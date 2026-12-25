package tasks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/dedup"
	"github.com/xxww0098/tulai/internal/download"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/prompts"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

// Progress 进度回调参数。
type Progress struct {
	Done  int
	Total int
}

// Engine 批量执行引擎。
type Engine struct {
	mu                 sync.Mutex
	store              *store.Store
	browsers           *browser.Manager
	solver             captcha.Solver
	opts               Options
	view               *QueueView
	cancel             context.CancelFunc
	running            bool
	runDone            chan struct{}
	closing            bool
	sessions           map[string]*cdp.Session // key: backend:platform:browserID
	washChats          map[*cdp.Session]washChat
	pendingDeleteChats map[*cdp.Session]pendingDeleteChat
	washBatchKey       string            // 单次运行的洗图批次标识，用于生成唯一上传文件名
	runBrowsers        map[int64]bool    // 本批实际使用过的受管浏览器账号
	unavailableEngines sync.Map          // account engines that failed this run's local preflight
	srcHashes          map[string]string // 测试注入的源图 SHA256；正式运行走惰性流式缓存 srcHashCache
	srcHashCache       sync.Map          // 源图路径 → SHA256（惰性流式缓存）
	srcSigs            sync.Map          // 源图路径 → dedup.Signature（洗图质检/裂变择优的惰性缓存）
	fissionMu          sync.Mutex
	fissionHashes      []uint64 // 本轮裂变已保存结果的 63 位 pHash，供多候选择优避碰
	dataRoot           string
	active             map[int64]bool
	manual             map[int64]bool
	manualWake         chan struct{}
	liveConcurrency    map[string]int    // 运行中动态调整的每平台并发上限（<=0 表示自动默认）
	dlFetch            *download.Fetcher // 结果图改用直接下载时共用：站点并发和限速按这一次运行算

	loginProbe     func(context.Context, store.Browser) (string, error)
	loginFocus     func(context.Context, store.Browser) error
	sliderFn       func(context.Context, store.Browser) error
	onHeal         func()
	onRecover      func(healAction, int64)
	loginLast      map[int64]time.Time
	loginPrev      map[int64]string
	attention      string
	attentionID    int64
	notes          []string
	wake           chan struct{}
	wakes          []chan struct{}
	gap            func(time.Duration) time.Duration // 测试把发送间隔钉死。空则 base±随机
	deleteConvFn   func(context.Context, string, *cdp.Session, string) error
	convIDFn       func(*cdp.Session) string
	jimengLiveCost map[string]int // 本轮运行在即梦网页实测到的各分辨率单张积分消耗（key 为小写分辨率如 "2k"/"4k"）
	jimengProbeFn  func(int64, *cdp.Session) (cdp.JimengStatus, error)
	noAccountNoted bool

	liveMu      sync.Mutex
	clock       laneClock
	acctMeta    map[int64]accountInfo
	starts      sync.Map // task index → time.Time
	activeSched *slotSched
}

type accountInfo struct {
	name string
	port int
}

// NewEngine 创建引擎（solver 可后置注入）。
func NewEngine(st *store.Store, bm *browser.Manager, solver captcha.Solver, dataRoot string) *Engine {
	return &Engine{
		store:    st,
		browsers: bm,
		solver:   solver,
		sessions: map[string]*cdp.Session{},
		dataRoot: dataRoot,
	}
}

// AccountBusy 报告这个账号是否正在出图。读额度要避开这段时间。
func (e *Engine) AccountBusy(id int64) bool {
	return e.accountBusy(id)
}

// SetSolver 设置验证码求解后端（UI 启动任务前按配置注入）。
func (e *Engine) SetSolver(s captcha.Solver) {
	e.mu.Lock()
	e.solver = s
	e.mu.Unlock()
}

// IsRunning 是否在跑。
func (e *Engine) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// View 队列视图。
func (e *Engine) View() *QueueView {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.view
}

// Run 构建队列并执行（阻塞直至完成或停止；应在 goroutine 中调用）。
// onTask/onProgress 在任务状态变化时回调（用于 UI 刷新）。
func (e *Engine) Run(ctx context.Context, opts Options, onTask func(Task), onProgress func(Progress)) error {
	return e.run(ctx, opts, onTask, onProgress, nil)
}

