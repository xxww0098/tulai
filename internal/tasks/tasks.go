// Package tasks 批量任务模型与执行引擎。对应原软件 MainForm 的任务队列：
// BuildTaskQueue / ExecuteTasksAsync / StartTasksAsync / StopTasks / UpdateQueueProgress。
package tasks

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Status 任务状态。
type Status string

// 任务状态常量。
const (
	StatusPending     Status = "等待"
	StatusRunning     Status = "执行中"
	StatusRetry       Status = "重试中"
	StatusSuccess     Status = "成功"
	StatusFailed      Status = "失败"
	StatusSkipped     Status = "跳过"
	StatusNeedsUser   Status = "待验证"
	StatusAwaitUser   Status = "需要人工验证"
	StatusNeedsReview Status = "需核对"
)

// Phase 表示进行中任务当前所处的真实网页执行阶段，用于前端精确控制点阵等待动效时机。
type Phase string

const (
	PhasePreparing   Phase = "preparing"   // 准备浏览器/会话/对话页
	PhaseUploading   Phase = "uploading"   // 正在网页端上传源图
	PhaseGenerating  Phase = "generating"  // 网页端已上传完并提交，正在生成图片
	PhaseDownloading Phase = "downloading" // 已检测到成图，正在下载并保存
)

// Task 一条批量任务：一个平台 × 一条提示词。图生图另带一张源图；文生图 Images 为空。
type Task struct {
	Index        int      // 序号（从 1 起）
	RetryOf      int      // 显式重试对应的原任务序号，仅在本次运行中使用。
	InterruptedFrom *Status // 恢复时保留中断前的持久化状态，供再次打开时区分已完成的裂变质检。
	Platform     string   // 服务商名称
	BrowserID    int64    // 执行用的浏览器（构建后分配）
	Prompt       string   // 提示词（已拼后缀）
	Images       []string // 源图路径；文生图为空，执行时不上传
	Status       Status
	Phase        Phase // 运行期子阶段：preparing / uploading / generating / downloading
	Attempts     int   // 已尝试次数
	Error        string
	Results      []string      // 已保存结果路径
	Rewritten    bool          // 审核失败后提示词被改写过，卡片上要能看见
	AccountName  string        // 实际派发/执行账号的显示名快照
	StartedAt    time.Time     // 当前派发开始执行的时间
	Elapsed      time.Duration // 执行结束后的最终耗时
	Undispatched bool          // 从未实际派发即被停止跳过的排队项

	submitted          bool      // 已确认发送，重试时继续等待原任务
	sentAt             time.Time // 最近一次确认发送的时间，用于计算账号发送间隔
	sentURL            string    // 千问 /chat/<id>，重试只回到这一条
	sentWrap           string    // data-chat-question-wrap
	savedHashes        map[string]bool
	matchedSavedResult bool   // 本轮是否再次获取到本任务已成功落盘的原图
	washWaitTimedOut   bool   // 豆包已确认接收多图批次，等待结果超时
	slot               int64  // 这次派发时占用的浏览器，完成后用来释放并发名额
	ranOn              int64  // 实际打到的账号。轮换后 BrowserID 会改成下一个
	avoidBrowser       int64     // 刚因普通失败换出的账号，避免目标账号忙时立刻弹回原账号
	rotated            bool      // 失败后已改派，调度器要把任务放回队列
	retryAfter         time.Time // 失败换号后的非阻塞退避截止时间，不占用原账号和并发名额
	pauseNote          string    // quota 或 login。换号日志已经写过时，不再补一句容易看错的说明
	replyRetried       bool   // 平台回了报错后已经在新对话里重试过一次
	presendRetried     bool   // 发送前就失败的任务已自动重试过一次
	Reassigned         string // 改派到的账号名。卡片写「已改由…」，成功后也留着
	ReassignWhy        string // 改派前的失败原因
	soften             int    // 审核改写已经自动重试的次数
	batch              []Task // 豆包洗图一次发送的原始单图任务
	batchSendOnly      bool   // 仅提交的批次按发送确认更新成员状态。
	maxBatch           int    // 拆分审核批次或标记为需单独发送时限制单批上限（1 表示单独发）
	splitModeration    bool   // 由触发内容审核的豆包批次拆出，防止全批审核循环拆单
	partialRetried     bool   // 豆包部分出图批次已自动补跑过一次缺失源图，防止循环补跑
	sendSeq             int    // 同一任务拆分、改写或换新对话重发时递增，区分扩展发送幂等键
	everSent            bool   // 本次账号派发中是否已真正尝试或确认过发送
	noUse               bool   // 确认还未尝试发送，不占账号每日次数
	jimengCount         int    // 即梦本次经余额分析后实际设置的生成张数（1..6）
	jimengShrinkCap     int    // 上传前实时余额分析要求缩减到的单批张数上限
	jimengShrinkBrowser int64  // 触发缩减重派时的原即梦账号 ID
	QualityNote         string // 本地质检提示（白边/黑边/疑似未改写回声等，不阻断落盘）
}

