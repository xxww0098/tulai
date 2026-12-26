package imageedit

import (
	"fmt"
	"image"
	"math"
)

// CropBounds returns the source rectangle shown by the editor and sampled by
// export. Legacy pixel crops have no reference size and retain strict bounds.
func CropBounds(o Options, sw, sh int) (image.Rectangle, error) {
	n, err := Normalize(o)
	if err != nil {
		return image.Rectangle{}, err
	}
	return cropBounds(o, n, sw, sh)
}

func cropBounds(o Options, n Normalized, sw, sh int) (image.Rectangle, error) {
	if sw < 1 || sh < 1 || sw > MaxPixels/sh {
		return image.Rectangle{}, ErrImageTooLarge
	}
	w, h := n.CropWidth, n.CropHeight
	x, y := n.CropLeft, n.CropTop
	var ratio float64
	if n.ResizeMode == "cover" && n.ResizeWidth > 0 && n.ResizeHeight > 0 {
		ratio = float64(n.ResizeWidth) / float64(n.ResizeHeight)
	} else if n.CropRatio != "" {
		rw, rh, _ := parseRatio(n.CropRatio)
		ratio = rw / rh
	}
	if w > 0 && h > 0 && o.CropRefWidth > 0 && o.CropRefHeight > 0 && x >= 0 && y >= 0 && (o.CropRefWidth != sw || o.CropRefHeight != sh) {
		// Anchor at the same relative center, keeping the selected fraction of
		// the largest matching frame. A wide photo can safely follow a tall one.
		rw, rh := o.CropRefWidth, o.CropRefHeight
		if ratio == 0 {
			ratio = float64(w) / float64(h)
		}
		mw, mh := largestFrame(sw, sh, ratio)
		ow, oh := largestFrame(rw, rh, ratio)
		scale := min(1.0, float64(w)/float64(ow), float64(h)/float64(oh))
		cx := (float64(x) + float64(w)/2) * float64(sw) / float64(rw)
		cy := (float64(y) + float64(h)/2) * float64(sh) / float64(rh)
		w, h = max(1, int(math.Round(float64(mw)*scale))), max(1, int(math.Round(float64(mh)*scale)))
		x, y = max(0, int(math.Round(cx-float64(w)/2))), max(0, int(math.Round(cy-float64(h)/2)))
	} else if ratio > 0 && w == 0 && h == 0 {
		w, h = largestFrame(sw, sh, ratio)
	}
	if w == 0 {
		w = sw
	}
	if h == 0 {
		h = sh
	}
	if w > sw || h > sh {
		return image.Rectangle{}, fmt.Errorf("imageedit: crop %dx%d exceeds source %dx%d", w, h, sw, sh)
	}
	if x < 0 || y < 0 {
		x, y = cropOffset(sw, sh, w, h, n.CropPosition)
	}
	x, y = min(x, sw-w), min(y, sh-h)
	return image.Rect(x, y, x+w, y+h), nil
}

func largestFrame(w, h int, r float64) (int, int) {
	if float64(w)/float64(h) > r {
		return max(1, int(math.Round(float64(h)*r))), h
	}
	return w, max(1, int(math.Round(float64(w)/r)))
}

// outputSize describes the exported canvas, independently of the display
// limit of the interactive preview.
func outputSize(n Normalized, box image.Rectangle) (int, int, error) {
	w, h := box.Dx(), box.Dy()
	tw, th := n.ResizeWidth, n.ResizeHeight
	if n.ResizeMode == "cover" {
		if tw > 0 && th == 0 {
			th = max(1, int(math.Round(float64(h)*float64(tw)/float64(w))))
		}
		if th > 0 && tw == 0 {
			tw = max(1, int(math.Round(float64(w)*float64(th)/float64(h))))
		}
	}
	if n.Rotate == 90 || n.Rotate == 270 {
		w, h = h, w
		if n.ResizeMode == "cover" {
			tw, th = th, tw
		}
	}
	if n.ResizeMode == "inside" {
		tw, th = containedSize(w, h, tw, th)
	} else {
		if tw == 0 {
			tw = w
		}
		if th == 0 {
			th = h
		}
	}
	if tw < 1 || th < 1 || tw > 65535 || th > 65535 || tw > MaxPixels/th {
		return 0, 0, ErrImageTooLarge
	}
	return tw, th, nil
}
