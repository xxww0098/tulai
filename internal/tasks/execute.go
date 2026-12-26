package tasks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/prompts"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

// prepTimer 记录发送前各步骤耗时，汇总成一行调试日志，用来找出拖慢出图的步骤。
type prepTimer struct {
	start, last time.Time
	parts       []string
}

func newPrepTimer() *prepTimer {
	now := time.Now()
	return &prepTimer{start: now, last: now}
}

// mark 记下从上一步结束到现在的耗时；不足 50 毫秒的步骤不记，避免日志被零耗时步骤占满。
func (p *prepTimer) mark(step string) {
	now := time.Now()
	if d := now.Sub(p.last); d >= 50*time.Millisecond {
		p.parts = append(p.parts, fmt.Sprintf("%s %.1fs", step, d.Seconds()))
	}
	p.last = now
}

func (p *prepTimer) summary() string {
	total := fmt.Sprintf("共 %.1fs", time.Since(p.start).Seconds())
	if len(p.parts) == 0 {
		return total
	}
	return total + "（" + strings.Join(p.parts, " · ") + "）"
}

// errUploadFailed 标记发送前上传源图失败，可以安全地自动重试。
var errUploadFailed = errors.New("上传源图失败")

// uploadFailure 保留原错误文案，同时让 errors.Is 识别出上传失败。
type uploadFailure struct{ err error }

func (u uploadFailure) Error() string   { return u.err.Error() }
func (u uploadFailure) Unwrap() []error { return []error{u.err, errUploadFailed} }

func submissionUncertain(err error) bool {
	return err != nil && (errors.Is(err, strategy.ErrSubmissionUncertain) || sendUnconfirmed(err.Error()))
}

