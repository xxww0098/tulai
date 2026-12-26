package ui

import (
	"context"
	"errors"
	"time"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/fingerprint"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/store"
)

func (a *App) wireHealing() {
	if a == nil || a.engine == nil {
		return
	}
	a.engine.SetLoginProbe(a.probeAccount)
	a.engine.SetSlider(a.solveSlider)
	a.engine.SetHealNotify(func() {
		a.emit("workbench", "browsers")
	})
}

func (a *App) probeAccount(ctx context.Context, b store.Browser) (string, error) {
	if !accountWindowOpen(b) {
		return "unknown", nil
	}
	return cdp.ProbeLogin(ctx, browser.AccountEndpoint(b), accountHomeURL(b))
}

// openBrowserStandalone switches an account from the in-app headless preview drawer
// (or idle stopped state) into a visible OS Chromium window on the same profile
// so the user can handle captchas or logins directly.
func (a *App) openBrowserStandalone(row store.Browser) {
	if a == nil || row.ID <= 0 {
		return
	}
	if a.accountOpen != nil {
		if s := a.browserDrawer; s != nil && s.row.ID == row.ID {
			a.closeBrowserDrawer()
		}
		if err := a.accountOpen(row); err != nil {
			logging.Log.Errorf("%s 打开独立窗口失败：%v", accountLabel(row), err)
			return
		}
		a.watchLogin(row, loginEndpoint(row))
		return
	}
	if a.manager == nil || a.browserDrawerBusy(row.ID) {
		return
	}
	if a.manager.IsRunning(row.ID) && !a.manager.IsHeadless(row.ID) {
		viewingDrawer := a.browserDrawer
		rowCopy := row
		go func() {
			showCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			err := cdp.BringToFront(showCtx, loginEndpoint(rowCopy))
			cancel()
			a.postUI(func() {
				if err != nil {
					logging.Log.Warning("%s 窗口没有拿到前台：%v", accountLabel(rowCopy), err)
					if viewingDrawer != nil && a.browserDrawer == viewingDrawer && viewingDrawer.row.ID == rowCopy.ID {
						viewingDrawer.err = "无法唤起浏览器窗口：" + err.Error()
						a.emit("browserDrawer")
					} else {
						a.pushToast("warning", "无法唤起账号窗口："+err.Error())
					}
					return
				}
				if viewingDrawer != nil && a.browserDrawer == viewingDrawer && viewingDrawer.row.ID == rowCopy.ID {
					a.closeBrowserDrawer()
				}
			})
		}()
		return
	}

	headless := a.manager.IsHeadless(row.ID)
	active := a.engine != nil && a.engine.ActiveAccounts()[row.ID]
	awaiting := a.engine != nil && a.engine.AccountAwaitingUser(row.ID)
	if headless && active && !awaiting {
		a.pushToast("warning", "当前账号正在出图中，请等待本单结束或需要验证时再切换独立窗口")
		return
	}
	if a.browserPending == nil {
		a.browserPending = map[int64]browserOperation{}
	}
	a.browserPending[row.ID] = browserOperation{stopping: false}
	a.pushProxy()
	a.refreshDetected()

	var drawerDone <-chan struct{}
	if s := a.browserDrawer; s != nil && s.row.ID == row.ID {
		drawerDone = s.done
		a.closeBrowserDrawer()
	}
	a.emit("browsers", "workbench", "browserDrawer")

	handoff := headless && awaiting
	if handoff && a.engine != nil {
		// Hold manual lock after closeBrowserDrawer() releases the drawer's hold,
		// so the scheduler cannot re-dispatch to this account while relaunching.
		a.engine.SetAccountManual(row.ID, true)
		a.engine.ReleaseAwaitingVerify(row.ID)
	}

	dataRoot := a.dataRoot
	rowCopy := row
	go func() {
		var opErr error
		defer func() {
			if handoff && a.engine != nil {
				a.engine.SetAccountManual(rowCopy.ID, false)
			}
			a.postUI(func() {
				a.finishBrowserOperation(rowCopy.ID, opErr)
				if a.browserDrawer != nil {
					a.emit("browserDrawer")
				}
			})
		}()
		if drawerDone != nil {
			select {
			case <-drawerDone:
			case <-time.After(5 * time.Second):
			}
		}
		if handoff && a.engine != nil {
			deadline := time.Now().Add(5 * time.Second)
			for a.engine.ActiveAccounts()[rowCopy.ID] {
				if time.Now().After(deadline) {
					opErr = errors.New("当前账号尚未暂停")
					a.postUI(func() {
						a.pushToast("warning", "当前账号尚未暂停，请稍后再切换独立窗口")
					})
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		if a.engine != nil {
			a.engine.DropAccountSessions(rowCopy.ID)
		}
		if a.manager.IsHeadless(rowCopy.ID) {
			a.manager.Stop(rowCopy.ID)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		page := accountHomeURL(rowCopy)
		ws, err := a.manager.Start(rowCopy, dataRoot, page, false)
		if errors.Is(err, browser.ErrDebugPort) {
			if a.store != nil {
				a.store.SetRunning(rowCopy.ID, true)
			}
			a.watchLogin(rowCopy, loginEndpoint(rowCopy))
			return
		}
		if err != nil {
			if isClosedBrowserError(err) {
				a.postUI(func() { _ = a.noteClosedLoginBrowser(rowCopy, false) })
				return
			}
			logging.Log.Errorf("%s 打开独立窗口失败：%s", accountLabel(rowCopy), kernel.DiagnosticError(err))
			opErr = err
			a.postUI(func() {
				a.pushToast("error", "打开独立窗口失败："+formatDrawerLaunchError(err))
			})
			return
		}
		if a.store != nil {
			a.store.SetRunning(rowCopy.ID, true)
		}
		a.postUI(func() { a.refreshBrowsers() })
		if ws != "" {
			showCtx, showCancel := context.WithTimeout(ctx, 4*time.Second)
			_ = cdp.BringToFront(showCtx, ws)
			showCancel()
		}
		if page != "" && ws != "" {
			if navErr := cdp.OpenURLContext(ctx, ws, page); navErr != nil {
				if isClosedBrowserError(navErr) {
					a.manager.StopLogin(rowCopy.ID)
					a.postUI(func() { _ = a.noteClosedLoginBrowser(rowCopy, false) })
					return
				}
				if errors.Is(navErr, cdp.ErrDebugUnavailable) {
					logging.Log.Warning("%s 调试端口还没连上，已在独立窗口打开页面", accountLabel(rowCopy))
					a.watchLogin(rowCopy, ws)
					return
				}
				logging.Log.Errorf("%s 打开独立窗口页面失败：%v", accountLabel(rowCopy), navErr)
				opErr = navErr
				a.postUI(func() {
					a.pushToast("error", "打开独立窗口页面失败："+navErr.Error())
				})
				return
			}
		}
		a.watchLogin(rowCopy, ws)
		logging.Log.Success("账号[%s] 已在独立窗口打开%s，可在窗口中完成验证或操作", accountLabel(rowCopy), rowCopy.Platform)
	}()
}

func accountLabel(b store.Browser) string {
	if b.Name != "" {
		return b.Name
	}
	if b.Platform != "" {
		return b.Platform
	}
	return "账号"
}

func (a *App) solveSlider(ctx context.Context, b store.Browser) error {
	if (b.Platform != "千问" && b.Platform != "千问国际") || b.Port <= 0 {
		return errors.New("没有滑块处理")
	}
	return captcha.ErrVerificationRequired
}

func accountWindowOpen(b store.Browser) bool {
	if b.Port <= 0 {
		return false
	}
	_, err := fingerprint.Find(browser.AccountEndpoint(b))
	return err == nil
}
