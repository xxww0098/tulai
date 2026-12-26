package profile

import (
	"fmt"
	"slices"
	"strings"
)

// Graphics is a unit. WebGL, its limits profile and the WebGPU adapter are
// always chosen together. No renderer strings come from user input.
type Graphics struct {
	Name         string `json:"name"`
	Vendor       string `json:"vendor"`
	Renderer     string `json:"renderer"`
	Family       string `json:"family"`
	GPUVendor    string `json:"gpuVendor"`
	Architecture string `json:"architecture"`
	cores        []int
	minOS        int
}

func (g Graphics) supports(h hardware) bool {
	return len(g.cores) == 0 || slices.Contains(g.cores, h.cores)
}

func appleGraphics() []Graphics {
	var cards []Graphics
	for _, chip := range []struct {
		name  string
		os    int
		cores []int
	}{
		{"M1", 11, []int{8}}, {"M1 Pro", 11, []int{8, 10}}, {"M1 Max", 11, []int{10}},
		{"M2", 12, []int{8}}, {"M2 Pro", 13, []int{10, 12}}, {"M2 Max", 13, []int{12}},
		{"M3", 14, []int{8}}, {"M3 Pro", 14, []int{11, 12}}, {"M3 Max", 14, []int{14, 16}},
		{"M4", 15, []int{8, 10}}, {"M4 Pro", 15, []int{12, 14}}, {"M4 Max", 15, []int{14, 16}},
		{"M5", 26, []int{10}}, {"M5 Pro", 26, []int{15, 18}}, {"M5 Max", 26, []int{18}},
	} {
		name := "Apple " + chip.name
		cards = append(cards, Graphics{Name: name, Vendor: "Google Inc. (Apple)",
			Renderer: "ANGLE (Apple, ANGLE Metal Renderer: " + name + ", Unspecified Version)",
			Family:   "macos-apple", GPUVendor: "apple", Architecture: "metal-3", cores: chip.cores, minOS: chip.os})
	}
	return cards
}

func windowsGraphics() []Graphics {
	var cards []Graphics
	for _, api := range []struct{ vendor, name, device, architecture string }{
		{"Intel", "Intel(R) UHD Graphics 630", "3E9B", "gen-9"},
		{"Intel", "Intel(R) UHD Graphics 730", "4692", "gen-12lp"},
		{"Intel", "Intel(R) UHD Graphics 770", "4680", "gen-12lp"},
		{"Intel", "Intel(R) Iris(R) Xe Graphics", "9A49", "gen-12lp"},
		{"Intel", "Intel(R) Arc(TM) Graphics", "7D55", "xe-lpg"},
		{"NVIDIA", "NVIDIA GeForce GTX 1650", "1F82", "turing"},
		{"NVIDIA", "NVIDIA GeForce RTX 2060", "1F08", "turing"},
		{"NVIDIA", "NVIDIA GeForce RTX 3060", "2503", "ampere"},
		{"NVIDIA", "NVIDIA GeForce RTX 3070", "2484", "ampere"},
		{"NVIDIA", "NVIDIA GeForce RTX 4060", "2882", "ada-lovelace"},
		{"NVIDIA", "NVIDIA GeForce RTX 4070", "2786", "ada-lovelace"},
		{"AMD", "AMD Radeon RX 6600", "73FF", "rdna-2"},
		{"AMD", "AMD Radeon RX 7600", "7480", "rdna-3"},
		{"AMD", "AMD Radeon 780M Graphics", "15BF", "rdna-3"},
	} {
		vendor := strings.ToLower(api.vendor)
		label := strings.NewReplacer("(R)", "", "(TM)", "").Replace(api.name)
		cards = append(cards, Graphics{Name: label, Vendor: "Google Inc. (" + api.vendor + ")",
			Renderer: fmt.Sprintf("ANGLE (%s, %s (0x0000%s) Direct3D11 vs_5_0 ps_5_0, D3D11)", api.vendor, api.name, api.device),
			Family:   "windows-" + vendor, GPUVendor: vendor, Architecture: api.architecture})
	}
	return cards
}

var gpuCatalog = map[string][]Graphics{
	"macos:arm64":    appleGraphics(),
	"macos:x86_64":   {{Name: "Intel Iris Plus", Vendor: "Google Inc. (Intel)", Renderer: "ANGLE (Intel Inc., Intel(R) Iris(TM) Plus Graphics OpenGL Engine, OpenGL 4.1)", Family: "macos-apple", GPUVendor: "intel", Architecture: "gen-9"}},
	"windows:x86_64": windowsGraphics(),
	"linux:x86_64": {
		{Name: "Intel UHD 630 · Mesa", Vendor: "Google Inc. (Intel)", Renderer: "ANGLE (Intel, Mesa Intel(R) UHD Graphics 630 (CFL GT2), OpenGL 4.6)", Family: "linux-mesa", GPUVendor: "intel", Architecture: "gen-9"},
		{Name: "Intel Iris Xe · Mesa", Vendor: "Google Inc. (Intel)", Renderer: "ANGLE (Intel, Mesa Intel(R) Xe Graphics (TGL GT2), OpenGL 4.6)", Family: "linux-mesa", GPUVendor: "intel", Architecture: "gen-12lp"},
	},
	"android:arm64": {
		{Name: "Mali-G715", Vendor: "ARM", Renderer: "Mali-G715", Family: "android-mali", GPUVendor: "arm", Architecture: "valhall"},
		{Name: "Adreno 740", Vendor: "Qualcomm", Renderer: "Adreno (TM) 740", Family: "android-adreno", GPUVendor: "qualcomm", Architecture: "adreno-7xx"},
	},
	"ios:arm64": {{Name: "Apple GPU", Vendor: "Apple Inc.", Renderer: "Apple GPU", Family: "ios-apple", GPUVendor: "apple", Architecture: "metal-3"}},
}