// execute 执行单个任务（含重试）。
func (e *Engine) execute(ctx context.Context, t Task, attempt func(context.Context, *Task) error) Task {
	maxAttempts := 1 + e.opts.RetryCount
	sliderTried := false
	for t.Attempts < maxAttempts {
		select {
		case <-ctx.Done():
			return stoppedTask(ctx, t)
		default:
		}
		if t.Attempts > 0 {
			t.Status = StatusRetry
		}
		t.Attempts++
		if t.BrowserID > 0 {
			t.ranOn = t.BrowserID
		}
		err := attempt(ctx, &t)
		if ctx.Err() != nil && !endedByTimeout(ctx, nil) {
			return stoppedTask(ctx, t)
		}
		// 点击后的错误可能同时含网络、验证码或额度信息，先守住不能重发的边界。
		if submissionUncertain(err) {
			t.Status = StatusFailed
			t.Error = err.Error()
			if endedByTimeout(ctx, err) {
				t.Error = "出图超时；" + err.Error()
			}
			return t
		}
		if errors.Is(err, context.Canceled) && ctx.Err() == nil && !(t.submitted && len(t.batch) > 1) {
			t.Status, t.Error = StatusSkipped, "已停止"
			return t
		}
		if errors.Is(err, errJimengBatchShrink) {
			if t.Attempts > 0 {
				t.Attempts--
			}
			t.noUse = true
			t.rotated = true
			t.Status = StatusPending
			t.Error = ""
			t.pauseNote = "shrink"
			if t.jimengShrinkCap <= 0 {
				if row, ok := e.browserByID(t.BrowserID); ok {
					if maxN := e.jimengBatchMaxFor(row, true, time.Now()); maxN > 0 {
						logging.Log.Info("#%d 即梦「%s」剩余积分仅够生成 %d 张，本批由 %d 张缩减重派",
							t.Index, e.accountName(t.BrowserID), maxN, max(len(t.batch), len(t.Images)))
					}
				}
			}
			return t
		}
		if errors.Is(err, errHumanGaveUp) {
			if e.maybeRotate(&t, err, time.Now()) {
				return t
			}
			t.Status = StatusNeedsUser
			t.Error = errHumanGaveUp.Error()
			return t
		}
		if endedByTimeout(ctx, err) {
			t.Status = StatusFailed
			if t.submitted {
				t.Error = submittedTimeoutError(t.Platform)
			} else {
				t.Error = "出图超时"
			}
			return t
		}
		if err == nil {
			t.Status = StatusSuccess
			t.Error = ""
			return t
		}
		if errors.Is(err, errWashFrame) {
			t.Status, t.Error = StatusFailed, err.Error()
			return t
		}
		if len(t.batch) > 1 && t.submitted {
			if kind := classifyFault(err); kind == faultQuota {
				if e.maybeRotate(&t, err, time.Now()) {
					return t
				}
			} else if kind == faultRate || kind == faultDegraded || kind == faultReply {
				id := t.ranOnOr(t.BrowserID)
				e.noteFault(id, kind, err, time.Now())
				e.announceAccount(id, kind)
			}
			t.Status = StatusFailed
			plat := washPlatformLabel(t.Platform)
			if t.washWaitTimedOut {
				t.Error = fmt.Sprintf("%s已确认接收本批，等待生成结果超时，请在原对话核对结果后再重试", plat)
				return t
			}
			if errors.Is(err, errHealCrashed) || errors.Is(err, context.Canceled) {
				t.Error = fmt.Sprintf("%s已确认接收本批，页面连接中断，请在原对话核对结果后再重试", plat)
				return t
			}
			msg := err.Error()
			if strings.Contains(msg, "未按源图保存") || strings.Contains(msg, "已按源图关联保存") || strings.Contains(msg, "未匹配结果保存在 ") || isModeration(err) || classifyFault(err) != faultNone || errors.Is(err, strategy.ErrWashNeedsReview) || errors.Is(err, strategy.ErrPlatformReply) {
				t.Error = msg
			} else {
				t.Error = fmt.Sprintf("本批已发送或发送状态未确认，请检查%s结果后再重试：%s", plat, msg)
			}
			return t
		}
		if errors.Is(err, strategy.ErrPlatformReply) {
			t.submitted = false
			t.sendSeq++
			t.sentURL, t.sentWrap = "", ""
			name := e.accountName(t.ranOnOr(t.BrowserID))
			if !t.replyRetried {
				t.replyRetried = true
				logging.Log.Warning("#%d %s「%s」回复异常（%s），%d 秒后换新对话重试一次", t.Index, t.Platform, name, err, int(replyBackoff/time.Second))
				if t.Attempts >= maxAttempts {
					maxAttempts = t.Attempts + 1
				}
				select {
				case <-time.After(replyBackoff):
				case <-ctx.Done():
					return stoppedTask(ctx, t)
				}
				continue
			}
			logging.Log.Warning("#%d %s「%s」新对话里仍回复异常，账号冷却 %d 分钟", t.Index, t.Platform, name, int(replyCooldown/time.Minute))
			if e.maybeRotate(&t, err, time.Now()) {
				return t
			}
			t.Status = StatusFailed
			t.Error = err.Error()
			return t
		}
		if again, done := e.healAttempt(ctx, &t, err, &sliderTried); done || again {
			if done {
				return t
			}
			continue
		}
		if e.maybeRotate(&t, err, time.Now()) {
			return t
		}
		if t.submitted && isModeration(err) && !errors.Is(err, strategy.ErrModeration) {
			t.Status, t.Error = StatusFailed, err.Error()
			return t
		}
		if again, stop := e.softenModeration(&t, err); again || stop {
			if stop {
				return t
			}
			continue
		}
		if t.submitted && strings.Contains(err.Error(), "出图超时") {
			t.Error = submittedTimeoutError(t.Platform)
		} else {
			t.Error = err.Error()
		}
		kind := classifyFault(err)
		if errors.Is(err, captcha.ErrVerificationRequired) {
			t.Status = StatusNeedsUser
			return t
		}
		if kind == faultQuota || kind == faultRate || kind == faultAuth || kind == faultDegraded || kind == faultWorkMode {
			t.Status = StatusFailed
			return t
		}
		if errors.Is(err, errUploadFailed) && !t.everSent && !t.submitted && !t.presendRetried && t.Attempts >= maxAttempts {
			// 上传源图失败时还没有发出任何内容（如上传窗口没弹出），自动再试一次不会重复发送。
			t.presendRetried = true
			maxAttempts = t.Attempts + 1
			logging.Log.Info("#%d 尚未发送就失败（%s），自动重试一次", t.Index, err)
		}
		prevSlot := e.slotKey(t.slot)
		switched := ""
		if kind == faultNone && t.Attempts < maxAttempts && e.rotateOnFailure(&t, time.Now()) {
			switched = e.accountName(t.BrowserID)
		}
		if switched != "" {
			logging.Log.Warning("#%d 第 %d 次尝试失败: %s，改用「%s」", t.Index, t.Attempts, err, switched)
		} else {
			logging.Log.Warning("#%d 第 %d 次尝试失败: %s", t.Index, t.Attempts, err)
		}
		if t.Attempts >= maxAttempts {
			break
		}
		if switched != "" && t.slot != 0 && e.slotKey(t.BrowserID) != prevSlot {
			// 立即释放失败账号与并发名额，把 3 秒退避交给调度器按 retryAfter 非阻塞计时。
			t.rotated = true
			t.Status = StatusPending
			t.Reassigned = switched
			t.ReassignWhy = "失败换号"
			t.pauseNote = "rotate"
			t.retryAfter = time.Now().Add(3 * time.Second)
			return t
		}
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return stoppedTask(ctx, t)
		}
	}
	t.Status = StatusFailed
	return t
}

// endedByTimeout 是这一单自己的时限到了。用户点停止是 Canceled，不能标成超时。
func endedByTimeout(ctx context.Context, err error) bool {
	if ctx != nil && (errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(context.Cause(ctx), context.DeadlineExceeded)) {
		return true
	}
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	return errors.Is(err, context.DeadlineExceeded)
}

// stoppedTask 是这一条任务自己的上下文结束了。不取消还在跑的其他任务。
func stoppedTask(ctx context.Context, t Task) Task {
	if endedByTimeout(ctx, nil) {
		t.Status = StatusFailed
		if t.submitted {
			t.Error = submittedTimeoutError(t.Platform)
		} else {
			t.Error = "出图超时"
		}
		return t
	}
	if ctx.Err() != nil {
		t.Status = StatusSkipped
		t.Error = "已停止"
		return t
	}
	t.Status = StatusFailed
	return t
}