// Worked 报告这条任务是否已经实际派发或执行过（排队中及未派发即停止的任务返回 false）。
func (t Task) Worked() bool {
	if t.Status == "" || t.Status == StatusPending {
		return false
	}
	if t.Status == StatusSkipped && t.Undispatched {
		return false
	}
	return true
}

// Numbering 是输出文件自动编号的设置。开启后结果按「前缀+补零序号」命名（如图001.png），
// 生图不用提示词、洗图不用原文件名做词根。
type Numbering struct {
	Enabled bool
	Prefix  string // 序号前的固定前缀，留空则文件只有序号
	Start   int    // 起始值；同一天同前缀已有更大的号时从已有的号接着排
	Width   int    // 补零位数，0 不补零
}

// Options 引擎运行参数（由设置表构造）。
type Options struct {
	Platforms          []string
	Prompts            []string
	PromptSuffix       string
	UseSuffix          bool
	StructuredPrompt   string
	Images             []string
	Concurrency        int // 0 按可用账号自动；正数是同时出图的上限
	RetryCount         int
	SendWait           int // 发送间隔秒
	WaitBeforeSend     int // 发送前等待秒
	WaitResult         bool
	WaitResultSeconds  int
	TaskSwitching      bool
	TaskSwitchingCount int
	StartBrowserIndex  int
	OutputPath         string
	OutputSize         OutputSize
	RepeatCount        int    // 自由生图每条提示词或每张参考图的生成次数（<=1 视为 1）
	AutoDeleteHistory  bool   // 确认保存结果后自动删除本次平台聊天记录（发送未确认/失败不删）
	DailyCap           int
	DailyCaps          map[string]int // 按供应商设置每个账号的每日上限；缺省或非正数用 DailyCap
	RiskyWords         []string
	// Wash 是洗图：每张源图一单，结果按源文件名存成 PNG，「原名_01.png」起。
	Wash bool
	// SoloImages 指定在洗图队列里单独发送（不参与多图合批）的源图路径。
	SoloImages []string
	// Fission 将一张母图（或 FissionTextOnly 时的纯提示词）和 N 条方向指令组成 N 个独立任务，
	// N 在 prompts.FissionMinCount..prompts.FissionMaxCount 之间。
	Fission bool
	// FissionTextOnly 开启后允许不传母图，仅按方向提示词直接裂变。
	FissionTextOnly bool
	// FissionKeepPaths 裂变重试时已通过核对的结果路径，供多候选择优避让相似度碰撞。
	FissionKeepPaths []string
	// Numbering 开启后结果文件按「前缀+补零序号」自动编号命名，替代默认词根。
	Numbering Numbering
	// CombineImages 让自由生图把全部 Images 作为同一单的多张参考图一起上传，
	// 不再按源图拆单（供 MCP 外部调用传入多参考图）。洗图与裂变忽略此项。
	CombineImages bool
	// 结果图不经页面、直接按地址下载时的设置。并发按站点算，整批任务共用。
	DownloadConcurrency int // 每个站点同时下载几个，0 按 2
	DownloadRetries     int // 失败重试次数
	DownloadRateKBps    int // 限速，0 不限制
}

// queueUnit 是队列的一行原料。图生图带源图并循环提示词；文生图固定一条提示词且没有源图。
type queueUnit struct {
	images []string
	prompt string
	fixed  bool
}

