package profile

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// DeviceOptions is the same compatibility matrix used for the editor, imports
// and launches. Each CPU/memory pair lists only compatible graphics adapters.
type DeviceOptions struct {
	Platform string           `json:"platform"`
	Name     string           `json:"name"`
	Family   string           `json:"family"`
	Mobile   bool             `json:"mobile"`
	Hardware []HardwareOption `json:"hardware"`
	Displays []string         `json:"displays"`
}
type HardwareOption struct {
	Cores  int      `json:"cores"`
	Memory int      `json:"memory"`
	GPUs   []string `json:"gpus"`
}

type system struct {
	id, name, family, arch string
	mobile                 bool
	hardware               []hardware
	displays               []display
	graphics               []Graphics
}

var systems = buildSystems(hostPlatform(), hostVersion(), runtime.GOARCH)

func buildSystems(host, nativeVersion, nativeArch string) []system {
	var list []system
	add := func(id, name string) {
		parts := strings.Split(id, ":")
		family, arch := parts[0], parts[2]
		spec := system{id: id, name: name, family: family, arch: arch}
		version, _, _ := strings.Cut(parts[1], ".")
		major, _ := strconv.Atoi(version)
		for _, g := range gpuCatalog[family+":"+arch] {
			if major >= g.minOS {
				spec.graphics = append(spec.graphics, g)
			}
		}
		switch family {
		case "android":
			spec.mobile = true
			spec.hardware = []hardware{{6, 4}, {8, 4}, {8, 8}}
			spec.displays = []display{phone(360, 800, 3), phone(384, 854, 2.8125), phone(412, 915, 2.625), phone(432, 960, 2.5)}
		case "ios":
			spec.mobile = true
			spec.hardware = []hardware{{6, 4}, {6, 8}}
			spec.displays = []display{phone(375, 812, 3), phone(390, 844, 3), phone(393, 852, 3), phone(430, 932, 3)}
		default:
			d := platforms[family]
			spec.displays = d.displays
			spec.hardware = d.hardware
			if family == "macos" && arch == "x86_64" {
				spec.hardware = []hardware{{4, 4}, {8, 8}, {12, 8}, {16, 8}}
			}
		}
		if len(spec.graphics) != 0 {
			spec.hardware = slices.DeleteFunc(slices.Clone(spec.hardware), func(h hardware) bool {
				return !slices.ContainsFunc(spec.graphics, func(g Graphics) bool { return g.supports(h) })
			})
		}
		list = append(list, spec)
	}
	arch := "x86_64"
	if nativeArch == "arm64" {
		arch = "arm64"
	}
	if platforms[host] != nil {
		// An empty preference keeps Chromium's own OS and UA. The catalog
		// still restricts graphics and screen options to this host family.
		add(host+":"+nativeVersion+":"+arch, "本机系统")
		list[0].id = ""
	}
	add("windows:10.0.0:x86_64", "Windows 10 · x64")
	add("windows:15.0.0:x86_64", "Windows 11 · x64")
	add("windows:19.0.0:x86_64", "Windows 11 24H2 · x64")
	add("macos:14.7.1:arm64", "macOS 14 · Apple 芯片")
	add("macos:15.5.0:arm64", "macOS 15 · Apple 芯片")
	add("macos:26.4.0:arm64", "macOS 26 · Apple 芯片")
	add("macos:27.1.0:arm64", "macOS 27 · Apple 芯片")
	add("macos:15.5.0:x86_64", "macOS 15 · Intel")
	add("linux:6.8.0:x86_64", "Linux 6.8 · x64")
	add("android:14.0.0:arm64", "Android 14 · 触控模拟")
	add("android:15.0.0:arm64", "Android 15 · 触控模拟")
	add("ios:17.6:arm64", "iOS 17 · 触控模拟")
	add("ios:18.2:arm64", "iOS 18 · 触控模拟")
	return list
}

func phone(w, h int, scale float64) display {
	return display{width: w, height: h, dpr: scale, windowW: w, windowH: h}
}
func (d display) key() string { return fmt.Sprintf("%dx%d@%g", d.width, d.height, d.dpr) }

func Catalog() []DeviceOptions {
	catalog := make([]DeviceOptions, 0, len(systems))
	for _, s := range systems {
		option := DeviceOptions{Platform: s.id, Name: s.name, Family: s.family, Mobile: s.mobile}
		for _, d := range s.displays {
			option.Displays = append(option.Displays, d.key())
		}
		for _, h := range s.hardware {
			candidate := HardwareOption{Cores: h.cores, Memory: h.memory, GPUs: []string{}}
			for _, g := range s.graphics {
				if g.supports(h) {
					candidate.GPUs = append(candidate.GPUs, g.Name)
				}
			}
			option.Hardware = append(option.Hardware, candidate)
		}
		catalog = append(catalog, option)
	}
	return catalog
}

var kernelID = regexp.MustCompile(`^[1-9][0-9]{2,3}(\.(0|[1-9][0-9]{0,8})){3}(-v[1-9][0-9]{0,8})?$`)

