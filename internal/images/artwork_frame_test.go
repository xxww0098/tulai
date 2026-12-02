package images

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestArtworkFrameCrop(t *testing.T) {
	bounds := image.Rect(31, 18, 511, 658)
	interior := image.Rect(50, 49, 492, 627)
	for _, tc := range []struct {
		name       string
		frame, art color.Color
		rect       image.Rectangle
		wantCrop   bool
	}{
		{"light mat", color.Gray{192}, color.Gray{50}, interior, true},
		{"dark frame", color.Gray{22}, color.Gray{211}, interior, true},
		{"open at top", color.White, color.Black, image.Rect(50, bounds.Min.Y, 492, 627), false},
		{"off centre subject", color.White, color.Black, image.Rect(50, 49, 440, 627), false},
		{"transparent surround", color.Transparent, color.Black, interior, false},
		{"subtle variation", color.Gray{242}, color.Gray{223}, interior, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := image.NewNRGBA(bounds)
			draw.Draw(img, bounds, image.NewUniform(tc.frame), image.Point{}, draw.Src)
			draw.Draw(img, tc.rect, image.NewUniform(tc.art), image.Point{}, draw.Src)
			got := ArtworkFrameCrop(img)
			if tc.wantCrop {
				if !got.In(interior) || !interior.Inset(9).In(got) {
					t.Fatalf("cropped %v, want the inside edge of %v", got, interior)
				}
			} else if got != bounds {
				t.Fatalf("unexpected crop %v from %v", got, bounds)
			}
		})
	}
}
