package ui

import (
	"context"
	"encoding/base64"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/fingerprint"
	"github.com/xxww0098/tulai/internal/fingerprinttest"
	"github.com/xxww0098/tulai/internal/store"
)

func TestQwenIntlLoginWindowClosesAfterOAuthReturn(t *testing.T) {
	manager := browser.NewManagerWithConfig(fingerprinttest.ConfigDir(t))
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	row, err := st.AddManagedBrowser("千问国际", "千问国际1", browser.ProfileDir(root, browser.KindFingerprint, "fixture"), browser.KindFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := manager.Start(row, root, browser.KindFingerprint, "about:blank", false)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.StopAll()
	st.SetRunning(row.ID, true)
	proc, err := fingerprint.Find(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	home := accountHomeURL(row)
	const help = "https://support.google.com/accounts/fixture"
	const auth = "https://accounts.google.com/fixture"
	pages := map[string]string{
		help:         `<input type="text"><a aria-label="打开 Google 账号帮助中心">Help</a>`,
		auth:         `<input type="email"><button>Continue</button>`,
		home:         `<button class="header-right-auth-button">Log in</button><textarea></textarea><header><button aria-haspopup="menu"><img><span>Help</span></button></header>`,
		home + "c/1": `<button class="header-right-auth-button">Log in</button><div class="user-menu-btn"><span class="user-menu-btn-text">Qwen Fixture</span></div>`,
	}
	fixtureTab := func(target string) context.Context {
		tab := fingerprint.PageContext(ctx, proc, target)
		fingerprint.ListenTarget(tab, func(event any) {
			if req, ok := event.(*fetch.EventRequestPaused); ok {
				var reply fingerprint.Action = fetch.FailRequest(req.RequestID, network.ErrorReasonBlockedByClient)
				if html, ok := pages[req.Request.URL]; ok {
					reply = fetch.FulfillRequest(req.RequestID, 200).
						WithResponseHeaders([]*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html; charset=utf-8"}}).
						WithBody(base64.StdEncoding.EncodeToString([]byte(html)))
				}
				go func() { _ = fingerprint.Run(tab, reply) }()
			}
		})
		if err := fingerprint.Run(tab, fetch.Enable()); err != nil {
			t.Fatal(err)
		}
		return tab
	}
	first := fixtureTab(proc.Page)
	if err := fingerprint.Run(first, fingerprint.Navigate(help)); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	a := &App{store: st, manager: manager, loginPoll: 20 * time.Millisecond, afterClose: func() { close(closed) }}
	a.StartActor()
	defer a.StopActor()
	a.markFreshLogin(row.ID)
	a.watchLogin(row, endpoint)
	defer func() {
		a.mu.Lock()
		a.loginWatchGen[row.ID]++
		a.mu.Unlock()
	}()
	if state, err := cdp.ProbeLogin(ctx, endpoint, home); err != nil || state != "unknown" {
		t.Fatalf("external account page: state=%q err=%v", state, err)
	}
	if name, err := cdp.ProbeAccountUsername(ctx, endpoint, home); err != nil || name != "" {
		t.Fatalf("external account page: name=%q err=%v", name, err)
	}
	if err := fingerprint.Run(first, fingerprint.Navigate(auth)); err != nil {
		t.Fatal(err)
	}
	if state, err := cdp.ProbeLogin(ctx, endpoint, home); err != nil || state != "out" {
		t.Fatalf("OAuth page: state=%q err=%v", state, err)
	}
	if err := fingerprint.Run(first, fingerprint.Navigate(home)); err != nil {
		t.Fatal(err)
	}
	if state, err := cdp.ProbeLogin(ctx, endpoint, home); err != nil || state != "out" {
		t.Fatalf("guest page: state=%q err=%v", state, err)
	}
	// OAuth can leave the original guest tab open and return in a second tab.
	var returned struct {
		TargetID string `json:"targetId"`
	}
	if err := proc.Call(ctx, "", "Target.createTarget", nil, &returned); err != nil {
		t.Fatal(err)
	}
	if err := fingerprint.Run(fixtureTab(returned.TargetID), fingerprint.Navigate(home+"c/1")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("Qwen account menu appeared but the login window stayed open")
	}
	saved := st.Browsers()[0]
	if proc.Alive() || manager.IsRunning(row.ID) || saved.IsRunning || !saved.IsLoggedIn || saved.Name != "Qwen Fixture" {
		t.Fatalf("browser alive=%t, saved account=%+v", proc.Alive(), saved)
	}
}
