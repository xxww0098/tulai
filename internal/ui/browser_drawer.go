package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

type browserDrawerState struct {
	row             store.Browser
	startedByDrawer bool
	cancel          context.CancelFunc
	done            chan struct{}
	inputs          chan cdp.PageInput
	held            atomic.Bool
	lastInput       atomic.Int64
	resuming        bool
	loading         bool
	err             string
	title, url      string
	frameVersion    uint64
	width, height   float64
	copyText        string
	copyReady       bool
}

// ---- CDP Browser Drawer ----

func (a *App) openBrowserDrawer(row store.Browser) {
	home := accountHomeURL(row)
	if home == "" {
		return
	}
	previous := a.browserDrawer
	if previous != nil && previous.row.ID == row.ID && previous.err == "" {
		return
	}
	wasRunning := a.manager != nil && a.manager.IsRunning(row.ID)
	ctx, cancel := context.WithCancel(context.Background())
	s := &browserDrawerState{
		row:             row,
		startedByDrawer: !wasRunning,
		cancel:          cancel,
		done:            make(chan struct{}),
		inputs:          make(chan cdp.PageInput, 128),
		loading:         true,
	}
	a.browserDrawer = s
	a.mu.Lock()
	a.browserViewingID = row.ID
	if a.loginWatchGen == nil {
		a.loginWatchGen = map[int64]int{}
	}
	a.loginWatchGen[row.ID]++
	a.mu.Unlock()
	var detached <-chan struct{}
	if previous != nil {
		detached = previous.done
		previous.stop(a.engine)
	}
	a.emit("browserDrawer")
	root := a.dataRoot
	go func() {
		defer close(s.done)
		// Keep detach and input in order even if several accounts are selected rapidly.
		if detached != nil {
			<-detached
		}
		if ctx.Err() != nil {
			return
		}
		endpoint, err := a.startDrawerBrowser(ctx, row, root, home)
		if ctx.Err() != nil {
			if err == nil && s.startedByDrawer && a.manager != nil {
				a.manager.Stop(row.ID)
				a.postUI(func() { a.refreshBrowsers() })
			}
			return
		}
		if err != nil {
			logging.Log.Errorf("打开账号[%s]内置页面失败：%s", accountLabel(row), kernel.DiagnosticError(err))
			a.browserDrawerUpdate(s, func() {
				s.loading = false
				s.err = "无法打开内置页面：" + formatDrawerLaunchError(err)
			})
			return
		}
		// A reused account browser may no longer have its platform tab.
		connectCtx, stop := context.WithTimeout(ctx, 75*time.Second)
		err = cdp.OpenURLBackground(connectCtx, endpoint, home)
		var page *cdp.PageView
		if err == nil {
			page, err = cdp.AttachPageView(connectCtx, endpoint, home)
		}
		stop()
		if err != nil {
			a.browserDrawerUpdate(s, func() {
				s.loading = false
				s.err = "连接内置页面失败：" + err.Error()
			})
			return
		}
		defer page.Close()
		defer s.releaseManual(a.engine)
		a.runBrowserDrawer(ctx, s, page)
	}()
}

func formatDrawerLaunchError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, kernel.ErrProfileInUse) {
		return err.Error()
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "内置浏览器启动失败（详情见运行日志）"
	}
	truncated := false
	for _, marker := range []string{"Browser logs:", "Call log:"} {
		if idx := strings.Index(msg, marker); idx >= 0 {
			truncated = true
			msg = strings.TrimSpace(msg[:idx])
		}
	}
	if idx := strings.IndexAny(msg, "\r\n"); idx >= 0 {
		truncated = true
		msg = strings.TrimSpace(msg[:idx])
	}
	if msg == "" {
		return "内置浏览器启动失败（详情见运行日志）"
	}
	if code := extractExitCodeTag(err.Error()); code != "" && !strings.Contains(strings.ToLower(msg), "exitcode=") {
		msg += " (" + code + ")"
	}
	if truncated && !strings.Contains(msg, "详情见运行日志") {
		msg += "（详情见运行日志）"
	}
	return msg
}

