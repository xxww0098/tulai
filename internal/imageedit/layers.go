package imageedit

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
)

var typefaces sync.Map // font family -> *opentype.Font; rasterizers are per job.

func layerTypeface(family string) (*opentype.Font, error) {
	if family != "serif" && family != "bold" {
		family = "sans"
	}
	if f, ok := typefaces.Load(family); ok {
		return f.(*opentype.Font), nil
	}
	paths := []string{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc"}
	switch runtime.GOOS {
	case "darwin":
		paths = []string{"/System/Library/Fonts/STHeiti Light.ttc", "/System/Library/Fonts/Hiragino Sans GB.ttc", "/System/Library/Fonts/Supplemental/Arial Unicode.ttf"}
		if family == "serif" {
			paths = append([]string{"/System/Library/Fonts/Supplemental/Songti.ttc"}, paths...)
		}
		if family == "bold" {
			paths = append([]string{"/System/Library/Fonts/STHeiti Medium.ttc"}, paths...)
		}
	case "windows":
		paths = []string{`C:\Windows\Fonts\msyh.ttc`, `C:\Windows\Fonts\simsun.ttc`}
		if family == "serif" {
			paths[0], paths[1] = paths[1], paths[0]
		}
		if family == "bold" {
			paths = append([]string{`C:\Windows\Fonts\msyhbd.ttc`}, paths...)
		}
	default:
		if family == "serif" {
			paths = append([]string{"/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc"}, paths...)
		}
		if family == "bold" {
			paths = append([]string{"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc"}, paths...)
		}
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		c, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		f, err := c.Font(0)
		if err == nil {
			actual, _ := typefaces.LoadOrStore(family, f)
			return actual.(*opentype.Font), nil
		}
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	typefaces.Store(family, f)
	return f, nil
}

func textStamp(l Layer, width int) (*image.NRGBA, error) {
	f, err := layerTypeface(l.Font)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(l.Text, "\r", ""), "\n")
	if len(lines) > 24 {
		return nil, errors.New("文字图层最多 24 行")
	}
	for _, r := range l.Text {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if idx, _ := f.GlyphIndex(nil, r); idx == 0 {
			return nil, fmt.Errorf("本机字体不支持字符 %q，请更换字体或使用图片图层", r)
		}
	}
	measure := func(face font.Face) int {
		w := 1
		for _, line := range lines {
			w = max(w, font.MeasureString(face, line).Ceil())
		}
		return w
	}
	base, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 100, DPI: 72})
	if err != nil {
		return nil, err
	}
	size := math.Max(2, math.Min(400, float64(width)*100/float64(measure(base)+24)))
	base.Close()
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	pad := max(2, int(math.Ceil(size*.14)))
	lineHeight := max(face.Metrics().Height.Ceil(), int(size*1.22))
	w, h := measure(face)+pad*2, lineHeight*len(lines)+pad*2
	if w > 16000000/h {
		return nil, ErrImageTooLarge
	}
	stamp := image.NewNRGBA(image.Rect(0, 0, w, h))
	if l.Fill != "" {
		fillNRGBA(stamp, parseColor(l.Fill, color.NRGBA{}))
	}
	d := font.Drawer{Dst: stamp, Face: face}
	for i, line := range lines {
		x := (w - font.MeasureString(face, line).Ceil()) / 2
		y := pad + i*lineHeight + face.Metrics().Ascent.Ceil()
		if l.Stroke != "" {
			d.Src = image.NewUniform(parseColor(l.Stroke, color.NRGBA{A: 255}))
			radius := max(1, int(math.Round(size*.035)))
			for j := range 12 {
				angle := math.Pi * float64(j) / 6
				d.Dot = fixed.P(x+int(math.Round(math.Cos(angle)*float64(radius))), y+int(math.Round(math.Sin(angle)*float64(radius))))
				d.DrawString(line)
			}
		}
		d.Src = image.NewUniform(parseColor(l.Color, color.NRGBA{255, 255, 255, 255}))
		d.Dot = fixed.P(x, y)
		d.DrawString(line)
	}
	return stamp, nil
}

func readAsset(path string) (*image.NRGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取素材失败: %w", err)
	}
	img, _, err := LoadDecoded(data)
	return img, err
}

func layerStamp(l Layer, width int) (*image.NRGBA, error) {
	if l.Path != "" {
		return readAsset(l.Path)
	}
	if l.Sticker != "" {
		data, err := base64.StdEncoding.DecodeString(l.Sticker)
		if err != nil {
			return nil, errors.New("贴纸数据无效")
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 1024 || cfg.Height > 1024 {
			return nil, errors.New("贴纸尺寸无效")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return toNRGBA(img), nil
	}
	return textStamp(l, min(4096, max(384, width)))
}

func drawLayer(dst *image.NRGBA, l Layer, aspect *float64) error {
	if l.Opacity == 0 || (strings.TrimSpace(l.Text) == "" && l.Path == "" && l.Sticker == "") {
		return nil
	}
	w, h := float64(dst.Rect.Dx()), float64(dst.Rect.Dy())
	stamp, err := layerStamp(l, int(w*float64(l.Size)/100))
	if err != nil {
		return err
	}
	sw, sh := float64(stamp.Rect.Dx()), float64(stamp.Rect.Dy())
	if aspect != nil {
		*aspect = sw / sh
	}
	scale := min(w*float64(l.Size)/(100*sw), h/sh)
	if l.Opacity < 100 {
		for i := 3; i < len(stamp.Pix); i += 4 {
			stamp.Pix[i] = uint8((int(stamp.Pix[i])*l.Opacity + 50) / 100)
		}
	}
	s, c := math.Sincos(math.Pi * float64(l.Angle) / 180)
	s *= scale
	c *= scale
	place := func(cx, cy float64) {
		transform := f64.Aff3{c, -s, cx - (c*sw-s*sh)*.5, s, c, cy - (s*sw+c*sh)*.5}
		xdraw.BiLinear.Transform(dst, transform, stamp, stamp.Bounds(), draw.Over, nil)
	}
	if !l.Tile {
		place(l.X*w, l.Y*h)
		return nil
	}
	dx, dy := max(sw*scale*1.45, w/25), max((sh*.95+sw*.32)*scale, h/30)
	for j, y := 0, math.Mod(l.Y*h, dy)-dy; y < h+dy; y += dy {
		for x := math.Mod(l.X*w, dx) - dx*1.5 + float64(j%2)*.5*dx; x < w+dx; x += dx {
			place(x, y)
		}
		j++
	}
	return nil
}
