package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
)

// errHumanGaveUp 是等了 5 分钟还没人完成验证。任务改派，这个账号标成需验证。
var errHumanGaveUp = errors.New("需要人工验证")

// humanVerifyLimit 是等人完成验证的上限。这段时间不算出图超时。
var humanVerifyLimit = 5 * time.Minute

// 测试替换这些函数。出图代码不为此另做接口。
var (
	captchaVisible = captcha.Visible
	captchaManual  = stopSolving
	captchaAlert   = sendSystemNotification
)

func stopSolving(s *cdp.Session) {
	if s == nil {
		return
	}
	_, _ = s.Evaluate(`(window.__tulaiCaptcha && window.__tulaiCaptcha.setManual(true), true)`)
}

// holdIfCaptcha 在验证码还在时等人。held 为真表示刚刚等过，出图计时从现在重新算。
func (e *Engine) holdIfCaptcha(ctx context.Context, sess *cdp.Session, t *Task) (bool, error) {
	blocked, err := captchaVisible(sess)
	if err != nil || !blocked {
		return false, nil
	}
	if err := e.holdForHuman(ctx, sess, t); err != nil {
		return true, err
	}
	return true, nil
}

// holdForHuman 暂停出图计时，等待用户在应用内的账号查看器完成验证。
func (e *Engine) holdForHuman(ctx context.Context, sess *cdp.Session, t *Task) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil && !endedByTimeout(ctx, nil) {
		return ctx.Err()
	}
	blocked, readErr := captchaVisible(sess)
	if readErr == nil && !blocked {
		return nil
	}
	captchaManual(sess)
	e.setAwaiting(t, true)
	id := int64(0)
	if t != nil {
		id = t.ranOnOr(t.BrowserID)
	}
	var handoff chan struct{}
	if e != nil && id > 0 {
		handoff = make(chan struct{})
		e.liveMu.Lock()
		if e.clock.verifyHandoff == nil {
			e.clock.verifyHandoff = map[int64]chan struct{}{}
		}
		e.clock.verifyHandoff[id] = handoff
		e.liveMu.Unlock()
		defer func() {
			e.liveMu.Lock()
			if e.clock.verifyHandoff[id] == handoff {
				delete(e.clock.verifyHandoff, id)
			}
			e.liveMu.Unlock()
		}()
	}
	if t != nil {
		e.noteExitRisk(t.Platform, id)
	}
	// 单次出图和外层任务时限都从这里停表，验证结束再接着走。
	e.pauseBudget(budgetIDs(t)...)
	defer e.resumeBudget(budgetIDs(t)...)
	name := ""
	if t != nil {
		name = e.accountName(id)
		if name == "" {
			name = t.Platform
		}
	}
	if name == "" {
		name = "账号"
	}
	logging.Log.Warning("#%d %s 需要人工验证，请打开账号的查看浏览器并接管操作", taskIndex(t), name)
	captchaAlert("需要人工验证", fmt.Sprintf("%s 出图遇到验证码，请在应用内查看浏览器并接管操作", name))
	defer e.setAwaiting(t, false)

	waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), humanVerifyLimit)
	defer cancel()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	ignoreDeadline := false
	for {
		if !ignoreDeadline && ctx.Err() != nil && !endedByTimeout(ctx, nil) {
			return ctx.Err()
		}
		if sess != nil && sess.Ctx() != nil && sess.Ctx().Err() != nil {
			return sess.Ctx().Err()
		}
		blocked, readErr = captchaVisible(sess)
		if readErr == nil && !blocked && (t == nil || !e.AccountManual(t.ranOnOr(t.BrowserID))) {
			logging.Log.Info("#%d %s 验证已通过，继续出图", taskIndex(t), name)
			return nil
		}
		var user <-chan struct{}
		if !ignoreDeadline {
			user = ctx.Done()
		}
		select {
		case <-handoff:
			logging.Log.Info("#%d %s 切换到独立窗口处理验证", taskIndex(t), name)
			return errHumanGaveUp
		case <-user:
			if endedByTimeout(ctx, nil) {
				ignoreDeadline = true
				continue
			}
			return ctx.Err()
		case <-waitCtx.Done():
			if ctx.Err() != nil && !endedByTimeout(ctx, nil) {
				return ctx.Err()
			}
			logging.Log.Warning("#%d %s 等待人工验证超过 %s，交给同平台其他账号", taskIndex(t), name, humanVerifyLimit)
			return errHumanGaveUp
		case <-tick.C:
		}
	}
}

