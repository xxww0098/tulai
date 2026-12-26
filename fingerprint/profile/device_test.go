package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogMatchesLaunchResolver(t *testing.T) {
	var combinations int
	for _, s := range Catalog() {
		if len(s.Displays) == 0 || len(s.Hardware) == 0 {
			t.Fatal("empty device family", s.Name)
		}
		for _, h := range s.Hardware {
			for _, gpu := range append([]string{""}, h.GPUs...) {
				for _, screen := range s.Displays {
					settings := Preferences{Platform: s.Platform, Cores: h.Cores, Memory: h.Memory, Display: screen, GPU: gpu}
					if err := settings.Validate(); err != nil {
						t.Fatal(s.Name, settings, err)
					}
					p := Profile{Identity: Identity{Seed: 65001}, Preferences: settings}
					d, err := p.Device()
					if err != nil || d.Seed != p.Seed || d.Mobile != s.Mobile || !d.FixedScreen || d.HardwareConcurrency != h.Cores || d.DeviceMemory != h.Memory || !s.Mobile && !d.Screen.valid() ||
						gpu != "" && (d.Graphics.Name != gpu || d.Graphics.Renderer == "" || d.Graphics.GPUVendor == "" || d.Graphics.Architecture == "") {
						t.Fatalf("%s %v -> %+v %v", s.Name, settings, d, err)
					}
					combinations++
				}
			}
		}
	}
	t.Logf("%d compatible choices", combinations)
}

func TestValidateDeviceAndPolicy(t *testing.T) {
	for _, prefs := range []Preferences{
		{Platform: "android:99.0.0:arm64"}, {Platform: "windows:15.0.0:x86_64", GPU: "Apple M1"},
		{Platform: "macos:14.7.1:arm64", GPU: "Apple M4"}, {Platform: "macos:15.5.0:arm64", Cores: 8, Memory: 8, GPU: "Apple M3 Pro"},
		{Platform: "ios:18.2:arm64", Cores: 8, Memory: 8}, {Platform: "android:15.0.0:arm64", WindowWidth: 500, WindowHeight: 600},
		{Platform: "windows:15.0.0:x86_64", Display: "1920x1080@1.25", WindowWidth: 1900, WindowHeight: 1070},
		{Cores: 42, Memory: 8}, {Memory: 4}, {Cores: 8}, {Display: "1234x728@1"}, {WebRTC: "direct"}, {Audio: "invalid"},
		{Canvas: "--flag"}, {ClientRects: "none"}, {WebGL: "noise"}, {MediaCapture: "grant"}, {Fonts: "foo"}, {Speech: "locale"},
		{Geolocation: "custom"}, {Geolocation: "custom", Accuracy: 1, Latitude: 91}, {Geolocation: "custom", Accuracy: 100, Longitude: -181},
		{Geolocation: "block", Accuracy: 1}, {KernelVersion: "../chrome"}, {KernelVersion: "159.0.0.0-v0"},
	} {
		if prefs.Validate() == nil {
			t.Errorf("accepted %+v", prefs)
		}
	}
}