// RunObserved 和 Run 走同一条调度。attempt 换成测试里的页面操作，用来看任务落到哪个账号。
func (e *Engine) RunObserved(ctx context.Context, opts Options, onTask func(Task), onProgress func(Progress), attempt func(context.Context, *Task) error) error {
	return e.run(ctx, opts, onTask, onProgress, attempt)
}

// Retry 只重跑失败、跳过或待验证的任务。提示词沿用已经拼好的正文。
func (e *Engine) Retry(ctx context.Context, opts Options, failed []Task, onTask func(Task), onProgress func(Progress)) error {
	return e.retry(ctx, opts, failed, onTask, onProgress, nil)
}

func (e *Engine) retry(ctx context.Context, opts Options, failed []Task, onTask func(Task), onProgress func(Progress), attempt func(context.Context, *Task) error) error {
	for _, task := range failed {
		if supportsOutputSize(task.Platform) {
			if err := opts.OutputSize.ValidateFor(task.Platform); err != nil {
				return fmt.Errorf("%s输出尺寸: %w", task.Platform, err)
			}
		}
	}
	e.mu.Lock()
	if err := e.claimRun(); err != nil {
		e.mu.Unlock()
		return err
	}
	browsersOf := e.browsersOfPlatforms()
	queue := RebuildRetry(failed)
	if len(queue) == 0 {
		e.mu.Unlock()
		return fmt.Errorf("任务队列为空：请添加提示词，或添加源图片")
	}
	seen := map[string]bool{}
	for _, task := range queue {
		if seen[task.Platform] {
			continue
		}
		seen[task.Platform] = true
		if len(browsersOf[task.Platform]) == 0 {
			e.mu.Unlock()
			return missingPlatform(task.Platform)
		}
	}
	opts.UseSuffix = false
	opts.Images = nil
	for _, task := range queue {
		opts.Images = append(opts.Images, task.Images...)
	}
	return e.driveLocked(ctx, opts, queue, onTask, onProgress, attempt)
}

func missingPlatform(platform string) error {
	return fmt.Errorf("平台[%s]没有配置浏览器，请先在浏览器管理中添加", platform)
}

func (e *Engine) run(ctx context.Context, opts Options, onTask func(Task), onProgress func(Progress), attempt func(context.Context, *Task) error) error {
	if opts.Fission {
		validImages := len(opts.Images) == 1
		if opts.FissionTextOnly {
			validImages = len(opts.Images) == 0
		}
		if !validImages || !validFissionCount(len(opts.Prompts)) || len(opts.Platforms) != 1 {
			if opts.FissionTextOnly {
				return fmt.Errorf("纯提示词裂变需要 %d–%d 个方向和一个服务商", prompts.FissionMinCount, prompts.FissionMaxCount)
			}
			return fmt.Errorf("裂变图片需要一张母图、%d–%d 个方向和一个服务商", prompts.FissionMinCount, prompts.FissionMaxCount)
		}
	}
	for _, platform := range opts.Platforms {
		if supportsOutputSize(platform) {
			if err := opts.OutputSize.ValidateFor(platform); err != nil {
				return fmt.Errorf("%s输出尺寸: %w", platform, err)
			}
		}
	}
	e.mu.Lock()
	if err := e.claimRun(); err != nil {
		e.mu.Unlock()
		return err
	}
	// 按平台列出已配置的账号。
	browsersOf := e.browsersOfPlatforms()
	for _, p := range opts.Platforms {
		if len(browsersOf[p]) == 0 {
			e.mu.Unlock()
			return missingPlatform(p)
		}
	}
	queue := BuildQueue(opts, browsersOf)
	if len(queue) == 0 {
		e.mu.Unlock()
		return fmt.Errorf("任务队列为空：请添加提示词，或添加源图片")
	}
	return e.driveLocked(ctx, opts, queue, onTask, onProgress, attempt)
}

