package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/profile"
)

func TestCapabilitiesRejectMismatchedAndUnavailableFeatures(t *testing.T) {
	manifest := "Chromium 159.0.8154.113 \r\nmoltskin-hardware-profile\r\nmoltskin-screen-metrics\nmoltskin-locale\nmoltskin-canvas-noise\nmoltskin-locale\n"
	caps, err := parseCapabilities(manifest, "159.0.8154.113-v118")
	if err != nil || !slices.Equal(caps, []string{"canvas-noise", "hardware-profile", "locale", "screen-metrics"}) {
		t.Fatal(caps, err)
	}
	for _, s := range []string{"", strings.ReplaceAll(manifest, ".113", ".112"), strings.ReplaceAll(manifest, "hardware-profile", "invalid")} {
		if _, err := parseCapabilities(s, "159.0.8154.113"); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
	for _, p := range []profile.Preferences{{Canvas: "block"}, {Audio: "noise"}, {ClientRects: "noise"}, {MediaCapture: "block"}, {Speech: "factory"}, {Geolocation: "custom"}, {Fonts: "restrict"}, {Platform: "ios:18.2:arm64"}, {GPU: "Apple M2"}} {
		if err := checkCapabilities(p, caps); err == nil {
			t.Fatalf("missing capability ignored %+v", p)
		}
	}
}

func TestManagedVersionHistoryOnlySelectsVerifiedInstalls(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rt")
	writeTestRuntime(t, dir)
	previous, ok := activeKernel(dir)
	if !ok {
		t.Fatal("missing previous")
	}
	rel, file := offlineRelease(t, "501.0.1.0")
	current, err := installKernel(t.Context(), dir, rel, "", file, nil, func(_ context.Context, _ Runtime) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	old, err := current.selectVersion(previous.Version)
	if err != nil || old != previous {
		t.Fatal("verified previous version lost", err)
	}
	if rt, err := current.selectVersion(""); err != nil || rt != current {
		t.Fatal("automatic version did not follow active")
	}
	for _, invalid := range []string{"148.0.0.1", "./chrome", "501.0.1.1", "159.0.0.0-v1"} {
		if _, err := current.selectVersion(invalid); err == nil {
			t.Errorf("selected %q", invalid)
		}
	}
	path := t.TempDir()
	prefs := profile.Preferences{KernelVersion: previous.Version}
	if err := prefs.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	opts := Options{Profile: path}
	launch, err := current.launchParams(t.Context(), opts)
	if err != nil || launch.Executable != previous.Executable || launch.ProductVersion != previous.Version {
		t.Fatal("incorrect selected release", err)
	}
	if err := os.WriteFile(filepath.Join(path, "Last Version"), []byte("501.0.1.0"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := current.launchParams(t.Context(), opts); err == nil {
		t.Fatal("per-account pin bypassed downgrade guard")
	}
	if err := os.Remove(old.Executable); err != nil {
		t.Fatal(err)
	}
	if _, err := current.selectVersion(previous.Version); err == nil {
		t.Fatal("missing predecessor was used")
	}
}

func checkByName(t *testing.T, report Report, name string) Check {
	t.Helper()
	for _, c := range report.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("missing %s", name)
	return Check{}
}

func TestManagedAccountInspection(t *testing.T) {
	data := os.Getenv("TULAI_FINGERPRINT_TEST_DATA")
	if testing.Short() || data == "" {
		t.Skip("requires an isolated managed runtime")
	}
	ctx := t.Context()
	editions := Editions(ctx, data)
	if len(editions) == 0 || !editions[0].Active || editions[0].Problem != "" || !slices.Contains(editions[0].Capabilities, "audio-noise") {
		t.Fatal(editions)
	}
	dir := t.TempDir()
	p := profile.Preferences{Platform: "windows:15.0.0:x86_64", Cores: 8, Memory: 8, Display: "1920x1080@1.25", GPU: "NVIDIA GeForce RTX 4060",
		Lang: "en-GB", Timezone: "Europe/London", Fonts: "restrict", MediaCapture: "block", Geolocation: "block", WebRTC: "proxy", Audio: "noise", ClientRects: "noise", Canvas: "noise", Speech: "locale", KernelVersion: editions[0].Version}
	if err := p.Save(ctx, dir); err != nil {
		t.Fatal(err)
	}
	dry, err := Inspect(ctx, data, dir, nil)
	if err != nil || dry.Live || dry.Stale || !dry.Headless {
		t.Fatal(dry, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Default")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspection opened account Chromium data")
	}
	for _, field := range []string{"内核主版本", "系统", "逻辑处理器", "设备内存", "设备像素比", "可用区域", "屏幕", "语言", "时区", "请求首选语言", "请求系统", "请求移动标识", "Worker 语言", "Worker 处理器", "Worker 内存", "麦克风权限", "摄像头权限", "定位权限"} {
		if c := checkByName(t, dry, field); c.Status != "match" {
			t.Errorf("unexpected result %+v", c)
		}
	}
	for _, field := range []string{"WebGL 厂商", "WebGL", "WebGPU"} {
		if c := checkByName(t, dry, field); c.Status == "different" {
			t.Errorf("GPU mismatch %+v", c)
		}
	}
	proc, err := Start(ctx, data, Options{Profile: dir, Headless: true, DirectNetwork: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Close()
	var title string
	if err := proc.Evaluate(ctx, `document.title="account-local-page"`, &title); err != nil {
		t.Fatal(err)
	}
	live, err := Inspect(ctx, data, dir, nil)
	if err != nil || !live.Live || live.Stale {
		t.Fatal(live, err)
	}
	for _, field := range []string{"Canvas", "AudioContext", "ClientRects"} {
		first, second := checkByName(t, dry, field), checkByName(t, live, field)
		if first.Status != "observed" || len(first.Actual) != 16 || first.Actual != second.Actual {
			t.Errorf("unstable %s: %#v %#v", field, first, second)
		}
	}
	if err := proc.Evaluate(ctx, `document.title`, &title); err != nil || title != "account-local-page" {
		t.Fatal("inspection changed live page")
	}
	saved, err := profile.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if last := LastReport(data, dir, saved); last == nil || last.Stale || !last.Live {
		t.Fatal(last)
	}
	p.Canvas, p.WebGL, p.Audio, p.ClientRects = "block", "block", "native", "native"
	if err := p.Save(ctx, dir); err != nil {
		t.Fatal(err)
	}
	saved, err = profile.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if last := LastReport(data, dir, saved); last == nil || !last.Stale {
		t.Fatal("changes should invalidate old measurements")
	}
	proc.Close()
	r, err := Inspect(ctx, data, dir, nil)
	if err != nil || r.Stale || checkByName(t, r, "Canvas").Actual != "blocked" {
		t.Fatal("canvas policy not applied", r, err)
	}
	if c := checkByName(t, r, "WebGL"); c.Status == "different" {
		t.Errorf("WebGL debug info remained readable: %+v", c)
	}
	for _, name := range []string{"AudioContext", "ClientRects"} {
		before, after := checkByName(t, dry, name), checkByName(t, r, name)
		if after.Status != "observed" || after.Actual == before.Actual {
			t.Errorf("no change after restoring original %s: %+v / %+v", name, before, after)
		}
	}
}

func TestManagedTouchProfiles(t *testing.T) {
	data := os.Getenv("TULAI_FINGERPRINT_TEST_DATA")
	if testing.Short() || data == "" {
		t.Skip("requires an isolated managed runtime")
	}
	for _, p := range []profile.Preferences{
		{Platform: "android:15.0.0:arm64", Display: "412x915@2.625", GPU: "Mali-G715"},
		{Platform: "ios:18.2:arm64", Display: "393x852@3", GPU: "Apple GPU"},
	} {
		t.Run(p.Platform, func(t *testing.T) {
			dir := t.TempDir()
			if err := p.Save(t.Context(), dir); err != nil {
				t.Fatal(err)
			}
			r, err := Inspect(t.Context(), data, dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"系统", "移动端标识", "触控", "请求系统", "请求移动标识", "Worker 内存", "Worker 处理器", "屏幕", "可用区域", "设备像素比"} {
				if c := checkByName(t, r, name); c.Status != "match" {
					t.Error(c)
				}
			}
		})
	}
}

func TestPrivateLaunchParametersStayOutOfErrors(t *testing.T) {
	log := "Chromium --moltskin-audio-noise=119842 --moltskin-hardware-seed=558821 --moltskin-canvas-noise=558821 " +
		"--moltskin-client-rects-noise=912723 --moltskin-geolocation=-12.134568,12.454565,100 --proxy-server=http://private.local:3128\n" +
		"http://proxy-user:private@proxy.invalid:1234 exitCode=21"
	err := launchError(errors.New(log))
	for _, secret := range []string{"119842", "558821", "912723", "12.134568", "12.454565", "proxy-user", "private"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatal("private flag reached UI or logs", err)
		}
	}
	if !IsProfileInUseError(err) || !errors.Is(launchError(context.Canceled), context.Canceled) {
		t.Fatal("lost error classification", err)
	}
}

func TestBatchPreflightVerifiesEachExistingChromiumProfile(t *testing.T) {
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "ok")
	root := fakeProfileLockRuntime(t)
	a, b := t.TempDir(), t.TempDir()
	p := profile.Preferences{KernelVersion: Version()}
	if err := ValidatePreferences(t.Context(), root, p, a, b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "Last Version"), []byte("9999.0.0.1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePreferences(t.Context(), root, p, a, b); err == nil || !strings.Contains(err.Error(), "9999.0.0.1") {
		t.Fatal("accepted an incompatible account in batch", err)
	}
}

func TestReportUsesReplayedWorkAreaAndChecksEachContext(t *testing.T) {
	input := inspectionInput{headless: true, prefs: profile.Preferences{Lang: "en-GB"}}
	var sample observation
	if err := json.Unmarshal([]byte(`{"width":1440,"height":900,"availWidth":1370,"availHeight":815,"dpr":2,
	"replayedDisplay":{"width":1440,"height":900,"availLeft":70,"availTop":25,"availBottom":60,"dpr":2},
	"cores":10,"memory":8,"language":"en-GB","os":"Windows","mobile":false,
	"request":{"language":"zh-CN","platform":"Windows","mobile":"?0"},"worker":{"cores":8,"memory":8}}`), &sample); err != nil {
		t.Fatal(err)
	}
	r := input.report(sample, false)
	for name, want := range map[string]string{"屏幕": "match", "可用区域": "match", "设备像素比": "match", "请求首选语言": "different", "请求系统": "match", "请求移动标识": "match", "Worker 处理器": "different", "Worker 内存": "match", "Worker 语言": "unavailable"} {
		if c := checkByName(t, r, name); c.Status != want {
			t.Errorf("expected %s for %+v", want, c)
		}
	}
	input.headless = false
	sample.ReplayedDisplay = nil
	if c := checkByName(t, input.report(sample, true), "屏幕"); c.Status != "observed" {
		t.Errorf("unexpected comparison to automatic preset: %+v", c)
	}
}

func TestExitLookupRequiresOptInAndStopsLaunchOnProxyFailure(t *testing.T) {
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "ok")
	data := fakeProfileLockRuntime(t)
	dir := t.TempDir()
	var count atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "CONNECT" || r.Host != "api.ip.sb:443" {
			t.Errorf("unexpected request %s %q", r.Method, r.Host)
		}
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()
	ctx := t.Context()
	opts := Options{Profile: dir, Proxy: proxy.URL, Headless: true}
	launch := func() error {
		p, err := Start(ctx, data, opts, nil)
		if p != nil {
			p.Close()
		}
		return err
	}
	if err := launch(); err != nil || count.Load() != 0 {
		t.Fatal("default launched an exit lookup", count.Load(), err)
	}
	if err := (profile.Preferences{FollowExit: true}).Save(ctx, dir); err != nil {
		t.Fatal(err)
	}
	p, err := profile.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	opts.snapshot = &p
	if err := launch(); err != nil || count.Load() != 0 {
		t.Fatal("offline replay made a network request", count.Load(), err)
	}
	opts.snapshot = nil
	if err := launch(); err == nil || !strings.Contains(err.Error(), "无法匹配出口地区") || count.Load() != 1 {
		t.Fatal("opted-in launch failed to enforce proxy policy", count.Load(), err)
	}
	if err := (profile.Preferences{}).Save(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if err := launch(); err != nil || count.Load() != 1 {
		t.Fatal("could not opt out after proxy failure", count.Load(), err)
	}
}
