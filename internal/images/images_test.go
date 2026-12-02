package images

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/gen2brain/webp"
)

func TestAcceptGeneratedRejectsIconSizedPNG(t *testing.T) {
	icon := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for i := range icon.Pix {
		icon.Pix[i] = byte(i)
	}
	var small bytes.Buffer
	if err := png.Encode(&small, icon); err != nil {
		t.Fatal(err)
	}
	if AcceptGenerated(small.Bytes()) {
		t.Fatalf("24px icon png (%d bytes) must not count as a result", small.Len())
	}
	const n = 128
	photo := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			photo.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x * y), A: 255})
		}
	}
	var big bytes.Buffer
	if err := png.Encode(&big, photo); err != nil {
		t.Fatal(err)
	}
	if !AcceptGenerated(big.Bytes()) {
		t.Fatalf("128px noisy png (%d bytes) should be a result", big.Len())
	}
}

func TestIsValidImageBytes(t *testing.T) {
	for _, tt := range []struct {
		name string
		data []byte
		want bool
	}{
		{"empty", nil, false},
		{"text", []byte("not an image"), false},
		{"short RIFF", []byte("RIFF00"), false},
		{"RIFF header", []byte("RIFF0000"), false},
		{"truncated WEBP", []byte("RIFF0000WEB"), false},
		{"other RIFF", []byte("RIFF0000WAVE"), false},
		{"WEBP", []byte("RIFF0000WEBP"), true},
		{"PNG", []byte("\x89PNG\r\n\x1a\n"), true},
		{"JPEG", []byte{0xff, 0xd8, 0xff}, true},
		{"GIF", []byte("GIF89a"), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsValidImageBytes(tt.data); got != tt.want {
				t.Fatalf("IsValidImageBytes(%q) = %v, want %v", tt.data, got, tt.want)
			}
		})
	}
}

func TestDecodeLosslessWebPPreservesStraightAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{91, 183, 22, 7})
	src.SetNRGBA(1, 0, color.NRGBA{21, 75, 189, 255})
	var buf bytes.Buffer
	if err := webp.Encode(&buf, src, webp.Options{Lossless: true, Exact: true}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if !IsStaticWebP(data) {
		t.Fatal("lossless still identified as animation")
	}
	if _, _, err := Decode(data[:len(data)-1]); err == nil {
		t.Fatal("accepted truncated WebP")
	}
	got, format, err := Decode(data)
	if err != nil || format != "webp" {
		t.Fatalf("decode = %q, %v", format, err)
	}
	for x := 0; x < 2; x++ {
		if pixel := color.NRGBAModel.Convert(got.At(x, 0)); pixel != src.NRGBAAt(x, 0) {
			t.Errorf("pixel %d = %v, want %v", x, pixel, src.NRGBAAt(x, 0))
		}
	}
}

func TestDecodeAnimatedWebPFirstFrame(t *testing.T) {
	first := image.NewRGBA(image.Rect(0, 0, 16, 16))
	second := image.NewRGBA(first.Bounds())
	draw.Draw(first, first.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(second, second.Bounds(), image.Black, image.Point{}, draw.Src)
	var buf bytes.Buffer
	err := webp.EncodeAll(&buf, &webp.WEBP{Image: []image.Image{first, second}, Delay: []int{100, 100}}, webp.Options{Lossless: true})
	if err != nil {
		t.Fatal(err)
	}
	if IsStaticWebP(buf.Bytes()) {
		t.Fatal("animation identified as a still")
	}
	got, _, err := Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if pixel := color.RGBAModel.Convert(got.At(0, 0)); pixel != first.RGBAAt(0, 0) {
		t.Errorf("first frame pixel = %v, want %v", pixel, first.RGBAAt(0, 0))
	}
}