// claimRun 在持有 e.mu 时占用引擎。任务已在跑或正在退出时返回错误，锁仍由调用方释放。
func (e *Engine) claimRun() error {
	if e.closing {
		return fmt.Errorf("应用正在退出")
	}
	if e.running {
		return fmt.Errorf("任务已在执行中")
	}
	for key, sess := range e.sessions {
		if sess.Ctx().Err() != nil {
			delete(e.sessions, key)
		}
	}
	return nil
}

// driveLocked 执行已经建好的队列。调用时持有 e.mu。
func (e *Engine) driveLocked(ctx context.Context, opts Options, queue []Task, onTask func(Task), onProgress func(Progress), attempt func(context.Context, *Task) error) error {
	e.opts = opts
	e.washChats = nil
	e.pendingDeleteChats = nil
	e.dlFetch = newResultFetcher(opts)
	e.starts.Clear()
	e.srcSigs.Clear()
	e.fissionMu.Lock()
	e.fissionHashes = nil
	if opts.Fission && len(opts.FissionKeepPaths) > 0 {
		for _, keep := range opts.FissionKeepPaths {
			if sig, err := dedup.Hash(keep); err == nil && !sig.Flat {
				e.fissionHashes = append(e.fissionHashes, sig.Hash)
			}
		}
	}
	e.fissionMu.Unlock()
	e.noAccountNoted = false
	e.view = NewQueueView(queue)
	// 源图哈希改为惰性流式计算，避免大批量任务启动前同步读取全部源图。
	e.srcHashes = nil
	e.srcHashCache.Clear()
	e.liveConcurrency = nil
	e.jimengLiveCost = nil
	e.clearAccountMeta()
	ctx, cancel := context.WithCancel(ctx)
	nudge := make(chan struct{}, 1)
	done := make(chan struct{})
	e.cancel = cancel
	e.running = true
	e.runDone = done
	e.runBrowsers = make(map[int64]bool)
	e.wake = nudge
	e.washBatchKey = strconv.FormatInt(time.Now().UnixNano(), 36)
	e.mu.Unlock()
	started := time.Now()
	e.beginLanes()

	defer func() {
		cancel()
		e.closeRunBrowsers()
		e.finishLanes()
		e.clearAccountMeta()
		logging.Event(logging.Line{Stage: "queue", Msg: "任务结束", Elapsed: time.Since(started)})
		e.mu.Lock()
		e.running = false
		if e.runDone == done {
			e.runDone = nil
		}
		e.washChats = nil
		e.pendingDeleteChats = nil
		e.liveConcurrency = nil
		e.srcHashCache.Clear()
		e.srcSigs.Clear()
		e.cancel = nil
		if e.wake == nudge {
			e.wake = nil
		}
		close(done)
		e.mu.Unlock()
	}()

	logging.SetRun(started.Format("20060102T150405.000"))
	logging.Event(logging.Line{Stage: "queue", Msg: fmt.Sprintf("任务开始：共 %d 个", len(queue)), Images: len(queue)})
	if onProgress == nil {
		onProgress = func(Progress) {}
	}
	onProgress(Progress{Done: 0, Total: len(queue)})
	runErr := e.runPlatforms(ctx, nudge, queue, onTask, onProgress, attempt)
	// 批次正常结束后，清理复用的豆包洗图会话历史（仅保留在未取消且全部成功时）。
	e.flushPendingAutoDelete(ctx)
	// 跑完或停下时，还排着的都改成已停止。界面和计数共用这一份状态。
	e.stopLeftovers()
	return runErr
}

// noteCool 把同平台最近的冷却结束时间算进下一轮唤醒。
// 正在跑的任务不会挡住刚恢复的账号。
func noteCool(earliest *time.Time, rows []store.Browser, now time.Time) {
	until := earliestCool(rows, now)
	if until.IsZero() {
		return
	}
	if earliest.IsZero() || until.Before(*earliest) {
		*earliest = until
	}
}

func (e *Engine) sendGap(base time.Duration) time.Duration {
	if e != nil && e.gap != nil {
		return e.gap(base)
	}
	return JitterWait(base, rand.Float64())
}

