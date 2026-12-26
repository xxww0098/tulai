// Package kernel manages a dedicated Chromium runtime through private pipes.
package kernel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xxww0098/tulai/fingerprint/network"
	"github.com/xxww0098/tulai/fingerprint/profile"
)

// The launch command may appear more than once in a Playwright error. Keep
// failure codes and lock diagnostics, but never include private switch values.
var launchSecrets = regexp.MustCompile(`(?i)(--(?:moltskin-(?:geolocation|hardware-seed|[a-z-]+-noise)|proxy-server)=)[^\s]+|((?:https?|socks5)://)[^\s/]+@`)
var ansiEscapeRe = regexp.MustCompile("\x1b\\[[0-9;]*[a-zA-Z]")

func stripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

// Playwright includes the full command line and a suggestion to disable
// sandboxing. Keep the sandbox required and expose a concise remedy instead.
func launchError(err error) error {
	message := err.Error()
	if strings.Contains(message, "Chromium sandboxing failed!") ||
		strings.Contains(message, "No usable sandbox!") ||
		strings.Contains(message, "Running as root without --no-sandbox") {
		return errors.New("Chromium 无法启用沙箱。请使用普通用户运行图来，并确认系统允许浏览器创建用户命名空间。")
	}
	if launchSecrets.MatchString(message) {
		return errors.New(launchSecrets.ReplaceAllString(message, "$1$2[redacted]"))
	}
	return err
}

// Options describes a managed launch. The runtime supplies the executable and
// profile.Ensure supplies the account's identity and display preferences.
type Options struct {
	Profile           string   `json:"profile"`
	Proxy             string   `json:"proxy,omitempty"`
	DirectNetwork     bool     `json:"directNetwork,omitempty"`
	Headless          bool     `json:"headless"`
	CollisionRoots    []string `json:"-"`
	IgnoreHTTPSErrors bool     `json:"ignoreHTTPSErrors,omitempty"`
	// Only the local inspector can temporarily reuse an account's device.
	snapshot *profile.Profile
}

type launchParams struct {
	Options
	profile.Preferences
	Identity       profile.Identity `json:"identity"`
	Family         string           `json:"family"`
	FixedScreen    bool             `json:"fixedScreen"`
	Mobile         bool             `json:"mobile"`
	Graphics       profile.Graphics `json:"graphics"`
	Capabilities   []string         `json:"capabilities"`
	Executable     string           `json:"executable"`
	ProductVersion string           `json:"productVersion"`
}

type Event struct {
	Event  string          `json:"event"`
	Target string          `json:"target"`
	Data   json.RawMessage `json:"data"`
}

type reply struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
	Event
}

type Process struct {
	child           *os.Process
	job             *processJob
	profile         string
	in              io.WriteCloser
	ctx             context.Context
	cancel          context.CancelFunc
	done            chan struct{}
	writeMu         sync.Mutex
	mu              sync.Mutex
	pending         map[int64]chan reply
	listeners       map[int64]func(Event)
	next            atomic.Int64
	closeOnce       sync.Once
	Page            string
	ChromiumVersion string
	inspection      inspectionInput
}

func (p *Process) releaseJob() {
	if p != nil && p.job != nil {
		p.job.Close()
	}
}

func (rt Runtime) launchParams(ctx context.Context, opts Options) (launchParams, error) {
	if err := checkProfileVersion(opts.Profile, rt.Version); err != nil {
		return launchParams{}, err
	}
	var saved profile.Profile
	var err error
	if opts.snapshot != nil {
		saved = *opts.snapshot
	} else {
		saved, err = profile.Ensure(ctx, opts.Profile, opts.CollisionRoots)
		if err != nil {
			return launchParams{}, fmt.Errorf("读取指纹配置: %w", err)
		}
	}
	rt, err = rt.selectVersion(saved.KernelVersion)
	if err != nil {
		return launchParams{}, err
	}
	if saved.KernelVersion != "" {
		if err := checkProfileVersion(opts.Profile, rt.Version); err != nil {
			return launchParams{}, err
		}
	}
	device, err := saved.Device()
	if err != nil {
		return launchParams{}, err
	}
	return launchParams{Options: opts, Preferences: saved.Preferences, Identity: device.Identity, Family: device.Family,
		Mobile: device.Mobile, FixedScreen: device.FixedScreen, Graphics: device.Graphics,
		Executable: rt.Executable, ProductVersion: rt.Version}, nil
}

