package kernel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/fingerprint/profile"
)

func (index activationIndex) verified(dir string) []activation {
	if _, ok := index.activation.runtime(dir); !ok {
		return nil
	}
	entries := []activation{index.activation}
	last, _ := versionParts(index.Version)
	for _, entry := range index.Previous {
		v, valid := versionParts(entry.Version)
		if !valid || slices.Compare(v[:], last[:]) >= 0 {
			continue
		}
		if _, ok := entry.runtime(dir); ok {
			entries = append(entries, entry)
			last = v
		}
	}
	return entries
}

// Select from the managed activation history only. An unavailable pin must not
// silently move a profile to a different release.
func (rt Runtime) selectVersion(pin string) (Runtime, error) {
	if pin == "" || pin == rt.Version {
		return rt, nil
	}
	for _, entry := range installedBuilds(rt.Dir).verified(rt.Dir) {
		if entry.Version == pin {
			if match, ok := entry.runtime(rt.Dir); ok {
				return match, nil
			}
		}
	}
	return Runtime{}, errors.New("该账号固定的 Chromium 版本不可用，请在指纹设置中选择已安装版本或跟随更新")
}

type Edition struct {
	Version      string   `json:"version"`
	Active       bool     `json:"active"`
	Capabilities []string `json:"capabilities"`
	Problem      string   `json:"problem,omitempty"`
}

// Editions never exposes paths or accepts a caller-provided executable.
func Editions(ctx context.Context, dataDir string) []Edition {
	editions := []Edition{}
	active, ok := Installed(dataDir)
	if !ok {
		return editions
	}
	for _, entry := range installedBuilds(active.Dir).verified(active.Dir) {
		rt, ok := entry.runtime(active.Dir)
		if !ok {
			continue
		}
		e := Edition{Version: entry.Version, Active: len(editions) == 0}
		caps, err := rt.capabilities(ctx)
		if err != nil {
			e.Problem = err.Error()
		}
		e.Capabilities = append([]string{}, caps...)
		editions = append(editions, e)
	}
	return editions
}

type capabilityKey struct {
	path, version  string
	size, modified int64
}

func (rt Runtime) capabilityKey() (capabilityKey, error) {
	file, err := os.Lstat(rt.Executable)
	if err != nil || !file.Mode().IsRegular() {
		return capabilityKey{}, errors.New("Chromium 文件不可用")
	}
	return capabilityKey{rt.Executable, rt.Version, file.Size(), file.ModTime().UnixNano()}, nil
}

var capabilityCache sync.Map // capabilityKey -> []string, immutable after publication
var capabilityName = regexp.MustCompile(`^moltskin-([a-z][a-z0-9-]{1,63})$`)

func parseCapabilities(raw, version string) ([]string, error) {
	product, _, _ := strings.Cut(version, "-v")
	header, body, ok := strings.Cut(raw, "\n")
	if !ok || !slices.Contains(strings.Fields(header), product) || len(raw) > 32768 {
		return nil, fmt.Errorf("Chromium 能力清单与所选版本 %s 不一致", version)
	}
	var caps []string
	for _, line := range strings.Fields(body) {
		if match := capabilityName.FindStringSubmatch(line); match != nil {
			caps = append(caps, match[1])
		}
	}
	slices.Sort(caps)
	caps = slices.Compact(caps)
	for _, required := range []string{"hardware-profile", "canvas-noise", "screen-metrics", "locale"} {
		if !slices.Contains(caps, required) {
			return nil, fmt.Errorf("Chromium 缺少必需能力 %s", required)
		}
	}
	return caps, nil
}

func (rt Runtime) capabilities(ctx context.Context) ([]string, error) {
	key, err := rt.capabilityKey()
	if err != nil {
		return nil, err
	}
	if cached, ok := capabilityCache.Load(key); ok {
		return cached.([]string), nil
	}
	// The version switch exits in ChromeMain before a browser is created.
	// Isolate even this query from login profiles and the system keychain.
	dir, err := os.MkdirTemp("", "tulai-chromium-version-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	args := []string{"--user-data-dir=" + dir, "--version", "--moltskin-capabilities"}
	if runtime.GOOS == "darwin" {
		args = append(args, "--use-mock-keychain")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, rt.Executable, args...)
	cmd.Env = browserRuntimeEnv(rt.Dir, true)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	configureCommand(cmd)
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法读取 Chromium 能力清单，请检查内核安装")
	}
	caps, err := parseCapabilities(string(data), rt.Version)
	if err == nil {
		capabilityCache.Store(key, caps)
	}
	return caps, err
}

// ValidatePreferences is shared by the editor and batch preflight. Allow
// preparing unpinned preferences before a runtime has been installed.
func ValidatePreferences(ctx context.Context, dataDir string, prefs profile.Preferences, dirs ...string) error {
	if err := prefs.Validate(); err != nil {
		return err
	}
	rt, ok := Installed(dataDir)
	if !ok {
		if prefs.KernelVersion != "" {
			return errors.New("请先安装选定的 Chromium 版本")
		}
		return nil
	}
	rt, err := rt.selectVersion(prefs.KernelVersion)
	if err != nil {
		return err
	}
	// Check all targets before saving the first one. Launch repeats this
	// check under the profile reservation in case another process ran since.
	for _, dir := range dirs {
		if err := checkProfileVersion(dir, rt.Version); err != nil {
			return err
		}
	}
	caps, err := rt.capabilities(ctx)
	if err != nil {
		return err
	}
	return checkCapabilities(prefs, caps)
}

func checkCapabilities(p profile.Preferences, caps []string) error {
	requireGraphics := p.Platform != "" || (p.GPU != "" && p.GPU != "native")
	for _, check := range []struct {
		active     bool
		capability string
	}{
		{p.Platform != "", "platform"},
		{strings.HasPrefix(p.Platform, "ios:") || strings.HasPrefix(p.Platform, "android:"), "mobile"},
		{p.Display != "" || p.Platform != "", "screen-avail"},
		{requireGraphics, "webgl-info"},
		{requireGraphics, "webgpu"},
		{p.Canvas == "block", "block-canvas-readback"},
		{p.Audio == "noise", "audio-noise"},
		{p.ClientRects == "noise", "client-rects-noise"},
		{p.Fonts == "restrict", "disable-local-font-access"},
		{p.Fonts == "restrict", "font-filter"},
		{p.Fonts == "restrict", "font-filter-profiles"},
		{p.Speech == "factory", "speech-factory-only"},
		{p.Speech == "locale", "speech-voices"},
		{p.Geolocation == "block", "block-geolocation"},
		{p.Geolocation == "custom", "geolocation"},
		{p.MediaCapture == "block", "block-media-capture"},
		{p.WebGL == "block", "block-webgl-debug-info"},
	} {
		if check.active && !slices.Contains(caps, check.capability) {
			return fmt.Errorf("所选 Chromium 不支持 %s，请更换已安装版本或调整指纹设置", check.capability)
		}
	}
	return nil
}
