package images

import (
	"image"
	"image/draw"
)

const frameGrid = 320

// ArtworkFrameCrop returns the interior of a contrasting four-sided display frame.
// An uncertain edge leaves the artwork at its original bounds.
func ArtworkFrameCrop(src image.Image) image.Rectangle {
	if src == nil {
		return image.Rectangle{}
	}
	bounds := src.Bounds()
	if min(bounds.Dx(), bounds.Dy()) < 256 {
		return bounds
	}
	small := resize(src, frameGrid, frameGrid)
	if opaque, ok := small.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		return bounds
	}
	gray := image.NewGray(small.Bounds())
	draw.Draw(gray, gray.Bounds(), small, small.Bounds().Min, draw.Src)
	top := frameEdgeLines(gray.Pix, 0, frameGrid, 1)
	bottom := frameEdgeLines(gray.Pix, (frameGrid-1)*frameGrid, -frameGrid, 1)
	left := frameEdgeLines(gray.Pix, 0, 1, frameGrid)
	right := frameEdgeLines(gray.Pix, frameGrid-1, -1, frameGrid)
	for polarity := uint8(1); polarity <= 2; polarity++ {
		t, b := pairedFrameInsets(top, bottom, polarity)
		l, r := pairedFrameInsets(left, right, polarity)
		if t > 0 && l > 0 {
			scale := func(inset, size int) int { return (inset*size + frameGrid - 1) / frameGrid }
			return image.Rect(bounds.Min.X+scale(l, bounds.Dx()), bounds.Min.Y+scale(t, bounds.Dy()),
				bounds.Max.X-scale(r, bounds.Dx()), bounds.Max.Y-scale(b, bounds.Dy()))
		}
	}
	return bounds
}

type frameLines [frameGrid * 29 / 100]uint8

func frameEdgeLines(pixels []byte, origin, inward, along int) frameLines {
	var lines frameLines
	for depth := 2; depth < len(lines); depth++ {
		bright, dark := 0, 0
		for pos := frameGrid / 5; pos < frameGrid-frameGrid/5; pos += 4 {
			i := origin + depth*inward + pos*along
			contrast := int(pixels[i-2*inward]) - int(pixels[i+2*inward])
			switch {
			case contrast >= 36:
				bright++
			case contrast <= -36:
				dark++
			}
		}
		// At least 41 of 48 samples must cross a contrasting edge in the same direction.
		switch {
		case bright >= 41:
			lines[depth] = 1
		case dark >= 41:
			lines[depth] = 2
		}
	}
	return lines
}

func pairedFrameInsets(a, b frameLines, polarity uint8) (int, int) {
	inside := func(lines frameLines, i int) int {
		// Step past the transition sampled two pixels on either side of the line.
		for i+1 < len(lines) && lines[i+1] == polarity {
			i++
		}
		return i + 2
	}
	for i, line := range a {
		if line != polarity {
			continue
		}
		for j, opposite := range b {
			if polarity == opposite && max(i, j)-min(i, j) <= max(4, max(i, j)*2/5) {
				return inside(a, i), inside(b, j)
			}
		}
	}
	return 0, 0
}
