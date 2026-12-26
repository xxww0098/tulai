package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/profile"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/ui"
)

func TestBrowserServicePersistsAccountFingerprint(t *testing.T) {
	var id int64
	svcs, _, _, data := setupServiceSuite(t, false, func(s *store.Store) {
		row, err := s.AddBrowser("豆包", "设置测试", "")
		if err != nil {
			t.Fatal(err)
		}
		id = row.ID
	})
	empty, err := svcs.Browser.GetAccountFingerprint(t.Context(), id)
	if err != nil || empty.Device != nil {
		t.Fatalf("unopened account = %+v, %v", empty, err)
	}
	dir, err := browser.AccountProfileDir(data, store.Browser{ID: id, Name: "设置测试"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("viewing settings created a profile: %v", err)
	}
	original, err := profile.Ensure(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	prefs := ui.BrowserFingerprintDTO{Lang: "zh-CN", Timezone: "Asia/Shanghai", WindowWidth: 1024, WindowHeight: 768, ColorScheme: "dark"}
	if err := svcs.Browser.SaveAccountFingerprint(ctx, id, prefs); err != nil {
		t.Fatal(err)
	}
	got, err := svcs.Browser.GetAccountFingerprint(ctx, id)
	if err != nil || got.Preferences != prefs || got.Device == nil {
		t.Fatalf("account preferences = %+v, error = %v", got, err)
	}
	d := got.Device
	if d.HardwareConcurrency != original.HardwareConcurrency || d.DeviceMemory != original.DeviceMemory ||
		d.ScreenWidth != original.Screen.Width || d.ScreenHeight != original.Screen.Height || d.DevicePixelRatio != original.Screen.DPR {
		t.Fatalf("incorrect saved desktop: %+v", d)
	}
	if raw, err := json.Marshal(got); err != nil || strings.Contains(string(raw), "seed") {
		t.Fatalf("unexpected device data in IPC: %s, %v", raw, err)
	}
	bad := prefs
	bad.Timezone = "invalid/timezone"
	if err := svcs.Browser.SaveAccountFingerprint(ctx, id, bad); err == nil {
		t.Fatal("saved invalid timezone")
	}
	if f, err := profile.Read(dir); err != nil || f.Identity != original.Identity || f.Timezone != prefs.Timezone {
		t.Fatalf("lost existing profile data: %+v %v", f, err)
	}
	if _, err := svcs.Browser.GetAccountFingerprint(ctx, id+1); err == nil {
		t.Fatal("returned preferences for a missing account")
	}
	svcs.Settings.SetSettingField(ctx, "kernelAutoUpdate", "true")
	if !svcs.Settings.GetSettingsState(ctx).KernelAutoUpdate {
		t.Fatal("auto-update setting was not saved")
	}
}