// BuildQueue 生成批量队列。
//
// 图生图：Images 非空时，每张源图 × 每个平台一个任务，提示词按任务序号顺序循环，可以为空。
// 文生图：Images 为空且 Prompts 含非空白条目时，每条提示词 × 每个平台一个任务，不附带源图。
// 两条都空时返回空队列。
func BuildQueue(opts Options, browsersOf map[string][]int64) []Task {
	var out []Task
	idx := 0
	browserIdx := map[string]int{} // 每平台浏览器轮转游标
	for _, platform := range opts.Platforms {
		if ids := browsersOf[platform]; opts.StartBrowserIndex > 1 && len(ids) > 0 {
			browserIdx[platform] = (opts.StartBrowserIndex - 1) % len(ids)
		}
	}
	var units []queueUnit
	if opts.Fission {
		if !validFissionCount(len(opts.Prompts)) || len(opts.Platforms) != 1 {
			return nil
		}
		if opts.FissionTextOnly {
			if len(opts.Images) != 0 {
				return nil
			}
		} else if len(opts.Images) != 1 {
			return nil
		}
		for _, prompt := range opts.Prompts {
			if strings.TrimSpace(prompt) == "" {
				return nil
			}
			if opts.FissionTextOnly {
				units = append(units, queueUnit{prompt: prompt, fixed: true})
			} else {
				units = append(units, queueUnit{images: opts.Images[:1], prompt: prompt, fixed: true})
			}
		}
	} else if len(opts.Images) > 0 && opts.CombineImages && !opts.Wash {
		prompt := strings.TrimSpace(strings.Join(opts.Prompts, "\n"))
		units = append(units, queueUnit{images: opts.Images, prompt: prompt, fixed: true})
	} else if len(opts.Images) > 0 {
		for _, img := range opts.Images {
			units = append(units, queueUnit{images: []string{img}})
		}
	} else {
		for _, prompt := range opts.Prompts {
			prompt = strings.TrimSpace(prompt)
			if prompt == "" {
				continue
			}
			units = append(units, queueUnit{prompt: prompt, fixed: true})
		}
		if len(units) == 0 && strings.TrimSpace(opts.StructuredPrompt) != "" {
			units = append(units, queueUnit{fixed: true})
		}
	}
	solo := make(map[string]bool, len(opts.SoloImages))
	for _, p := range opts.SoloImages {
		if clean := strings.TrimSpace(p); clean != "" {
			solo[filepath.Clean(clean)] = true
		}
	}
	repeat := 1
	if !opts.Fission && !opts.Wash && opts.RepeatCount > 1 {
		repeat = opts.RepeatCount
	}
	for unitIdx, unit := range units {
		for rep := 0; rep < repeat; rep++ {
			for _, platform := range opts.Platforms {
				idx++
				prompt := unit.prompt
				if !unit.fixed && len(opts.Prompts) > 0 {
					if repeat > 1 {
						prompt = opts.Prompts[unitIdx%len(opts.Prompts)]
					} else {
						prompt = opts.Prompts[(idx-1)%len(opts.Prompts)]
					}
				}
				if opts.UseSuffix && opts.PromptSuffix != "" {
					prompt = strings.TrimSpace(prompt + "\n" + opts.PromptSuffix)
				}
				if extra := strings.TrimSpace(opts.StructuredPrompt); extra != "" {
					if strings.TrimSpace(prompt) == "" {
						prompt = extra
					} else {
						prompt = strings.TrimSpace(prompt + "\n附加要求：\n" + extra)
					}
				}
				var images []string
				if len(unit.images) > 0 {
					images = append([]string(nil), unit.images...)
				}
				t := Task{
					Index:    idx,
					Platform: platform,
					Prompt:   prompt,
					Images:   images,
					Status:   StatusPending,
				}
				if opts.Wash && len(images) == 1 && solo[filepath.Clean(images[0])] {
					t.maxBatch = 1
				}
				// 分配浏览器（按平台轮转）
				if ids := browsersOf[platform]; len(ids) > 0 {
					bi := browserIdx[platform]
					t.BrowserID = ids[bi%len(ids)]
					browserIdx[platform] = bi + 1
				}
				out = append(out, t)
			}
		}
	}
	return out
}

// RebuildRetry 在用户主动操作后，把失败、跳过、待验证或需核对的任务收成一批新的等待任务。
// 提示词保持原样（后缀已经拼过），不沿用上次的账号，方便重新挑一个健康账号。
func RebuildRetry(items []Task) []Task {
	var out []Task
	for _, task := range items {
		switch task.Status {
		case StatusFailed, StatusSkipped, StatusNeedsUser, StatusNeedsReview:
		default:
			continue
		}
		if strings.TrimSpace(task.Platform) == "" {
			continue
		}
		if len(task.Images) == 0 && strings.TrimSpace(task.Prompt) == "" {
			continue
		}
		next := Task{
			Index:     len(out) + 1,
			RetryOf:   task.Index,
			Platform:  task.Platform,
			Prompt:    task.Prompt,
			Rewritten: task.Rewritten,
			Status:    StatusPending,
		}
		if task.maxBatch == 1 || (task.Error != "" && isModeration(errors.New(task.Error))) {
			next.maxBatch = 1
		}
		if len(task.Images) > 0 {
			next.Images = append([]string(nil), task.Images...)
		}
		out = append(out, next)
	}
	return out
}

