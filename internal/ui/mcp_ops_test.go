package ui

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xxww0098/tulai/internal/mcpserver"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

func newMCPTestApp(t *testing.T, platforms ...string) (*App, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for i, platform := range platforms {
		if _, err := st.AddBrowser(platform, platform+"账号", filepath.Join(dir, "profile", string(rune('a'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(st, nil, tasks.NewEngine(st, nil, nil, dir), dir)
	a.outputPath = filepath.Join(dir, "out")
	a.mcp.runtimeReady = func([]store.Browser, string) bool { return true }
	return a, st, dir
}

func TestMCPPrepareResolvesProviderAndOutputSize(t *testing.T) {
	a, _, dir := newMCPTestApp(t, "即梦", "豆包")
	refs := []string{filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")}

	req, opts, err := a.prepareMCPRequest(mcpserver.Request{
		Provider: "jimeng", Prompt: "融合两张图", Images: refs, Count: 3, Ratio: "21:9", Resolution: "4k",
	})
	if err != nil {
		t.Fatal(err)
	}
	if req.Provider != "即梦" || req.Ratio != "21:9" || req.Resolution != "4K" {
		t.Fatalf("req = %+v", req)
	}
	if !opts.CombineImages || opts.Wash || opts.Fission || opts.UseSuffix || opts.StructuredPrompt != "" {
		t.Fatalf("opts must be a plain combined free-generation run: %+v", opts)
	}
	if len(opts.Platforms) != 1 || opts.Platforms[0] != "即梦" || opts.RepeatCount != 3 || len(opts.Images) != 2 {
		t.Fatalf("opts = %+v", opts)
	}
	if opts.OutputSize.Ratio != "21:9" || opts.OutputSize.Resolution != "4K" {
		t.Fatalf("output size = %+v", opts.OutputSize)
	}
	queue := tasks.BuildQueue(opts, map[string][]int64{"即梦": {1}})
	if len(queue) != 3 || len(queue[0].Images) != 2 || queue[0].Prompt != "融合两张图" {
		t.Fatalf("queue = %+v", queue)
	}

	auto, _, err := a.prepareMCPRequest(mcpserver.Request{Provider: "豆包", Prompt: "猫", Count: 1, Ratio: "auto"})
	if err != nil || auto.Ratio != "auto" {
		t.Fatalf("auto ratio: req=%+v err=%v", auto, err)
	}

	bad := []mcpserver.Request{
		{Provider: "nope", Prompt: "x", Count: 1},
		{Provider: "gemini", Prompt: "x", Count: 1},                   // no account
		{Provider: "jimeng", Prompt: "x", Count: 1, Ratio: "5:1"},     // unsupported ratio
		{Provider: "doubao", Prompt: "x", Count: 1, Resolution: "4K"}, // doubao has no resolution menu
	}
	for _, r := range bad {
		if _, _, err := a.prepareMCPRequest(r); err == nil {
			t.Errorf("%+v: want error", r)
		}
	}

	a.mcp.runtimeReady = func([]store.Browser, string) bool { return false }
	if _, _, err := a.prepareMCPRequest(mcpserver.Request{Provider: "豆包", Prompt: "x", Count: 1}); err == nil || !strings.Contains(err.Error(), "内置浏览器") {
		t.Fatalf("missing runtime err = %v", err)
	}
}

func TestMCPDefaultProviderPrefersWorkbenchSelection(t *testing.T) {
	a, _, _ := newMCPTestApp(t, "千问", "Gemini")
	a.setSinglePlatform("Gemini")
	req, _, err := a.prepareMCPRequest(mcpserver.Request{Prompt: "x", Count: 1})
	if err != nil || req.Provider != "Gemini" {
		t.Fatalf("selected provider: req=%+v err=%v", req, err)
	}
	// Selected provider without accounts falls back to the first provider that has one.
	a.setSinglePlatform("豆包")
	req, _, err = a.prepareMCPRequest(mcpserver.Request{Prompt: "x", Count: 1})
	if err != nil || req.Provider != "千问" {
		t.Fatalf("fallback provider: req=%+v err=%v", req, err)
	}
	infos := a.mcpProviders()
	if len(infos) != 5 {
		t.Fatalf("providers = %+v", infos)
	}
	for _, info := range infos {
		if info.Ratios == nil || info.Resolutions == nil {
			t.Fatalf("%s: nil slices serialize as null", info.ID)
		}
		if info.Default != (info.Name == "千问") {
			t.Fatalf("default flag on %+v", info)
		}
	}
}

func TestMCPClaimWaitsForWorkbenchAndRestoresRunState(t *testing.T) {
	a, _, _ := newMCPTestApp(t, "豆包")
	ctx := context.Background()
	req := mcpserver.Request{Provider: "豆包", Prompt: "x", Count: 1}

	a.running, a.runPage = true, pageWash
	if claim := a.claimGeneration(ctx, req, mcpOutputDir); claim.ok || claim.err != nil {
		t.Fatalf("claim during workbench run = %+v", claim)
	}

	a.running, a.runPage, a.useRunView = false, pageWash, true
	claim := a.claimGeneration(ctx, req, mcpOutputDir)
	if !claim.ok || claim.err != nil {
		t.Fatalf("idle claim = %+v", claim)
	}
	if !a.running || !a.mcpRunning() || a.runPage != pageMCP {
		t.Fatalf("running=%v runPage=%d", a.running, a.runPage)
	}
	if want := filepath.Join(a.outputPath, mcpOutputDir); claim.opts.OutputPath != want {
		t.Fatalf("output path = %q, want %q", claim.opts.OutputPath, want)
	}
	if got := a.buildWorkbenchStartLabel(true, 1); got != "停止 MCP 任务" {
		t.Fatalf("start label = %q", got)
	}
	a.mcp.progText = "MCP 1 / 2"
	if sh := a.buildShellState(); !sh.Running || sh.ProgText != "MCP 1 / 2" {
		t.Fatalf("shell = running %v prog %q", sh.Running, sh.ProgText)
	}
	if q := a.workspaceQueue(a.selectedPlatform(), pageHome); len(q) != 0 {
		t.Fatalf("workbench must not show the MCP queue, got %d tasks", len(q))
	}

	a.releaseMCPClaim(claim)
	if a.running || a.runPage != pageWash || !a.useRunView || a.mcp.progText != "" {
		t.Fatalf("after release running=%v runPage=%d useRunView=%v prog=%q", a.running, a.runPage, a.useRunView, a.mcp.progText)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if claim := a.claimGeneration(canceled, req, mcpOutputDir); claim.ok || claim.err == nil {
		t.Fatalf("canceled claim = %+v", claim)
	}
}

func TestMCPSettingsToggleTokenAndConfig(t *testing.T) {
	a, st, _ := newMCPTestApp(t, "豆包")
	a.StartActor()
	t.Cleanup(func() {
		a.stopMCPForShutdown()
		a.StopActor()
	})
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()

	svc := &SettingsService{app: a}
	ctx := context.Background()
	if s := svc.GetSettingsState(ctx); s.McpEnabled || s.McpStatus != "未开启" {
		t.Fatalf("default = %+v", s)
	}
	for _, partial := range []string{"80", "4", "70000", "abc"} {
		svc.SetSettingField(ctx, "mcpPort", partial)
		if a.mcp.port != mcpserver.DefaultPort {
			t.Fatalf("port %q should be ignored, got %d", partial, a.mcp.port)
		}
	}
	svc.SetSettingField(ctx, "mcpPort", strconv.Itoa(port))
	svc.SetSettingField(ctx, "mcpEnabled", "true")
	s := svc.GetSettingsState(ctx)
	if !s.McpEnabled || s.McpStatus != "运行中" || s.McpError != "" {
		t.Fatalf("enabled = status %q err %q", s.McpStatus, s.McpError)
	}
	if len(s.McpToken) < 32 || st.Get(settingMCPToken) != s.McpToken || !st.GetBool(settingMCPEnabled) || st.GetInt(settingMCPPort) != port {
		t.Fatalf("token/settings not persisted: %+v", s)
	}
	if s.McpURL != mcpserver.URL(port) || !strings.Contains(s.McpConfig, s.McpURL) || !strings.Contains(s.McpConfig, "Bearer "+s.McpToken) {
		t.Fatalf("config = %s", s.McpConfig)
	}

	old := s.McpToken
	svc.SetSettingField(ctx, "mcpResetToken", "")
	if s = svc.GetSettingsState(ctx); s.McpToken == old || s.McpStatus != "运行中" {
		t.Fatalf("reset token = %q status %q", s.McpToken, s.McpStatus)
	}

	// A fresh app restores the persisted settings and starts the listener.
	svc.SetSettingField(ctx, "mcpEnabled", "false")
	if s = svc.GetSettingsState(ctx); s.McpStatus != "未开启" || a.mcp.svc.Running() {
		t.Fatalf("disabled = %q", s.McpStatus)
	}
	st.SetInt(settingMCPEnabled, 1)
	b := NewApp(st, nil, nil, t.TempDir())
	b.startMCPFromSettings()
	t.Cleanup(b.stopMCPForShutdown)
	if !b.mcp.enabled || b.mcp.port != port || b.mcp.token != s.McpToken || b.mcp.svc == nil || !b.mcp.svc.Running() {
		t.Fatalf("restored state = %+v", b.mcp)
	}
}