// SetConcurrency 在任务运行中动态调整单平台并发上限，立即唤醒调度器生效。
// limit <= 0 表示自动模式默认上限（PlatformInFlight）；正数限制在 [1, MaxPlatformInFlight]。
func (e *Engine) SetConcurrency(platform string, limit int) {
	if e == nil || strings.TrimSpace(platform) == "" {
		return
	}
	if limit > MaxPlatformInFlight {
		limit = MaxPlatformInFlight
	}
	if limit < 0 {
		limit = 0
	}
	e.mu.Lock()
	if e.liveConcurrency == nil {
		e.liveConcurrency = map[string]int{}
	}
	e.liveConcurrency[platform] = limit
	sched := e.activeSched
	e.mu.Unlock()
	if sched != nil {
		sched.ping()
	}
	e.Wake()
}

// concurrencyLimits 返回该平台的单平台上限与全局并发上限（0 表示不设全局上限）。
// 仅在未设置运行期单平台覆盖且初始 Concurrency > 0 时启用全局上限（例如手动单并发跨平台串行）。
func (e *Engine) concurrencyLimits(platform string) (platLimit, globalLimit int) {
	if e == nil {
		return PlatformInFlight, 0
	}
	e.mu.Lock()
	if e.liveConcurrency != nil {
		if v, ok := e.liveConcurrency[platform]; ok {
			e.mu.Unlock()
			if v > 0 {
				return min(v, MaxPlatformInFlight), 0
			}
			return PlatformInFlight, 0
		}
	}
	c := e.opts.Concurrency
	e.mu.Unlock()
	if c > 0 {
		lim := min(c, MaxPlatformInFlight)
		return lim, lim
	}
	return PlatformInFlight, 0
}

func (e *Engine) platformLimit(platform string) int {
	platLimit, _ := e.concurrencyLimits(platform)
	return platLimit
}

func (e *Engine) hasLoginProbe() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	has := e.loginProbe != nil
	e.mu.Unlock()
	return has
}

func (e *Engine) refreshAccountMeta(rows []store.Browser) {
	if e == nil {
		return
	}
	meta := make(map[int64]accountInfo, len(rows))
	for _, b := range rows {
		meta[b.ID] = accountInfo{name: accountLabel(b), port: b.Port}
	}
	e.liveMu.Lock()
	e.acctMeta = meta
	e.liveMu.Unlock()
}

func (e *Engine) clearAccountMeta() {
	if e == nil {
		return
	}
	e.liveMu.Lock()
	e.acctMeta = nil
	e.liveMu.Unlock()
}

// slotKey 是调度名额。每个受管浏览器账号独立使用自己的 ID，负数占位 ID 同样保持原值。
func (e *Engine) slotKey(id int64) int64 {
	return id
}

// pickIdleAccount 优先使用当日已用次数较多的健康空闲账号（集中耗尽单号日额度后再切下一号）。
func (e *Engine) pickIdleAccount(platform string, preferred, avoid int64, busy map[int64]bool, readyAt map[int64]time.Time, now time.Time) (int64, bool) {
	return e.pickIdleAccountExcept(platform, preferred, avoid, busy, readyAt, now, nil, false)
}

func (e *Engine) pickIdleAccountExcept(platform string, preferred, avoid int64, busy map[int64]bool, readyAt map[int64]time.Time, now time.Time, excluded map[int64]bool, preferFirst bool) (int64, bool) {
	if e == nil || e.store == nil {
		return 0, false
	}
	return e.pickIdleAccountFromRows(e.accountsFor(platform), platform, preferred, avoid, busy, readyAt, nil, nil, nil, now, excluded, preferFirst)
}

func exitLoadFor(exitKey string, busyExitCount map[string]int) int {
	if exitKey == "" || len(busyExitCount) == 0 {
		return 0
	}
	return busyExitCount[exitKey]
}

