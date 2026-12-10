package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/mcpserver"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

const (
	settingMCPEnabled = "mcp_enabled"
	settingMCPPort    = "mcp_port"
	settingMCPToken   = "mcp_token"

	// pageMCP marks a.runPage while an MCP request holds the engine. It matches no
	// workspace page, so every workbench page keeps showing the user's own queue.
	pageMCP = -1

	mcpIdlePoll = time.Second
	// mcpOutputDir is the subfolder of the output directory that MCP results go to.
	mcpOutputDir = "MCP"
)

// mcpState is the desktop-side state of the local MCP service. Actor-owned.
type mcpState struct {
	svc      *mcpserver.Service
	enabled  bool
	port     int
	token    string
	err      string
	progText string
	progress float64
	// runtimeReady overrides the managed-browser install check in tests.
	runtimeReady func(rows []store.Browser, platform string) bool
}

func (a *App) mcpInboxDir() string {
	return filepath.Join(mustWd(), mcpOutputDir, "inbox")
}

// mcpService lazily creates the service and clears reference images a previous
// process left behind when it exited mid-request.
func (a *App) mcpService() *mcpserver.Service {
	if a.mcp.svc == nil {
		inbox := a.mcpInboxDir()
		_ = os.RemoveAll(inbox)
		a.mcp.svc = mcpserver.New(mcpRunner{app: a}, inbox, currentVersion())
	}
	return a.mcp.svc
}

func (a *App) loadMCPSettings() {
	a.mcp.port = mcpserver.DefaultPort
	if a.store == nil {
		return
	}
	a.mcp.enabled = a.store.GetBool(settingMCPEnabled)
	if p := a.store.GetInt(settingMCPPort); p > 0 && p <= 65535 {
		a.mcp.port = p
	}
	a.mcp.token = strings.TrimSpace(a.store.Get(settingMCPToken))
}

func (a *App) ensureMCPToken() {
	if len(a.mcp.token) >= 16 {
		return
	}
	a.mcp.token = mcpserver.NewToken()
	if a.store != nil {
		a.store.Set(settingMCPToken, a.mcp.token)
	}
}

// applyMCP makes the listener match a.mcp.enabled, port and token. Runs on the actor.
func (a *App) applyMCP() {
	if !a.mcp.enabled {
		a.mcp.err = ""
		if a.mcp.svc != nil && a.mcp.svc.Running() {
			a.mcp.svc.Stop()
			logging.Log.Info("MCP 服务已关闭")
		}
		return
	}
	a.ensureMCPToken()
	if err := a.mcpService().Start(a.mcp.port, a.mcp.token); err != nil {
		a.mcp.err = err.Error()
		logging.Log.Errorf("启动 MCP 服务失败: %v", err)
		return
	}
	a.mcp.err = ""
	logging.Log.Info("MCP 服务已启动：%s", mcpserver.URL(a.mcp.port))
}

// startMCPFromSettings runs once at app start, after NewApp loaded the settings.
func (a *App) startMCPFromSettings() {
	if a.mcp.enabled {
		a.applyMCP()
	}
}

// stopMCPForShutdown cancels MCP requests before the actor stops, so a request
// waiting for the engine can no longer claim it during shutdown.
func (a *App) stopMCPForShutdown() {
	if a.mcp.svc != nil {
		a.mcp.svc.Stop()
	}
}

func (a *App) setMCPField(field, value string) bool {
	switch field {
	case "mcpEnabled":
		a.mcp.enabled = value == "true" || value == "1"
		if a.store != nil {
			a.store.SetInt(settingMCPEnabled, boolInt(a.mcp.enabled))
		}
	case "mcpPort":
		// Ignore partial or out-of-range input (the field commits while typing)
		// instead of clamping, so typing "47632" never restarts the listener on 1024.
		port := parseIntDefault(strings.TrimSpace(value), 0)
		if port < 1024 || port > 65535 || port == a.mcp.port {
			return true
		}
		a.mcp.port = port
		if a.store != nil {
			a.store.SetInt(settingMCPPort, port)
		}
	case "mcpResetToken":
		a.mcp.token = ""
		if a.store != nil {
			a.store.Set(settingMCPToken, "")
		}
		a.ensureMCPToken()
		a.pushToast("success", "已生成新的 MCP 访问令牌，旧令牌立即失效")
	default:
		return false
	}
	a.applyMCP()
	return true
}

