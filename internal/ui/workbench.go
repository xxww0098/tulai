package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/tasks"
)

const (
	pageHome = iota
	pageWash
	pageFission
	pageDedup
	pageBrowser
	pagePrompts
	pageDownload
	pageRename
	pageImageEdit
	pageSettings
)

// DefaultOutputName 是没填输出目录时用的文件夹名。
const DefaultOutputName = "输出结果"

// StartAction 是「开始出图」这一下要做的事。
type StartAction int

const (
	// StartNone 表示现在不能出图：正在跑，缺少输入或没有可用账号。
	StartNone StartAction = iota
	// StartGenerate 用已经登录的账号直接出图。
	StartGenerate
)

// AccountSnap 是判断平台和向导时用的账号快照。
type AccountSnap struct {
	Platform  string
	LoggedIn  bool
	Disabled  bool
	Health    string
	CoolUntil int64
}

// WorkbenchInput 是主页默认值和开始按钮需要的输入。
type WorkbenchInput struct {
	Running      bool
	HasImages    bool
	HasPrompts   bool
	AutoPlatform bool
	Wanted       map[provider.ID]bool
	OnlyPlatform string
	Accounts     []AccountSnap
	Now          time.Time
}

// WorkbenchPlan 是这一次开始按钮的决定。
type WorkbenchPlan struct {
	Action    StartAction
	Platforms []string
}

// PlanWorkbench 决定开始按钮该出图还是先不动。
// 右栏选了平台时只跑这个平台。否则自动平台用已登录且还能恢复的账号；关掉自动后只保留勾选的平台。
func PlanWorkbench(in WorkbenchInput) WorkbenchPlan {
	if in.Running || (!in.HasImages && !in.HasPrompts) {
		return WorkbenchPlan{Action: StartNone}
	}
	only := strings.TrimSpace(in.OnlyPlatform)
	want := func(platform string) bool {
		// 右栏选中的平台就是这次要跑的平台，不再看设置里的勾选。
		if only != "" {
			return platform == only
		}
		if in.AutoPlatform {
			return wizardValidPlatform(platform)
		}
		spec, ok := provider.ByName(platform)
		return ok && in.Wanted[spec.ID]
	}
	platforms := platformsFromAccounts(in.Accounts, in.Now, want)
	if len(platforms) == 0 {
		return WorkbenchPlan{Action: StartNone}
	}
	return WorkbenchPlan{Action: StartGenerate, Platforms: platforms}
}

func (a AccountSnap) carries(now time.Time) bool {
	if a.Disabled {
		return false
	}
	return wizardKeepsClosed(wizardAccount{
		Platform:  a.Platform,
		LoggedIn:  a.LoggedIn,
		Health:    a.Health,
		CoolUntil: a.CoolUntil,
	}, now)
}

func platformsFromAccounts(accounts []AccountSnap, now time.Time, want func(string) bool) []string {
	has := map[string]bool{}
	for _, account := range accounts {
		if account.carries(now) && want(account.Platform) {
			has[account.Platform] = true
		}
	}
	var out []string
	for _, spec := range provider.All() {
		if has[spec.Name] {
			out = append(out, spec.Name)
		}
	}
	return out
}

// DefaultOutputDir 在没填目录时用工作目录下的「输出结果」。
func DefaultOutputDir(explicit, workDir string) string {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		return explicit
	}
	workDir = strings.TrimSpace(workDir)
	if workDir == "" {
		workDir = "."
	}
	return filepath.Join(workDir, DefaultOutputName)
}

// EnsureOutputDir 创建输出目录。
func EnsureOutputDir(path string) (string, error) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", err
	}
	return path, nil
}

// TaskTally 是左栏进度和右栏「出图进度」共用的计数。已停止算未完成，不算失败。
type TaskTally struct {
	Done, Running, Queued, Failed, Needs, Review, Stopped int
}

// TallyTasks 统计一批任务。调用方不要再各写一套成败判断。
func TallyTasks(items []tasks.Task) TaskTally {
	var tally TaskTally
	for _, task := range items {
		switch task.Status {
		case tasks.StatusSuccess:
			tally.Done++
		case tasks.StatusRunning, tasks.StatusRetry, tasks.StatusAwaitUser:
			tally.Running++
		case tasks.StatusPending:
			tally.Queued++
		case tasks.StatusFailed:
			tally.Failed++
		case tasks.StatusNeedsUser:
			tally.Needs++
		case tasks.StatusNeedsReview:
			tally.Review++
		case tasks.StatusSkipped:
			tally.Stopped++
		default:
			tally.Queued++
		}
	}
	return tally
}