func submittedTimeoutError(platform string) string {
	platform = strings.TrimSpace(platform)
	if platform == "" {
		return "出图超时：已发送，请先在网页核对是否已出图"
	}
	ascii := true
	for i := 0; i < len(platform); i++ {
		if platform[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return fmt.Sprintf("出图超时：已发送，请先在 %s 网页核对是否已出图", platform)
	}
	return fmt.Sprintf("出图超时：已发送，请先在%s网页核对是否已出图", platform)
}

// setTaskPhase 更新运行中任务的执行子阶段并刷新队列快照，供前端在真正开始网页生图后再播放点阵动效。
func (e *Engine) setTaskPhase(t *Task, phase Phase) {
	if e == nil || t == nil || t.Phase == phase {
		return
	}
	t.Phase = phase
	if e.view != nil && t.Index > 0 {
		e.view.UpdateBatch(batchMembers(*t))
	}
	e.notify()
}

// attempt 单次尝试：会话准备 → 上传 → 发送 → 等结果 → 保存。
func (e *Engine) attempt(ctx context.Context, t *Task) (attemptErr error) {
	if !t.submitted && !t.everSent {
		t.noUse = true
	}
	if t.submitted {
		e.setTaskPhase(t, PhaseGenerating)
	} else {
		e.setTaskPhase(t, PhasePreparing)
	}
	strat := strategy.Factory(t.Platform)
	if e.opts.Wash && t.Platform == "千问国际" {
		strat = &strategy.QwenIntlWash{}
	}
	if strat == nil {
		return fmt.Errorf("不支持的平台 %s", t.Platform)
	}
	if doubao, ok := strat.(*strategy.Doubao); ok && len(t.batch) > 1 {
		files, release, err := prepareWashUploads(t)
		if err != nil {
			return fmt.Errorf("准备洗图参考图: %w", err)
		}
		defer release()
		cleanup, err := doubao.PrepareWashBatch(files, washBatchUploadNames(e.washBatchPrefix(t), files))
		if err != nil {
			return fmt.Errorf("准备豆包洗图附件: %w", err)
		}
		defer cleanup()
	}
	if jimeng, ok := strat.(*strategy.Jimeng); ok {
		initRatio := e.opts.OutputSize.NativeRatio("即梦")
		if initRatio == "" {
			initRatio = strings.TrimSpace(e.opts.OutputSize.AutoValue)
			if initRatio == "" {
				initRatio = strategy.JimengAutoRatio
			}
		}
		jimeng.SetOutputSize(nil, initRatio, e.opts.OutputSize.NativeResolution("即梦"))
		switch {
		case t.submitted && t.jimengCount > 0:
			jimeng.SetImageCount(t.jimengCount)
		case e.opts.Wash:
			jimeng.SetImageCount(min(max(len(t.Images), 1), strategy.JimengMaxUploadImages))
		case e.opts.Fission:
			jimeng.SetImageCount(1)
		default:
			count := strategy.JimengDefaultCount
			if row, found := e.browserByID(t.BrowserID); found {
				if maxByCredits := e.jimengBatchMaxFor(row, true, time.Now()); maxByCredits > 0 {
					count = min(count, maxByCredits)
				}
			}
			jimeng.SetImageCount(count)
		}
	}
	if t.ranOn <= 0 {
		t.ranOn = t.BrowserID
	}
	browserAt := time.Now()
	sess, err := e.session(ctx, t.Platform, t.BrowserID, strat)
	e.tracePhase(t, "browser", "浏览器就绪", time.Since(browserAt), 0, err)
	if err != nil {
		return err
	}
	sess.SetLogAccount(t.Platform, e.accountName(t.BrowserID), e.accountPort(t.BrowserID), t.Index)
	sess.KeepOffscreen()
	work, workCancel := context.WithCancel(ctx)
	defer workCancel()
	// 调试连接断了就结束这一次尝试，整批任务继续，交给自愈重启。
	stopWatching := context.AfterFunc(sess.Ctx(), workCancel)
	defer stopWatching()
	closed := make(chan struct{})
	stopSession := context.AfterFunc(ctx, func() {
		sess.Close()
		close(closed)
	})
	defer func() {
		if errors.Is(attemptErr, captcha.ErrVerificationRequired) && ctx.Err() == nil && !errors.Is(attemptErr, context.Canceled) && !errors.Is(attemptErr, context.DeadlineExceeded) {
			if !stopSession() {
				<-closed
			}
			attemptErr = closeFailedSession(ctx, sess, attemptErr)
			e.forgetSession(sess)
			return
		}
		if !stopSession() {
			<-closed
		}
		if ctx.Err() != nil {
			sess.Close()
			e.forgetSession(sess)
			return
		}
		if sess.Ctx().Err() != nil {
			sess.Close()
			e.forgetSession(sess)
			if !submissionUncertain(attemptErr) && (attemptErr == nil || errors.Is(attemptErr, context.Canceled) || errors.Is(attemptErr, context.DeadlineExceeded)) {
				attemptErr = errHealCrashed
			}
		}
	}()
	if e.opts.Wash && t.Platform == "豆包" && e.opts.WaitResult {
		defer func() {
			e.finishWashChat(sess, len(t.Images), attemptErr == nil && t.submitted && ctx.Err() == nil)
			e.maybeAutoDeleteHistory(work, t, sess, attemptErr)
		}()
	} else {
		defer func() {
			e.maybeAutoDeleteHistory(work, t, sess, attemptErr)
		}()
	}
	// 发送前等待（等待页面/登录就绪）
	if !t.submitted && e.opts.WaitBeforeSend > 0 {
		select {
		case <-time.After(time.Duration(e.opts.WaitBeforeSend) * time.Second):
		case <-work.Done():
			if ctx.Err() != nil {
				return fmt.Errorf("已停止")
			}
			return fmt.Errorf("%w", errHealCrashed)
		}
	}
	if !t.submitted {
		if row, ok := e.browserByID(t.BrowserID); ok {
			if state, stateErr := sess.LoginState(); stateErr == nil {
				switch state {
				case "out":
					e.applyLogin(row, loginStateOut)
					return fmt.Errorf("未登录")
				case "challenge":
					e.applyLogin(row, loginStateChallenge)
					return errNeedsVerify
				case "in":
					e.applyLogin(row, loginStateIn)
				}
			}
		}
	}
	submitAt := time.Now()
	if err := e.submitTask(work, t, strat, sess); err != nil {
		e.tracePhase(t, "submit", "上传并发送", time.Since(submitAt), len(t.Images), err)
		return err
	}
	e.tracePhase(t, "submit", "上传并发送", time.Since(submitAt), len(t.Images), nil)
	if !e.opts.WaitResult {
		if t.Platform == "即梦" && sess != nil {
			e.syncJimengQuotaFromSession(t.ranOnOr(t.BrowserID), sess)
		}
		return nil
	}
	return e.waitAndSave(work, t, strat, sess)
}

func (e *Engine) submitTask(ctx context.Context, t *Task, strat strategy.Strategy, sess *cdp.Session) error {
	if t == nil {
		return nil
	}
	if t.sentURL != "" {
		strategy.FocusQwenChatFor(sess, t.Platform, t.sentURL, t.sentWrap)
		t.submitted = true
		e.setTaskPhase(t, PhaseGenerating)
		return nil
	}
	if t.submitted {
		e.setTaskPhase(t, PhaseGenerating)
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := e.holdIfCaptcha(ctx, sess, t); err != nil {
			return err
		}
		err := e.submitOnce(t, strat, sess)
		if err == nil || t.submitted || submissionUncertain(err) {
			return err
		}
		blocked, _ := captchaVisible(sess)
		if !blocked {
			return err
		}
	}
}

func (e *Engine) submitOnce(t *Task, strat strategy.Strategy, sess *cdp.Session) error {
	if t.submitted {
		return nil
	}
	prep := newPrepTimer()
	defer func() { logging.Log.Debugf("#%d 发送前耗时 %s", t.Index, prep.summary()) }()
	reuse := e.reuseWashChat(t, sess)
	_, intlWash := strat.(*strategy.QwenIntlWash)
	// 同一账号只留这一张标签，前面任务漏关的豆包页在这里关掉。
	if sess != nil && strat != nil {
		sess.KeepOnePage(strat.HomeURL())
	}
	// 重试前重新打开新对话页。上一次可能卡在没加载完的页面上，原地再等也不会好。
	if sess != nil && strat != nil && t.Attempts > 1 {
		logging.Log.Info("#%d %s「%s」重试前重新打开新对话页", t.Index, t.Platform, e.accountName(t.BrowserID))
		if err := sess.Navigate(strat.HomeURL()); err != nil {
			logging.Log.Debugf("#%d %s「%s」打开新对话页 %s", t.Index, t.Platform, e.accountName(t.BrowserID), err.Error())
		}
	}
	if reuse {
		sess.ResetChat()
		logging.Log.Debugf("#%d 复用已完成的豆包洗图对话", t.Index)
	} else {
		if sess != nil {
			e.deletePendingWashChat(sess.Ctx(), sess)
		}
		if intlWash && sess != nil {
			sess.ResetChat()
		} else if err := strategy.FreshChat(sess); err != nil {
			return fmt.Errorf("新对话: %w", err)
		}
	}
	prep.mark("新对话")
	// 清理上个任务残留
	if err := strat.CleanComposer(sess); err != nil {
		return fmt.Errorf("清理输入区: %w", err)
	}
	prep.mark("清理输入区")
	files := t.Images
	if e.opts.Wash && len(files) > 0 && !(t.Platform == "豆包" && len(t.batch) > 1) {
		prepared, cleanup, err := prepareWashUploads(t)
		if err != nil {
			return fmt.Errorf("准备洗图参考图: %w", err)
		}
		defer cleanup()
		files = prepared
	} else if e.opts.Fission && len(files) > 0 {
		uploads := e.fissionUploads
		if uploads == nil {
			// 独立提交没有批次负责清理，临时文件只活到本次提交结束。
			uploads = &fissionUploadCache{}
			defer uploads.clear()
		}
		prepared, err := uploads.prepare(t)
		if err != nil {
			return fmt.Errorf("准备裂变参考图: %w", err)
		}
		files = prepared
		prep.mark("准备母图")
	}
	upload := func() error {
		e.setTaskPhase(t, PhaseUploading)
		err := strat.UploadFiles(sess, files)
		prep.mark("上传")
		if err != nil {
			return fmt.Errorf("上传: %w", uploadFailure{err})
		}
		e.traceTask(t, "upload", fmt.Sprintf("#%d 已上传 %d 张源图", t.Index, len(files)), len(files), 0, nil)
		return nil
	}
	if intlWash && len(files) > 0 {
		if err := upload(); err != nil {
			return err
		}
	}
	targetRatio, targetRes, explicitRatio, err := e.applyOutputRatio(t, strat, sess, files)
	prep.mark("设置比例")
	if err != nil {
		return err
	}
	// 每次调用即梦（洗图、自由生图、裂变）上传参考图与发送提示词之前，实时分析当前账号剩余积分
	// 与当前模型/分辨率单张消耗：够 6 张按 6 张发，不够则按余额可生张数发，不足 1 张直接换号/停跑。
	if !t.submitted && t.Platform == "即梦" && (sess != nil || e.jimengProbeFn != nil) {
		if _, err := e.analyzeJimengCreditsBeforeSend(t, strat, sess); err != nil {
			return err
		}
	}
	// 上传源图
	if len(t.Images) > 0 && !intlWash {
		if targetRatio == "" && targetRes == "" {
			if ensurer, ok := strat.(interface{ EnsureImageMode(*cdp.Session) error }); ok {
				if err := ensurer.EnsureImageMode(sess); err != nil {
					return fmt.Errorf("确认图像模式: %w", err)
				}
			}
			prep.mark("确认图像模式")
		}
		if err := upload(); err != nil {
			return err
		}
		// 上传参考图后页面可能重绘输入区工具栏（豆包/千问/千问国际/即梦），无论是否指定比例都必须确认仍在图像模式；已一致时零点击秒过。
		if ensurer, ok := strat.(interface{ EnsureImageMode(*cdp.Session) error }); ok {
			if err := ensurer.EnsureImageMode(sess); err != nil {
				return fmt.Errorf("确认图像模式: %w", err)
			}
		}
		prep.mark("上传后确认模式")
		if targetRatio != "" || targetRes != "" {
			var applied bool
			var why string
			var hasSetter bool
			if sizeSetter, ok := strat.(interface {
				SetOutputSize(*cdp.Session, string, string) (bool, string)
			}); ok {
				hasSetter = true
				applied, why = sizeSetter.SetOutputSize(sess, targetRatio, targetRes)
			} else if targetRatio != "" {
				if setter, ok := strat.(interface {
					SetOutputRatio(*cdp.Session, string) (bool, string)
				}); ok {
					hasSetter = true
					applied, why = setter.SetOutputRatio(sess, targetRatio)
				}
			}
			if hasSetter && !applied {
				if explicitRatio {
					if why == "" {
						why = "未生效"
					}
					return fmt.Errorf("上传源图后设置%s输出比例 %s 失败: %s", t.Platform, formatOutputTarget(targetRatio, targetRes), why)
				}
				if why != "" {
					logging.Log.Debugf("#%d 上传源图后%s原生比例未恢复 %s（%s）", t.Index, t.Platform, formatOutputTarget(targetRatio, targetRes), why)
				}
			}
		}
	}
	prompt := strings.TrimSpace(t.Prompt)
	if e.opts.Wash && t.Platform == "千问" && len(files) == 2 {
		prompt = prompts.QianwenWashPair + "\n" + prompt
	}
	if e.opts.Wash && t.Platform == "即梦" && len(files) > 1 {
		prompt += fmt.Sprintf("\n按本条消息的附件顺序返回 %d 张独立画作，每张只对应一张原图。", len(files))
	}
	prep.mark("上传后设置比例")
	// 上传预览就绪后再标记，避免把源图回显当作生成结果。
	if err := strat.MarkTask(sess); err != nil {
		return err
	}
	if reuse && len(t.batch) <= 1 {
		if err := strategy.MarkDoubaoTurn(sess, prompt); err != nil {
			return err
		}
	}
	// 发送提示词
	err = strat.SendPrompt(sess, prompt)
	prep.mark("发送提示词")
	if err != nil {
		if adoptSentChat(t, sess) {
			t.submitted = true
			t.everSent = true
			t.noUse = false
			t.sentAt = time.Now()
			e.setTaskPhase(t, PhaseGenerating)
			return nil
		}
		if submissionUncertain(err) {
			t.everSent = true
			t.noUse = false
		} else if !t.everSent {
			t.noUse = true
		}
		return fmt.Errorf("发送: %w", err)
	}
	adoptSentChat(t, sess)
	t.submitted = true
	t.everSent = true
	t.noUse = false
	t.sentAt = time.Now()
	e.setTaskPhase(t, PhaseGenerating)
	e.traceTask(t, "submit", fmt.Sprintf("#%d %s 已提交", t.Index, e.accountName(t.BrowserID)), 0, 0, nil)
	return nil
}

func formatOutputTarget(ratio, res string) string {
	switch {
	case ratio != "" && res != "":
		return ratio + " · " + res
	case ratio != "":
		return ratio
	case res != "":
		return res
	default:
		return "默认"
	}
}

// applyOutputRatio 在网页端通过点击切换平台原生「比例」与分辨率控件，绝不向提示词写入尺寸或比例说明。
// 返回目标原生比例、目标分辨率（供上传源图后复核）、是否为用户显式指定的规格，以及显式设置失败时的错误。
func (e *Engine) applyOutputRatio(t *Task, strat strategy.Strategy, sess *cdp.Session, files []string) (string, string, bool, error) {
	sizeSetter, hasSizeSetter := strat.(interface {
		SetOutputSize(*cdp.Session, string, string) (bool, string)
	})
	ratioSetter, hasRatioSetter := strat.(interface {
		SetOutputRatio(*cdp.Session, string) (bool, string)
	})
	if !hasSizeSetter && !hasRatioSetter {
		return "", "", false, nil
	}
	applyTarget := func(ratio, res string) (bool, string) {
		if hasSizeSetter {
			return sizeSetter.SetOutputSize(sess, ratio, res)
		}
		if ratio == "" {
			return true, ""
		}
		return ratioSetter.SetOutputRatio(sess, ratio)
	}

	targetRes := e.opts.OutputSize.NativeResolution(t.Platform)
	if ratio := e.opts.OutputSize.NativeRatio(t.Platform); ratio != "" {
		if applied, why := applyTarget(ratio, targetRes); applied {
			logging.Log.Info("#%d 已设置%s原生输出规格 %s", t.Index, t.Platform, formatOutputTarget(ratio, targetRes))
			return ratio, targetRes, true, nil
		} else {
			if why == "" {
				why = "未生效"
			}
			return "", "", true, fmt.Errorf("设置%s输出比例 %s 失败: %s", t.Platform, formatOutputTarget(ratio, targetRes), why)
		}
	}

	autoVal := strings.TrimSpace(e.opts.OutputSize.AutoValue)
	if t.Platform == "豆包" {
		if autoVal == "" {
			autoVal = "自动"
		}
		if applied, why := applyTarget(autoVal, targetRes); applied {
			logging.Log.Debugf("#%d 豆包原生比例已确认 %s", t.Index, autoVal)
		} else if why != "" {
			logging.Log.Debugf("#%d 豆包原生比例重置 %s 未生效（%s）", t.Index, autoVal, why)
		}
		return autoVal, targetRes, false, nil
	}
	if t.Platform == "即梦" {
		if autoVal == "" {
			autoVal = strategy.JimengAutoRatio
		}
		if applied, why := applyTarget(autoVal, targetRes); applied {
			logging.Log.Debugf("#%d 即梦原生输出规格已确认 %s", t.Index, formatOutputTarget(autoVal, targetRes))
		} else if targetRes != "" {
			if why == "" {
				why = "未生效"
			}
			return "", "", true, fmt.Errorf("设置即梦输出比例 %s 失败: %s", formatOutputTarget(autoVal, targetRes), why)
		} else if why != "" {
			logging.Log.Debugf("#%d 即梦原生比例未生效（%s）", t.Index, why)
		}
		return autoVal, targetRes, targetRes != "", nil
	}
	if t.Platform == "Gemini" {
		if autoVal != "" {
			if applied, why := applyTarget(autoVal, targetRes); applied {
				logging.Log.Debugf("#%d Gemini 原生比例已确认 %s", t.Index, autoVal)
			} else if why != "" {
				logging.Log.Debugf("#%d Gemini 原生比例重置 %s 未生效（%s）", t.Index, autoVal, why)
			}
			return autoVal, targetRes, false, nil
		}
		return "", targetRes, false, nil
	}
	if t.Platform != "千问" && t.Platform != "千问国际" {
		return "", targetRes, false, nil
	}
	if autoVal != "" {
		if applied, why := applyTarget(autoVal, targetRes); applied {
			logging.Log.Debugf("#%d %s原生比例已确认 %s", t.Index, t.Platform, autoVal)
		} else if why != "" {
			logging.Log.Debugf("#%d %s原生比例重置 %s 未生效（%s）", t.Index, t.Platform, autoVal, why)
		}
		return autoVal, targetRes, false, nil
	}
	if len(files) > 0 {
		if ratio := closestImageNativeRatioFor(t.Platform, files[0], e.opts.OutputSize.AllowedRatios); ratio != "" {
			if applied, why := applyTarget(ratio, targetRes); applied {
				logging.Log.Info("#%d 已按源图画幅设置%s原生比例 %s", t.Index, t.Platform, ratio)
			} else if why != "" {
				logging.Log.Debugf("#%d %s原生比例未设置（%s）", t.Index, t.Platform, why)
			}
			return ratio, targetRes, false, nil
		}
		return "", targetRes, false, nil
	}
	// 纯文生图避免继承上一单发送前失败遗留在空白页的横屏/方图比例，回正至默认比例（千问 3:4，千问国际 16:9）。
	defaultRatio := "3:4"
	if t.Platform == "千问国际" {
		defaultRatio = "16:9"
	}
	if applied, why := applyTarget(defaultRatio, targetRes); applied {
		logging.Log.Debugf("#%d %s文生图原生比例已确认 %s", t.Index, t.Platform, defaultRatio)
	} else if why != "" {
		logging.Log.Debugf("#%d %s文生图原生比例重置未生效（%s）", t.Index, t.Platform, why)
	}
	return defaultRatio, targetRes, false, nil
}

func adoptSentChat(t *Task, sess *cdp.Session) bool {
	if t == nil || sess == nil {
		return false
	}
	urlID, wrapID := sess.BoundChat()
	if urlID == "" {
		return false
	}
	t.sentURL = urlID
	if wrapID != "" {
		t.sentWrap = wrapID
	}
	return true
}

const (
	defaultResultWait = 4 * time.Minute
	// Gemini 生成复杂图片可能超过四分钟，允许用设置页的完整等待范围。
	geminiMaxResultWait = 30 * time.Minute
)

// qianwenRetryWait 盖住千问实际出图的 40–90 秒。重试是回到原对话再读，不是再等一个更短的时限。
const qianwenRetryWait = 90 * time.Second

// resultWait 同时用于等图和外层任务预算，避免外层提前终止长任务。
func (e *Engine) resultWait(platform string) time.Duration {
	if e == nil || e.opts.WaitResultSeconds <= 0 {
		return defaultResultWait
	}
	limit := defaultResultWait
	if platform == "Gemini" {
		limit = geminiMaxResultWait
	}
	return time.Duration(min(e.opts.WaitResultSeconds, int(limit/time.Second))) * time.Second
}

func (e *Engine) resultWaitFor(t *Task) time.Duration {
	if t == nil {
		return e.resultWait("")
	}
	d := e.resultWait(t.Platform)
	if (t.Platform == "千问" || t.Platform == "千问国际" || t.Platform == "Gemini" || t.Platform == "即梦") && t.Attempts > 1 && d < qianwenRetryWait {
		return qianwenRetryWait
	}
	return d
}

func (e *Engine) waitAndSave(ctx context.Context, t *Task, strat strategy.Strategy, sess *cdp.Session) error {
	budget := e.resultWaitFor(t)
	var used, waited, savedFor time.Duration
	var waitedN, savedN int
	var sawCandidate bool
	var waitErrSeen, saveErrSeen error
	lastProgress := time.Now()
	defer func() {
		if t != nil && sess != nil && ctx.Err() == nil && (savedN > 0 || (t.Platform == "即梦" && t.submitted) || errors.Is(waitErrSeen, strategy.ErrAccountQuota) || errors.Is(waitErrSeen, strategy.ErrAccountRate)) {
			switch t.Platform {
			case "千问":
				e.syncQwenQuotaFromSession(t.ranOnOr(t.BrowserID), sess)
			case "豆包":
				e.syncDoubaoQuotaFromSession(t.ranOnOr(t.BrowserID), sess)
			case "Gemini":
				e.syncGeminiQuotaFromSession(t.ranOnOr(t.BrowserID), sess)
			case "即梦":
				e.syncJimengQuotaFromSession(t.ranOnOr(t.BrowserID), sess)
			}
			e.maybeSyncOutputCapsFromSession(t.Platform, sess)
		}
		if waited > 0 || waitErrSeen != nil {
			e.tracePhase(t, "generate", "等待生成", waited, waitedN, waitErrSeen)
		}
		if savedFor > 0 || saveErrSeen != nil {
			e.tracePhase(t, "save", "保存结果", savedFor, savedN, saveErrSeen)
		}
	}()
	for used < budget {
		if err := ctx.Err(); err != nil {
			return err
		}
		held, err := e.holdIfCaptcha(ctx, sess, t)
		if err != nil {
			return err
		}
		if held {
			lastProgress = time.Now()
			if err := e.submitTask(ctx, t, strat, sess); err != nil {
				return err
			}
		}
		left := budget - used
		start := time.Now()
		results, waitErr := strat.WaitForResult(sess, left)
		if t.Platform == "Gemini" && t.sentURL == "" {
			// Gemini 可能在发送确认之后才分配 /app/<id>。
			adoptSentChat(t, sess)
		}
		// 无法保存的候选会进入下一次等待，不能把后续的额度提示当作整轮从未出图。
		sawCandidate = sawCandidate || len(results) > 0
		if sawCandidate && waitErr == strategy.ErrDoubaoQuotaRejected {
			waitErr = fmt.Errorf("%w，已检测到候选图片，请先核对原对话", strategy.ErrAccountQuota)
		}
		spent := time.Since(start)
		used += spent
		waited += spent
		waitedN = len(results)
		waitErrSeen = waitErr
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(waitErr, captcha.ErrVisible) {
			if err := e.holdForHuman(ctx, sess, t); err != nil {
				return err
			}
			lastProgress = time.Now()
			if err := e.submitTask(ctx, t, strat, sess); err != nil {
				return err
			}
			continue
		}
		if errors.Is(waitErr, context.Canceled) || errors.Is(waitErr, context.DeadlineExceeded) || (waitErr != nil && len(results) == 0) {
			t.washWaitTimedOut = errors.Is(waitErr, strategy.ErrWashWaitTimeout)
			return waitErr
		}
		downloads := 0
		for _, result := range results {
			if result.Data != nil {
				downloads++
			}
		}
		if len(results) > 0 {
			e.traceTask(t, "detect_done", fmt.Sprintf("#%d 检测到 %d 张", t.Index, len(results)), len(results), 0, nil)
		}
		if downloads > 0 {
			e.traceTask(t, "download", fmt.Sprintf("#%d 下载 %d 张", t.Index, downloads), downloads, 0, nil)
		}
		if candidates := len(results) - downloads; candidates > 0 {
			logging.Log.Debugf("#%d 截获 %d 个候选结果", t.Index, candidates)
		}
		saveAt := time.Now()
		if len(results) > 0 {
			e.setTaskPhase(t, PhaseDownloading)
		}
		if len(t.batch) > 1 {
			indices := make([]int, len(results))
			for i, result := range results {
				indices[i] = result.SourceIndex
			}
			saveErrSeen = e.saveWashResults(ctx, sess, t, results, indices, waitErr)
			savedFor += time.Since(saveAt)
			savedN = len(t.Results)
			return saveErrSeen
		}
		saved, err := e.saveResults(ctx, t, strat, sess, results)
		savedFor += time.Since(saveAt)
		t.Results = append(t.Results, saved...)
		savedN += len(saved)
		if err = errors.Join(waitErr, err); err != nil {
			saveErrSeen = err
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(saved) > 0 || t.matchedSavedResult {
			return nil
		}
		e.setTaskPhase(t, PhaseGenerating)
		if time.Since(lastProgress) >= stallAfter {
			return fmt.Errorf("%w", errHealStuck)
		}
		logging.Log.Debugf("#%d 候选暂无有效生成图，继续等待", t.Index)
		pause := min(1500*time.Millisecond, budget-used)
		if pause < 0 {
			pause = 0
		}
		sleepStart := time.Now()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		used += time.Since(sleepStart)
	}
	waitErrSeen = fmt.Errorf("出图超时，没有可保存的图片")
	return waitErrSeen
}

func (e *Engine) syncQwenQuotaFromSession(id int64, sess *cdp.Session) {
	if e == nil || e.store == nil || sess == nil || id <= 0 {
		return
	}
	raw, err := sess.ProbeQwenStatus()
	if err != nil {
		return
	}
	quota, ok := cdp.NormalizeQwenStatus(raw, time.Now())
	if !ok {
		return
	}
	if err := e.store.UpdateBrowserQuota(id, quota); err != nil {
		logging.Log.Debugf("保存千问账号 %d 状态失败: %v", id, err)
		return
	}
	e.notify()
}

func (e *Engine) syncDoubaoQuotaFromSession(id int64, sess *cdp.Session) {
	if e == nil || e.store == nil || sess == nil || id <= 0 {
		return
	}
	raw, err := sess.ProbeDoubaoStatus()
	if err != nil {
		return
	}
	quota, ok := cdp.NormalizeDoubaoStatus(raw, time.Now())
	if !ok {
		return
	}
	if err := e.store.UpdateBrowserQuota(id, quota); err != nil {
		logging.Log.Debugf("保存豆包账号 %d 状态失败: %v", id, err)
		return
	}
	e.notify()
}

func (e *Engine) syncGeminiQuotaFromSession(id int64, sess *cdp.Session) {
	if e == nil || e.store == nil || sess == nil || id <= 0 {
		return
	}
	raw, err := sess.ProbeGeminiStatus()
	if err != nil {
		return
	}
	quota, ok := cdp.NormalizeGeminiStatus(raw, time.Now())
	if !ok {
		return
	}
	if err := e.store.UpdateBrowserQuota(id, quota); err != nil {
		logging.Log.Debugf("保存 Gemini 账号 %d 状态失败: %v", id, err)
		return
	}
	e.notify()
}

func (e *Engine) syncJimengQuotaFromSession(id int64, sess *cdp.Session) {
	if e == nil || e.store == nil || sess == nil || id <= 0 {
		return
	}
	raw, err := sess.ProbeJimengStatus()
	if err != nil {
		return
	}
	e.persistJimengStatus(id, raw, time.Now())
}

const outputCapsAutoRefreshTTL = 30 * time.Minute

func (e *Engine) maybeSyncOutputCapsFromSession(platform string, sess *cdp.Session) {
	if e == nil || e.store == nil || sess == nil || !store.OutputCapsSupportedPlatform(platform) {
		return
	}
	if cached, ok := e.store.GetOutputCaps(platform); ok && cached.SyncedAt > 0 {
		if time.Since(time.Unix(cached.SyncedAt, 0)) < outputCapsAutoRefreshTTL {
			return
		}
	}
	caps, err := sess.ProbeOutputCaps(platform)
	if err != nil {
		return
	}
	if err := e.store.SaveOutputCaps(platform, caps); err != nil {
		logging.Log.Debugf("保存%s网页输出规格缓存失败: %v", platform, err)
		return
	}
	e.notify()
}