// mcpClientConfig is the JSON snippet users paste into an MCP client config.
func (a *App) mcpClientConfig() string {
	token := a.mcp.token
	if token == "" {
		token = "<先开启 MCP 服务生成令牌>"
	}
	return fmt.Sprintf(`{
  "mcpServers": {
    "tulai": {
      "type": "http",
      "url": %q,
      "headers": {
        "Authorization": "Bearer %s"
      }
    }
  }
}`, mcpserver.URL(a.mcp.port), token)
}

func (a *App) mcpStatusLabel() string {
	switch {
	case !a.mcp.enabled:
		return "未开启"
	case a.mcp.err != "":
		return "启动失败"
	case a.mcp.svc == nil || !a.mcp.svc.Running():
		return "未运行"
	}
	queued, active := a.mcp.svc.Counts()
	switch {
	case active > 0 && queued > 0:
		return fmt.Sprintf("处理中 · 排队 %d", queued)
	case active > 0:
		return "处理中"
	default:
		return "运行中"
	}
}

func (a *App) mcpRunning() bool {
	return a.running && a.runPage == pageMCP
}

// mcpRunner adapts the desktop controller to mcpserver.Runner.
type mcpRunner struct {
	app *App
}

func (r mcpRunner) Providers(ctx context.Context) ([]mcpserver.ProviderInfo, error) {
	return callValue(r.app, ctx, r.app.mcpProviders)
}

func (r mcpRunner) Prepare(ctx context.Context, req mcpserver.Request) (mcpserver.Request, error) {
	type result struct {
		req mcpserver.Request
		err error
	}
	out, err := callValue(r.app, ctx, func() result {
		next, _, err := r.app.prepareMCPRequest(req)
		return result{next, err}
	})
	if err != nil {
		return req, err
	}
	return out.req, out.err
}

func (r mcpRunner) Run(ctx context.Context, req mcpserver.Request, hooks mcpserver.RunHooks) ([]mcpserver.TaskResult, error) {
	a := r.app
	claim, err := a.waitMCPClaim(ctx, req)
	if err != nil {
		return nil, err
	}
	if hooks.OnStart != nil {
		hooks.OnStart()
	}
	report := func() []mcpserver.TaskResult {
		view := a.engine.View()
		if view == nil || view == claim.previousView {
			return []mcpserver.TaskResult{}
		}
		return mcpTaskResults(view.Snapshot())
	}
	onTask := func(tasks.Task) {
		if hooks.OnProgress != nil {
			hooks.OnProgress(report())
		}
		a.postUI(func() { a.emit("workbench") })
	}
	onProgress := func(p tasks.Progress) {
		a.postUI(func() {
			if p.Total > 0 {
				a.mcp.progress = float64(p.Done) / float64(p.Total)
			}
			a.mcp.progText = fmt.Sprintf("MCP %d / %d", p.Done, p.Total)
			a.emit("shell", "workbench")
		})
	}
	runErr := a.engine.Run(ctx, claim.opts, onTask, onProgress)
	results := report()
	a.postUI(func() { a.releaseMCPClaim(claim) })
	if runErr != nil {
		runErr = errors.New(HumanReason(runErr.Error()))
	}
	return results, runErr
}

type mcpClaim struct {
	ok           bool
	err          error
	opts         tasks.Options
	previousView *tasks.QueueView
	runPage      int
	runPlatform  string
	useRunView   bool
}

// waitMCPClaim polls until the workbench is idle, then takes the engine for req.
func (a *App) waitMCPClaim(ctx context.Context, req mcpserver.Request) (mcpClaim, error) {
	for {
		if err := ctx.Err(); err != nil {
			return mcpClaim{}, err
		}
		// Background context: once fn is queued it must report back, otherwise a
		// claim that succeeded on the actor would leave a.running stuck.
		claim, err := callValue(a, context.Background(), func() mcpClaim { return a.claimMCPRun(ctx, req) })
		if err != nil {
			return mcpClaim{}, err
		}
		if claim.err != nil {
			return mcpClaim{}, claim.err
		}
		if claim.ok {
			return claim, nil
		}
		select {
		case <-ctx.Done():
			return mcpClaim{}, ctx.Err()
		case <-time.After(mcpIdlePoll):
		}
	}
}

