// Package mcpserver 在本机回环地址上提供 MCP（Model Context Protocol）Streamable HTTP 服务，
// 让外部 agent 直接传入提示词与参考图调用图来的生图能力。
//
// 本包负责传输、Bearer token 鉴权、参考图校验落盘与外部请求排队；真正的执行通过 Runner
// 交给桌面端控制层（internal/ui），由它复用账号池、调度引擎与全局设置。
package mcpserver

import "context"

// Task status codes reported to MCP clients. They are stable English identifiers
// so agents can branch on them without parsing localized text.
const (
	TaskPending     = "pending"
	TaskRunning     = "running"
	TaskSucceeded   = "succeeded"
	TaskFailed      = "failed"
	TaskSkipped     = "skipped"
	TaskNeedsUser   = "needs_user"   // 需要在图来里人工完成验证码或登录
	TaskNeedsReview = "needs_review" // 发送状态未确认，图来不会自动重发
)

// Request 是一次外部生图请求。Images 为已落盘的本机参考图路径（可为空，即文生图）。
type Request struct {
	Provider   string   // 服务商 ID 或名称；Runner.Prepare 规范化为展示名
	Prompt     string   // 完整提示词，不拼接工作台后缀
	Images     []string // 本次一起上传的参考图
	Count      int      // 同一请求重复生成的次数（每次一单）
	Ratio      string   // 输出比例，空值沿用工作台设置
	Resolution string   // 输出分辨率，空值沿用工作台设置
}

// ProviderInfo 描述一个可调用的服务商及其当前账号与输出能力。
type ProviderInfo struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Default      bool     `json:"default"`
	Accounts     int      `json:"accounts"`
	LoggedIn     int      `json:"loggedIn"`
	Ratios       []string `json:"ratios"`
	Resolutions  []string `json:"resolutions"`
	SupportsAuto bool     `json:"supportsAuto"`
}

// TaskResult 是请求内一单生图任务的结果快照。
type TaskResult struct {
	Index   int      `json:"index"`
	Status  string   `json:"status"`
	Error   string   `json:"error,omitempty"`
	Account string   `json:"account,omitempty"`
	Results []string `json:"results"`
}

// RunHooks 让 Runner 回报执行进度。回调可能来自任意 goroutine。
type RunHooks struct {
	// OnStart 在 Runner 拿到调度引擎、真正开始执行时调用一次。
	OnStart func()
	// OnProgress 在任一任务状态变化时调用，参数为全部任务的最新快照。
	OnProgress func([]TaskResult)
}

// Runner 是桌面端提供的执行后端，实现必须可以并发调用。
type Runner interface {
	// Providers 列出全部服务商及其账号就绪情况。
	Providers(ctx context.Context) ([]ProviderInfo, error)
	// Prepare 在入队前校验并规范化请求：服务商、账号、运行环境、比例与分辨率。
	Prepare(ctx context.Context, req Request) (Request, error)
	// Run 等待工作台空闲后执行请求，阻塞到结束或 ctx 取消，返回全部任务的最终快照。
	Run(ctx context.Context, req Request, hooks RunHooks) ([]TaskResult, error)
}