// Start opens the selected managed Chromium runtime for this profile.
func Start(ctx context.Context, dataDir string, options Options, stderr io.Writer) (*Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	options.Proxy = strings.TrimSpace(options.Proxy)
	if options.DirectNetwork && options.Proxy != "" {
		return nil, errors.New("浏览器直连模式不能同时指定代理")
	}
	runtime, ok := Installed(dataDir)
	if !ok {
		return nil, errors.New("Chromium 尚未准备好，请先在「设置 → 浏览器与网络」安装 Chromium")
	}
	if strings.TrimSpace(options.Profile) == "" || filepath.Clean(options.Profile) == "." {
		return nil, errors.New("缺少浏览器账号资料目录")
	}
	profile, err := filepath.Abs(options.Profile)
	if err != nil {
		return nil, err
	}
	if err := writeDriverFiles(runtime.Dir, bridgeScripts); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(profile); err != nil || !info.IsDir() {
		return nil, errors.New("浏览器资料必须是独立目录")
	}
	options.Profile = profile

	var previous error
	for {
		p, err := startOnce(ctx, runtime, options, stderr, previous)
		if err == nil || errors.Is(err, ErrProfileInUse) {
			return p, err
		}
		if ctx.Err() != nil || !IsProfileInUseError(err) {
			return nil, fmt.Errorf("启动 Chromium: %w", err)
		}
		if previous != nil {
			return nil, &ProfileInUseError{
				Summary: "该账号浏览器资料仍被残留进程占用，请关闭残留的图来浏览器进程或重启应用后重试",
				Detail:  err.Error(),
			}
		}
		previous = err
	}
}

func startOnce(ctx context.Context, runtime Runtime, options Options, stderr io.Writer, previous error) (*Process, error) {
	// Take ownership before touching Chromium's locks, including on a retry.
	// A different account may use the same installed browser concurrently.
	release, err := ReserveProfile(options.Profile)
	if err != nil {
		return nil, err
	}
	started := false
	defer func() {
		if !started {
			release()
		}
	}()
	params, err := runtime.launchParams(ctx, options)
	if err != nil {
		return nil, err
	}
	runtime.Executable, runtime.Version = params.Executable, params.ProductVersion
	params.Capabilities, err = runtime.capabilities(ctx)
	if err != nil {
		return nil, err
	}
	if err = checkCapabilities(params.Preferences, params.Capabilities); err != nil {
		return nil, err
	}
	// Only this explicit account opt-in can cause a lookup at launch. Never
	// send a diagnostic from a temporary offline inspection or installer.
	input := newInspectionInput(params)
	if params.FollowExit && options.snapshot == nil {
		exit, err := network.Check(ctx, options.Proxy)
		if err != nil {
			return nil, fmt.Errorf("无法匹配出口地区，可在指纹设置中关闭启动时匹配: %w", err)
		}
		if exit.Language == "" || exit.Timezone == "" {
			return nil, errors.New("出口服务未提供完整的语言与时区，请改用手动设置")
		}
		params.Lang, params.Timezone = exit.Language, exit.Timezone
		input.language, input.timezone = params.Lang, params.Timezone
	}
	if previous != nil {
		if profileReclaimFn(ctx, runtime.Executable, options.Profile).OtherAppRunning {
			return nil, &ProfileInUseError{
				OtherAppRunning: true,
				Detail:          previous.Error(),
				Summary:         "该账号资料正被另一个运行中的图来进程占用，请先关闭重复打开的图来窗口后重试",
			}
		}
	} else {
		removeStaleProfileLocks(options.Profile)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := []string{filepath.Join(runtime.Dir, "bridge.mjs")}
	cmd := exec.Command(runtime.Node, args...)
	cmd.Dir = runtime.Dir
	cmd.Env = browserRuntimeEnv(runtime.Dir, options.DirectNetwork)
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, writer, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	cmd.Stdout = writer
	configureCommand(cmd)
	cmd.WaitDelay = 3 * time.Second
	err = cmd.Start()
	_ = writer.Close()
	if err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	started = true
	job := attachProcessJob(cmd.Process.Pid)
	life, cancel := context.WithCancel(context.Background())
	p := &Process{
		inspection: input,
		child:      cmd.Process,
		job:        job,
		profile:    options.Profile,
		in:         in,
		ctx:        life,
		cancel:     cancel,
		done:       make(chan struct{}),
		pending:    map[int64]chan reply{},
		listeners:  map[int64]func(Event){},
	}
	registerActiveProfile(options.Profile, p)
	go func() {
		p.read(out)
		_ = out.Close()
		_ = cmd.Wait()
		p.releaseJob()
		unregisterActiveProfile(p.profile, p)
		release()
		cancel()
		close(p.done)
	}()
	var result struct {
		TargetID string `json:"targetId"`
		Version  string `json:"version"`
	}
	if err := p.Call(ctx, "", "start", params, &result); err != nil {
		p.Close()
		return nil, launchError(err)
	}
	// Confirm the full product version on each private pipe before exposing
	// a page handle, even when the installation was verified in an earlier run.
	expected, _, _ := strings.Cut(runtime.Version, "-v")
	if result.Version != expected || expected == "" {
		p.Close()
		return nil, fmt.Errorf("预期 Chromium %s，实际启动的内核版本为 %q", expected, result.Version)
	}
	if result.TargetID == "" {
		p.Close()
		return nil, errors.New("Chromium 没有返回可用的页面")
	}
	p.Page, p.ChromiumVersion = result.TargetID, result.Version
	return p, nil
}

func (p *Process) read(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 128<<20)
	for scanner.Scan() {
		var msg reply
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			continue
		}
		if msg.ID != 0 {
			p.mu.Lock()
			ch := p.pending[msg.ID]
			delete(p.pending, msg.ID)
			p.mu.Unlock()
			if ch != nil {
				ch <- msg
			}
			continue
		}
		if msg.Event.Event == "" {
			continue
		}
		p.mu.Lock()
		listeners := make([]func(Event), 0, len(p.listeners))
		for _, fn := range p.listeners {
			listeners = append(listeners, fn)
		}
		p.mu.Unlock()
		for _, fn := range listeners {
			fn(msg.Event)
		}
	}
	p.mu.Lock()
	pending := p.pending
	p.pending = map[int64]chan reply{}
	p.mu.Unlock()
	for _, ch := range pending {
		ch <- reply{Error: "browser driver closed"}
	}
}