// ReleaseAwaitingVerify stops an in-progress verification wait cleanly so the
// account can switch from a headless browser to a standalone visible window.
func (e *Engine) ReleaseAwaitingVerify(id int64) bool {
	if e == nil || id <= 0 {
		return false
	}
	e.liveMu.Lock()
	ch := e.clock.verifyHandoff[id]
	if ch != nil {
		delete(e.clock.verifyHandoff, id)
	}
	e.liveMu.Unlock()
	if ch == nil {
		return false
	}
	close(ch)
	return true
}

func budgetIDs(t *Task) []int64 {
	if t == nil {
		return nil
	}
	return []int64{t.BrowserID, t.ranOn}
}

// pauseBudget 停住这个账号的出图时限。验证码还在时，单次尝试和外层任务都不该算超时。
func (e *Engine) pauseBudget(ids ...int64) {
	if e == nil {
		return
	}
	e.liveMu.Lock()
	defer e.liveMu.Unlock()
	if e.clock.holdStart == nil {
		e.clock.holdStart = map[int64]time.Time{}
	}
	now := time.Now()
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := e.clock.holdStart[id]; !ok {
			e.clock.holdStart[id] = now
		}
	}
}

func (e *Engine) resumeBudget(ids ...int64) {
	if e == nil {
		return
	}
	e.liveMu.Lock()
	defer e.liveMu.Unlock()
	if e.clock.held == nil {
		e.clock.held = map[int64]time.Duration{}
	}
	now := time.Now()
	seen := map[int64]bool{}
	resumed := false
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if e.clock.holdStart == nil {
			continue
		}
		start, ok := e.clock.holdStart[id]
		if !ok {
			continue
		}
		delete(e.clock.holdStart, id)
		resumed = true
		if !start.IsZero() && now.After(start) {
			e.clock.held[id] += now.Sub(start)
		}
	}
	if resumed && e.clock.budgetWake != nil {
		close(e.clock.budgetWake)
		e.clock.budgetWake = nil
	}
}

func (e *Engine) pausedFor(id int64, now time.Time) time.Duration {
	extra, _, _ := e.budgetPauseState(id, now)
	return extra
}

// budgetPauseState 返回账号累计暂停时长、当前是否正处于验证暂停，以及恢复时关闭的唤醒通道。
func (e *Engine) budgetPauseState(id int64, now time.Time) (extra time.Duration, active bool, wake <-chan struct{}) {
	if e == nil || id <= 0 {
		return 0, false, nil
	}
	e.liveMu.Lock()
	defer e.liveMu.Unlock()
	if e.clock.held != nil {
		extra = e.clock.held[id]
	}
	if e.clock.holdStart != nil {
		if start, ok := e.clock.holdStart[id]; ok {
			active = true
			if !start.IsZero() && now.After(start) {
				extra += now.Sub(start)
			}
			if e.clock.budgetWake == nil {
				e.clock.budgetWake = make(chan struct{})
			}
			wake = e.clock.budgetWake
		}
	}
	return extra, active, wake
}

func taskIndex(t *Task) int {
	if t == nil {
		return 0
	}
	return t.Index
}

func (e *Engine) setAwaiting(t *Task, on bool) {
	if e == nil || t == nil {
		return
	}
	id := t.ranOnOr(t.BrowserID)
	e.liveMu.Lock()
	if e.clock.verify == nil {
		e.clock.verify = map[int64]bool{}
	}
	if on && id > 0 {
		e.clock.verify[id] = true
	} else {
		delete(e.clock.verify, id)
	}
	e.liveMu.Unlock()
	e.setSlotPaused(id, on)
	if e.view != nil && t.Index > 0 {
		shown := *t
		if on {
			shown.Status = StatusAwaitUser
			shown.Error = errHumanGaveUp.Error()
		} else if shown.Status == "" || shown.Status == StatusRunning || shown.Status == StatusAwaitUser {
			shown.Status = StatusRunning
			shown.Error = ""
		}
		e.view.UpdateBatch(batchMembers(shown))
	}
	e.notify()
}
