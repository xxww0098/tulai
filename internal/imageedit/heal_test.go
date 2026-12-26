package imageedit

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
)

func TestBatchRepairLocalBackground(t *testing.T) {
	// Place a colored mark over a known background, so even a subtle seam,
	// copying the mark back or blurring regular texture is measurable.
	const w, h = 192, 128
	for _, tc := range []struct {
		name  string
		rect  image.Rectangle
		pixel func(int, int) color.NRGBA
	}{
		{"horizontalGradient", image.Rect(62, 26, 128, 58), func(x, y int) color.NRGBA { return color.NRGBA{uint8(20 + x), uint8(y), 100, 255} }},
		{"touchingEdge", image.Rect(0, 20, 68, 54), func(x, y int) color.NRGBA { return color.NRGBA{uint8(20 + x), uint8(y), 100, 255} }},
		{"texture", image.Rect(85, 44, 125, 70), func(x, y int) color.NRGBA {
			v := uint8(40 + 160*((x/6+y/4)%2))
			return color.NRGBA{v, v, 100, 255}
		}},
		{"smallCorner", image.Rect(0, 0, 9, 11), func(x, y int) color.NRGBA { return color.NRGBA{195, 205, 211, 255} }},
		{"longStrip", image.Rect(0, 64, w, 78), func(x, y int) color.NRGBA { return color.NRGBA{uint8(20 + x), uint8(y), 100, 255} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := image.NewNRGBA(image.Rect(0, 0, w, h))
			for y := range h {
				for x := range w {
					img.SetNRGBA(x, y, tc.pixel(x, y))
				}
			}
			box := tc.rect
			draw.Draw(img, box, image.NewUniform(color.NRGBA{255, 0, 222, 255}), image.Point{}, draw.Src)
			healArea(img, Region{X: float64(box.Min.X) / w, Y: float64(box.Min.Y) / h, W: float64(box.Dx()) / w, H: float64(box.Dy()) / h})
			maxDelta := 0.
			for y := range h {
				for x := range w {
					a, b := img.NRGBAAt(x, y), tc.pixel(x, y)
					if !image.Pt(x, y).In(box) && a != b {
						t.Fatalf("changed an unselected pixel at %d,%d", x, y)
					}
					maxDelta = max(maxDelta, math.Abs(float64(a.R)-float64(b.R)), math.Abs(float64(a.G)-float64(b.G)), math.Abs(float64(a.B)-float64(b.B)), math.Abs(float64(a.A)-float64(b.A)))
				}
			}
			if maxDelta > 1 {
				t.Fatalf("repair left a seam or missing texture (max channel delta %.1f)", maxDelta)
			}
		})
	}
}
