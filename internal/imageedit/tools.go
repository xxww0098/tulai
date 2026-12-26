package imageedit

import (
	"errors"
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// BatchTools travels with a recipe. Coordinates are fractions of the final
// canvas, so one placement works on images of different sizes and orientations.
// Callers publish a fresh value on each edit and never mutate a running job.
type BatchTools struct {
	Tuning     map[string]int `json:"tuning"`
	Filter     string         `json:"filter,omitempty"`
	Strength   int            `json:"strength,omitempty"`
	Enhance    string         `json:"enhance,omitempty"`
	Background string         `json:"background,omitempty"`
	Backdrop   string         `json:"backdrop,omitempty"`
	Tolerance  int            `json:"tolerance,omitempty"`
	PadColor   string         `json:"padColor,omitempty"`
	Layers     []Layer        `json:"layers"`
	AutoErase  []string       `json:"autoErase"`
	Erase      []Region       `json:"erase"`
	Compress   string         `json:"compress,omitempty"`
	TargetKB   int            `json:"targetKb,omitempty"`
	Rename     bool           `json:"rename,omitempty"`
	Prefix     string         `json:"prefix,omitempty"`
	Start      int            `json:"start,omitempty"`
	Digits     int            `json:"digits,omitempty"`
}

type Region struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Layer is either an imported picture, a rasterized library sticker or text.
// X and Y locate its center. Size is a percentage of the canvas width.
type Layer struct {
	Kind    string  `json:"kind"`
	Text    string  `json:"text,omitempty"`
	Path    string  `json:"path,omitempty"`
	Sticker string  `json:"sticker,omitempty"`
	Font    string  `json:"font,omitempty"`
	Color   string  `json:"color,omitempty"`
	Stroke  string  `json:"stroke,omitempty"`
	Fill    string  `json:"fill,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Size    int     `json:"size"`
	Opacity int     `json:"opacity"`
	Angle   int     `json:"angle"`
	Tile    bool    `json:"tile,omitempty"`
}

func (t *BatchTools) Active() bool {
	return t != nil && (t.Filter != "" || t.Enhance != "" || t.Background != "" || t.PadColor != "" ||
		len(t.Tuning) > 0 || len(t.Layers) > 0 || len(t.AutoErase) > 0 || len(t.Erase) > 0 || t.Compress != "" || t.Rename)
}

func (t *BatchTools) Validate() error {
	if t == nil {
		return nil
	}
	if len(t.Layers) > 32 || len(t.Erase) > 128 || len(t.Tuning) > 150 {
		return errors.New("超出批处理图层或选区上限")
	}
	for k, v := range t.Tuning {
		if len(k) > 64 || v < -100 || v > 100 {
			return fmt.Errorf("调节数值无效 %q", k)
		}
	}
	if t.Strength < 0 || t.Strength > 100 || t.Tolerance < 0 || t.Tolerance > 100 {
		return errors.New("强度应在 0 到 100 之间")
	}
	if t.Filter != "" {
		if _, ok := filterStyles[t.Filter]; !ok {
			return errors.New("无法识别的滤镜")
		}
	}
	if err := t.validateBackground(); err != nil {
		return err
	}
	if len(t.AutoErase) > 6 {
		return errors.New("消除模式过多")
	}
	for _, m := range t.AutoErase {
		switch m {
		case "text", "logo", "watermark", "document", "people", "passerby":
		default:
			return errors.New("未知的消除模式")
		}
	}
	switch t.Enhance {
	case "", "hd", "ultra", "repair", "night", "text", "portrait":
	default:
		return errors.New("未知的清晰度模式")
	}
	switch t.Compress {
	case "", "small", "clear":
	case "limit":
		if t.TargetKB < 1 || t.TargetKB > 1024*512 {
			return errors.New("文件大小应在 1 KB 到 512 MB 之间")
		}
	default:
		return errors.New("未知的压缩方式")
	}
	if t.Rename && (t.Start < 0 || t.Start > 999999999 || t.Digits < 0 || t.Digits > 12 ||
		len(t.Prefix) > 180 || strings.ContainsAny(t.Prefix, "/\\:*?\"<>|\x00\r\n")) {
		return errors.New("请输入有效的名称前缀和起始序列号")
	}
	for _, r := range t.Erase {
		if !(r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 && r.X+r.W <= 1.000001 && r.Y+r.H <= 1.000001) || r.W*r.H > 0.9 {
			return errors.New("消除区域过大或超出画布")
		}
	}
	for _, l := range t.Layers {
		if l.Kind != "text" && l.Kind != "watermark" && l.Kind != "sticker" {
			return errors.New("未知图层类型")
		}
		if !(l.X >= 0 && l.X <= 1 && l.Y >= 0 && l.Y <= 1) || l.Size < 1 || l.Size > 100 ||
			l.Opacity < 0 || l.Opacity > 100 || l.Angle < -180 || l.Angle > 180 ||
			len(l.Text) > 2048 || len(l.Sticker) > 128*1024 || len(l.Path) > 4096 {
			return errors.New("图层内容、位置或大小无效")
		}
	}
	return nil
}

func parseColor(s string, fallback color.NRGBA) color.NRGBA {
	if s == "transparent" {
		return color.NRGBA{}
	}
	s = strings.TrimPrefix(s, "#")
	v, err := strconv.ParseUint(s, 16, 24)
	if err != nil || len(s) != 6 {
		return fallback
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func unit(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// Without returns a new recipe with only the requested tool removed. History
// entries and jobs may still be reading the original slices and tuning map.
func (t *BatchTools) Without(id string) *BatchTools {
	if t == nil {
		return nil
	}
	next := *t
	switch id {
	case "enhance":
		next.Enhance = ""
	case "erase":
		next.Erase = nil
		next.AutoErase = nil
	case "background":
		next.Background, next.Backdrop, next.Tolerance = "", "", 0
	case "crop":
		next.PadColor = ""
	case "filter":
		next.Filter, next.Strength = "", 0
	case "text", "watermark", "sticker":
		next.Layers = slices.DeleteFunc(slices.Clone(t.Layers), func(l Layer) bool { return l.Kind == id })
	case "compress":
		next.Compress, next.TargetKB = "", 0
	case "rename":
		next.Rename, next.Prefix, next.Start, next.Digits = false, "", 0, 0
	case "light", "color", "detail", "reshape", "skin", "eyes", "teeth", "body":
		next.Tuning = maps.Clone(t.Tuning)
		maps.DeleteFunc(next.Tuning, func(k string, _ int) bool { return tuningTool(k) == id })
	}
	if !next.Active() {
		return nil
	}
	return &next
}

func tuningTool(key string) string {
	if kind, _, ok := strings.Cut(key, ":"); ok {
		switch kind {
		case "skin", "eyes", "teeth", "body":
			return kind
		}
		return "reshape"
	}
	switch key {
	case "fillLight", "exposure", "glow", "highlights", "shadows", "atmosphere", "fade", "dehaze":
		return "light"
	case "sharpness", "clarity", "vignette", "grain", "fringe":
		return "detail"
	}
	return "color"
}
