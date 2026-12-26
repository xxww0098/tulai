package dedup

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

func benchRGBA(w, h int, seed uint64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b9))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			v := rng.Uint32()
			img.Pix[off+x*4] = uint8((x*255/max(1, w) + int(v&0x3f)) & 0xff)
			img.Pix[off+x*4+1] = uint8((y*255/max(1, h) + int((v>>8)&0x3f)) & 0xff)
			img.Pix[off+x*4+2] = uint8(((x+y)*128/max(1, w+h) + int((v>>16)&0x3f)) & 0xff)
			img.Pix[off+x*4+3] = 255
		}
	}
	return img
}

func benchYCbCr(w, h int, seed uint64) *image.YCbCr {
	src := benchRGBA(w, h, seed)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 85}); err != nil {
		panic(err)
	}
	img, err := jpeg.Decode(&buf)
	if err != nil {
		panic(err)
	}
	return img.(*image.YCbCr)
}

func benchTexturedScene(w, h int, seed uint64) *image.RGBA {
	rng := rand.New(rand.NewPCG(seed, 0x51a7c3))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{215, 220, 225, 255}), image.Point{}, draw.Src)
	for range 120 {
		cw := 16 + rng.IntN(90)
		ch := 16 + rng.IntN(90)
		x := rng.IntN(max(1, w-cw))
		y := rng.IntN(max(1, h-ch))
		c := color.RGBA{
			R: uint8(rng.IntN(256)),
			G: uint8(rng.IntN(256)),
			B: uint8(rng.IntN(256)),
			A: 255,
		}
		draw.Draw(img, image.Rect(x, y, x+cw, y+ch), image.NewUniform(c), image.Point{}, draw.Src)
	}
	return img
}

func BenchmarkHashImage2K(b *testing.B) {
	rgba := benchRGBA(2048, 2048, 1)
	ycbcr := benchYCbCr(2048, 2048, 2)
	b.Run("RGBA", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = HashImage(rgba)
		}
	})
	b.Run("YCbCr", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = HashImage(ycbcr)
		}
	})
}

func BenchmarkHashFile2K(b *testing.B) {
	dir := b.TempDir()
	rgba := benchRGBA(2048, 2048, 3)
	jpgPath := filepath.Join(dir, "sample.jpg")
	pngPath := filepath.Join(dir, "sample.png")
	{
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: 85}); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(jpgPath, buf.Bytes(), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	{
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, rgba); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(pngPath, buf.Bytes(), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("JPEG_Default", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := hashFile(jpgPath, false); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("PNG_Default", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := hashFile(pngPath, false); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkGroupIntoPHash2000(b *testing.B) {
	rng := rand.New(rand.NewPCG(42, 99))
	sigs := make([]Signature, 2000)
	for i := range sigs {
		layout := make([]uint8, layoutLen)
		for j := range layout {
			layout[j] = uint8(rng.IntN(256))
		}
		sigs[i] = Signature{
			Path:   fmt.Sprintf("img_%04d.png", i),
			Width:  1024,
			Height: 1024,
			Bytes:  int64(100000 + i),
			Pixels: fmt.Sprintf("px_%04d", i),
			Hash:   rng.Uint64() & ((1 << 63) - 1),
			Layout: layout,
		}
	}
	opts := Options{MaxDistance: 12}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = GroupInto(sigs, opts)
	}
}

func BenchmarkGroupIntoVisual300(b *testing.B) {
	const count = 300
	sigs := make([]Signature, count)
	for i := range count {
		img := benchTexturedScene(96, 96, uint64(1000+i))
		sig := HashImage(img)
		sig.Path = fmt.Sprintf("v_%04d.png", i)
		sig.Width = 1024
		sig.Height = 1024
		sig.Bytes = int64(200000 + i)
		sig.Pixels = fmt.Sprintf("vpx_%04d", i)
		sigs[i] = sig
	}
	b.Run("Balanced", func(b *testing.B) {
		opts := Options{MaxDistance: 12, Visual: VisualBalanced}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = GroupInto(sigs, opts)
		}
	})
	b.Run("Strict", func(b *testing.B) {
		opts := Options{MaxDistance: 12, Visual: VisualStrict}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = GroupInto(sigs, opts)
		}
	})
}

func BenchmarkSceneFeatures(b *testing.B) {
	img := benchTexturedScene(1024, 1024, 7)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = sceneFeatures(img)
	}
}

func BenchmarkSceneScore(b *testing.B) {
	a := benchTexturedScene(900, 1200, 11)
	c := benchTexturedScene(900, 1200, 22)
	sigA := sceneFeatures(a)
	sigC := sceneFeatures(c)
	sub := a.SubImage(image.Rect(100, 120, 820, 1080)).(*image.RGBA)
	sigMatch := sceneFeatures(sub)

	b.Run("NonMatch", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = sceneScore(sigA, sigC)
		}
	})
	b.Run("Match", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = sceneScore(sigA, sigMatch)
		}
	})
}