// Incomplete 是还没成功、也没失败、也不是待验证或需核对的任务，含已停止。
func (t TaskTally) Incomplete() int {
	return t.Running + t.Queued + t.Stopped
}

// HumanReason 把任务错误收成一行中文。已经是短中文的原样留下。
func HumanReason(raw string) string {
	s := oneLine(raw)
	if s == "" {
		return "出图失败，请重试"
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(s, "已停止"):
		return "已停止"
	case strings.Contains(s, "出图超时"):
		if msg, ok := strings.CutPrefix(s, "出图超时："); ok && strings.Contains(msg, "已发送") {
			return msg
		}
		return "出图超时"
	case strings.Contains(s, "等待生成结果超时") || strings.Contains(s, "交还浏览器超时"):
		return "等太久了，没有拿到新图片"
	case strings.Contains(s, "没有配置浏览器"):
		return "这个平台还没有可用账号"
	case strings.Contains(s, "任务队列为空"):
		return "请先添加图片或提示词"
	case strings.Contains(s, "任务已在执行中"):
		return "正在出图，请稍候"
	case strings.Contains(s, "发送状态未确认"):
		return "发送结果不确定，请看网页后再试"
	case strings.Contains(s, "额度") || strings.Contains(s, "已达到图片生成上限") || strings.Contains(s, "已达生成上限") || strings.Contains(lower, "quota") || strings.Contains(lower, "not enough credits") || strings.Contains(lower, "insufficient credits") || strings.Contains(lower, "out of credits") || strings.Contains(lower, "daily free allowance") || strings.Contains(lower, "chat limit") || strings.Contains(lower, "image generation limit") || strings.Contains(lower, "limit for creating images"):
		return "账号额度已用完"
	case strings.Contains(s, "频繁") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many") || strings.Contains(lower, "too frequent"):
		return "请求太频繁，请稍后再试"
	case strings.Contains(s, "未登录") || strings.Contains(s, "请先登录") || strings.Contains(s, "登录已失效") || strings.Contains(s, "登录状态"):
		return "账号未登录，请先登录"
	case strings.Contains(s, "浏览器崩溃"):
		if strings.Contains(s, "仍失败") || strings.Contains(s, "自动重启") {
			return "浏览器崩溃，自动重启后仍失败"
		}
		return "浏览器崩溃了"
	case strings.Contains(s, "没有进展") || strings.Contains(s, "页面卡住"):
		return "页面长时间没有进展"
	case strings.Contains(lower, "target closed") || strings.Contains(s, "连接已断开") || strings.Contains(lower, "websocket: close"):
		return "浏览器断开了"
	case strings.Contains(s, "滑块") || strings.Contains(s, "安全验证") || strings.Contains(s, "验证"):
		return "需要在网页里完成验证"
	case strings.Contains(s, "扩展") && (strings.Contains(s, "未连接") || strings.Contains(s, "没连")):
		return "扩展没有连上"
	case strings.Contains(s, "输出比例"):
		return "网页端输出比例设置失败，请重试"
	case strings.Contains(s, "上传"):
		return "图片上传失败"
	case strings.Contains(s, "下载") || strings.Contains(s, "校验失败"):
		return "结果图片保存失败"
	case strings.Contains(s, "同平台账号都不可用") || strings.Contains(s, "账号不可用"):
		return "账号暂时不可用"
	case strings.Contains(s, "启动浏览器") || strings.Contains(s, "未找到"):
		return "浏览器没有打开"
	case strings.Contains(s, "网络") || strings.Contains(lower, "connection") || strings.Contains(lower, "websocket"):
		return "网络中断，请重试"
	}
	if mostlyHan(s) {
		rs := []rune(s)
		if len(rs) > 36 {
			return string(rs[:36]) + "…"
		}
		return s
	}
	return "出图失败，请重试"
}

func shortLine(s string, n int) string {
	s = oneLine(s)
	rs := []rune(s)
	if n > 0 && len(rs) > n {
		return string(rs[:n]) + "…"
	}
	return s
}

func oneLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

func mostlyHan(s string) bool {
	han, letters := 0, 0
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return han > 0 && han >= letters
}
