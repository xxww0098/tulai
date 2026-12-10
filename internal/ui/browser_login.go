package ui

import (
	"context"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func accountHealthLabel(b store.Browser, active, signedIn bool, now time.Time) string {
	if b.Disabled && !active {
		return "已禁用"
	}
	if !b.Usable(now) {
		if b.Health == store.HealthCooling {
			if strings.Contains(b.LastError, "验证") {
				return "需要人工验证"
			}
			return "冷却中"
		}
		if b.QuotaExhausted(now) {
			if b.PlatformLimited && b.CreditsRemain < 0 {
				return "冷却中"
			}
			return "已用尽"
		}
		if strings.Contains(b.LastError, "登录") {
			if signedIn {
				return accountReadyLabel(b, active)
			}
			return "未登录"
		}
		if strings.Contains(b.LastError, "生图能力受限") || strings.Contains(b.LastError, "降级纯文本") || strings.Contains(b.LastError, "flow.agent.shell") {
			return "生图受限"
		}
		return "已用尽"
	}
	return accountReadyLabel(b, active)
}

func accountReadyLabel(b store.Browser, active bool) string {
	if active {
		return "使用中"
	}
	if b.IsRunning {
		return "运行中"
	}
	return "就绪"
}

func accountHomeURL(b store.Browser) string {
	p := strategy.Factory(b.Platform)
	if p == nil {
		return ""
	}
	return p.HomeURL()
}

func loginEndpoint(b store.Browser) string {
	return browser.AccountEndpoint(b)
}

// ---- Login tracking & auto-naming ----

func (a *App) markFreshLogin(id int64) {
	if a == nil || id <= 0 {
		return
	}
	a.mu.Lock()
	if a.loginFresh == nil {
		a.loginFresh = map[int64]struct{}{}
	}
	a.loginFresh[id] = struct{}{}
	a.mu.Unlock()
}

func (a *App) loginIsFresh(id int64) bool {
	if a == nil || id <= 0 {
		return false
	}
	a.mu.Lock()
	_, ok := a.loginFresh[id]
	a.mu.Unlock()
	return ok
}

func (a *App) markAutoName(id int64, placeholder string) {
	if a == nil || id <= 0 {
		return
	}
	a.mu.Lock()
	if a.loginAutoName == nil {
		a.loginAutoName = map[int64]string{}
	}
	a.loginAutoName[id] = strings.TrimSpace(placeholder)
	a.mu.Unlock()
}

func (a *App) clearAutoName(id int64) {
	if a == nil || id <= 0 {
		return
	}
	a.mu.Lock()
	delete(a.loginAutoName, id)
	a.mu.Unlock()
}

func (a *App) autoNamePlaceholder(id int64) (string, bool) {
	if a == nil || id <= 0 {
		return "", false
	}
	a.mu.Lock()
	placeholder, ok := a.loginAutoName[id]
	a.mu.Unlock()
	return placeholder, ok
}

func (a *App) needsAutoAccountName(id int64, fallback store.Browser) bool {
	if a == nil || id <= 0 {
		return false
	}
	if _, ok := a.autoNamePlaceholder(id); ok {
		return true
	}
	if a.store != nil {
		for _, row := range a.store.Browsers() {
			if row.ID == id {
				return !row.IsLoggedIn && isDefaultPlatformName(row.Platform, row.Name)
			}
		}
		return false
	}
	return !fallback.IsLoggedIn && isDefaultPlatformName(fallback.Platform, fallback.Name)
}

func (a *App) probeAccountUsername(ctx context.Context, endpoint, home string) (string, error) {
	if a == nil {
		return "", nil
	}
	if a.accountNameProbe != nil {
		return a.accountNameProbe(ctx, endpoint)
	}
	if a.wizardProbe != nil {
		return "", nil
	}
	return cdp.ProbeAccountUsername(ctx, endpoint, home)
}

func (a *App) waitAccountUsername(endpoint, home string, stale func() bool) string {
	if a == nil || endpoint == "" {
		return ""
	}
	if a.accountNameProbe == nil && a.wizardProbe != nil {
		return ""
	}
	a.mu.Lock()
	waitBudget := a.accountNameWait
	poll := a.accountNamePoll
	a.mu.Unlock()
	if waitBudget <= 0 {
		waitBudget = 4 * time.Second
	}
	if poll <= 0 {
		poll = 300 * time.Millisecond
	}
	deadline := time.Now().Add(waitBudget)
	for {
		if stale != nil && stale() {
			return ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		raw, err := a.probeAccountUsername(ctx, endpoint, home)
		cancel()
		if err == nil {
			if name := cdp.SanitizeAccountUsername(raw); name != "" {
				return name
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return ""
		}
		time.Sleep(min(poll, remaining))
	}
}

func (a *App) applyAutoAccountName(id int64, rawName string) string {
	if a == nil || id <= 0 || a.store == nil {
		return ""
	}
	rows := a.store.Browsers()
	var target store.Browser
	found := false
	for _, r := range rows {
		if r.ID == id {
			target = r
			found = true
			break
		}
	}
	if !found {
		a.clearAutoName(id)
		return ""
	}
	if placeholder, tracked := a.autoNamePlaceholder(id); tracked {
		if strings.TrimSpace(target.Name) != placeholder {
			a.clearAutoName(id)
			return ""
		}
	} else if !isDefaultPlatformName(target.Platform, target.Name) && !cdp.IsGoogleAccountLabel(target.Name) {
		// 旧版本可能把「Google 账号：姓名 (邮箱)」原文存成了名字，这种名字仍允许自动改正。
		return ""
	}
	var samePlatform []string
	for _, r := range rows {
		if r.ID != id && r.Platform == target.Platform {
			samePlatform = append(samePlatform, r.Name)
		}
	}
	finalName := uniqueAccountName(rawName, samePlatform)
	if finalName == "" {
		return ""
	}
	a.store.RenameBrowser(id, finalName)
	for i := range a.browserRows {
		if a.browserRows[i].ID == id {
			a.browserRows[i].Name = finalName
		}
	}
	if a.wizardAccount.ID == id {
		a.wizardAccount.Name = finalName
		a.wizardName = finalName
	}
	a.clearAutoName(id)
	if finalName != target.Name {
		logging.Log.Info("账号[%s] 已自动识别用户名：%s", target.Name, finalName)
	}
	return finalName
}

func (a *App) clearLoginHold(id int64) {
	a.mu.Lock()
	delete(a.loginHold, id)
	a.mu.Unlock()
}

func (a *App) setLoginShot(id int64, state, hint string) {
	a.mu.Lock()
	if a.loginShots == nil {
		a.loginShots = map[int64]loginShot{}
	}
	a.loginShots[id] = loginShot{state: state, hint: hint}
	a.mu.Unlock()
}

func accountNeedsLogin(b store.Browser) bool {
	if !b.IsLoggedIn {
		return true
	}
	return (b.Health == store.HealthExhausted || b.Health == store.HealthCooling) &&
		strings.Contains(b.LastError, "登录")
}

func (a *App) acceptLogin(id int64) {
	a.confirmLogin(id, true)
}

func (a *App) confirmLogin(id int64, wake bool) {
	if a == nil || id <= 0 {
		return
	}
	a.mu.Lock()
	delete(a.loginFresh, id)
	if a.loginWatchGen != nil {
		a.loginWatchGen[id]++
	}
	a.mu.Unlock()
	if a.store != nil {
		a.store.ConfirmLogin(id)
	}
	a.setLoginShot(id, "in", "已登录")
	if wake && a.engine != nil {
		a.engine.NoteLoginConfirmed(id)
		a.engine.Wake()
	}
	a.refreshBrowsers()
}

func (a *App) abandonUnlogged(b store.Browser) {
	if a == nil || b.ID <= 0 || a.store == nil {
		return
	}
	a.mu.Lock()
	delete(a.loginFresh, b.ID)
	delete(a.loginAutoName, b.ID)
	a.mu.Unlock()
	if a.manager != nil {
		a.manager.Stop(b.ID)
	}
	a.store.DeleteBrowser(b.ID)
	_ = browser.RemoveProfile(a.dataRoot, a.browserBackend, b)
	a.refreshBrowsers()
}

// watchLogin 轮询打开的浏览器登录状态。
// 新建账号、未登录/登录失效账号，或页面持续处于未登录态并在扫码后完成登录的窗口会自动关闭；
// 手动打开且本就已登录的健康账号保持打开。
func (a *App) watchLogin(b store.Browser, endpoint string) {
	if a == nil || b.ID <= 0 || endpoint == "" {
		return
	}
	a.mu.Lock()
	if a.loginWatchGen == nil {
		a.loginWatchGen = map[int64]int{}
	}
	a.loginWatchGen[b.ID]++
	gen := a.loginWatchGen[b.ID]
	poll := a.loginPoll
	a.mu.Unlock()
	if poll <= 0 {
		poll = 2 * time.Second
	}
	needsLogin := accountNeedsLogin(b)
	home := accountHomeURL(b)
	go func() {
		outCount := 0
		for {
			time.Sleep(poll)
			a.mu.Lock()
			stale := a.quitting || a.loginWatchGen[b.ID] != gen
			a.mu.Unlock()
			if stale {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			state, err := a.probeWizardLogin(ctx, endpoint, home)
			cancel()
			if err != nil {
				continue
			}
			state = cdp.NormalizeLoginState(state)
			if state == "out" {
				outCount++
				continue
			}
			if state != "in" {
				continue
			}
			var scraped string
			if a.needsAutoAccountName(b.ID, b) {
				scraped = a.waitAccountUsername(endpoint, home, func() bool {
					a.mu.Lock()
					s := a.quitting || a.loginWatchGen[b.ID] != gen
					a.mu.Unlock()
					return s
				})
			}
			var qwenSt cdp.QwenStatus
			var doubaoSt cdp.DoubaoStatus
			var geminiSt cdp.GeminiStatus
			var jimengSt cdp.JimengStatus
			switch b.Platform {
			case "千问":
				if a.wizardProbe == nil || a.qwenStatusProbe != nil {
					qCtx, qCancel := context.WithTimeout(context.Background(), 6*time.Second)
					if st, qErr := a.probeQwenStatus(qCtx, endpoint); qErr == nil && st.OK {
						qwenSt = st
					}
					qCancel()
				}
			case "豆包":
				if a.wizardProbe == nil || a.doubaoStatusProbe != nil {
					dCtx, dCancel := context.WithTimeout(context.Background(), 6*time.Second)
					if st, dErr := a.probeDoubaoStatus(dCtx, endpoint); dErr == nil && st.OK {
						doubaoSt = st
					}
					dCancel()
				}
			case "Gemini":
				if a.wizardProbe == nil || a.geminiStatusProbe != nil {
					gCtx, gCancel := context.WithTimeout(context.Background(), 8*time.Second)
					if st, gErr := a.probeGeminiStatus(gCtx, endpoint); gErr == nil && st.OK {
						geminiSt = st
						if scraped == "" && a.needsAutoAccountName(b.ID, b) {
							if candidate := cdp.SanitizeAccountUsername(st.Username); candidate != "" {
								scraped = candidate
							} else if candidate := cdp.SanitizeAccountUsername(st.Email); candidate != "" {
								scraped = candidate
							}
						}
					}
					gCancel()
				}
			case "即梦":
				if a.wizardProbe == nil || a.jimengStatusProbe != nil {
					jCtx, jCancel := context.WithTimeout(context.Background(), 8*time.Second)
					if st, jErr := a.probeJimengStatus(jCtx, endpoint); jErr == nil && st.OK {
						jimengSt = st
						if scraped == "" && a.needsAutoAccountName(b.ID, b) {
							if candidate := cdp.SanitizeAccountUsername(st.Username); candidate != "" {
								scraped = candidate
							}
						}
					}
					jCancel()
				}
				displayName := b.Name
				if scraped != "" {
					displayName = scraped
				}
				a.ensureJimengWatermarkOnLogin(displayName, endpoint)
			}
			var accepted, closeAfterLogin bool
			a.syncUI(func() {
				a.mu.Lock()
				stale := a.quitting || a.loginWatchGen[b.ID] != gen
				a.mu.Unlock()
				if stale {
					return
				}
				accepted = true
				if scraped != "" {
					if renamed := a.applyAutoAccountName(b.ID, scraped); renamed != "" {
						b.Name = renamed
					}
				}
				if qwenSt.OK {
					a.applyQwenStatus(b.ID, qwenSt)
				}
				if doubaoSt.OK {
					a.applyDoubaoStatus(b.ID, doubaoSt)
				}
				if geminiSt.OK {
					a.applyGeminiStatus(b.ID, geminiSt)
				}
				if jimengSt.OK {
					a.applyJimengStatus(b.ID, jimengSt)
				}
				closeAfterLogin = a.loginIsFresh(b.ID) || needsLogin || outCount >= 2
				if closeAfterLogin {
					a.clearAutoName(b.ID)
				}
				a.confirmLogin(b.ID, !closeAfterLogin)
				if a.loginFollow != nil {
					a.loginFollow(b, endpoint)
				}
			})
			if !accepted {
				return
			}
			if closeAfterLogin {
				a.closeLoginWindow(b)
				if a.engine != nil {
					a.engine.NoteLoginConfirmed(b.ID)
					a.engine.Wake()
				}
			}
			return
		}
	}()
}
