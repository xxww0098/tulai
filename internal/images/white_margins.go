package images

import (
	"image"
	"image/color"
)

// WhiteSideCrop returns the artwork bounds when an opaque white strip meets
// a straight, contrasting edge spanning the height or width of the image.
func WhiteSideCrop(img image.Image) image.Rectangle {
	b := img.Bounds()
	if b.Dx() < 16 || b.Dy() < 16 {
		return b
	}
	b.Min.X += whiteSideWidth(img, b.Min.X, 1, false)
	b.Max.X -= whiteSideWidth(img, b.Max.X-1, -1, false)
	b.Min.Y += whiteSideWidth(img, b.Min.Y, 1, true)
	b.Max.Y -= whiteSideWidth(img, b.Max.Y-1, -1, true)
	if b.Empty() {
		return img.Bounds()
	}
	return b
}

func makeRGBAAccessor(img image.Image) func(x, y int) (r, g, b, a uint32) {
	switch s := img.(type) {
	case *image.RGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			i := (y-s.Rect.Min.Y)*s.Stride + (x-s.Rect.Min.X)*4
			return uint32(s.Pix[i]) * 257, uint32(s.Pix[i+1]) * 257, uint32(s.Pix[i+2]) * 257, uint32(s.Pix[i+3]) * 257
		}
	case *image.NRGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			i := (y-s.Rect.Min.Y)*s.Stride + (x-s.Rect.Min.X)*4
			a := uint32(s.Pix[i+3])
			if a == 255 {
				return uint32(s.Pix[i]) * 257, uint32(s.Pix[i+1]) * 257, uint32(s.Pix[i+2]) * 257, 0xffff
			}
			return uint32(s.Pix[i]) * a * 257 / 255, uint32(s.Pix[i+1]) * a * 257 / 255, uint32(s.Pix[i+2]) * a * 257 / 255, a * 257
		}
	case *image.YCbCr:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			yi := s.YOffset(x, y)
			ci := s.COffset(x, y)
			r, g, b := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
			return uint32(r) * 257, uint32(g) * 257, uint32(b) * 257, 0xffff
		}
	default:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			return img.At(x, y).RGBA()
		}
	}
}

func whiteSideWidth(img image.Image, edge, step int, horizontal bool) int {
	b := img.Bounds()
	depth, start, span := b.Dx(), b.Min.Y, b.Dy()
	rawAt := makeRGBAAccessor(img)
	at := rawAt
	if horizontal {
		depth, start, span = b.Dy(), b.Min.X, b.Dx()
		at = func(y, x int) (uint32, uint32, uint32, uint32) { return rawAt(x, y) }
	}
	samples := min(96, span)
	limit := depth / 2
	width := 0
	for ; width < limit; width++ {
		white := 0
		for i := 0; i < samples; i++ {
			pos := start + i*(span-1)/(samples-1)
			r, g, bl, a := at(edge+step*width, pos)
			if a == 0xffff && min(r, g, bl) >= 245*257 && max(r, g, bl)-min(r, g, bl) <= 10*257 {
				white++
			}
		}
		if white*100 < samples*95 {
			break
		}
	}
	if width < 3 || width == limit {
		return 0
	}

	// A white product background or a gradual fade has no such seam at
	// both ends and throughout the height. Allow a few JPEG transition pixels.
	var firstContrast [9]int
	contrasting := 0
	for i := 0; i < samples; i++ {
		pos := start + i*(span-1)/(samples-1)
		found := false
		for offset := 0; offset < min(len(firstContrast), depth-width); offset++ {
			r, g, bl, a := at(edge+step*(width+offset), pos)
			if a == 0xffff && min(r, g, bl) < 225*257 {
				firstContrast[offset]++
				found = true
				break
			}
		}
		if found {
			contrasting++
		} else if i == 0 || i == samples-1 {
			return 0
		}
	}
	if contrasting*100 < samples*90 {
		return 0
	}
	seen := 0
	for offset, count := range firstContrast {
		seen += count
		if seen*2 >= samples {
			width += offset
			break
		}
	}

	// Check every pixel before discarding the strip, including small marks
	// between sampled rows. Mild JPEG ringing at the seam is harmless.
	_, subsampled := img.(*image.YCbCr)
	for dx := 0; dx < width; dx++ {
		for pos := start; pos < start+span; pos++ {
			r, g, bl, a := at(edge+step*dx, pos)
			lower, spread := min(r, g, bl), max(r, g, bl)-min(r, g, bl)
			if subsampled && width-dx <= len(firstContrast) {
				if lower >= 225*257 && spread <= 27*257 || width-dx <= 2 && lower >= 190*257 && spread <= 65*257 {
					continue
				}
			}
			if a != 0xffff || lower < 231*257 || spread > 20*257 {
				if dx >= 3 && width-dx <= len(firstContrast) {
					return dx
				}
				return 0
			}
		}
	}
	return width
}