func (p *Process) write(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err = p.in.Write(data)
	return err
}

func (p *Process) Call(ctx context.Context, target, method string, params, out any) error {
	if p == nil {
		return errors.New("账号浏览器尚未启动")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	id := p.next.Add(1)
	ch := make(chan reply, 1)
	p.mu.Lock()
	if p.ctx.Err() != nil {
		p.mu.Unlock()
		return errors.New("账号浏览器已关闭")
	}
	p.pending[id] = ch
	p.mu.Unlock()
	timeout := int64(60000)
	if deadline, ok := ctx.Deadline(); ok {
		timeout = max(1, time.Until(deadline).Milliseconds())
	}
	if err := p.write(map[string]any{"id": id, "target": target, "method": method, "params": params, "timeout": timeout}); err != nil {
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
		return err
	}
	select {
	case msg := <-ch:
		if msg.Error != "" {
			return errors.New(stripANSI(msg.Error))
		}
		if out != nil && len(msg.Result) > 0 {
			return json.Unmarshal(msg.Result, out)
		}
		return nil
	case <-ctx.Done():
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
		_ = p.write(map[string]any{"id": id, "method": "cancel"})
		return ctx.Err()
	case <-p.ctx.Done():
		return errors.New("账号浏览器已关闭")
	}
}

func (p *Process) Context() context.Context { return p.ctx }
func (p *Process) Alive() bool              { return p != nil && p.ctx.Err() == nil }
func (p *Process) PID() int {
	if p == nil || p.child == nil {
		return 0
	}
	return p.child.Pid
}

// Subscribe callbacks must return promptly; page calls belong in a separate goroutine.
func (p *Process) Subscribe(listener func(Event)) func() {
	id := p.next.Add(1)
	p.mu.Lock()
	p.listeners[id] = listener
	p.mu.Unlock()
	return func() { p.mu.Lock(); delete(p.listeners, id); p.mu.Unlock() }
}

// Close lets the browser flush its profile before the private launcher exits.
func (p *Process) Close() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = p.Call(ctx, "", "Browser.close", nil, nil)
		cancel()
		_ = p.in.Close()
		select {
		case <-p.done:
		case <-time.After(3 * time.Second):
			_ = killProcessTree(p.child)
			<-p.done
		}
	})
}

func browserRuntimeEnv(dir string, direct bool) []string {
	env := runtimeEnv("", dir)
	if !direct {
		return env
	}
	return slices.DeleteFunc(env, func(item string) bool {
		key, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(key) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NPM_CONFIG_PROXY", "NPM_CONFIG_HTTP_PROXY", "NPM_CONFIG_HTTPS_PROXY":
			return true
		default:
			return false
		}
	})
}

func runtimeEnv(proxy, dir string) []string {
	inherited := os.Environ()
	env := make([]string, 0, len(inherited)+6)
	for _, item := range inherited {
		key, _, _ := strings.Cut(item, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "NAPI_RS_") || key == "FONTCONFIG_FILE" || key == "TULAI_FINGERPRINT_MIRROR" || key == "TULAI_FINGERPRINT_MIRRORS" || key == "TULAI_FINGERPRINT_DIRECT_FIRST" || key == "TULAI_FINGERPRINT_ARCHIVE" || key == "TULAI_FINGERPRINT_URL" || key == "TULAI_FINGERPRINT_DEST" {
			continue
		}
		env = append(env, item)
	}
	if proxy != "" {
		env = append(env, "HTTPS_PROXY="+proxy, "HTTP_PROXY="+proxy, "npm_config_proxy="+proxy, "npm_config_https_proxy="+proxy)
	}
	return append(env, "NODE_USE_ENV_PROXY=1", "NO_COLOR=1", "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1")
}

// Evaluate runs an expression on the initial page and decodes its JSON result.
// Use Call when targeting another page or invoking a lower-level command.
func (p *Process) Evaluate(ctx context.Context, expression string, dst any) error {
	var reply struct {
		Result struct {
			Value json.RawMessage `json:"value"`
			Type  string          `json:"type"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.Call(ctx, p.Page, "Runtime.evaluate", map[string]string{"expression": expression}, &reply); err != nil {
		return err
	}
	if reply.Exception != nil {
		return fmt.Errorf("页面脚本执行失败: %s", reply.Exception.Text)
	}
	if dst == nil {
		return nil
	}
	if reply.Result.Type == "undefined" || len(reply.Result.Value) == 0 {
		return errors.New("页面脚本没有返回值")
	}
	return json.Unmarshal(reply.Result.Value, dst)
}