func extractExitCodeTag(raw string) string {
	lower := strings.ToLower(raw)
	idx := strings.Index(lower, "exitcode=")
	if idx < 0 {
		return ""
	}
	rest := raw[idx+len("exitcode="):]
	end := 0
	for end < len(rest) && ((rest[end] >= '0' && rest[end] <= '9') || (end == 0 && rest[end] == '-')) {
		end++
	}
	if end == 0 || (end == 1 && rest[0] == '-') {
		return ""
	}
	return "exitCode=" + rest[:end]
}

func (a *App) startDrawerBrowser(ctx context.Context, row store.Browser, root, home string) (string, error) {
	if a.manager == nil {
		return "", errors.New("没有浏览器管理器")
	}
	endpoint, err := a.manager.StartView(ctx, row, root, home)
	if err == nil {
		a.postUI(func() { a.refreshBrowsers() })
	}
	return endpoint, err
}

func (s *browserDrawerState) holdManual(engine *tasks.Engine) {
	if s == nil {
		return
	}
	if !s.held.Swap(true) && engine != nil && s.row.ID > 0 {
		engine.SetAccountManual(s.row.ID, true)
	}
}

func (s *browserDrawerState) releaseManual(engine *tasks.Engine) {
	if s == nil {
		return
	}
	wasHeld := s.held.Swap(false)
	if engine != nil && wasHeld {
		if s.row.ID > 0 {
			engine.SetAccountManual(s.row.ID, false)
		}
		engine.Wake()
	}
}

func (s *browserDrawerState) stop(engine *tasks.Engine) {
	if s.cancel != nil {
		s.cancel()
	}
	s.releaseManual(engine)
}

func (a *App) closeBrowserDrawer() {
	s := a.browserDrawer
	if s == nil {
		return
	}
	a.browserDrawer = nil
	a.setDrawerFrame(nil)
	a.mu.Lock()
	if a.browserViewingID == s.row.ID {
		a.browserViewingID = 0
	}
	a.mu.Unlock()
	s.stop(a.engine)
	a.emit("browserDrawer")
}

// closeBrowserDrawerByUser closes the preview drawer after an explicit user action
// and stops any idle headless browser that has no visible OS window left.
func (a *App) closeBrowserDrawerByUser() {
	s := a.browserDrawer
	if s == nil {
		return
	}
	id := s.row.ID
	a.closeBrowserDrawer()
	if a.running || a.manager == nil || !a.manager.IsHeadless(id) {
		return
	}
	if a.engine != nil && a.engine.ActiveAccounts()[id] {
		return
	}
	target, ok := a.browserByID(id)
	if !ok {
		target = s.row
	}
	target.IsRunning = true
	a.stopBrowserInstance(target, nil)
}

func (a *App) browserDrawerUpdate(s *browserDrawerState, fn func()) {
	a.postUI(func() {
		if a.browserDrawer != s || fn == nil {
			return
		}
		fn()
		a.emit("browserDrawer")
	})
}

func (a *App) browserDrawerBusy(id int64) bool {
	if a == nil || a.browserPending == nil {
		return false
	}
	_, ok := a.browserPending[id]
	return ok
}

func (a *App) browserDrawerTaskBusy(id int64) bool {
	return a != nil && id > 0 && a.engine != nil && a.engine.AccountBusy(id) && !a.engine.AccountAwaitingUser(id)
}

func (a *App) browserDrawerInteractive(s *browserDrawerState) bool {
	return a != nil && s != nil && !s.loading && s.err == "" && !s.resuming && s.held.Load() &&
		!a.browserDrawerBusy(s.row.ID) && !a.browserDrawerTaskBusy(s.row.ID)
}

func (a *App) canOpenBrowserStandalone(id int64) bool {
	if a == nil || id <= 0 || a.browserDrawerBusy(id) {
		return false
	}
	if a.manager != nil && a.manager.IsHeadless(id) && a.engine != nil {
		return !a.engine.ActiveAccounts()[id] || a.engine.AccountAwaitingUser(id)
	}
	return true
}

