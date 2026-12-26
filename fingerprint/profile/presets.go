package profile

import (
	"crypto/rand"
	"errors"
	"math/big"
	prng "math/rand/v2"
	"slices"
)

const (
	minSeed = 50000
	maxSeed = 1<<31 - 1
)

// Presets use CSS pixels for both screen and work area.
type display struct {
	width, height, top, bottom int
	dpr                        float64
	windowW, windowH           int
}

type hardware struct{ cores, memory int }

type desktop struct {
	hardware []hardware
	displays []display
}

var platforms = map[string]*desktop{
	"macos": {
		hardware: []hardware{{8, 4}, {8, 8}, {10, 4}, {10, 8}, {11, 8}, {12, 8}, {14, 8}, {15, 8}, {16, 8}, {18, 8}},
		displays: []display{
			{1280, 800, 25, 52, 2, 1220, 680}, {1352, 878, 37, 54, 2, 1280, 726}, {1440, 900, 25, 60, 2, 1366, 800}, {1470, 956, 37, 64, 2, 1380, 836}, {1512, 982, 37, 70, 2, 1440, 860},
			{1680, 1050, 25, 65, 2, 1440, 900}, {1710, 1112, 37, 68, 2, 1480, 920}, {1728, 1117, 37, 70, 2, 1512, 940},
			{1920, 1080, 25, 64, 1, 1520, 920}, {2048, 1280, 25, 68, 2, 1600, 980}, {2560, 1440, 25, 70, 2, 1680, 1020},
			{1496, 967, 37, 68, 2, 1360, 822}, {1600, 1000, 25, 60, 2, 1440, 840},
			{1800, 1169, 37, 72, 2, 1536, 948}, {1920, 1200, 25, 68, 2, 1600, 960},
			{2304, 1296, 25, 64, 2, 1600, 960}, {2560, 1440, 25, 64, 1, 1680, 1020}, {3008, 1692, 25, 72, 2, 1920, 1080},
		},
	},
	"windows": {
		hardware: []hardware{{4, 2}, {4, 4}, {4, 8}, {6, 4}, {6, 8}, {8, 4}, {8, 8}, {12, 8}, {16, 8}, {20, 8}, {24, 8}},
		displays: []display{
			{1600, 900, 0, 40, 1, 1366, 800}, {1680, 1050, 0, 48, 1, 1440, 900}, {1707, 960, 0, 48, 1.5, 1420, 840},
			{1920, 1080, 0, 40, 1, 1440, 900}, {1920, 1080, 0, 48, 1.25, 1536, 920}, {1920, 1080, 0, 48, 2, 1520, 920},
			{1920, 1200, 0, 48, 1, 1560, 960}, {2048, 1152, 0, 48, 1.25, 1600, 960}, {2560, 1440, 0, 48, 1, 1600, 960},
			{2560, 1600, 0, 48, 1.5, 1660, 1000},
			{1366, 768, 0, 40, 1, 1280, 680}, {1536, 864, 0, 48, 1.25, 1360, 770},
			{2048, 1152, 0, 48, 1.5, 1600, 960}, {2560, 1440, 0, 48, 1.5, 1680, 1020},
			{3840, 2160, 0, 48, 1, 1920, 1080},
		},
	},
	"linux": {
		hardware: []hardware{{4, 4}, {6, 4}, {8, 8}, {12, 8}, {16, 8}},
		displays: []display{
			{1440, 900, 27, 0, 1, 1366, 820}, {1600, 900, 27, 0, 1, 1380, 820}, {1680, 1050, 27, 0, 1, 1440, 880},
			{1920, 1080, 27, 0, 1, 1440, 900}, {1920, 1080, 32, 0, 2, 1500, 920}, {1920, 1200, 27, 0, 1, 1560, 960},
			{2560, 1440, 27, 0, 1, 1640, 980},
		},
	},
}

// A valid desktop is one combination supported by this host. Checking each
// field in isolation would also accept devices assembled from different OSes.
func (d *desktop) supports(id Identity) bool {
	if d == nil || !slices.Contains(d.hardware, hardware{id.HardwareConcurrency, id.DeviceMemory}) {
		return false
	}
	s := id.Screen
	return slices.ContainsFunc(d.displays, func(p display) bool {
		return s.Width == p.width && s.Height == p.height && s.DPR == p.dpr &&
			s.AvailTop == p.top && s.AvailBottom == p.bottom
	})
}