func (p Preferences) validateDevice() error {
	if p.KernelVersion != "" && !kernelID.MatchString(p.KernelVersion) {
		return errors.New("Chromium 版本格式无效")
	}
	for _, field := range []struct {
		name, value string
		allowed     []string
	}{
		{"Canvas", p.Canvas, []string{"native", "noise", "block"}},
		{"音频", p.Audio, []string{"native", "noise"}},
		{"布局测量", p.ClientRects, []string{"native", "noise"}},
		{"WebGL 调试信息", p.WebGL, []string{"block"}},
		{"本地字体", p.Fonts, []string{"restrict"}},
		{"语音列表", p.Speech, []string{"factory", "locale"}},
		{"摄像头和麦克风", p.MediaCapture, []string{"block"}},
		{"地理位置", p.Geolocation, []string{"block", "custom"}},
		{"WebRTC", p.WebRTC, []string{"public", "proxy"}},
	} {
		if field.value != "" && !slices.Contains(field.allowed, field.value) {
			return fmt.Errorf("%s 策略无效", field.name)
		}
	}
	if p.Geolocation == "custom" {
		if !(math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180 && p.Accuracy >= 1 && p.Accuracy <= 100000) {
			return errors.New("纬度范围为 ±90，经度范围为 ±180，精度须为 1 至 100000 米")
		}
	} else if p.Latitude != 0 || p.Longitude != 0 || p.Accuracy != 0 {
		return errors.New("仅自定义定位可以保存坐标")
	}
	_, err := p.resolve(Identity{})
	return err
}

// Device describes the effective launch only. The original host identity
// remains intact when changing systems, editing a template, or resetting it.
type Device struct {
	Identity
	Family              string
	Architecture        string
	Mobile, FixedScreen bool
	Graphics            Graphics
}

func (p Profile) Device() (Device, error) {
	if p.Seed == 0 {
		return Device{}, errors.New("尚未分配浏览器设备")
	}
	return p.Preferences.resolve(p.Identity)
}

func (p Preferences) resolve(id Identity) (Device, error) {
	for _, s := range systems {
		if s.id == p.Platform {
			return s.resolve(p, id)
		}
	}
	return Device{}, errors.New("请选择支持的系统版本与架构")
}

func (s system) resolve(p Preferences, id Identity) (Device, error) {
	if p.Speech == "locale" && (s.family != "windows" || p.Lang == "") {
		return Device{}, errors.New("按语言生成语音列表需要选择 Windows 系统并填写语言")
	}
	if s.mobile && (p.WindowWidth != 0 || p.WindowHeight != 0) {
		return Device{}, errors.New("触控模拟使用手机屏幕尺寸，请清空窗口大小")
	}
	if p.GPU == "native" && p.Platform != "" {
		return Device{}, errors.New("只有本机系统可以直接使用本机显卡")
	}
	var candidates []hardware
	for _, h := range s.hardware {
		if (p.Cores != 0 || p.Memory != 0) && (h.cores != p.Cores || h.memory != p.Memory) {
			continue
		}
		if (p.GPU == "native" || (p.GPU == "" && len(s.graphics) == 0)) || slices.ContainsFunc(s.graphics, func(g Graphics) bool {
			return (p.GPU == "" || g.Name == p.GPU) && g.supports(h)
		}) {
			candidates = append(candidates, h)
		}
	}
	if len(candidates) == 0 {
		return Device{}, errors.New("处理器、内存或显卡与所选系统版本、架构不匹配")
	}
	h := hardware{id.HardwareConcurrency, id.DeviceMemory}
	if !slices.Contains(candidates, h) {
		h = candidates[int(id.Seed)%len(candidates)]
	}
	var graphics []Graphics
	for _, g := range s.graphics {
		if g.supports(h) && (p.GPU == "" || p.GPU == g.Name) {
			graphics = append(graphics, g)
		}
	}
	device := Device{Identity: id, Family: s.family, Architecture: s.arch, Mobile: s.mobile, FixedScreen: p.Display != "" || s.id != ""}
	device.HardwareConcurrency, device.DeviceMemory = h.cores, h.memory
	if len(graphics) > 0 {
		device.Graphics = graphics[int(id.Seed/7)%len(graphics)]
	}
	if device.FixedScreen {
		var fits []display
		for _, d := range s.displays {
			if p.Display != "" && p.Display != d.key() {
				continue
			}
			if p.WindowWidth <= d.width && p.WindowHeight <= d.height-d.top-d.bottom {
				fits = append(fits, d)
			}
		}
		if len(fits) == 0 {
			return Device{}, errors.New("屏幕或缩放比例与此系统不匹配，或窗口大于屏幕可用区域")
		}
		d := fits[int(id.Seed/11)%len(fits)]
		device.Screen = Screen{Width: d.width, Height: d.height, AvailTop: d.top, AvailBottom: d.bottom, DPR: d.dpr,
			WindowWidth: d.windowW, WindowHeight: d.windowH, WindowX: (d.width - d.windowW) / 2, WindowY: d.top + (d.height-d.top-d.bottom-d.windowH)/2}
	}
	return device, nil
}