// claimMCPRun takes the engine when nothing else runs. Runs on the actor.
func (a *App) claimMCPRun(ctx context.Context, req mcpserver.Request) mcpClaim {
	if ctx.Err() != nil {
		return mcpClaim{err: ctx.Err()}
	}
	if a.engine == nil {
		return mcpClaim{err: errors.New("图来调度引擎未就绪")}
	}
	if a.running || a.engine.IsRunning() || a.renameUpdateActive() || len(a.browserPending) > 0 {
		return mcpClaim{}
	}
	req, opts, err := a.prepareMCPRequest(req)
	if err != nil {
		return mcpClaim{err: err}
	}
	dir, err := EnsureOutputDir(filepath.Join(DefaultOutputDir(a.outputPath, mustWd()), mcpOutputDir))
	if err != nil {
		return mcpClaim{err: errors.New(HumanReason(err.Error()))}
	}
	opts.OutputPath = dir
	claim := mcpClaim{
		ok:           true,
		opts:         opts,
		previousView: a.engine.View(),
		runPage:      a.runPage,
		runPlatform:  a.runPlatform,
		useRunView:   a.useRunView,
	}
	a.running = true
	a.runPage = pageMCP
	a.runPlatform = ""
	a.useRunView = false
	a.mcp.progress = 0
	a.mcp.progText = "MCP 生成中"
	a.engine.SetSolver(captcha.Build(a.captchaConfig()))
	logging.Log.Info("MCP 请求开始执行：%s，%d 张参考图，生成 %d 次", req.Provider, len(req.Images), req.Count)
	a.emit("workbench", "shell", "browsers", "settings")
	return claim
}

// releaseMCPClaim mirrors the end of runQueue for an MCP run. Runs on the actor.
func (a *App) releaseMCPClaim(claim mcpClaim) {
	if a.runPage != pageMCP {
		return
	}
	a.running = false
	a.runPage, a.runPlatform, a.useRunView = claim.runPage, claim.runPlatform, claim.useRunView
	a.mcp.progText, a.mcp.progress = "", 0
	if a.browserDrawer != nil && a.manager != nil && !a.manager.IsRunning(a.browserDrawer.row.ID) {
		a.closeBrowserDrawer()
	}
	if a.manager != nil {
		for i := range a.browserRows {
			a.browserRows[i].IsRunning = a.manager.IsRunning(a.browserRows[i].ID)
		}
	}
	a.maybeInstallPending()
	a.emit("workbench", "shell", "browsers", "settings")
}

// prepareMCPRequest validates req against current accounts and settings and builds
// engine options. Runs on the actor.
func (a *App) prepareMCPRequest(req mcpserver.Request) (mcpserver.Request, tasks.Options, error) {
	rows := a.configuredBrowsers()
	spec, err := a.mcpProvider(req.Provider, rows)
	if err != nil {
		return req, tasks.Options{}, err
	}
	req.Provider = spec.Name
	if mcpAccountCount(rows, spec.Name) == 0 {
		return req, tasks.Options{}, fmt.Errorf("%s 没有可用账号，请先在图来的浏览器页添加并登录账号", spec.Name)
	}
	if !a.mcpRuntimeReady(rows, spec.Name) {
		return req, tasks.Options{}, errors.New("内置浏览器尚未安装，请先在图来里完成安装")
	}
	size, ratio, resolution, err := a.mcpOutputSize(spec.Name, req.Ratio, req.Resolution)
	if err != nil {
		return req, tasks.Options{}, err
	}
	req.Ratio, req.Resolution = ratio, resolution
	opts := a.baseTaskOptions(spec.Name)
	opts.Platforms = []string{spec.Name}
	opts.Prompts = []string{req.Prompt}
	opts.Images = append([]string(nil), req.Images...)
	opts.CombineImages = true
	opts.RepeatCount = req.Count
	opts.OutputSize = size
	return req, opts, nil
}

func (a *App) mcpProvider(raw string, rows []store.Browser) (provider.Spec, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		spec, ok := provider.Lookup(raw)
		if !ok {
			return provider.Spec{}, fmt.Errorf("未知服务商 %q，可选：%s", raw, strings.Join(mcpProviderIDs(), "、"))
		}
		return spec, nil
	}
	if spec, ok := provider.ByName(a.selectedPlatform()); ok && mcpAccountCount(rows, spec.Name) > 0 {
		return spec, nil
	}
	for _, spec := range provider.All() {
		if mcpAccountCount(rows, spec.Name) > 0 {
			return spec, nil
		}
	}
	return provider.Spec{}, errors.New("图来还没有可用的服务商账号，请先在浏览器页添加并登录账号")
}

func mcpProviderIDs() []string {
	all := provider.All()
	ids := make([]string, 0, len(all))
	for _, spec := range all {
		ids = append(ids, string(spec.ID))
	}
	return ids
}

func mcpAccountCount(rows []store.Browser, platform string) int {
	n := 0
	for _, row := range rows {
		if row.Platform == platform && !row.Disabled {
			n++
		}
	}
	return n
}

