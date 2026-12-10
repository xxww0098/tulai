package ui

import (
	"context"
	"strings"

	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/mcpserver"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/tasks"
)

// SettingsService exposes application settings and preferences IPCs.
type SettingsService struct {
	app *App
}

// ProviderSettingDTO carries per-provider concurrency and daily-cap settings keyed by provider.ID.
type ProviderSettingDTO struct {
	ConcurrencyAuto bool `json:"concurrencyAuto"`
	ConcurrencyMax  int  `json:"concurrencyMax"`
	DailyCap        int  `json:"dailyCap"`
}

// SettingsStateDTO represents all configurable application preferences.
type SettingsStateDTO struct {
	Tab                int                           `json:"tab"` // 0: 常规与输出 1: 账号与任务 2: 网络与高级 3: 关于与更新
	OutputPath         string                        `json:"outputPath"`
	ResolvedOutput     string                        `json:"resolvedOutput"`
	GenAutoNumber      bool                          `json:"genAutoNumber"`
	WashAutoNumber     bool                          `json:"washAutoNumber"`
	NumPrefix          string                        `json:"numPrefix"`
	NumStart           int                           `json:"numStart"`
	NumWidth           int                           `json:"numWidth"`
	DlDir              string                        `json:"dlDir"`
	ResolvedDlDir      string                        `json:"resolvedDlDir"`
	DownloadConc       int                           `json:"downloadConc"`
	DownloadRetries    int                           `json:"downloadRetries"`
	DownloadRateKB     int                           `json:"downloadRateKb"`
	AutoDeleteHistory  bool                          `json:"autoDeleteHistory"`
	Providers          map[string]ProviderSettingDTO `json:"providers"`
	SendStrategy       string                        `json:"sendStrategy"`
	RetryCount         int                           `json:"retryCount"`
	SendWait           int                           `json:"sendWait"`
	WaitBefore         int    `json:"waitBefore"`
	WaitResult         bool   `json:"waitResult"`
	WaitResultSeconds  int    `json:"waitResultSeconds"`
	TaskSwitch         bool   `json:"taskSwitch"`
	SwitchCount        int    `json:"switchCount"`
	StartBrowserIdx    int    `json:"startBrowserIdx"`
	TaskBrowserVisible bool   `json:"taskBrowserVisible"`
	RiskyWords         string `json:"riskyWords"`
	ProxyCustom        bool   `json:"proxyCustom"`
	ProxyURL           string `json:"proxyUrl"`
	CaptchaEnabled     bool   `json:"captchaEnabled"`
	CaptchaBackend     string `json:"captchaBackend"`
	CustomURL          string `json:"customUrl"`
	CustomKey          string `json:"customKey"`
	CustomModel        string `json:"customModel"`
	IkunocrKey         string `json:"ikunocrKey"`
	KernelAutoUpdate   bool   `json:"kernelAutoUpdate"`
	AutoCheck          bool   `json:"autoCheck"`
	UpdateMirror       string `json:"updateMirror"`
	Version            string `json:"version"`
	UpdateBusy         bool   `json:"updateBusy"`
	UpdateErr          string `json:"updateErr"`
	UpdateNotice       string `json:"updateNotice"`
	DotMatrixEffect    string `json:"dotMatrixEffect"`
	McpEnabled         bool   `json:"mcpEnabled"`
	McpPort            int    `json:"mcpPort"`
	McpURL             string `json:"mcpUrl"`
	McpToken           string `json:"mcpToken"`
	McpStatus          string `json:"mcpStatus"`
	McpError           string `json:"mcpError"`
	McpConfig          string `json:"mcpConfig"`
}

func (a *App) buildProviderSettingsDTO() map[string]ProviderSettingDTO {
	all := provider.All()
	out := make(map[string]ProviderSettingDTO, len(all))
	for _, spec := range all {
		out[string(spec.ID)] = ProviderSettingDTO{
			ConcurrencyAuto: a.concurrencyAutoFor(spec.Name),
			ConcurrencyMax:  a.concurrencyMaxFor(spec.Name),
			DailyCap:        a.shownDailyCapFor(spec.Name),
		}
	}
	return out
}

