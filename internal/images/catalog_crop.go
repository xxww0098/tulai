package images

import "image"

// CatalogTileCrop selects one of the largest repeated rectangular prints on a white product sheet.
func CatalogTileCrop(img image.Image) image.Rectangle {
	b := img.Bounds()
	if min(b.Dx(), b.Dy()) < 96 {
		return b
	}
	if opaque, ok := img.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		return b
	}
	long := max(b.Dx(), b.Dy())
	scale := min(384, long)
	w, h := b.Dx()*scale/long, b.Dy()*scale/long
	if min(w, h) < 24 {
		return b
	}
	// A blank sentinel around the grid keeps the four-neighbour flood fill within bounds.
	stride := w + 2
	ink := make([]bool, (h+2)*stride)
	at := makeRGBAAccessor(img)
	bw, bh := b.Dx(), b.Dy()
	for y := range h {
		sy := b.Min.Y + (2*y+1)*bh/(2*h)
		rowOff := (y+1)*stride + 1
		for x := range w {
			sx := b.Min.X + (2*x+1)*bw/(2*w)
			r, g, blue, a := at(sx, sy)
			ink[rowOff+x] = a == 65535 && min(r, g, blue) < 223*257
		}
	}
	var tiles []image.Rectangle
	var stack []int
	coverage := 0
	for pos, painted := range ink {
		if !painted {
			continue
		}
		box := image.Rect(pos%stride-1, pos/stride-1, pos%stride, pos/stride)
		ink[pos] = false
		stack = append(stack[:0], pos)
		count := 0
		for len(stack) > 0 {
			k := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := k%stride-1, k/stride-1
			box = box.Union(image.Rect(x, y, x+1, y+1))
			count++
			for _, next := range [...]int{k - 1, k + 1, k - stride, k + stride} {
				if ink[next] {
					ink[next] = false
					stack = append(stack, next)
				}
			}
		}
		area := box.Dx() * box.Dy()
		if area*100 > w*h*38 {
			return b // A single continuous scene occupies the sheet.
		}
		if box.Min.X > 0 && box.Min.Y > 0 && box.Max.X < w && box.Max.Y < h &&
			box.Dx()*24 >= w && box.Dy()*24 >= h && area*450 >= w*h && count*100 >= 84*area {
			tiles = append(tiles, box)
			coverage += area
		}
	}
	pair := false
	if len(tiles) == 2 && coverage*100 >= w*h*45 {
		a, b := tiles[0], tiles[1]
		aligned := func(i, j int) bool { return i >= j-3 && i <= j+3 }
		row := aligned(a.Min.Y, b.Min.Y) && aligned(a.Max.Y, b.Max.Y)
		column := aligned(a.Min.X, b.Min.X) && aligned(a.Max.X, b.Max.X)
		pair = !a.Overlaps(b) && (row || column)
	}
	if (!pair && len(tiles) < 6) || coverage*100 < w*h*19 {
		return b
	}
	var repeated []image.Rectangle
	largest := 0
	for _, tile := range tiles {
		peers := 0
		for _, other := range tiles {
			if max(tile.Dx(), other.Dx())-min(tile.Dx(), other.Dx()) <= max(2, tile.Dx()*8/100) &&
				max(tile.Dy(), other.Dy())-min(tile.Dy(), other.Dy()) <= max(2, tile.Dy()*8/100) {
				peers++
			}
		}
		if peers >= 3 || (pair && peers == 2) {
			repeated = append(repeated, tile)
			largest = max(largest, tile.Dx()*tile.Dy())
		}
	}
	var chosen image.Rectangle
	firstRow := h
	for _, tile := range repeated {
		if tile.Dx()*tile.Dy()*100 < largest*92 || tile.Min.Y > firstRow+3 {
			continue
		}
		firstRow = min(firstRow, tile.Min.Y)
		if chosen.Empty() || chosen.Min.Y > firstRow+3 || tile.Min.X < chosen.Min.X {
			chosen = tile
		}
	}
	if chosen.Empty() {
		return b
	}
	return image.Rect(b.Min.X+(2*chosen.Min.X+1)*b.Dx()/(2*w), b.Min.Y+(2*chosen.Min.Y+1)*b.Dy()/(2*h),
		b.Min.X+(2*chosen.Max.X-1)*b.Dx()/(2*w)+1, b.Min.Y+(2*chosen.Max.Y-1)*b.Dy()/(2*h)+1)
}