type geometry struct {
	w, h int
	dpr  float64
}

func generate(platform string, prefs Preferences, others []Identity) (Identity, error) {
	desktop := platforms[platform]
	if desktop == nil {
		return Identity{}, errors.New("不支持当前浏览器平台")
	}
	seeds := make(map[uint32]bool, len(others))
	windows := make(map[[2]int]bool, len(others))
	screens := make(map[geometry]int)
	devices := make(map[hardware]int)
	cores, memory := make(map[int]int), make(map[int]int)
	for _, id := range others {
		seeds[id.Seed] = true
		s := id.Screen
		windows[[2]int{s.WindowWidth, s.WindowHeight}] = true
		screens[geometry{s.Width, s.Height, s.DPR}]++
		devices[hardware{id.HardwareConcurrency, id.DeviceMemory}]++
		cores[id.HardwareConcurrency]++
		memory[id.DeviceMemory]++
	}
	var seed uint32
	for seed == 0 || seeds[seed] {
		n, err := rand.Int(rand.Reader, big.NewInt(maxSeed-minSeed+1))
		if err != nil {
			return Identity{}, err
		}
		seed = minSeed + uint32(n.Int64())
	}
	// Prefer an unused paired preset, using per-field counts to break ties.
	choices := desktop.hardware
	if len(systems) > 0 && systems[0].id == "" && systems[0].family == platform {
		choices = systems[0].hardware
	}
	device := leastUsed(choices, func(h hardware) int {
		return devices[h]*(2*len(others)+1) + cores[h.cores] + memory[h.memory]
	})
	// Automatic task windows need room for the providers' desktop editors.
	// Compact displays remain available as explicit compatibility presets.
	var candidates, fitting []display
	for _, d := range desktop.displays {
		if d.width < 1440 || d.height < 900 {
			continue
		}
		candidates = append(candidates, d)
		if d.width >= prefs.WindowWidth && d.height-d.top-d.bottom >= prefs.WindowHeight {
			fitting = append(fitting, d)
		}
	}
	if len(fitting) > 0 {
		candidates = fitting
	}
	d := leastUsed(candidates, func(d display) int { return screens[geometry{d.width, d.height, d.dpr}] })
	screen := Screen{Width: d.width, Height: d.height, AvailTop: d.top, AvailBottom: d.bottom, DPR: d.dpr,
		WindowWidth: d.windowW, WindowHeight: d.windowH}
	if err := placeWindow(&screen, windows); err != nil {
		return Identity{}, err
	}
	return Identity{Seed: seed, HardwareConcurrency: device.cores, DeviceMemory: device.memory, Screen: screen}, nil
}

// Visit every size in the preset window range at most once. Random retries
// alone could fail even when a valid unused size remained.
func placeWindow(s *Screen, windows map[[2]int]bool) error {
	workH := s.Height - s.AvailTop - s.AvailBottom
	minW, minH := max(1280, s.WindowWidth-64), max(748, s.WindowHeight-48)
	cols := min(s.Width, s.WindowWidth+64) - minW + 1
	rows := min(workH, s.WindowHeight+48) - minH + 1
	start := prng.IntN(cols * rows)
	for i := range cols * rows {
		cell := (start + i) % (cols * rows)
		w, h := minW+cell%cols, minH+cell/cols
		if windows[[2]int{w, h}] {
			continue
		}
		x := prng.IntN(s.Width - w + 1)
		y := s.AvailTop + prng.IntN(workH-h+1)
		s.WindowWidth, s.WindowHeight, s.WindowX, s.WindowY = w, h, x, y
		return nil
	}
	return errors.New("无法分配独立的浏览器窗口尺寸")
}

func leastUsed[T any](items []T, usage func(T) int) T {
	choice := items[0]
	low, ties := usage(choice), 1
	for _, item := range items[1:] {
		count := usage(item)
		if count < low {
			choice, low, ties = item, count, 1
		} else if count == low {
			ties++
			if prng.IntN(ties) == 0 {
				choice = item
			}
		}
	}
	return choice
}