// GetSettingsState returns the current application settings snapshot.
func (s *SettingsService) GetSettingsState(ctx context.Context) SettingsStateDTO {
	if s.app == nil {
		return SettingsStateDTO{
			Providers:       map[string]ProviderSettingDTO{},
			Version:         currentVersion(),
			DotMatrixEffect: defaultDotMatrixEffect,
		}
	}
	out, err := callValue(s.app, ctx, func() SettingsStateDTO {
		a := s.app
		taskVisible := false
		if a.store != nil {
			taskVisible = a.store.GetBool(settingTaskBrowserVisible)
		}
		return SettingsStateDTO{
			Tab:                clampInt(a.settingsTab, 0, 3),
			OutputPath:         a.outputPath,
			ResolvedOutput:     a.resolvedOutputDir(),
			GenAutoNumber:      a.genAutoNumber,
			WashAutoNumber:     a.washAutoNumber,
			NumPrefix:          a.numPrefix,
			NumStart:           int(a.numStart),
			NumWidth:           int(a.numWidth),
			DlDir:              a.dlDir,
			ResolvedDlDir:      a.downloadDir(),
			DownloadConc:       int(a.downloadConc),
			DownloadRetries:    int(a.downloadRetries),
			DownloadRateKB:     int(a.downloadRateKB),
			AutoDeleteHistory:  a.autoDeleteHistory,
			Providers:          a.buildProviderSettingsDTO(),
			SendStrategy:       a.sendStrategy,
			RetryCount:         int(a.retryCount),
			SendWait:           int(a.sendWait),
			WaitBefore:         int(a.waitBefore),
			WaitResult:         a.waitResult,
			WaitResultSeconds:  int(a.waitResultS),
			TaskSwitch:         a.taskSwitch,
			SwitchCount:        int(a.switchCount),
			StartBrowserIdx:    int(a.startBrowserIdx),
			TaskBrowserVisible: taskVisible,
			RiskyWords:         a.riskyWords,
			ProxyCustom:        a.proxyCustom,
			ProxyURL:           a.proxyURL,
			CaptchaEnabled:     a.captchaEnabled,
			CaptchaBackend:     a.captchaBackend,
			CustomURL:          a.customURL,
			CustomKey:          a.customKey,
			CustomModel:        a.customModel,
			IkunocrKey:         a.ikunocrKey,
			KernelAutoUpdate:   a.store != nil && a.store.GetBool(settingKernelAutoUpdate),
			AutoCheck:          a.autoCheck,
			UpdateMirror:       a.updateMirror,
			Version:            currentVersion(),
			UpdateBusy:         a.updateBusy,
			UpdateErr:          a.updateErr,
			UpdateNotice:       a.updateNotice,
			DotMatrixEffect:    a.resolvedDotMatrixEffect(),
			McpEnabled:         a.mcp.enabled,
			McpPort:            a.mcp.port,
			McpURL:             mcpserver.URL(a.mcp.port),
			McpToken:           a.mcp.token,
			McpStatus:          a.mcpStatusLabel(),
			McpError:           a.mcp.err,
			McpConfig:          a.mcpClientConfig(),
		}
	})
	if err != nil {
		return SettingsStateDTO{
			Providers:       map[string]ProviderSettingDTO{},
			Version:         currentVersion(),
			DotMatrixEffect: defaultDotMatrixEffect,
		}
	}
	return out
}

func (a *App) setProviderSetting(spec provider.Spec, kind provider.SettingKind, value string) {
	cfg := a.providerCfg(spec.ID)
	switch kind {
	case provider.SettingConcurrencyAuto:
		cfg.concurrencyAuto = value == "true" || value == "1"
		if a.engine != nil {
			a.engine.SetConcurrency(spec.Name, a.taskConcurrencyFor(spec.Name))
		}
	case provider.SettingConcurrencyMax:
		cfg.concurrencyMax = clampInt(parseIntDefault(value, tasks.PlatformInFlight), tasks.PlatformInFlight, tasks.MaxPlatformInFlight)
		if a.engine != nil {
			a.engine.SetConcurrency(spec.Name, a.taskConcurrencyFor(spec.Name))
		}
	case provider.SettingDailyCap:
		cfg.dailyCap = clampInt(parseIntDefault(value, 0), 0, 200)
		cfg.dailyCapSet = true
	}
}