func (a *App) mcpRuntimeReady(rows []store.Browser, platform string) bool {
	if a.mcp.runtimeReady != nil {
		return a.mcp.runtimeReady(rows, platform)
	}
	if !browser.RuntimeSupported(runtime.GOOS, runtime.GOARCH, a.browserBackend) {
		return false
	}
	for _, kind := range browser.AccountEngines(rows, platform, a.browserBackend) {
		if _, ok := browser.InstalledRuntime(browser.ConfigDir(), kind); ok {
			return true
		}
	}
	return false
}

// mcpOutputSize starts from the workbench output preference and applies the
// requested ratio/resolution after checking them against the provider's caps.
func (a *App) mcpOutputSize(platform, ratio, resolution string) (tasks.OutputSize, string, string, error) {
	size := a.outputSizeFor(platform)
	caps := a.outputCapsFor(platform)
	if ratio = strings.TrimSpace(ratio); ratio != "" {
		switch {
		case isAutoLabelToken(caps, ratio):
			if !caps.SupportsAuto {
				return size, "", "", fmt.Errorf("%s 不支持自动比例，可选：%s", platform, strings.Join(caps.Ratios, "、"))
			}
			size.Ratio, size.AutoValue = "", caps.AutoValue
			ratio = "auto"
		default:
			picked := normalizeRatioInCaps(caps, ratio)
			if picked == "" {
				return size, "", "", fmt.Errorf("%s 不支持比例 %s，可选：%s", platform, ratio, strings.Join(caps.Ratios, "、"))
			}
			size.Ratio, size.AutoValue = picked, ""
			ratio = picked
		}
	}
	if resolution = strings.TrimSpace(resolution); resolution != "" {
		if len(caps.Resolutions) == 0 {
			return size, "", "", fmt.Errorf("%s 不支持指定分辨率", platform)
		}
		picked := normalizeResolutionInCaps(caps, resolution)
		if picked == "" {
			return size, "", "", fmt.Errorf("%s 不支持分辨率 %s，可选：%s", platform, resolution, strings.Join(caps.Resolutions, "、"))
		}
		size.Resolution = picked
		resolution = picked
	}
	if err := size.ValidateFor(platform); err != nil {
		return size, "", "", fmt.Errorf("%s输出尺寸：%w", platform, err)
	}
	return size, ratio, resolution, nil
}

// mcpProviders lists every provider with account counts and output caps. Runs on the actor.
func (a *App) mcpProviders() []mcpserver.ProviderInfo {
	rows := a.configuredBrowsers()
	def, _ := a.mcpProvider("", rows)
	all := provider.All()
	out := make([]mcpserver.ProviderInfo, 0, len(all))
	for _, spec := range all {
		info := mcpserver.ProviderInfo{
			ID:          string(spec.ID),
			Name:        spec.Name,
			Default:     spec.ID == def.ID,
			Ratios:      []string{},
			Resolutions: []string{},
		}
		for _, row := range rows {
			if row.Platform != spec.Name || row.Disabled {
				continue
			}
			info.Accounts++
			if row.IsLoggedIn {
				info.LoggedIn++
			}
		}
		caps := a.outputCapsFor(spec.Name)
		info.Ratios = append(info.Ratios, caps.Ratios...)
		info.Resolutions = append(info.Resolutions, caps.Resolutions...)
		info.SupportsAuto = caps.SupportsAuto
		out = append(out, info)
	}
	return out
}

func mcpTaskResults(items []tasks.Task) []mcpserver.TaskResult {
	out := make([]mcpserver.TaskResult, 0, len(items))
	for _, t := range items {
		res := mcpserver.TaskResult{
			Index:   t.Index,
			Status:  mcpTaskStatus(t.Status),
			Account: t.AccountName,
			Results: []string{},
		}
		if t.Error != "" && t.Status != tasks.StatusSuccess {
			res.Error = HumanReason(t.Error)
		}
		for _, path := range t.Results {
			if abs, err := filepath.Abs(path); err == nil {
				path = abs
			}
			res.Results = append(res.Results, path)
		}
		out = append(out, res)
	}
	return out
}

func mcpTaskStatus(s tasks.Status) string {
	switch s {
	case tasks.StatusRunning, tasks.StatusRetry:
		return mcpserver.TaskRunning
	case tasks.StatusSuccess:
		return mcpserver.TaskSucceeded
	case tasks.StatusFailed:
		return mcpserver.TaskFailed
	case tasks.StatusSkipped:
		return mcpserver.TaskSkipped
	case tasks.StatusNeedsUser, tasks.StatusAwaitUser:
		return mcpserver.TaskNeedsUser
	case tasks.StatusNeedsReview:
		return mcpserver.TaskNeedsReview
	default:
		return mcpserver.TaskPending
	}
}