func TestBatchValidatesBeforeChangingAndRetainsIdentity(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	ctx := t.Context()
	original, err := Ensure(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings := Preferences{Platform: "ios:18.2:arm64", Display: "393x852@3", Audio: "native", Geolocation: "block"}
	put(t, b, profileFile, "bad")
	if err := settings.Apply(ctx, []string{a, b}); err == nil {
		t.Fatal("wrote over damaged data")
	}
	if got, err := Read(a); err != nil || got != original {
		t.Fatal("partial write", err)
	}
	if err := os.Remove(filepath.Join(b, profileFile)); err != nil {
		t.Fatal(err)
	}
	if err := settings.Apply(ctx, []string{a, a}); err == nil {
		t.Fatal("duplicate profile")
	}
	if err := settings.Apply(ctx, []string{b, a}); err != nil {
		t.Fatal(err)
	}
	first, _ := Read(a)
	second, _ := Read(b)
	if first.Identity != original.Identity || second.Seed != 0 || first.Preferences != settings || second.Preferences != settings {
		t.Fatal("batch changed identity or settings")
	}
	if d, err := first.Device(); err != nil || !d.Mobile || d.Screen.Width != 393 || d.Screen.DPR != 3 {
		t.Fatal(d, err)
	}
	if err := (Preferences{}).Save(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(a); err != nil || got != original {
		t.Fatal("could not reset profile")
	}
}

func TestTemplateScopeAndImportValidation(t *testing.T) {
	root := t.TempDir()
	ctx := t.Context()
	prefs := Preferences{Lang: "zh-CN", FollowExit: true, Geolocation: "custom", Latitude: 10, Longitude: 20, Accuracy: 30, Fonts: "restrict"}
	raw, err := prefs.Export()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"latitude", "longitude", "accuracy", "followExit", "seed", "proxy", "identity", "custom"} {
		if strings.Contains(string(raw), key) {
			t.Fatal("unsafe template", key)
		}
	}
	file := filepath.Join(root, "config.json")
	put(t, root, "config.json", string(raw))
	got, err := Import(file)
	if err != nil || got != prefs.shareable() || got.Geolocation != "block" {
		t.Fatal(got, err)
	}
	for _, body := range []string{`{}`, string(raw) + "{}", strings.Replace(string(raw), templateFormat, "v0", 1),
		strings.Replace(string(raw), "\"lang\"", "\"seed\"", 1), strings.Replace(string(raw), "\"lang\"", "\"proxy\"", 1),
		strings.Replace(string(raw), "\"lang\"", "\"followExit\":true,\"lang\"", 1)} {
		put(t, root, "config.json", body)
		if _, err := Import(file); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	for _, b := range builtIns() {
		if err := b.Preferences.Validate(); err != nil {
			t.Fatal(b.Name, err)
		}
	}
	all, err := SaveTemplate(ctx, root, " 我的模板 ", prefs)
	if err != nil || all[len(all)-1].Preferences != got {
		t.Fatal(err)
	}
	for _, name := range []string{"", "我的模板", all[0].Name} {
		if _, err := SaveTemplate(ctx, root, name, prefs); err == nil {
			t.Fatal("invalid name", name)
		}
	}
	if _, err := DeleteTemplate(ctx, root, all[0].Name); err == nil {
		t.Fatal("removed built-in")
	}
	if list, err := DeleteTemplate(ctx, root, "我的模板"); err != nil || len(list) != len(builtIns()) {
		t.Fatal(err)
	}
}

func TestAutomaticMacUsesNativeVersionAndCompatibleHardware(t *testing.T) {
	for _, tc := range []struct {
		version         string
		allowed, denied string
	}{
		{"14.7.1", "Apple M3 Max", "Apple M4"},
		{"15.5.0", "Apple M4", "Apple M5"},
		{"26.4.0", "Apple M5 Max", ""},
		{"0", "", "Apple M1"},
	} {
		host := buildSystems("macos", tc.version, "arm64")[0]
		if host.id != "" || len(host.hardware) == 0 {
			t.Fatal("invalid host", host)
		}
		for _, h := range host.hardware {
			device, err := host.resolve(Preferences{}, Identity{Seed: 62000, HardwareConcurrency: h.cores, DeviceMemory: h.memory})
			if err != nil || device.HardwareConcurrency != h.cores || device.DeviceMemory != h.memory {
				t.Fatalf("generator and resolver disagree on %s with %+v", tc.version, h)
			}
		}
		if _, err := host.resolve(Preferences{GPU: tc.allowed}, Identity{}); err != nil {
			t.Error(tc, err)
		}
		if tc.denied != "" {
			if _, err := host.resolve(Preferences{GPU: tc.denied}, Identity{}); err == nil {
				t.Error("accepted unavailable GPU", tc)
			}
		}
		if tc.version == "0" && len(host.graphics) != 0 {
			t.Fatal("assumed a chip generation without an OS version")
		}
	}
	for _, cores := range []int{15, 18} {
		if err := (Preferences{Platform: "macos:26.4.0:arm64", Cores: cores, Memory: 8, GPU: "Apple M5 Pro"}).Validate(); err != nil {
			t.Fatal(err)
		}
	}
}
