package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/fingerprint/profile"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/store"
)

func fingerprintService(t *testing.T) (*BrowserService, string) {
	t.Helper()
	dir := t.TempDir()
	a := &App{dataRoot: dir, manager: browser.NewManagerWithConfig(dir)}
	a.browserRows = []store.Browser{{ID: 1, Name: "test1", Proxy: "http://proxy-user:private@test.invalid:1234"}, {ID: 2, Name: "test2", Proxy: "invalid"}}
	a.StartActor()
	t.Cleanup(a.StopActor)
	return &BrowserService{app: a}, dir
}

func TestFingerprintBridgeBatchAndIndependentProfiles(t *testing.T) {
	s, root := fingerprintService(t)
	ctx := t.Context()
	catalog, err := s.GetFingerprintCatalog(ctx)
	if err != nil || len(catalog.Systems) < 5 || len(catalog.Templates) < 5 || catalog.Kernels == nil {
		t.Fatal("missing device options", err)
	}
	a := browser.ProfileDir(root, "account-1")
	b := browser.ProfileDir(root, "account-2")
	p := BrowserFingerprintDTO{Platform: "windows:15.0.0:x86_64", GPU: "NVIDIA GeForce RTX 4060", Display: "1920x1080@1.25",
		Cores: 8, Memory: 8, Lang: "en-GB", Timezone: "Europe/London", WebGL: "block", Fonts: "restrict", MediaCapture: "block", ClientRects: "native"}
	for _, ids := range [][]int64{nil, {1, 3}, {2, 2}} {
		if err := s.ApplyAccountFingerprints(ctx, ids, p); err == nil {
			t.Fatal("missing or repeated account accepted")
		}
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatal("bad request created profile", err)
	}
	if err := s.ApplyAccountFingerprints(ctx, []int64{1, 2}, p); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetAccountFingerprint(ctx, 2); err != nil || got.Preferences != p || got.Device != nil {
		t.Fatal("unexpected unopened account", got, err)
	}
	p1, err := profile.Ensure(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := profile.Ensure(ctx, b, nil)
	if err != nil || p2.Seed == p1.Seed {
		t.Fatal("shared identity", err)
	}
	got, err := s.GetAccountFingerprint(ctx, 1)
	if err != nil || got.Device == nil || got.Device.GPU != p.GPU || got.Device.DevicePixelRatio != 1.25 || got.Device.HardwareConcurrency != 8 {
		t.Fatal(got, err)
	}
	raw, _ := json.Marshal(got)
	for _, key := range []string{"proxy-user", "private", "seed", "identity", root} {
		if strings.Contains(string(raw), key) {
			t.Fatalf("unexpected IPC value: %s", key)
		}
	}
	if _, err := s.CheckAccountExit(ctx, 2); err == nil || !strings.Contains(err.Error(), "代理") {
		t.Fatal("invalid proxy was ignored")
	}
	if _, err := s.InspectAccountFingerprint(ctx, 1); err == nil || !strings.Contains(err.Error(), "安装") {
		t.Fatal("inspected without managed runtime", err)
	}
	p.KernelVersion = "159.0.8154.113-v118"
	if err := s.SaveAccountFingerprint(ctx, 1, p); err == nil {
		t.Fatal("uninstalled pin accepted")
	}
}

func TestFingerprintNativeDialogsAndTemplateRedaction(t *testing.T) {
	s, root := fingerprintService(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	host := &logExportHost{}
	s.app.BindHost(host)
	p := BrowserFingerprintDTO{FollowExit: true, Lang: "zh-CN", Geolocation: "custom", Latitude: 12.345, Longitude: -45, Accuracy: 500, WebRTC: "proxy"}
	if ok, err := s.ExportFingerprint(ctx, p); err != nil || !ok {
		t.Fatal(err)
	}
	if strings.Contains(host.text, "12.345") || strings.Contains(host.text, "followExit") {
		t.Fatal(host.text)
	}
	file := filepath.Join(root, "config.json")
	if err := os.WriteFile(file, []byte(host.text), 0600); err != nil {
		t.Fatal(err)
	}
	host.pickFiles = []string{file}
	host.onPick = func() {
		// A native dialog may synchronously re-enter the controller.
		if _, err := s.GetAccountFingerprint(ctx, 2); err != nil {
			t.Error("actor blocked by picker", err)
		}
	}
	next, err := s.ImportFingerprint(ctx)
	if err != nil || next == nil || next.Geolocation != "block" || next.FollowExit || next.WebRTC != "proxy" || next.Latitude != 0 {
		t.Fatal(next, err)
	}
	if got, err := s.GetAccountFingerprint(ctx, 2); err != nil || got.Preferences != (BrowserFingerprintDTO{}) {
		t.Fatal("import mutated account")
	}
	list, err := s.SaveFingerprintTemplate(ctx, "账号模板", p)
	if err != nil || list[len(list)-1].Preferences != profile.Preferences(*next) {
		t.Fatal(err)
	}
	if _, err := s.DeleteFingerprintTemplate(ctx, "账号模板"); err != nil {
		t.Fatal(err)
	}
	host.pickFiles = nil
	if p, err := s.ImportFingerprint(ctx); err != nil || p != nil {
		t.Fatal("cancelled picker", p, err)
	}
}
