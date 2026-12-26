package imageedit

import (
	"errors"
	"image"
	"math"
	"strings"
)

type person struct {
	box      Region
	features map[string]point
}
type point struct{ x, y float64 }

func (p person) feature(key string, x, y float64) point {
	if pt, ok := p.features[key]; ok {
		return pt
	}
	return point{x, y}
}

func retouch(img *image.NRGBA, tuning map[string]int) error {
	face, body := false, false
	for key, v := range tuning {
		if v == 0 {
			continue
		}
		if strings.HasPrefix(key, "body:") {
			body = true
		} else if strings.Contains(key, ":") {
			face = true
		}
	}
	for _, full := range []bool{true, false} {
		if full && !body || !full && !face {
			continue
		}
		people, err := detectPeople(img, full)
		if err != nil {
			return err
		}
		if len(people) == 0 {
			if full {
				return errors.New("未识别到人物，请选择轮廓完整的照片")
			}
			return errors.New("未识别到人脸，请选择面部清晰的照片")
		}
		for _, p := range people {
			applyPortrait(img, p, full, tuning)
		}
	}
	return nil
}

// Each deformation is anchored to the detected subject, not to the center of
// the image. Combine all displacements before resampling, avoiding a chain of
// lossy transformations and keeping the boundary of each region stationary.
type warp struct{ x, y, rx, ry, sx, sy, dx, dy, tilt float64 }

