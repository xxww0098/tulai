package images

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestWhiteSideCrop(t *testing.T) {
	bounds := image.Rect(5, 7, 105, 307)
	ink := image.NewUniform(color.NRGBA{60, 90, 140, 255})
	for _, tc := range []struct {
		name                     string
		left, right, top, bottom int
	}{
		{"both", 11, 23, 0, 0},
		{"left", 16, 0, 0, 0},
		{"right", 0, 17, 0, 0},
		{"landscape", 0, 0, 29, 31},
		{"bottom", 0, 0, 0, 17},
		{"edge to edge", 0, 0, 0, 0},
	} {
		img := image.NewNRGBA(bounds)
		draw.Draw(img, bounds, image.White, image.Point{}, draw.Src)
		art := image.Rect(bounds.Min.X+tc.left, bounds.Min.Y+tc.top, bounds.Max.X-tc.right, bounds.Max.Y-tc.bottom)
		draw.Draw(img, art, ink, image.Point{}, draw.Src)
		if got := WhiteSideCrop(img); got != art {
			t.Errorf("%s: got %v, want %v", tc.name, got, art)
		}
	}
	for _, background := range []color.Color{color.White, color.Gray{220}, color.Transparent} {
		img := image.NewNRGBA(bounds)
		draw.Draw(img, bounds, image.NewUniform(background), image.Point{}, draw.Src)
		draw.Draw(img, bounds.Inset(22), ink, image.Point{}, draw.Src)
		if got := WhiteSideCrop(img); got != bounds {
			t.Errorf("subject on %v background: %v", background, got)
		}
	}
	img := image.NewNRGBA(bounds)
	draw.Draw(img, bounds, image.White, image.Point{}, draw.Src)
	art := bounds
	art.Min.X += 25
	draw.Draw(img, art, ink, image.Point{}, draw.Src)
	img.Set(bounds.Min.X+8, bounds.Min.Y+1, color.Black)
	if got := WhiteSideCrop(img); got != bounds {
		t.Errorf("lost an isolated mark between sampled rows: %v", got)
	}
	for x := range bounds.Dx() {
		shade := color.Gray{uint8(255 - x)}
		draw.Draw(img, image.Rect(bounds.Min.X+x, bounds.Min.Y, bounds.Min.X+x+1, bounds.Max.Y), image.NewUniform(shade), image.Point{}, draw.Src)
	}
	if got := WhiteSideCrop(img); got != bounds {
		t.Errorf("cropped a gradual fade: %v", got)
	}
}

func TestCatalogTileCrop(t *testing.T) {
	img := image.NewNRGBA(image.Rect(10, 20, 250, 260))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	ink := image.NewUniform(color.NRGBA{40, 105, 145, 255})
	first := image.Rect(35, 55, 85, 115)
	for row := range 2 {
		for col := range 3 {
			draw.Draw(img, first.Add(image.Pt(65*col, 85*row)), ink, image.Point{}, draw.Src)
		}
	}
	if got := CatalogTileCrop(img); got != first {
		t.Fatalf("expected upper-left print %v, got %v", first, got)
	}
	img.Set(img.Bounds().Min.X, img.Bounds().Min.Y, color.Black)
	if got := CatalogTileCrop(img); got != first {
		t.Fatalf("a corner label hid the grid: %v", got)
	}
	draw.Draw(img, first, image.White, image.Point{}, draw.Src)
	if got := CatalogTileCrop(img); got != img.Bounds() {
		t.Fatalf("sparse shapes on white were mistaken for a catalog: %v", got)
	}
	draw.Draw(img, img.Bounds().Inset(20), ink, image.Point{}, draw.Src)
	if got := CatalogTileCrop(img); got != img.Bounds() {
		t.Fatalf("cropped an individual print: %v", got)
	}
}

func TestCatalogTileCropTwoPrints(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 240, 240))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	left, right := image.Rect(8, 40, 115, 200), image.Rect(125, 40, 232, 200)
	draw.Draw(img, left, image.Black, image.Point{}, draw.Src)
	draw.Draw(img, right, image.Black, image.Point{}, draw.Src)
	if got := CatalogTileCrop(img); got != left {
		t.Fatalf("got %v, want left print %v", got, left)
	}
	draw.Draw(img, right, image.White, image.Point{}, draw.Src)
	draw.Draw(img, right.Add(image.Pt(0, 20)), image.Black, image.Point{}, draw.Src)
	if got := CatalogTileCrop(img); got != img.Bounds() {
		t.Fatalf("two unaligned shapes were treated as prints: %v", got)
	}
}
