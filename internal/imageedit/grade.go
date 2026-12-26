package imageedit

import (
	"image"
	"math"
	"strconv"
)

// Styles are independent of manual controls. Applying another style never
// changes the user's sliders. Values are contrast, saturation, exposure,
// warmth, tint, black lift and vignette.
type filterStyle struct{ contrast, sat, gain, warm, tint, fade, shade float64 }

var filterStyles = map[string]filterStyle{
	"自然": {1.04, 1.07, 1.02, 0, 0, 0, 0}, "黑白色": {1.16, 0, 1, 0, 0, 0, 0}, "通透": {1.14, 1.08, 1.04, -4, 0, 0, 0},
	"小美好": {.94, .88, 1.08, 8, 4, 5, 0}, "小森林": {1.06, 1.09, .97, -4, -8, 4, .18}, "橘粉": {.97, 1.1, 1.04, 14, 7, 4, 0},
	"暖食": {1.12, 1.24, 1.05, 12, 0, 0, 0}, "蜜桃": {.96, 1.08, 1.08, 9, 5, 5, 0}, "清茶": {1.06, .88, 1.03, 2, -5, 0, .09},
	"柔光": {.84, .84, 1.09, 5, 2, 6, 0}, "奶油": {.92, .79, 1.06, 13, 1, 8, 0}, "冷白": {1.02, .8, 1.09, -9, 0, 0, 0},
	"高光": {1.22, .94, 1.06, 0, 0, 0, .12}, "沉静": {1.14, .72, .92, -8, 0, 5, .25}, "雾蓝": {.88, .8, 1, -18, 0, 10, 0},
	"LOMO": {1.32, 1.35, 1.02, 2, -7, 8, .58}, "浓郁": {1.23, 1.44, 1, 8, 0, 0, .22}, "漏光": {1.12, 1.07, 1.04, 22, 7, 9, .19},
	"青橙": {1.18, 1.05, .98, -5, -4, 5, .27}, "胶片": {1.08, .86, .98, 7, -3, 14, .2}, "夜幕": {1.22, .74, .86, -12, 3, 6, .37},
	"朱砂": {1.2, 1.28, .97, 20, 10, 0, .15}, "青瓷": {1.03, .85, 1.02, -8, -9, 5, .14}, "墨色": {1.28, .14, 1, -3, 0, 2, .19},
	"棕褐": {1.06, .2, 1, 27, 1, 8, .22}, "铅灰": {1.12, .2, .88, -12, 0, 14, .1}, "琥珀": {1.08, 1.15, .95, 24, 3, 9, .13},
	"负片": {1.16, .82, 1.02, -6, 5, 8, .22}, "晴空": {1.14, 1.22, 1.04, -10, -4, 0, .05}, "日落": {1.04, 1.23, 1.02, 22, 4, 9, .12},
	"摩登": {1.26, .87, 1, -4, 5, 2, .17}, "都市": {1.15, .73, 1.01, -6, -3, 1, .05}, "霓虹": {1.23, 1.37, .97, -10, 10, 0, .21},
}

var hueStops = [...]float64{0, 30, 60, 120, 221, 284, 360}

type hslShift struct{ h, s, l float64 }

func hslAdjust(r, g, b float64, changes [6]hslShift) (float64, float64, float64) {
	hi, lo := max(r, g, b), min(r, g, b)
	chroma := hi - lo
	if chroma < 1 {
		return r, g, b
	}
	h := 0.0
	switch hi {
	case r:
		h = (g - b) / chroma
	case g:
		h = (b-r)/chroma + 2
	case b:
		h = (r-g)/chroma + 4
	}
	if h < 0 {
		h += 6
	}
	h *= 60
	k := 0
	for k < 5 && h >= hueStops[k+1] {
		k++
	}
	f := (h - hueStops[k]) / (hueStops[k+1] - hueStops[k])
	a, c := changes[k], changes[(k+1)%6]
	hue := h + (a.h*(1-f)+c.h*f)*45
	sat := a.s*(1-f) + c.s*f
	light := a.l*(1-f) + c.l*f
	if hue == h && sat == 0 && light == 0 {
		return r, g, b
	}
	mid := (hi + lo) / 2
	oldMax := max(1., 255-math.Abs(2*mid-255))
	mid = 255 * unit((mid+light*min(120., chroma))/255)
	chroma = (255 - math.Abs(2*mid-255)) * unit(chroma/oldMax*(1+sat))
	h = math.Mod(hue+360, 360) / 60
	x := chroma * (1 - math.Abs(math.Mod(h, 2)-1))
	d := mid - chroma/2
	switch int(h) {
	case 0:
		return d + chroma, d + x, d
	case 1:
		return d + x, d + chroma, d
	case 2:
		return d, d + chroma, d + x
	case 3:
		return d, d + x, d + chroma
	case 4:
		return d + x, d, d + chroma
	default:
		return d + chroma, d, d + x
	}
}

