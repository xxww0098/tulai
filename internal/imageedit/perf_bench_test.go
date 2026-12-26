package imageedit

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"testing"

	"github.com/gen2brain/webp"
)

func benchNRGBA(w, h int, seed uint64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(seed, 0x243f6a88))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			v := rng.Uint32()
			img.Pix[off+x*4] = uint8((x*255/max(1, w) + int(v&0x1f)) & 0xff)
			img.Pix[off+x*4+1] = uint8((y*255/max(1, h) + int((v>>8)&0x1f)) & 0xff)
			img.Pix[off+x*4+2] = uint8(v >> 16)
			img.Pix[off+x*4+3] = 255
		}
	}
	return img
}

func BenchmarkAdjustTone2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 1)
	work := image.NewNRGBA(base.Bounds())
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		copy(work.Pix, base.Pix)
		adjustTone(work, 15, 20, -25)
	}
}

func BenchmarkBlurGaussian2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 2)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = blurImage(base, 1.5)
	}
}

func BenchmarkBlurBox2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 3)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = blurImage(base, 12)
	}
}

func BenchmarkSharpen2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 4)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = sharpenImage(base)
	}
}

func BenchmarkRotate90_2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 5)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = rotateImage(base, 90)
	}
}

func BenchmarkResize4KTo1080(b *testing.B) {
	base := benchNRGBA(3840, 2160, 6)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = resizeImage(base, 1920, 1080)
	}
}

func BenchmarkProcessFull2K(b *testing.B) {
	base := benchNRGBA(2048, 2048, 7)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, base, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	src := buf.Bytes()
	opts := Options{
		Format:       "jpeg",
		JPEGQuality:  85,
		CropRatio:    "4:3",
		Rotate:       90,
		ResizeWidth:  1200,
		ResizeHeight: 1200,
		ResizeMode:   "inside",
		Brightness:   12,
		Contrast:     15,
		Saturation:   -10,
		Sharpen:      true,
	}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Process(ctx, src, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWebPDecodeInspect(b *testing.B) {
	base := benchNRGBA(1024, 1024, 8)
	var buf bytes.Buffer
	if err := webp.Encode(&buf, base, webp.Options{Quality: 80, Method: 2}); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		meta, err := inspect(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := decodeSource(data, meta.format); err != nil {
			b.Fatal(err)
		}
	}
}