func (a *App) setSettingFieldInternal(field, value string) {
	if a.setMCPField(field, value) {
		a.emit("settings")
		return
	}
	emitBrowsers := false
	switch field {
	case "tab":
		a.settingsTab = clampInt(parseIntDefault(value, 0), 0, 3)
	case "outputPath":
		a.outputPath = strings.TrimSpace(value)
	case "genAutoNumber":
		a.genAutoNumber = value == "true" || value == "1"
	case "washAutoNumber":
		a.washAutoNumber = value == "true" || value == "1"
	case "numPrefix":
		a.numPrefix = value
	case "numStart":
		a.numStart = float64(clampInt(parseIntDefault(value, 1), 0, 9_000_000_000_000_000))
	case "numWidth":
		a.numWidth = float64(clampInt(parseIntDefault(value, 0), 0, 16))
	case "dlDir":
		a.dlDir = strings.TrimSpace(value)
	case "downloadConc":
		a.downloadConc = float64(clampInt(parseIntDefault(value, 4), 1, 8))
	case "downloadRetries":
		a.downloadRetries = float64(clampInt(parseIntDefault(value, 1), 0, 10))
	case "downloadRateKb":
		a.downloadRateKB = float64(clampInt(parseIntDefault(value, 0), 0, 102400))
	case "autoDeleteHistory":
		a.autoDeleteHistory = value == "true" || value == "1"
	case "sendStrategy":
		a.sendStrategy = pickStr(value, "顺序循环", []string{"顺序循环", "随机循环"})
	case "retryCount":
		a.retryCount = float64(clampInt(parseIntDefault(value, 0), 0, 20))
	case "sendWait":
		a.sendWait = float64(clampInt(parseIntDefault(value, 0), 0, 600))
	case "waitBefore":
		a.waitBefore = float64(clampInt(parseIntDefault(value, 0), 0, 60))
	case "waitResult":
		a.waitResult = value == "true" || value == "1"
	case "waitResultSeconds":
		a.waitResultS = float64(clampInt(parseIntDefault(value, 60), 10, 1800))
	case "taskSwitch":
		a.taskSwitch = value == "true" || value == "1"
	case "switchCount":
		a.switchCount = float64(clampInt(parseIntDefault(value, 1), 1, 9999))
	case "startBrowserIdx":
		a.startBrowserIdx = float64(clampInt(parseIntDefault(value, 1), 1, 999))
	case "taskBrowserVisible":
		vis := value == "true" || value == "1"
		if a.store != nil {
			a.store.SetInt(settingTaskBrowserVisible, boolInt(vis))
		}
		if a.manager != nil {
			a.manager.SetTaskVisible(vis)
		}
	case "riskyWords":
		a.riskyWords = value
	case "resetRiskyWords":
		a.riskyWords = tasks.RiskySetting()
	case "proxyCustom":
		a.proxyCustom = value == "true" || value == "1"
		a.persistProxy()
		emitBrowsers = true
	case "proxyUrl":
		a.proxyURL = strings.TrimSpace(value)
		a.persistProxy()
		emitBrowsers = true
	case "captchaEnabled":
		a.captchaEnabled = value == "true" || value == "1"
	case "captchaBackend":
		a.captchaBackend = pickStr(value, "free", []string{"free", "custom", "ikunocr"})
		a.captchaChoice = a.captchaBackend
	case "customUrl":
		a.customURL = value
	case "customKey":
		a.customKey = value
	case "customModel":
		a.customModel = value
	case "ikunocrKey":
		a.ikunocrKey = value
	case "kernelAutoUpdate":
		if a.store != nil {
			a.store.SetInt(settingKernelAutoUpdate, boolInt(value == "true" || value == "1"))
		}
	case "autoCheck":
		a.autoCheck = value == "true" || value == "1"
		a.persistUpdatePrefs()
	case "updateMirror":
		a.updateMirror = strings.TrimSpace(value)
		a.persistUpdatePrefs()
	case "dotMatrixEffect":
		a.dotMatrixEffect = normalizeDotMatrixEffect(value)
	}
	a.saveSettings()
	if emitBrowsers {
		a.emit("settings", "shell", "workbench", "browsers")
		return
	}
	a.emit("settings", "shell", "workbench")
}

// SetSettingField updates one preference field and persists settings to SQLite.
func (s *SettingsService) SetSettingField(ctx context.Context, field, value string) {
	if s.app == nil {
		return
	}
	_ = s.app.call(ctx, func() {
		s.app.setSettingFieldInternal(field, value)
	})
}

// SetProviderSetting updates one per-provider preference field and persists settings to SQLite.
func (s *SettingsService) SetProviderSetting(ctx context.Context, providerID, field, value string) {
	if s.app == nil {
		return
	}
	spec, ok := provider.ByID(provider.ID(strings.TrimSpace(providerID)))
	if !ok {
		return
	}
	kind, ok := provider.ParseSettingKind(field)
	if !ok {
		return
	}
	_ = s.app.call(ctx, func() {
		s.app.setProviderSetting(spec, kind, value)
		s.app.saveSettings()
		s.app.emit("settings", "shell", "workbench", "browsers")
	})
}

// PickSettingDir opens a directory picker and updates the target path setting field.
func (s *SettingsService) PickSettingDir(ctx context.Context, field string) error {
	if s.app == nil {
		return nil
	}
	title := "选择目录"
	switch field {
	case "outputPath":
		title = "选择输出目录"
	case "dlDir":
		title = "选择下载目录"
	}
	paths, err := s.app.pickDirsAsync(ctx, title, false)
	if err != nil {
		logging.Log.Errorf("选择目录失败: %v", err)
		return err
	}
	if len(paths) == 0 {
		return nil
	}
	return s.app.call(ctx, func() {
		s.app.setSettingFieldInternal(field, paths[0])
	})
}

// PickSettingFile opens a file picker and updates the target file setting field.
func (s *SettingsService) PickSettingFile(ctx context.Context, field string) error {
	if s.app == nil {
		return nil
	}
	paths, err := s.app.pickFilesAsync(ctx, "选择文件", false, nil, "文件")
	if err != nil || len(paths) == 0 {
		return err
	}
	return s.app.call(ctx, func() {
		s.app.setSettingFieldInternal(field, paths[0])
	})
}

// SaveSettingsNow explicitly flushes settings to SQLite and shows a confirmation toast.
func (s *SettingsService) SaveSettingsNow(ctx context.Context) {
	if s.app == nil {
		return
	}
	_ = s.app.call(ctx, func() {
		s.app.saveSettings()
		s.app.pushToast("success", "设置已保存")
		s.app.emit("settings", "workbench")
	})
}