const (
	drawerFastInterval = 85 * time.Millisecond
	drawerIdleInterval = 250 * time.Millisecond
	drawerFastWindow   = 1500 * time.Millisecond
)

func (a *App) drawerFrameInterval(s *browserDrawerState) time.Duration {
	if s == nil {
		return drawerIdleInterval
	}
	if a != nil && a.engine != nil && a.engine.AccountAwaitingUser(s.row.ID) {
		return drawerFastInterval
	}
	if ts := s.lastInput.Load(); ts > 0 && time.Since(time.Unix(0, ts)) < drawerFastWindow {
		return drawerFastInterval
	}
	return drawerIdleInterval
}

func (a *App) syncDrawerRowName(s *browserDrawerState, id int64) {
	if a.browserDrawer != s {
		return
	}
	if row, ok := a.browserByID(id); ok && row.Name != "" && s.row.Name != row.Name {
		s.row.Name = row.Name
		a.emit("browserDrawer")
	}
}

func (a *App) syncDrawerAccountStatus(ctx context.Context, page *cdp.PageView, s *browserDrawerState, rowSnap store.Browser) bool {
	id := rowSnap.ID
	switch rowSnap.Platform {
	case "千问":
		if qSt, err := page.QwenStatus(ctx); err == nil && qSt.OK {
			a.postUI(func() { a.applyQwenStatus(id, qSt) })
			return true
		}
	case "豆包":
		if dSt, err := page.DoubaoStatus(ctx); err == nil && dSt.OK {
			a.postUI(func() { a.applyDoubaoStatus(id, dSt) })
			return true
		}
	case "Gemini":
		if gSt, err := page.GeminiStatus(ctx); err == nil && gSt.OK {
			a.postUI(func() {
				a.applyGeminiStatus(id, gSt)
				a.syncDrawerRowName(s, id)
			})
			return true
		}
	case "即梦":
		if jSt, err := page.JimengStatus(ctx); err == nil && jSt.OK {
			a.postUI(func() {
				a.applyJimengStatus(id, jSt)
				a.syncDrawerRowName(s, id)
			})
			return true
		}
	}
	return false
}

func (a *App) runBrowserDrawer(ctx context.Context, s *browserDrawerState, page *cdp.PageView) {
	rowSnap := s.row
	timer := time.NewTimer(10 * time.Millisecond)
	defer timer.Stop()
	lastProbe := time.Time{}
	lastFrame := time.Time{}
	statusSynced := false
	resetTimer := func(d time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(d)
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case in := <-s.inputs:
			if in.Kind == "resume" {
				stateIn := false
				if !a.browserDrawerTaskBusy(rowSnap.ID) {
					probeCtx, stopProbe := context.WithTimeout(ctx, 3*time.Second)
					state, stateErr := page.LoginState(probeCtx)
					stopProbe()
					stateIn = stateErr == nil && state == "in"
				}
				a.postUI(func() {
					if stateIn {
						a.acceptLogin(rowSnap.ID)
					}
					s.releaseManual(a.engine)
					if a.browserDrawer == s {
						s.resuming = false
						a.emit("browserDrawer")
					}
					a.emit("workbench", "browsers")
				})
				continue
			}
			if ctx.Err() != nil || !s.held.Load() || a.browserDrawerBusy(rowSnap.ID) || a.browserDrawerTaskBusy(rowSnap.ID) {
				continue
			}
			s.lastInput.Store(time.Now().UnixNano())
			inputTimeout := 3 * time.Second
			if in.Kind == "reload" {
				inputTimeout = 25 * time.Second
			}
			opCtx, stop := context.WithTimeout(ctx, inputTimeout)
			text, err := page.Input(opCtx, in)
			stop()
			if err != nil {
				a.browserDrawerUpdate(s, func() { s.err = "网页操作失败，请重新连接：" + err.Error() })
				return
			}
			if (in.Kind == "copy" || in.Kind == "cut") && text != "" {
				a.browserDrawerUpdate(s, func() {
					a.copyText(text)
					s.copyText, s.copyReady = text, true
				})
			}
			if in.Kind == "reload" || ((in.Kind == "mousePressed" || in.Kind == "mouseReleased") && time.Since(lastFrame) >= 50*time.Millisecond) {
				resetTimer(12 * time.Millisecond)
			}
		case <-timer.C:
			frameCtx, stop := context.WithTimeout(ctx, 20*time.Second)
			frame, err := page.Frame(frameCtx)
			if err != nil {
				stop()
				a.browserDrawerUpdate(s, func() { s.loading, s.err = false, "浏览器连接已断开，请重新连接："+err.Error() })
				return
			}
			if time.Since(lastProbe) >= 2*time.Second {
				lastProbe = time.Now()
				if state, err := page.LoginState(frameCtx); err == nil && state == "in" {
					if a.needsAutoAccountName(rowSnap.ID, rowSnap) {
						if name, err := page.AccountUsername(frameCtx); err == nil && name != "" {
							a.postUI(func() {
								if renamed := a.applyAutoAccountName(rowSnap.ID, name); renamed != "" {
									if a.browserDrawer == s {
										s.row.Name = renamed
										a.emit("browserDrawer")
									}
									a.refreshBrowsers()
								}
							})
						}
					}
					if !statusSynced && !a.browserDrawerTaskBusy(rowSnap.ID) && a.syncDrawerAccountStatus(frameCtx, page, s, rowSnap) {
						statusSynced = true
					}
					a.acceptLogin(rowSnap.ID)
				}
			}
			stop()
			lastFrame = time.Now()
			jpegBytes := append([]byte(nil), frame.JPEG...)
			a.browserDrawerUpdate(s, func() {
				if len(jpegBytes) > 0 {
					a.setDrawerFrame(jpegBytes)
					s.frameVersion++
				}
				s.width, s.height = frame.Width, frame.Height
				s.title, s.url, s.loading = frame.Title, frame.URL, false
			})
			resetTimer(a.drawerFrameInterval(s))
		}
	}
}