// pickIdleAccountFromRows 使用已缓存的平台账号快照择优挑选空闲账号：
// 1. 过滤忙碌、发送间隔中以及同出口错峰/风控退避中的账号，避免共享出口队头阻塞独立代理账号；
// 2. 仍优先用当日已用次数更高的账号；同额度且均非首选账号时，优先选择当前负载更低的出口以提升并发与降低风控。
func (e *Engine) pickIdleAccountFromRows(
	rows []store.Browser,
	platform string,
	preferred, avoid int64,
	busy map[int64]bool,
	readyAt map[int64]time.Time,
	exitKeys map[int64]string,
	exitBlocked func(exitKey string, accountID int64) bool,
	busyExitCount map[string]int,
	now time.Time,
	excluded map[int64]bool,
	preferFirst bool,
) (int64, bool) {
	if e == nil || len(rows) == 0 {
		return 0, false
	}
	capN := e.capFor(platform)
	var best *store.Browser
	bestUsed := -1
	bestExitLoad := 0
	for i := range rows {
		b := rows[i]
		if b.ID == avoid || excluded[b.ID] || !openAccount(b, now, capN) {
			continue
		}
		slot := b.ID
		if busy[slot] || now.Before(readyAt[slot]) {
			continue
		}
		exitKey := exitKeys[b.ID]
		if exitKey != "" && exitBlocked != nil && exitBlocked(exitKey, b.ID) {
			continue
		}
		if preferFirst && b.ID == preferred {
			return b.ID, true
		}
		used := b.UsedToday(now)
		exitLoad := exitLoadFor(exitKey, busyExitCount)
		better := best == nil || used > bestUsed
		if !better && used == bestUsed {
			if b.ID == preferred {
				better = true
			} else if best.ID != preferred {
				if exitLoad != bestExitLoad {
					better = exitLoad < bestExitLoad
				} else {
					better = b.LastUsed < best.LastUsed || (b.LastUsed == best.LastUsed && b.ID < best.ID)
				}
			}
		}
		if better {
			row := b
			best = &row
			bestUsed = used
			bestExitLoad = exitLoad
		}
	}
	if best == nil {
		return 0, false
	}
	return best.ID, true
}

// Wake 让正在跑的调度再看一眼账号。恢复账号或新的扩展连上时调用。
func (e *Engine) Wake() {
	if e == nil {
		return
	}
	e.poke()
}

// Stop 停止任务。
func (e *Engine) Stop() {
	if e == nil {
		return
	}
	e.mu.Lock()
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
		logging.Log.Info("已请求停止任务…")
	}
}

// StopAndWait 请求停止当前任务并等待其完全退出。
func (e *Engine) StopAndWait() {
	if e == nil {
		return
	}
	e.mu.Lock()
	cancel := e.cancel
	done := e.runDone
	e.mu.Unlock()
	if cancel != nil {
		cancel()
		logging.Log.Info("已请求停止任务…")
	}
	if done != nil {
		<-done
	}
}

// Shutdown 在应用退出时按序停止任务、禁止再起空闲定时器并关闭全部会话。
func (e *Engine) Shutdown() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.closing = true
	e.mu.Unlock()
	e.StopAndWait()
	e.CloseSessions()
}

// browsersOfPlatforms 返回每个平台可用的受管浏览器。
func (e *Engine) browsersOfPlatforms() map[string][]int64 {
	browsersOf := map[string][]int64{}
	if e.store == nil {
		return browsersOf
	}
	for _, b := range e.store.Browsers() {
		browsersOf[b.Platform] = append(browsersOf[b.Platform], b.ID)
	}
	return browsersOf
}

func (e *Engine) pageBackend() string {
	raw := ""
	if e.store != nil {
		raw = e.store.Get("browser_backend")
	}
	return browser.NormalizeStoredBackend(runtime.GOOS, raw)
}

