package imageedit

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	xdraw "golang.org/x/image/draw"
)

// The edge mode deliberately follows connected background only, so a white
// detail enclosed by a colored object isn't lost with a white backdrop.
func edgeMatte(src *image.NRGBA, tolerance int) *image.Gray {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	mask := image.NewGray(image.Rect(0, 0, w, h))
	for i := range mask.Pix {
		mask.Pix[i] = 255
	}
	colors := [4]color.NRGBA{src.NRGBAAt(0, 0), src.NRGBAAt(w-1, 0), src.NRGBAAt(0, h-1), src.NRGBAAt(w-1, h-1)}
	limit := float64(10 + tolerance*2)
	var queue []int
	mark := func(x, y int) {
		i := y*w + x
		if mask.Pix[i] != 255 {
			return
		}
		c := src.NRGBAAt(x, y)
		best := 1e6
		for _, ref := range colors {
			r, g, b := float64(c.R)-float64(ref.R), float64(c.G)-float64(ref.G), float64(c.B)-float64(ref.B)
			best = min(best, r*r*.3+g*g*.59+b*b*.11)
		}
		if best > limit*limit {
			return
		}
		mask.Pix[i] = clampByte(254 * unit((math.Sqrt(best)/limit-.72)/.28))
		queue = append(queue, i)
	}
	for x := range w {
		mark(x, 0)
		mark(x, h-1)
	}
	for y := range h {
		mark(0, y)
		mark(w-1, y)
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		x, y := i%w, i/w
		if x > 0 {
			mark(x-1, y)
		}
		if x+1 < w {
			mark(x+1, y)
		}
		if y > 0 {
			mark(x, y-1)
		}
		if y+1 < h {
			mark(x, y+1)
		}
	}
	return mask
}

func replaceBackground(img *image.NRGBA, t *BatchTools) (*image.NRGBA, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if isOpaqueNRGBA(img) {
		var mask *image.Gray
		if t.Tolerance == 0 {
			mask, _ = foregroundMask(img)
		}
		if mask == nil {
			mask = edgeMatte(img, max(t.Tolerance, 12))
		}
		if mask.Rect != img.Rect {
			full := image.NewGray(img.Rect)
			xdraw.BiLinear.Scale(full, full.Rect, mask, mask.Rect, draw.Src, nil)
			mask = full
		}
		kept, removed := false, false
		for y := range h {
			for x, a := range mask.Pix[y*mask.Stride:][:w] {
				if a > 127 {
					kept = true
				} else {
					removed = true
				}
				img.Pix[img.Stride*y+4*x+3] = a
			}
		}
		if !kept || !removed {
			return nil, errors.New("未能分离主体，请调整背景容差或更换图片")
		}
	}
	if t.Background == "transparent" {
		return img, nil
	}
	var dst *image.NRGBA
	if t.Background == "image" || t.Background == "preset" {
		bg, err := backdropImage(t)
		if err != nil {
			return nil, err
		}
		bw, bh := bg.Rect.Dx(), bg.Rect.Dy()
		scale := min(float64(bw)/float64(w), float64(bh)/float64(h))
		cw, ch := max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
		dst = resizeImage(cropImage(bg, (bw-cw)/2, (bh-ch)/2, cw, ch), w, h)
	} else {
		dst = image.NewNRGBA(img.Bounds())
		fillNRGBA(dst, parseColor(t.Background, color.NRGBA{255, 255, 255, 255}))
	}
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst, nil
}

func eraseDetected(img *image.NRGBA, modes []string, hasManual bool) error {
	any := func(m string) bool { return slices.Contains(modes, m) }
	var boxes []Region
	if any("people") || any("passerby") {
		people, err := detectPeople(img, true)
		if err != nil {
			return err
		}
		largest := -1
		for i, p := range people {
			if largest < 0 || p.box.W*p.box.H > people[largest].box.W*people[largest].box.H {
				largest = i
			}
		}
		for i, p := range people {
			if any("people") || i != largest {
				boxes = append(boxes, p.box)
			}
		}
	}
	if any("watermark") || any("logo") || any("text") || any("document") {
		lines, err := recognizeText(img)
		if err != nil {
			return err
		}
		for _, l := range lines {
			b := l.region
			edge := b.X < .09 || b.Y < .1 || b.X+b.W > .91 || b.Y+b.H > .9
			if any("text") || (any("watermark") && edge) || (any("logo") && edge && b.W < .35) || (any("document") && b.H > .045 && b.Y > .1 && b.Y < .9) {
				boxes = append(boxes, b)
			}
		}
	}
	applied := false
	for _, b := range boxes {
		p := min(.012, b.H*.15)
		if b.W*b.H > .85 {
			continue
		}
		healArea(img, Region{b.X - p, b.Y - p, b.W + 2*p, b.H + 2*p})
		applied = true
	}
	if !applied && !hasManual {
		return errors.New("未识别到可消除的区域，请切换到手动框选")
	}
	return nil
}