func grade(img *image.NRGBA, t *BatchTools) {
	m := t.Tuning
	v := func(key string) float64 { return float64(m[key]) * .01 }
	light, exposure := v("fillLight"), math.Exp2(2*v("exposure"))
	glow, whites, blacks := v("glow"), v("highlights"), v("shadows")
	atmosphere, fade, haze := v("atmosphere"), v("fade"), v("dehaze")
	warm, tint := v("temperature")*44, v("tint")*32
	shade, grain, fringe := v("vignette"), v("grain"), v("fringe")
	sharp, clarity := v("sharpness"), v("clarity")
	switch t.Enhance {
	case "hd":
		sharp += .52
		clarity += .16
	case "ultra":
		sharp += .86
		clarity += .32
		haze += .08
	case "repair":
		sharp += .36
		clarity += .18
		haze += .15
		light += .21
	case "night":
		light += .57
		sharp += .25
		exposure *= 1.18
	case "text":
		sharp += .72
		haze += .5
	case "portrait":
		clarity -= .24
		sharp += .24
		light += .19
	}
	var shifts [6]hslShift
	hasHSL := false
	for i := range shifts {
		k := strconv.Itoa(i)
		shifts[i] = hslShift{v("hue" + k), v("sat" + k), v("lum" + k)}
		hasHSL = hasHSL || shifts[i] != (hslShift{})
	}
	splitColors := [6][3]float64{{1, -.5, -.5}, {1, .15, -.7}, {.68, .72, -.86}, {-.65, 1, -.55}, {-.52, -.22, 1}, {.45, -.58, 1}}
	hi, lo := splitColors[clampInt(m["highlightColor"], 0, 5)], splitColors[clampInt(m["shadowColor"], 0, 5)]
	hs, ls := v("highlightSat")*85, v("shadowSat")*85
	style := filterStyles[t.Filter]
	mix := vStrength(t)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if fringe > 0 {
		d := max(1, int(fringe*float64(min(w, h))*.02))
		for y := range h {
			row := img.Pix[y*img.Stride:][:4*w]
			for x := 0; x < w; x++ {
				row[4*x] = row[4*min(x+d, w-1)]
			}
			for x := w - 1; x >= 0; x-- {
				row[4*x+2] = row[4*max(0, x-d)+2]
			}
		}
	}
	if sharp != 0 || clarity != 0 {
		soft := blurImage(img, 1.1)
		wide := soft
		if clarity != 0 {
			wide = blurImage(img, math.Max(2, math.Min(14, float64(min(w, h))*.007)))
		}
		parallelRows(h, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := 0; x < 4*w; x += 4 {
					for j := 0; j < 3; j++ {
						i := y*img.Stride + x + j
						p := float64(img.Pix[i])
						img.Pix[i] = clampByte(p + sharp*2*(p-float64(soft.Pix[y*soft.Stride+x+j])) + clarity*(p-float64(wide.Pix[y*wide.Stride+x+j])))
					}
				}
			}
		})
	}
	parallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			dy := 2*(float64(y)+.5)/float64(h) - 1
			for x := range w {
				i := y*img.Stride + 4*x
				p := img.Pix[i : i+4]
				if p[3] == 0 {
					continue
				}
				r, g, b := float64(p[0]), float64(p[1]), float64(p[2])
				luma := (.299*r + .587*g + .114*b) / 255
				dx := 2*(float64(x)+.5)/float64(w) - 1
				dist := (dx*dx + dy*dy) * .5
				vig := dist * dist
				if mix > 0 {
					s := style
					mid := luma * 255
					slope := s.gain * (1 - vig*s.shade) * s.contrast
					offset := (mid*(1-s.sat)-128)*slope + 128 + s.fade
					if t.Filter == "青橙" {
						s.warm += (luma - .42) * 46
					}
					r += (r*(s.sat*slope-1) + offset + s.warm + s.tint*.5) * mix
					g += (g*(s.sat*slope-1) + offset - s.tint) * mix
					b += (b*(s.sat*slope-1) + offset - s.warm + s.tint*.5) * mix
				}
				if hasHSL {
					r, g, b = hslAdjust(r, g, b, shifts)
				}
				shadow, highlight := (1-luma)*(1-luma), luma*luma
				add := light*110*(1-luma) + blacks*88*shadow + whites*88*highlight + glow*220*luma*(1-luma) + fade*55*(1-luma)
				if grain != 0 {
					// Stable per pixel across exports and previews at the same resolution.
					n := uint32(x)*374761393 + uint32(y)*668265263
					n = (n ^ (n >> 13)) * 1274126177
					add += (float64((n^(n>>16))&255) - 127.5) * .48 * grain
				}
				gain := exposure * (1 - shade*vig) * (1 + .44*haze + .12*atmosphere)
				add -= haze * 64
				chroma := atmosphere * .45
				add -= luma * 255 * chroma
				gain += chroma
				r = r*gain + add + warm + tint*.5 + hi[0]*hs*highlight + lo[0]*ls*shadow
				g = g*gain + add - tint + hi[1]*hs*highlight + lo[1]*ls*shadow
				b = b*gain + add - warm + tint*.5 + hi[2]*hs*highlight + lo[2]*ls*shadow
				p[0], p[1], p[2] = clampByte(r), clampByte(g), clampByte(b)
			}
		}
	})
}

func vStrength(t *BatchTools) float64 {
	if t.Filter == "" {
		return 0
	}
	return float64(t.Strength) * .01
}