// resultSource 是洗图命名用的源路径。没有源图时用提示词第一行造一个文件名。
func resultSource(t *Task) string {
	if t != nil && len(t.Images) > 0 {
		return t.Images[0]
	}
	prompt := ""
	if t != nil {
		prompt = t.Prompt
	}
	return promptFileName(prompt)
}

// promptFileName 把提示词收成可用的文件名。只取第一行，去掉路径非法字符，过长则截断。
func promptFileName(prompt string) string {
	line := strings.TrimSpace(prompt)
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	name := sanitizeNamePart(line, 40)
	if name == "" || name == "." || name == ".." {
		name = "文生图"
	}
	return name + ".png"
}

// sanitizeNamePart 把一段文字收成能进文件名的部分：替换路径非法字符和不可见字符，
// 去掉首尾的空格和点号，超过 maxRunes 个字符则截断。收成空串时原样返回，由调用方兜底。
func sanitizeNamePart(s string, maxRunes int) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if r < 32 {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	name := strings.Trim(b.String(), " .")
	if rs := []rune(name); len(rs) > maxRunes {
		name = strings.Trim(string(rs[:maxRunes]), " .")
	}
	return name
}

// resultStem 是序号前面的名字。生图用提示词（图生图无提示词时回退原文件名），洗图与裂变用源文件名。
func (o Options) resultStem(prompt, source string) string {
	if o.Wash || o.Fission {
		return sourceStem(source)
	}
	if strings.TrimSpace(prompt) == "" && strings.TrimSpace(source) != "" {
		return sourceStem(source)
	}
	return strings.TrimSuffix(promptFileName(prompt), ".png")
}

// resultName 是结果文件的词根和序号格式。默认沿用 resultStem，序号用「词根_01」；
// 开自动编号后词根是用户前缀（留空合法），序号直接拼在后面（前缀001.png）。
func (o Options) resultName(prompt, source string) (string, numberFmt) {
	if !o.Numbering.Enabled {
		return o.resultStem(prompt, source), defaultNumberFmt
	}
	style := numberFmt{start: o.Numbering.Start, width: o.Numbering.Width}
	if style.start < 0 {
		style.start = 0
	}
	if style.width < 0 {
		style.width = 0
	}
	if style.width > 16 {
		style.width = 16
	}
	return sanitizeNamePart(strings.TrimSpace(o.Numbering.Prefix), 40), style
}

func sourceStem(source string) string {
	base := filepath.Base(strings.TrimSpace(source))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.Trim(base, " .")
	if base == "" || base == ".." {
		return "洗图"
	}
	return base
}

// ResultDir 是这次保存用的日期目录。生图和洗图分开，按本地日期轮换，同一天进同一个文件夹。
func (o Options) ResultDir(when time.Time) string {
	if when.IsZero() {
		when = time.Now()
	}
	kind := "生图"
	if o.Fission {
		kind = "裂变图片"
	} else if o.Wash {
		kind = "洗图"
	}
	return filepath.Join(o.OutputPath, kind, when.Format("2006-01-02"))
}

// QueueView 队列快照（UI 读取）。
type QueueView struct {
	mu    sync.Mutex
	items []Task
	byIdx map[int]int
}

// NewQueueView 创建队列视图。
func NewQueueView(items []Task) *QueueView {
	cp := make([]Task, len(items))
	copy(cp, items)
	byIdx := make(map[int]int, len(cp))
	for i := range cp {
		byIdx[cp[i].Index] = i
	}
	return &QueueView{items: cp, byIdx: byIdx}
}

// Snapshot 返回队列快照。
func (q *QueueView) Snapshot() []Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Task, len(q.items))
	copy(out, q.items)
	return out
}

// Update 更新指定任务（按 Index，O(1) 查找）。
func (q *QueueView) Update(t Task) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i, ok := q.byIdx[t.Index]; ok && i < len(q.items) && q.items[i].Index == t.Index {
		q.items[i] = t
		return
	}
	for i := range q.items {
		if q.items[i].Index == t.Index {
			q.items[i] = t
			if q.byIdx == nil {
				q.byIdx = map[int]int{}
			}
			q.byIdx[t.Index] = i
			return
		}
	}
}

// UpdateBatch 在单次加锁内批量更新任务状态，减少多图洗图批次的锁竞争。
func (q *QueueView) UpdateBatch(items []Task) {
	if len(items) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range items {
		if i, ok := q.byIdx[t.Index]; ok && i < len(q.items) && q.items[i].Index == t.Index {
			q.items[i] = t
			continue
		}
		for i := range q.items {
			if q.items[i].Index == t.Index {
				q.items[i] = t
				if q.byIdx == nil {
					q.byIdx = map[int]int{}
				}
				q.byIdx[t.Index] = i
				break
			}
		}
	}
}