// BrowserInputDTO is a framework-free pointer/wheel/keyboard event sent from
// the frontend BrowserStage component to the active CDP PageView.
type BrowserInputDTO struct {
	Kind    string  `json:"kind"` // mousePressed | mouseReleased | mouseMoved | mouseWheel | keyDown | text | copy | cut | reload
	Button  string  `json:"button,omitempty"`
	Buttons int64   `json:"buttons,omitempty"`
	X       float64 `json:"x,omitempty"`
	Y       float64 `json:"y,omitempty"`
	DX      float64 `json:"dx,omitempty"`
	DY      float64 `json:"dy,omitempty"`
	Clicks  int     `json:"clicks,omitempty"`
	Key     string  `json:"key,omitempty"`
	Text    string  `json:"text,omitempty"`
	Alt     bool    `json:"alt,omitempty"`
	Control bool    `json:"control,omitempty"`
	Meta    bool    `json:"meta,omitempty"`
	Shift   bool    `json:"shift,omitempty"`
}

// BrowserKeyInput is a framework-free keyboard input used by handleBrowserDrawerKey.
type BrowserKeyInput struct {
	Key     string
	Alt     bool
	Control bool
	Meta    bool
	Shift   bool
}

func (a *App) browserDrawerSend(s *browserDrawerState, in cdp.PageInput) bool {
	if s == nil || s.inputs == nil {
		return false
	}
	select {
	case s.inputs <- in:
		return true
	default:
		return false
	}
}

func cdpModifiersFromFlags(alt, control, meta, shift bool) int64 {
	var flags int64
	if alt {
		flags |= 1
	}
	if control {
		flags |= 2
	}
	if meta {
		flags |= 4
	}
	if shift {
		flags |= 8
	}
	return flags
}

func cdpButtonMask(btn string) int64 {
	switch btn {
	case "right":
		return 2
	case "middle":
		return 4
	default:
		return 1
	}
}

