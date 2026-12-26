package kernel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
	"github.com/xxww0098/tulai/fingerprint/profile"
)

const reportFile = ".tulai-device-report.json"

// A report contains displayable measurements only. In particular, never write
// seeds, proxy details, coordinates or page content into the exported result.
type Report struct {
	MeasuredAt int64   `json:"measuredAt"`
	Version    string  `json:"version"`
	Live       bool    `json:"live"`
	Headless   bool    `json:"headless"`
	Stale      bool    `json:"stale"`
	Checks     []Check `json:"checks"`
}

type Check struct {
	Name     string `json:"name"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Status   string `json:"status"`
}

type reportRecord struct {
	Key    string `json:"key"`
	Report Report `json:"report"`
}

type inspectionInput struct {
	prefs              profile.Preferences
	device             profile.Identity
	graphics           profile.Graphics
	version, family    string
	mobile, headless   bool
	language, timezone string
}

func newInspectionInput(p launchParams) inspectionInput {
	return inspectionInput{prefs: p.Preferences, device: p.Identity, graphics: p.Graphics,
		version: p.ProductVersion, family: p.Family, mobile: p.Mobile, headless: p.Headless, language: p.Lang, timezone: p.Timezone}
}

func reportKey(prefs profile.Preferences, device profile.Identity, graphics profile.Graphics, version string) string {
	data, _ := json.Marshal([]any{prefs, device, graphics, version})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (r reportRecord) outdated(dataDir string, saved profile.Profile) bool {
	rt, ok := Installed(dataDir)
	if !ok {
		return true
	}
	rt, err := rt.selectVersion(saved.KernelVersion)
	if err != nil {
		return true
	}
	device, err := saved.Device()
	return err != nil || r.Key != reportKey(saved.Preferences, device.Identity, device.Graphics, rt.Version)
}

// LastReport is a best-effort cache. Invalid reports must never lock users out
// of the editor, and an old measurement is clearly distinguished after edits.
func LastReport(dataDir, dir string, saved profile.Profile) *Report {
	data, err := state.Read(filepath.Join(dir, reportFile), 64<<10)
	var r reportRecord
	if err != nil || json.Unmarshal(data, &r) != nil || len(r.Report.Checks) == 0 || r.Report.MeasuredAt <= 0 || len(r.Key) != 64 {
		return nil
	}
	r.Report.Stale = r.outdated(dataDir, saved)
	return &r.Report
}

// Inspect observes the actual process through an offline, ephemeral context.
// When closed, replay the saved launch settings in a temporary directory, never
// copying the Chromium profile, cookies or login session.
func Inspect(ctx context.Context, dataDir, dir string, roots []string) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	rt, ok := Installed(dataDir)
	if !ok {
		return Report{}, errors.New("请先安装受管 Chromium 再检测设备")
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return Report{}, errors.New("账号资料目录无效")
	}
	activeProfilesMu.Lock()
	proc := activeProfiles[canonicalProfileKey(dir)]
	activeProfilesMu.Unlock()
	live := proc.Alive()
	if !live {
		release, err := ReserveProfile(dir)
		if err != nil {
			return Report{}, err
		}
		defer release()
		if err := checkProfileVersion(dir, rt.Version); err != nil {
			return Report{}, err
		}
		saved, err := profile.Ensure(ctx, dir, roots)
		if err != nil {
			return Report{}, err
		}
		selected, err := rt.selectVersion(saved.KernelVersion)
		if err != nil {
			return Report{}, err
		}
		if err := checkProfileVersion(dir, selected.Version); err != nil {
			return Report{}, err
		}
		tmp, err := os.MkdirTemp("", "tulai-device-check-*")
		if err != nil {
			return Report{}, err
		}
		defer os.RemoveAll(tmp)
		// Only replay a display cache, which the driver validates on read.
		const displayFile = ".tulai-host-display.json"
		if cache, err := state.Read(filepath.Join(dir, displayFile), 4096); err == nil {
			if err := state.Write(filepath.Join(tmp, displayFile), cache); err != nil {
				return Report{}, err
			}
		}
		proc, err = Start(ctx, dataDir, Options{Profile: tmp, Headless: true, DirectNetwork: true, snapshot: &saved}, nil)
		if err != nil {
			return Report{}, err
		}
		defer proc.Close()
	}
	var sample observation
	if err := proc.Call(ctx, "", "Profile.inspect", struct{}{}, &sample); err != nil {
		return Report{}, fmt.Errorf("本地设备检测失败: %w", err)
	}
	if sample.UA == "" || sample.Width <= 0 || sample.Cores == 0 {
		return Report{}, errors.New("浏览器未返回完整的设备信息")
	}
	input := proc.inspection
	r := reportRecord{Key: reportKey(input.prefs, input.device, input.graphics, input.version), Report: input.report(sample, live)}
	saved, err := profile.Read(dir)
	if err != nil {
		return Report{}, err
	}
	r.Report.Stale = r.outdated(dataDir, saved)
	data, err := json.Marshal(r)
	if err != nil || len(data) > 64<<10 {
		return Report{}, errors.New("本地检测结果过大")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if err := state.Write(filepath.Join(dir, reportFile), data); err != nil {
		return Report{}, err
	}
	return r.Report, nil
}

type observation struct {
	ReplayedDisplay *struct {
		Width, Height, AvailLeft, AvailRight, AvailTop, AvailBottom int
		DPR                                                         float64
	}
	Request struct{ Language, Platform, Mobile string }
	Worker  struct {
		Cores, Memory int
		Language      string
	}
	Major, GLVendor                                                                       string
	UA, Platform, OS, OSVersion, Architecture, Language, Timezone, Appearance             string
	Width, Height, AvailWidth, AvailHeight, ViewportWidth, ViewportHeight                 int
	Cores, Memory                                                                         int
	DPR                                                                                   float64
	Mobile                                                                                *bool
	Touch                                                                                 bool
	GL, Adapter, Canvas, Audio, Rects, Camera, Microphone, Geolocation, Fonts, VoiceCount string
}

func (input inspectionInput) report(o observation, live bool) Report {
	r := Report{MeasuredAt: time.Now().UnixMilli(), Version: input.version, Live: live, Headless: input.headless, Checks: []Check{}}
	add := func(name, expected, actual string) {
		status := "match"
		switch {
		case actual == "":
			status = "unavailable"
		case expected == "":
			status = "observed"
		case !strings.EqualFold(actual, expected):
			status = "different"
		}
		r.Checks = append(r.Checks, Check{Name: name, Expected: expected, Actual: actual, Status: status})
	}
	p, d := input.prefs, input.device
	major, _, _ := strings.Cut(input.version, ".")
	add("内核主版本", major, o.Major)
	var version, architecture string
	if parts := strings.Split(p.Platform, ":"); len(parts) >= 3 {
		version = parts[1]
		architecture = map[string]string{"arm64": "arm", "x86_64": "x86"}[parts[2]]
	}
	add("系统", input.family, o.OS)
	add("系统版本", version, o.OSVersion)
	add("处理器架构", architecture, o.Architecture)
	add("平台", "", o.Platform)
	add("User-Agent", "", o.UA)
	var mobile string
	if o.Mobile != nil {
		mobile = yesNo(*o.Mobile)
	}
	add("移动端标识", yesNo(input.mobile), mobile)
	touch := ""
	if input.mobile {
		touch = yesNo(true)
	}
	add("触控", touch, yesNo(o.Touch))
	add("逻辑处理器", fmt.Sprint(d.HardwareConcurrency), fmt.Sprint(o.Cores))
	var memory string
	if o.Memory != 0 {
		memory = fmt.Sprintf("%d GB", o.Memory)
	}
	add("设备内存", fmt.Sprintf("%d GB", d.DeviceMemory), memory)
	pixels := func(w, h int) string { return fmt.Sprintf("%d × %d", w, h) }
	// Automatic headed sessions follow the actual monitor. The next
	// headless launch replays its validated record, including side insets.
	var screen, workArea, dpr string
	switch {
	case o.ReplayedDisplay != nil:
		cache := o.ReplayedDisplay
		screen = pixels(cache.Width, cache.Height)
		workArea = pixels(cache.Width-cache.AvailLeft-cache.AvailRight, cache.Height-cache.AvailTop-cache.AvailBottom)
		dpr = fmt.Sprintf("%.5g", cache.DPR)
	case input.headless || p.Display != "" || p.Platform != "":
		screen = pixels(d.Screen.Width, d.Screen.Height)
		workArea = pixels(d.Screen.Width, d.Screen.Height-d.Screen.AvailTop-d.Screen.AvailBottom)
		dpr = fmt.Sprintf("%.5g", d.Screen.DPR)
	}
	add("屏幕", screen, pixels(o.Width, o.Height))
	add("可用区域", workArea, pixels(o.AvailWidth, o.AvailHeight))
	add("设备像素比", dpr, fmt.Sprintf("%.5g", o.DPR))
	add("页面视口", "", pixels(o.ViewportWidth, o.ViewportHeight))
	add("语言", input.language, o.Language)
	add("时区", input.timezone, o.Timezone)
	add("请求首选语言", o.Language, o.Request.Language)
	add("请求系统", o.OS, o.Request.Platform)
	add("请求移动标识", mobile, map[string]string{"?0": yesNo(false), "?1": yesNo(true)}[o.Request.Mobile])
	add("Worker 语言", o.Language, o.Worker.Language)
	var workerCPU, workerRAM string
	if o.Worker.Cores > 0 {
		workerCPU = fmt.Sprint(o.Worker.Cores)
	}
	if o.Worker.Memory > 0 {
		workerRAM = fmt.Sprintf("%d GB", o.Worker.Memory)
	}
	add("Worker 处理器", fmt.Sprint(o.Cores), workerCPU)
	add("Worker 内存", memory, workerRAM)
	appearance := p.ColorScheme
	if appearance == "system" {
		appearance = ""
	}
	add("网页外观", appearance, o.Appearance)
	renderer := input.graphics.Renderer
	if p.WebGL == "block" {
		renderer = "blocked"
	} else {
		add("WebGL 厂商", input.graphics.Vendor, o.GLVendor)
	}
	add("WebGL", renderer, o.GL)
	var gpu string
	if input.graphics.Name != "" {
		gpu = input.graphics.GPUVendor + " · " + input.graphics.Architecture
	}
	add("WebGPU", gpu, o.Adapter)
	// A successful readback alone is not evidence of native noise. Keep the
	// local samples separate and report what was actually measured.
	canvas := ""
	if p.Canvas == "block" {
		canvas = "blocked"
	}
	add("Canvas", canvas, o.Canvas)
	add("AudioContext", "", o.Audio)
	add("ClientRects", "", o.Rects)
	denied := func(policy string) string {
		if policy == "block" || policy == "restrict" {
			return "denied"
		}
		return ""
	}
	add("摄像头权限", denied(p.MediaCapture), o.Camera)
	add("麦克风权限", denied(p.MediaCapture), o.Microphone)
	add("定位权限", denied(p.Geolocation), o.Geolocation)
	// The native font filter denies enumeration before consulting site
	// permissions. Querying the latter alone can still return "prompt".
	add("本地字体权限", "", o.Fonts)
	add("语音数量", "", o.VoiceCount)
	return r
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}
