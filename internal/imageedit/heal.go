package imageedit

import (
	"image"
	"math"
)

// healArea continues the surrounding gradient across a selection. When the
// perimeter matches a nearby patch, interpolate the color difference instead
// of the pixels themselves so fine texture and repeating details survive.
func healArea(img *image.NRGBA, r Region) {
	w, h := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	box := image.Rect(int(math.Floor(r.X*w+1e-8)), int(math.Floor(r.Y*h+1e-8)), int(math.Ceil((r.X+r.W)*w-1e-8)), int(math.Ceil((r.Y+r.H)*h-1e-8))).Intersect(img.Rect)
	if box.Empty() || box == img.Rect {
		return
	}
	dx, dy := box.Dx()+1, box.Dy()+1
	x0, y0, x1, y1 := box.Min.X-1, box.Min.Y-1, box.Max.X, box.Max.Y
	left, right, top, bottom := x0 >= img.Rect.Min.X, x1 < img.Rect.Max.X, y0 >= img.Rect.Min.Y, y1 < img.Rect.Max.Y
	shift := repairPatch(img, box)
	delta := shift.Y*img.Stride + shift.X*4
	for y := box.Min.Y; y < y1; y++ {
		fy := float64(y-y0) / float64(dy)
		for x := box.Min.X; x < x1; x++ {
			fx := float64(x-x0) / float64(dx)
			// Along a complete axis, linear interpolation exactly reconstructs a
			// planar ramp. Prefer the nearer pair of edges on narrow selections.
			vx, vy := float64(x-x0)*float64(x1-x), float64(y-y0)*float64(y1-y)
			across := vy / (vx + vy)
			switch {
			case !left && !right || ((!left || !right) && top && bottom):
				across = 0
			case !top && !bottom || ((!top || !bottom) && left && right):
				across = 1
			}
			if !left {
				fx = 1
			} else if !right {
				fx = 0
			}
			u := fy
			if !top {
				u = 1
			} else if !bottom {
				u = 0
			}
			weights := [4]float64{across * (1 - fx), across * fx, (1 - across) * (1 - u), (1 - across) * u}
			indices := [4]int{img.PixOffset(x0, y), img.PixOffset(x1, y), img.PixOffset(x, y0), img.PixOffset(x, y1)}
			i := img.PixOffset(x, y)
			for k := range 4 {
				v := 0.
				if delta != 0 {
					v = float64(img.Pix[i+delta+k])
				}
				for j, weight := range weights {
					if weight == 0 {
						continue
					}
					n := indices[j] + k
					value := float64(img.Pix[n])
					if delta != 0 {
						value -= float64(img.Pix[n+delta])
					}
					v += weight * value
				}
				img.Pix[i+k] = clampByte(v)
			}
		}
	}
}

// Only look outside the selection. A small perimeter sample bounds the cost
// independently of image size. Flat edges cannot identify a safe texture
// donor, so leave them to interpolation.
func repairPatch(img *image.NRGBA, box image.Rectangle) image.Point {
	border := box.Inset(-1).Intersect(img.Rect)
	offsets := make([]int, 0, 100)
	activity := 0
	edge := func(start, step image.Point, n int) {
		if !start.In(img.Rect) {
			return
		}
		for j := 0; j < n; j += max(1, (n+23)/24) {
			p := start.Add(step.Mul(j))
			a := img.PixOffset(p.X, p.Y)
			offsets = append(offsets, a)
			if j == 0 {
				continue
			}
			b := a - step.Y*img.Stride - step.X*4
			for k := range 4 {
				diff := int(img.Pix[a+k]) - int(img.Pix[b+k])
				activity += diff * diff
			}
		}
	}
	edge(image.Pt(box.Min.X, box.Min.Y-1), image.Pt(1, 0), box.Dx())
	edge(image.Pt(box.Min.X, box.Max.Y), image.Pt(1, 0), box.Dx())
	edge(image.Pt(box.Min.X-1, box.Min.Y), image.Pt(0, 1), box.Dy())
	edge(image.Pt(box.Max.X, box.Min.Y), image.Pt(0, 1), box.Dy())
	if len(offsets) < 4 || activity < 40*len(offsets) {
		return image.Point{}
	}
	best := min(activity*2/3, 4*18*18*len(offsets))
	var match image.Point
	try := func(p image.Point) {
		if !border.Add(p).In(img.Rect) {
			return
		}
		delta := p.Y*img.Stride + p.X*4
		score := 0
		for _, a := range offsets {
			for k := range 4 {
				d := int(img.Pix[a+k]) - int(img.Pix[a+delta+k])
				score += d * d
			}
			if score >= best {
				return
			}
		}
		best, match = score, p
	}
	for gap := 1; gap <= 48 && best != 0; gap++ {
		for _, sign := range []int{-1, 1} {
			for _, cross := range []int{0, -1, 1, -2, 2, -4, 4, -8, 8, -16, 16} {
				try(image.Pt(sign*(box.Dx()+gap), cross))
				try(image.Pt(cross, sign*(box.Dy()+gap)))
			}
		}
	}
	return match
}