// session 取/建平台会话（同一浏览器+平台复用一个标签页，SharedSession 语义）。
func (e *Engine) session(ctx context.Context, platform string, browserID int64, strat strategy.Strategy) (*cdp.Session, error) {
	b, found := e.browserByID(browserID)
	backend := browser.CanonicalBackend(b.Engine)
	key := fmt.Sprintf("%s:%s:%d", backend, platform, browserID)
	e.mu.Lock()
	if s, ok := e.sessions[key]; ok {
		if e.runBrowsers != nil {
			e.runBrowsers[browserID] = true
		}
		e.mu.Unlock()
		return s, nil
	}
	solver := e.solver
	e.mu.Unlock()

	if e.store == nil || e.browsers == nil {
		return nil, fmt.Errorf("浏览器 %d 不存在", browserID)
	}
	if !found {
		return nil, fmt.Errorf("浏览器 %d 不存在", browserID)
	}
	onLog := func(line string) {
		if len(line) == 0 || len(line) >= 400 {
			return
		}
		if strings.Contains(line, "was preloaded using link preload but not used") ||
			strings.Contains(line, "is ignored when delivered in a report-only policy") {
			return
		}
		logging.Log.Debugf("[页面] %s", line)
	}
	home := ""
	if strat != nil {
		home = strat.HomeURL()
	}
	ws, startErr := e.browsers.StartTask(ctx, b, e.dataRoot, backend, home)
	if startErr != nil {
		return nil, fmt.Errorf("启动浏览器[%s]: %w", b.Name, startErr)
	}
	e.mu.Lock()
	if e.runBrowsers != nil {
		e.runBrowsers[browserID] = true
	}
	e.mu.Unlock()
	client, clientErr := cdp.NewClient(ws)
	if clientErr != nil {
		return nil, clientErr
	}
	sess, err := client.NewBackgroundSession(home, onLog)
	e.traceTask(&Task{Index: 0, Platform: platform, BrowserID: browserID}, "open", "打开页面", 0, 0, err)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("打开页面: %w", err)
	}
	context.AfterFunc(sess.Ctx(), client.Close)
	// 注入平台 hook + 验证码求解
	if err := strat.InstallHook(sess); err != nil {
		return nil, closeFailedSession(ctx, sess, err)
	}
	// 出图不自动拖验证码。求解会和人工抢滑块。
	captcha.Attach(sess, solver, false, func() {
		e.store.UpdateBrowser(browserID, true, false)
	})
	// 页面会跨批次复用，创建它的单批任务结束时不能停掉保活。
	sess.KeepAlive(sess.Ctx(), 30*time.Second)

	e.mu.Lock()
	// 竞态：他人先建了就复用
	if s, ok := e.sessions[key]; ok {
		e.mu.Unlock()
		sess.Close()
		return s, nil
	}
	e.sessions[key] = sess
	e.mu.Unlock()
	e.store.UpdateBrowser(browserID, true, true)
	return sess, nil
}

func (e *Engine) closeRunBrowsers() {
	e.mu.Lock()
	ids := e.runBrowsers
	e.runBrowsers = nil
	e.mu.Unlock()
	var wg sync.WaitGroup
	for id := range ids {
		wg.Go(func() {
			e.dropSessions(id)
			if e.browsers != nil {
				e.browsers.Stop(id)
				if e.store != nil {
					e.store.SetRunning(id, e.browsers.IsRunning(id))
				}
			}
		})
	}
	wg.Wait()
}

func (e *Engine) accountProxy(id int64) string {
	if row, ok := e.browserByID(id); ok && strings.TrimSpace(row.Proxy) != "" {
		if norm, valid := browser.NormalizeProxy(row.Proxy); valid {
			return norm
		}
	}
	return browser.CurrentProxyServer()
}

func sharedExitKeyFromRows(all []store.Browser, row store.Browser, platform, globalProxy string) string {
	if row.ID <= 0 || len(browser.SamePlatformSharedExit(all, row, globalProxy)) == 0 {
		return ""
	}
	proxy := globalProxy
	if strings.TrimSpace(row.Proxy) != "" {
		if norm, valid := browser.NormalizeProxy(row.Proxy); valid {
			proxy = norm
		}
	}
	key := browser.NormalizeProxyKey(proxy)
	if key == "" {
		key = "direct"
	}
	return platform + "|" + key
}