func (a *App) handleBrowserDrawerInput(in BrowserInputDTO) bool {
	s := a.browserDrawer
	if s == nil {
		return false
	}
	switch in.Kind {
	case "keyDown":
		return a.handleBrowserDrawerKey(BrowserKeyInput{
			Key:     in.Key,
			Alt:     in.Alt,
			Control: in.Control,
			Meta:    in.Meta,
			Shift:   in.Shift,
		})
	case "mousePressed", "mouseReleased", "mouseMoved", "mouseWheel":
		if !a.browserDrawerInteractive(s) {
			return false
		}
		btn := in.Button
		if btn == "" && (in.Kind == "mousePressed" || in.Kind == "mouseReleased") {
			btn = "left"
		}
		buttons := in.Buttons
		if in.Kind == "mousePressed" && buttons == 0 {
			buttons = cdpButtonMask(btn)
		}
		clicks := in.Clicks
		if clicks == 0 && (in.Kind == "mousePressed" || in.Kind == "mouseReleased") {
			clicks = 1
		}
		return a.browserDrawerSend(s, cdp.PageInput{
			Kind:      in.Kind,
			Button:    btn,
			Buttons:   buttons,
			X:         in.X,
			Y:         in.Y,
			DX:        in.DX,
			DY:        in.DY,
			Clicks:    clicks,
			Modifiers: cdpModifiersFromFlags(in.Alt, in.Control, in.Meta, in.Shift),
		})
	case "text":
		if !a.browserDrawerInteractive(s) || in.Text == "" {
			return false
		}
		return a.browserDrawerSend(s, cdp.PageInput{Kind: "text", Text: in.Text})
	case "copy", "cut", "reload":
		if !a.browserDrawerInteractive(s) {
			return false
		}
		return a.browserDrawerSend(s, cdp.PageInput{Kind: in.Kind})
	default:
		return false
	}
}

func (a *App) handleBrowserDrawerKey(ev BrowserKeyInput) bool {
	s := a.browserDrawer
	if s == nil {
		return false
	}
	keyName := strings.TrimSpace(ev.Key)
	if ev.Key == " " {
		keyName = " "
	}
	if strings.EqualFold(keyName, "escape") || strings.EqualFold(keyName, "esc") {
		a.closeBrowserDrawerByUser()
		return true
	}
	if !a.browserDrawerInteractive(s) || keyName == "" {
		return false
	}
	if (ev.Control || ev.Meta) && strings.EqualFold(keyName, "c") {
		return a.browserDrawerSend(s, cdp.PageInput{Kind: "copy"})
	}
	if (ev.Control || ev.Meta) && strings.EqualFold(keyName, "x") {
		return a.browserDrawerSend(s, cdp.PageInput{Kind: "cut"})
	}
	if len([]rune(keyName)) == 1 && !ev.Alt && !ev.Control && !ev.Meta {
		return a.browserDrawerSend(s, cdp.PageInput{Kind: "text", Text: keyName})
	}
	mods := cdpModifiersFromFlags(ev.Alt, ev.Control, ev.Meta, ev.Shift)
	cdpKey, code := mapKeyToCDP(keyName)
	if cdpKey != "" {
		a.browserDrawerSend(s, cdp.PageInput{Kind: "keyDown", Key: cdpKey, VirtualKey: code, Modifiers: mods})
		a.browserDrawerSend(s, cdp.PageInput{Kind: "keyUp", Key: cdpKey, VirtualKey: code, Modifiers: mods})
		return true
	}
	return false
}

func mapKeyToCDP(k string) (string, int) {
	switch strings.ToLower(k) {
	case "enter", "return":
		return "Enter", 13
	case "backspace":
		return "Backspace", 8
	case "tab":
		return "Tab", 9
	case "space", " ":
		return " ", 32
	case "left", "arrowleft":
		return "ArrowLeft", 37
	case "up", "arrowup":
		return "ArrowUp", 38
	case "right", "arrowright":
		return "ArrowRight", 39
	case "down", "arrowdown":
		return "ArrowDown", 40
	case "delete":
		return "Delete", 46
	case "home":
		return "Home", 36
	case "end":
		return "End", 35
	case "pageup":
		return "PageUp", 33
	case "pagedown":
		return "PageDown", 34
	default:
		return k, 0
	}
}