func applyPortrait(img *image.NRGBA, p person, body bool, values map[string]int) {
	v := func(key string) float64 { return float64(values[key]) * .01 }
	var warps []warp
	add := func(x, y, rx, ry, sx, sy, dx, dy, tilt float64) {
		if sx == 0 && sy == 0 && dx == 0 && dy == 0 && tilt == 0 {
			return
		}
		warps = append(warps, warp{x, y, rx, ry, sx * .32, sy * .32, dx * .056, dy * .056, tilt * .27})
	}
	left, right := p.feature("leftEye", .29, .39), p.feature("rightEye", .71, .39)
	if left.x > right.x {
		left, right = right, left
	}
	mouth, nose := p.feature("outerLips", .5, .78), p.feature("nose", .5, .59)
	if body {
		b := func(key string) float64 { return v("body:" + key) }
		add(.5, .76, .56, .36, -b("瘦腿"), 0, 0, 0, 0)
		add(.5, .41, .52, .15, -b("瘦腰"), 0, 0, 0, 0)
		add(.5, .53, .56, .12, b("美胯"), 0, 0, 0, 0)
		add(.5, .28, .4, .12, b("丰胸"), b("丰胸"), 0, 0, 0)
		for _, x := range []float64{.13, .87} {
			add(x, .33, .19, .23, -b("瘦手臂"), 0, 0, 0, 0)
			add(x, .215, .24, .13, 0, 0, 0, -b("直角肩")*.32, 0)
		}
		add(.5, .22, .65, .16, b("肩宽"), 0, 0, 0, 0)
		add(.5, .16, .23, .105, b("脖子粗细")-b("天鹅颈"), b("脖子长短")+b("天鹅颈"), 0, 0, 0)
		add(.5, .078, .34, .128, -b("小头"), -b("小头"), 0, -b("脖子长短")*.4, 0)
	} else {
		f := func(k string) float64 { return v("face:" + k) }
		d := func(k string) float64 { return v("shape:" + k) }
		add(.5, .5, .88, .94, f("脸宽")-f("小脸"), -f("小脸")-d("短脸"), d("左右"), d("上下"), d("倾斜"))
		add(.5, -.15, .68, .41, 0, d("颅顶"), 0, -d("额头"), 0)
		add(.5, .06, .51, .3, 0, 0, 0, f("发际线"), 0)
		add(.5, .3, .67, .25, f("太阳穴"), 0, 0, 0, 0)
		add(.5, .55, .65, .26, f("颧骨"), d("中庭"), 0, 0, 0)
		add(.5, .78, .64, .28, f("下颌角")-f("V脸"), d("下庭"), 0, 0, 0)
		add(.5, .96, .43, .22, -f("尖下巴"), 0, 0, f("下巴长短"), 0)
		add(.5, 1.05, .69, .21, -f("下颌线"), -f("去双下巴"), 0, -f("去双下巴")*.68, 0)
		for i, eye := range []point{left, right} {
			sign := float64(2*i - 1)
			e := func(k string) float64 { return v("eye:" + k) }
			b := func(k string) float64 { return v("brow:" + k) }
			brow := p.feature([]string{"leftEyebrow", "rightEyebrow"}[i], eye.x, eye.y-.11)
			add(brow.x, brow.y, .24, .082, b("长短"), b("粗细"), sign*b("间距"), b("上下"), sign*b("倾斜"))
			add(brow.x-sign*.098, brow.y, .098, .082, 0, 0, sign*b("眉头间距"), 0, 0)
			add(brow.x+sign*.04, brow.y, .09, .085, 0, 0, 0, -b("眉峰"), 0)
			add(eye.x, eye.y, .217, .15, e("大小")+e("长度"), e("大小")+e("眼高"), sign*e("眼距"), e("上下"), sign*e("倾斜"))
			add(eye.x, eye.y, .075, .07, e("眼瞳大小"), e("眼瞳大小"), 0, 0, 0)
			add(eye.x-sign*.093, eye.y, .096, .081, 0, 0, -sign*e("内眼角"), 0, 0)
			add(eye.x+sign*.093, eye.y, .105, .081, 0, 0, sign*e("外眼角"), -e("眼尾上扬"), 0)
			add(eye.x, eye.y+.04, .129, .066, 0, 0, 0, e("眼睑下至")*.58, 0)
			add(mouth.x+sign*.135, mouth.y, .115, .1, 0, 0, 0, -v("lip:微笑"), 0)
		}
		n := func(k string) float64 { return v("nose:" + k) }
		add(nose.x, nose.y, .22, .225, n("大小"), n("大小")+n("鼻高"), 0, 0, 0)
		add(nose.x, nose.y+.045, .224, .13, n("鼻翼"), 0, 0, 0, 0)
		add(nose.x, nose.y-.15, .12, .18, n("山根"), 0, 0, 0, 0)
		add(nose.x, nose.y-.05, .10, .12, n("鼻梁"), 0, 0, 0, 0)
		add(nose.x, nose.y+.063, .091, .073, 0, n("鼻尖"), 0, n("鼻尖")*.38, 0)
		l := func(k string) float64 { return v("lip:" + k) }
		add(mouth.x, mouth.y, .273, .15, l("大小")+l("宽度"), l("大小")+l("丰唇"), l("左右"), l("上下")+d("人中"), l("倾斜"))
		add(mouth.x, mouth.y-.034, .065, .067, 0, 0, 0, l("M唇")*.47, 0)
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x0, y0 := p.box.X*float64(w), p.box.Y*float64(h)
	bw, bh := p.box.W*float64(w), p.box.H*float64(h)
	if bw < 2 || bh < 2 {
		return
	}
	box := image.Rect(int(x0-.45*bw), int(y0-.65*bh), int(x0+1.45*bw)+1, int(y0+1.45*bh)+1).Intersect(img.Bounds())
	if box.Empty() {
		return
	}
	src := cropImage(img, box.Min.X, box.Min.Y, box.Dx(), box.Dy())
	smooth, spot, white, red := v("skin:磨皮"), v("skin:祛斑祛痘"), v("skin:美白"), v("skin:红润")
	eyes, undereye, teeth := v("eyes:亮眼"), v("eyes:祛黑眼圈"), v("teeth:牙齿美白")
	var blurred *image.NRGBA
	if !body && (smooth > 0 || spot > 0) {
		blurred = blurImage(src, min(9, math.Max(1, bw*.012)))
	}
	parallelRows(box.Dy(), func(lo, hi int) {
		for y := lo; y < hi; y++ {
			py := (float64(y+box.Min.Y) - y0) / bh
			for x := range box.Dx() {
				px := (float64(x+box.Min.X) - x0) / bw
				ox, oy := 0., 0.
				for _, a := range warps {
					u, z := px-a.x, py-a.y
					weight := 1 - u*u/(a.rx*a.rx) - z*z/(a.ry*a.ry)
					if weight <= 0 {
						continue
					}
					weight *= weight
					ox += (u*a.sx + a.dx - z*a.tilt) * weight
					oy += (z*a.sy + a.dy + u*a.tilt) * weight
				}
				dst := img.PixOffset(x+box.Min.X, y+box.Min.Y)
				if ox != 0 || oy != 0 {
					sampleLinear(img.Pix[dst:dst+4], src, float64(x)-ox*bw, float64(y)-oy*bh)
				}
				if body {
					continue
				}
				falloff := func(pt point, rx, ry float64) float64 {
					u, z := (px-pt.x)/rx, (py-pt.y)/ry
					return unit((1 - u*u - z*z) * 2)
				}
				face := falloff(point{.5, .47}, .51, .59)
				if face == 0 {
					continue
				}
				eye := max(falloff(left, .135, .068), falloff(right, .135, .068))
				lips := falloff(mouth, .178, .072)
				skin := face * (1 - eye) * (1 - lips)
				dark := max(falloff(point{left.x, left.y + .078}, .15, .076), falloff(point{right.x, right.y + .078}, .15, .076))
				r, g, b := float64(img.Pix[dst]), float64(img.Pix[dst+1]), float64(img.Pix[dst+2])
				neutral := unit(1-(max(r, g, b)-min(r, g, b))/90) * unit((r+g+b-207)/200)
				boost := (eye*eyes*49+lips*teeth*87)*neutral + dark*undereye*37
				for c := range 3 {
					value := float64(img.Pix[dst+c])
					if blurred != nil {
						soft := float64(blurred.Pix[y*blurred.Stride+x*4+c])
						delta := soft - value
						value += delta * skin * unit(smooth*.83+spot*unit((delta-6)/24))
					}
					value += boost + skin*(white*(255-value)*.42+red*[3]float64{29, -8, -4}[c])
					img.Pix[dst+c] = clampByte(value)
				}
			}
		}
	})
}

func sampleLinear(dst []byte, src *image.NRGBA, x, y float64) {
	x = max(0, min(float64(src.Rect.Dx()-1), x))
	y = max(0, min(float64(src.Rect.Dy()-1), y))
	i, j := int(x), int(y)
	ix, jy := min(i+1, src.Rect.Dx()-1), min(j+1, src.Rect.Dy()-1)
	u, v := x-float64(i), y-float64(j)
	for k := range 4 {
		at := func(a, b int) float64 { return float64(src.Pix[b*src.Stride+a*4+k]) }
		dst[k] = clampByte((at(i, j)*(1-u)+at(ix, j)*u)*(1-v) + (at(i, jy)*(1-u)+at(ix, jy)*u)*v)
	}
}