func buildPlatformExitKeys(all, platformRows []store.Browser, platform string) map[int64]string {
	if len(platformRows) < 2 {
		return nil
	}
	globalProxy := browser.CurrentProxyServer()
	var out map[int64]string
	for _, b := range platformRows {
		if b.Disabled {
			continue
		}
		if key := sharedExitKeyFromRows(all, b, platform, globalProxy); key != "" {
			if out == nil {
				out = make(map[int64]string, len(platformRows))
			}
			out[b.ID] = key
		}
	}
	return out
}

func (e *Engine) sharedExitKey(platform string, id int64) string {
	if e == nil || e.store == nil || id <= 0 {
		return ""
	}
	all := e.store.Browsers()
	row := findBrowser(all, id)
	if row == nil {
		return ""
	}
	return sharedExitKeyFromRows(all, *row, platform, browser.CurrentProxyServer())
}

// sourceHash 按需流式计算并缓存源图 SHA256，用于结果回声过滤。
// 若测试通过 e.srcHashes 预先注入哈希，则优先使用注入值。
func (e *Engine) sourceHash(path string) string {
	if e == nil || strings.TrimSpace(path) == "" {
		return ""
	}
	if e.srcHashes != nil {
		if h, ok := e.srcHashes[path]; ok {
			return h
		}
	}
	if cached, ok := e.srcHashCache.Load(path); ok {
		return cached.(string)
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	h := sha256.New()
	_, copyErr := io.Copy(h, f)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		return ""
	}
	sum := hex.EncodeToString(h.Sum(nil))
	e.srcHashCache.Store(path, sum)
	return sum
}

func (e *Engine) washBatchPrefix(t *Task) string {
	e.mu.Lock()
	if e.washBatchKey == "" {
		e.washBatchKey = strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	key := e.washBatchKey
	e.mu.Unlock()
	if t == nil {
		return key
	}
	base := key + ":" + strconv.Itoa(t.Index)
	if t.sendSeq <= 0 {
		return base
	}
	return base + ":" + strconv.Itoa(t.sendSeq)
}

func (e *Engine) cacheSourceSignature(path string, img image.Image) {
	if e == nil || img == nil || strings.TrimSpace(path) == "" {
		return
	}
	if _, ok := e.srcSigs.Load(path); ok {
		return
	}
	e.srcSigs.Store(path, dedup.PerceptualHashImage(img))
}

func (e *Engine) sourceSignature(path string) *dedup.Signature {
	if e == nil || strings.TrimSpace(path) == "" {
		return nil
	}
	if cached, ok := e.srcSigs.Load(path); ok {
		sig := cached.(dedup.Signature)
		return &sig
	}
	sig, err := dedup.PerceptualHashFile(path)
	if err != nil {
		return nil
	}
	e.srcSigs.Store(path, sig)
	return &sig
}

type failedSession interface {
	Close()
}

func closeFailedSession(ctx context.Context, sess failedSession, err error) error {
	sess.Close()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func (e *Engine) accountBusy(id int64) bool {
	if e == nil || id <= 0 {
		return false
	}
	e.mu.Lock()
	on := e.active[id]
	e.mu.Unlock()
	return on
}

func (e *Engine) setActive(id int64, on bool) {
	if id <= 0 {
		return
	}
	e.mu.Lock()
	if e.active == nil {
		e.active = map[int64]bool{}
	}
	if on {
		e.active[id] = true
	} else {
		delete(e.active, id)
	}
	e.mu.Unlock()
}

// ActiveAccounts 是当前正在跑任务的账号。
func (e *Engine) ActiveAccounts() map[int64]bool {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[int64]bool, len(e.active))
	for id := range e.active {
		out[id] = true
	}
	return out
}

func (e *Engine) forgetSession(sess *cdp.Session) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for key, cached := range e.sessions {
		if cached == sess {
			delete(e.sessions, key)
		}
	}
}

// CloseSessions 关闭全部页面会话。
func (e *Engine) CloseSessions() {
	e.mu.Lock()
	for k, s := range e.sessions {
		s.Close()
		delete(e.sessions, k)
	}
	e.mu.Unlock()
	e.srcHashCache.Clear()
	e.srcSigs.Clear()
}
