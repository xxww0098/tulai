package images

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"testing"
)

func benchWatermarkImage(w, h int, platform, styleFile string, seed uint64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(seed, 0x12345678))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			n := rng.Uint32()
			img.Pix[off+x*4] = uint8(60 + (x*100/max(1, w)) + int(n&0x07))
			img.Pix[off+x*4+1] = uint8(80 + (y*90/max(1, h)) + int((n>>8)&0x07))
			img.Pix[off+x*4+2] = uint8(110 + ((x+y)*60/max(1, w+h)) + int((n>>16)&0x07))
			img.Pix[off+x*4+3] = 255
		}
	}
	var st watermarkStyle
	found := false
	for _, s := range watermarkStyles {
		if s.platform == platform && s.file == styleFile {
			st = s
			found = true
			break
		}
	}
	if !found {
		return img
	}
	data, err := watermarkFiles.ReadFile("watermarks/" + st.file)
	if err != nil {
		panic(err)
	}
	tpl, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	scale := float64(min(w, h)) / float64(st.ref)
	tw, th := int(math.Round(float64(tpl.Bounds().Dx())*scale)), int(math.Round(float64(tpl.Bounds().Dy())*scale))
	mask := resize(tpl, tw, th)
	x, y := int(math.Round(float64(st.x)*scale)), int(math.Round(float64(st.y)*scale))
	if !st.topLeft {
		x, y = w-x-tw, h-y-th
	}
	for row := range th {
		for col := range tw {
			r, g, b, _ := mask.At(col, row).RGBA()
			added := float64(max(r, g, b)) / 257.0
			if added <= 0 {
				continue
			}
			alpha := added / 255.0
			c := img.NRGBAAt(x+col, y+row)
			mix := func(v uint8) uint8 { return uint8(math.Round(float64(v)*(1-alpha) + added)) }
			img.SetNRGBA(x+col, y+row, color.NRGBA{mix(c.R), mix(c.G), mix(c.B), 255})
		}
	}
	return img
}

func BenchmarkRemoveWatermarkDoubao2K(b *testing.B) {
	src := benchWatermarkImage(1536, 2048, "豆包", "doubao.png", 1)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := RemoveWatermark(ctx, src, "豆包"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRemoveWatermarkJimeng2K(b *testing.B) {
	src := benchWatermarkImage(1536, 2048, "即梦", "jimeng-label.png", 2)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := RemoveWatermark(ctx, src, "即梦"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRemoveWatermarkQwen2K(b *testing.B) {
	src := benchWatermarkImage(2048, 2048, "千问", "qwen.png", 3)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := RemoveWatermark(ctx, src, "千问"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWhiteSideCrop2K(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 2048, 2048))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(180, 120, 1860, 1920), image.NewUniform(color.RGBA{70, 90, 140, 255}), image.Point{}, draw.Src)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = WhiteSideCrop(img)
	}
}

func BenchmarkCatalogTileCrop2K(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 2048, 2048))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	for row := range 3 {
		for col := range 3 {
			x0 := 120 + col*620
			y0 := 120 + row*620
			draw.Draw(img, image.Rect(x0, y0, x0+500, y0+500), image.NewUniform(color.RGBA{50 + uint8(row*40), 110 + uint8(col*30), 160, 255}), image.Point{}, draw.Src)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = CatalogTileCrop(img)
	}
}
