package dedup

import (
	"image"
	"image/color"
	"math"
	"sort"
	"sync"
)

const (
	visualSampleSide     = 48
	visualHistSide       = 24
	visualGridSide       = 12
	visualGridLen        = visualGridSide * visualGridSide
	visualMinDim         = 16
	visualMaxAspectRatio = 1.5
	visualHueBins        = 24
	visualHueL           = 3
	visualHueLen         = visualHueBins * visualHueL
	visualOKL            = 4
	visualOKA            = 7
	visualOKB            = 7
	visualOKLen          = visualOKL * visualOKA * visualOKB
	visualHOGLen         = 32
)

type nzBin struct {
	idx uint8
	val float32
}

// visualSig 是多尺度 OKLab 与边缘方向指纹，约 6 KB，用于在宽松档和同场景档识别 AI 裂变/微调变体。
type visualSig struct {
	w, h  int
	lBlur [visualGridLen]float32
	aBlur [visualGridLen]float32
	bBlur [visualGridLen]float32
	eBlur [visualGridLen]float32
	aRaw  [visualGridLen]float32
	bRaw  [visualGridLen]float32
	hueG  [visualHueLen]float32
	hueC  [visualHueLen]float32
	hueT  [visualHueLen]float32
	wAll  float32
	wCen  float32
	wTop  float32
	okG   [visualOKLen]float32
	okC   [visualOKLen]float32
	hog   [visualHOGLen]float32
	hogF  [visualHOGLen]float32
	l10   float32
	l90   float32
	edge  float32
	// Precomputed sparse non-zero bin lists for early-exit L1 histogram intersection.
	okGNZ  []nzBin
	okCNZ  []nzBin
	hueGNZ []nzBin
	hueCNZ []nzBin
}

func buildNZBins(arr []float32) []nzBin {
	var out []nzBin
	for i, v := range arr {
		if v > 0 {
			out = append(out, nzBin{idx: uint8(i), val: v})
		}
	}
	return out
}

var linearLUT = sync.OnceValue(func() [256]float64 {
	var t [256]float64
	for i := range t {
		t[i] = math.Pow(float64(i)/255.0, 2.2)
	}
	return t
})

func rgbToOKLab(r, g, b uint8) (float64, float64, float64) {
	lut := linearLUT()
	rf, gf, bf := lut[r], lut[g], lut[b]
	l := 0.4122214708*rf + 0.5363325363*gf + 0.0514459929*bf
	m := 0.2119034982*rf + 0.6806995451*gf + 0.1073969566*bf
	s := 0.0883024619*rf + 0.2817188376*gf + 0.6299787005*bf
	var l_, m_, s_ float64
	if l > 0 {
		l_ = math.Cbrt(l)
	}
	if m > 0 {
		m_ = math.Cbrt(m)
	}
	if s > 0 {
		s_ = math.Cbrt(s)
	}
	return 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_,
		1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_,
		0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_
}

// visualFeatures 从已解码图像中提取多尺度 OKLab 色彩分布、空间色度网格与边缘方向特征。
// 短边小于 visualMinDim 的图标级图片返回 nil，不参与视觉近似匹配。
func visualFeatures(img image.Image) *visualSig {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if min(w, h) < visualMinDim {
		return nil
	}

	var px48 [visualSampleSide * visualSampleSide * 3]uint8
	sampleRGB48(img, &px48)
	return visualFeaturesFromRGB48(w, h, &px48)
}

func visualFeaturesFromRGB48(w, h int, px48 *[visualSampleSide * visualSampleSide * 3]uint8) *visualSig {
	if min(w, h) < visualMinDim {
		return nil
	}

	var g48 [visualSampleSide * visualSampleSide]float64
	for i := 0; i < visualSampleSide*visualSampleSide; i++ {
		r := float64(px48[i*3])
		g := float64(px48[i*3+1])
		bl := float64(px48[i*3+2])
		g48[i] = (0.299*r + 0.587*g + 0.114*bl) / 255.0
	}

	var em [visualGridLen]float64
	var hog4 [4][4][8]float64
	var eTot float64
	for y := 1; y < visualSampleSide-1; y++ {
		for x := 1; x < visualSampleSide-1; x++ {
			gx := g48[y*visualSampleSide+x+1] - g48[y*visualSampleSide+x-1]
			gy := g48[(y+1)*visualSampleSide+x] - g48[(y-1)*visualSampleSide+x]
			mag := math.Hypot(gx, gy)
			eTot += mag
			em[(y/4)*visualGridSide+(x/4)] += mag
			if mag < 1e-6 {
				continue
			}
			ang := math.Atan2(gy, gx)
			if ang < 0 {
				ang += math.Pi
			}
			ob := min(7, int(ang/math.Pi*8))
			hog4[y/12][x/12][ob] += mag
		}
	}

	var hv, hvf [visualHOGLen]float64
	for cy := 0; cy < 2; cy++ {
		for cx := 0; cx < 2; cx++ {
			var bins, binsF [8]float64
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					c := hog4[cy*2+dy][cx*2+dx]
					cf := hog4[cy*2+dy][3-(cx*2+dx)]
					for bin := 0; bin < 8; bin++ {
						bins[bin] += c[bin]
						binsF[(8-bin)%8] += cf[bin]
					}
				}
			}
			var mean, meanF float64
			for bin := 0; bin < 8; bin++ {
				mean += bins[bin]
				meanF += binsF[bin]
			}
			mean /= 8.0
			meanF /= 8.0
			base := (cy*2 + cx) * 8
			for bin := 0; bin < 8; bin++ {
				hv[base+bin] = bins[bin] - mean
				hvf[base+bin] = binsF[bin] - meanF
			}
		}
	}

	var hg, hc, ht [visualHueLen]float64
	var ho, hoc [visualOKLen]float64
	var ls [visualHistSide * visualHistSide]float64
	var l12, a12, b12 [visualGridLen]float64
	var wAll, wCen, wTop float64

	for y := 0; y < visualHistSide; y++ {
		for x := 0; x < visualHistSide; x++ {
			i0 := ((2*y)*visualSampleSide + (2 * x)) * 3
			i1 := ((2*y)*visualSampleSide + (2*x + 1)) * 3
			i2 := ((2*y+1)*visualSampleSide + (2 * x)) * 3
			i3 := ((2*y+1)*visualSampleSide + (2*x + 1)) * 3
			r := uint8((int(px48[i0]) + int(px48[i1]) + int(px48[i2]) + int(px48[i3])) >> 2)
			g := uint8((int(px48[i0+1]) + int(px48[i1+1]) + int(px48[i2+1]) + int(px48[i3+1])) >> 2)
			bl := uint8((int(px48[i0+2]) + int(px48[i1+2]) + int(px48[i2+2]) + int(px48[i3+2])) >> 2)
			l, a, bb := rgbToOKLab(r, g, bl)
			ls[y*visualHistSide+x] = l
			wAll += addHueBin(&hg, l, a, bb)
			addOKBin(&ho, l, a, bb)
			if x >= 6 && x < 18 && y >= 6 && y < 18 {
				wCen += addHueBin(&hc, l, a, bb)
				addOKBin(&hoc, l, a, bb)
			}
			if y < 12 {
				wTop += addHueBin(&ht, l, a, bb)
			}
			idx12 := (y/2)*visualGridSide + (x / 2)
			l12[idx12] += l * 0.25
			a12[idx12] += a * 0.25
			b12[idx12] += bb * 0.25
		}
	}

	sort.Float64s(ls[:])
	sig := &visualSig{
		w:    w,
		h:    h,
		wAll: float32(wAll / float64(visualHistSide*visualHistSide)),
		wCen: float32(wCen / float64(12*12)),
		wTop: float32(wTop / float64(12*24)),
		l10:  float32(ls[57]),
		l90:  float32(ls[518]),
		edge: float32(eTot / float64((visualSampleSide-2)*(visualSampleSide-2))),
	}

	lb := blur2D12(l12)
	ab := blur2D12(a12)
	bb := blur2D12(b12)
	eb := blur2D12(em)
	for i := 0; i < visualGridLen; i++ {
		sig.lBlur[i] = float32(lb[i])
		sig.aBlur[i] = float32(ab[i])
		sig.bBlur[i] = float32(bb[i])
		sig.eBlur[i] = float32(eb[i])
		sig.aRaw[i] = float32(a12[i])
		sig.bRaw[i] = float32(b12[i])
	}

	normL1To32(hg[:], sig.hueG[:])
	normL1To32(hc[:], sig.hueC[:])
	normL1To32(ht[:], sig.hueT[:])
	normL1To32(ho[:], sig.okG[:])
	normL1To32(hoc[:], sig.okC[:])
	normL2To32(hv[:], sig.hog[:])
	normL2To32(hvf[:], sig.hogF[:])
	sig.okGNZ = buildNZBins(sig.okG[:])
	sig.okCNZ = buildNZBins(sig.okC[:])
	sig.hueGNZ = buildNZBins(sig.hueG[:])
	sig.hueCNZ = buildNZBins(sig.hueC[:])
	return sig
}

func addHueBin(h *[visualHueLen]float64, l, a, b float64) float64 {
	c := math.Hypot(a, b)
	if c < 0.015 {
		return 0
	}
	ang := math.Atan2(b, a)
	if ang < 0 {
		ang += 2 * math.Pi
	}
	fh := ang / (2 * math.Pi) * visualHueBins
	ih := int(fh) % visualHueBins
	dh := fh - float64(int(fh))
	ih2 := (ih + 1) % visualHueBins

	fl := max(0.0, min(float64(visualHueL-1)-1e-4, l*float64(visualHueL-1)))
	il := int(fl)
	dl := fl - float64(il)

	w := math.Pow(c, 1.3)
	for ol, wl := range [2]float64{1 - dl, dl} {
		base := (il + ol) * visualHueBins
		h[base+ih] += w * wl * (1 - dh)
		h[base+ih2] += w * wl * dh
	}
	return w
}

func addOKBin(h *[visualOKLen]float64, l, a, b float64) {
	fl := max(0.0, min(float64(visualOKL-1)-1e-4, l*float64(visualOKL-1)))
	fa := max(0.0, min(float64(visualOKA-1)-1e-4, (a+0.24)/0.48*float64(visualOKA-1)))
	fb := max(0.0, min(float64(visualOKB-1)-1e-4, (b+0.24)/0.48*float64(visualOKB-1)))
	il, ia, ib := int(fl), int(fa), int(fb)
	dl, da, db := fl-float64(il), fa-float64(ia), fb-float64(ib)
	for ol, wl := range [2]float64{1 - dl, dl} {
		for oa, wa := range [2]float64{1 - da, da} {
			base := ((il+ol)*visualOKA+(ia+oa))*visualOKB + ib
			wla := wl * wa
			h[base] += wla * (1 - db)
			h[base+1] += wla * db
		}
	}
}

func normL1To32(src []float64, dst []float32) {
	var sum float64
	for _, v := range src {
		sum += v
	}
	if sum <= 1e-9 {
		return
	}
	inv := 1.0 / sum
	for i, v := range src {
		dst[i] = float32(v * inv)
	}
}

func normL2To32(src []float64, dst []float32) {
	var sum float64
	for _, v := range src {
		sum += v * v
	}
	if sum <= 1e-18 {
		return
	}
	inv := 1.0 / math.Sqrt(sum)
	for i, v := range src {
		dst[i] = float32(v * inv)
	}
}

func blur2D12(src [visualGridLen]float64) [visualGridLen]float64 {
	var tmp, out [visualGridLen]float64
	for y := 0; y < visualGridSide; y++ {
		row := y * visualGridSide
		for x := 0; x < visualGridSide; x++ {
			x0 := max(0, x-1)
			x1 := min(visualGridSide-1, x+1)
			tmp[row+x] = 0.5*src[row+x] + 0.25*src[row+x0] + 0.25*src[row+x1]
		}
	}
	for y := 0; y < visualGridSide; y++ {
		y0 := max(0, y-1) * visualGridSide
		y1 := min(visualGridSide-1, y+1) * visualGridSide
		row := y * visualGridSide
		for x := 0; x < visualGridSide; x++ {
			out[row+x] = 0.5*tmp[row+x] + 0.25*tmp[y0+x] + 0.25*tmp[y1+x]
		}
	}
	return out
}

func l1InterSparseMin(nzA []nzBin, denseB []float32, minNeed float64) float64 {
	var sum, rem float64 = 0, 1.0
	for _, e := range nzA {
		va := float64(e.val)
		vb := float64(denseB[e.idx])
		if va < vb {
			sum += va
		} else {
			sum += vb
		}
		rem -= va
		if sum+rem < minNeed {
			return -1
		}
	}
	return sum
}

func l1Inter32(a, b []float32) float64 {
	var sum float64
	for i := range a {
		if a[i] < b[i] {
			sum += float64(a[i])
		} else {
			sum += float64(b[i])
		}
	}
	return sum
}

func dot32(a, b []float32) float64 {
	var sum float64
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

func hueSimSparse(nzA []nzBin, hb []float32, wa, wb float32, minNeed float64) float64 {
	if wa < 0.004 && wb < 0.004 {
		return 0.85
	}
	if wa < 0.004 || wb < 0.004 {
		return 0
	}
	ratio := float64(min(wa, wb)) / float64(max(wa, wb))
	scale := 0.65 + 0.35*ratio
	if minNeed > 0 && scale < minNeed {
		return 0
	}
	inter := l1InterSparseMin(nzA, hb, minNeed/scale)
	if inter < 0 {
		return 0
	}
	return inter * scale
}

func hueSim(ha, hb []float32, wa, wb float32) float64 {
	if wa < 0.004 && wb < 0.004 {
		return 0.85
	}
	if wa < 0.004 || wb < 0.004 {
		return 0
	}
	ratio := float64(min(wa, wb)) / float64(max(wa, wb))
	return l1Inter32(ha, hb) * (0.65 + 0.35*ratio)
}

// visualMatch 用对称的 OKLab 色彩分布、空间色度对齐、边缘能量与方向直方图判断两张非平坦图是否视觉近似。
// broad=false 对应 VisualBalanced（均衡档），broad=true 对应 VisualStrict（严格/同场景档，覆盖光照变体与稀疏剪影构图）。
func visualMatch(a, b Signature, broad bool) (bool, float64) {
	if a.Flat || b.Flat || a.visual == nil || b.visual == nil {
		return false, 0
	}
	va, vb := a.visual, b.visual
	arA := float64(va.w) / float64(va.h)
	arB := float64(vb.w) / float64(vb.h)
	if arA > arB*visualMaxAspectRatio || arB > arA*visualMaxAspectRatio {
		return false, 0
	}

	spanA := max(0.05, float64(va.l90-va.l10))
	spanB := max(0.05, float64(vb.l90-vb.l10))
	spanRatio := min(spanA, spanB) / max(spanA, spanB)
	edgeRatio := float64(min(va.edge, vb.edge)) / max(float64(max(va.edge, vb.edge)), 1e-6)
	if spanRatio < 0.55 || edgeRatio < 0.62 {
		return false, 0
	}

	okG := l1InterSparseMin(va.okGNZ, vb.okG[:], 0.65)
	if okG < 0.65 {
		return false, 0
	}
	okC := l1InterSparseMin(va.okCNZ, vb.okC[:], 0.58)
	if okC < 0.58 {
		return false, 0
	}
	hueG := hueSimSparse(va.hueGNZ, vb.hueG[:], va.wAll, vb.wAll, 0.58)
	if hueG < 0.58 {
		return false, 0
	}
	hueC := hueSimSparse(va.hueCNZ, vb.hueC[:], va.wCen, vb.wCen, 0.45)
	if hueC < 0.45 {
		return false, 0
	}
	hueT := hueSim(va.hueT[:], vb.hueT[:], va.wTop, vb.wTop)

	bestObj := -9.0
	var corrL, corrLc, corrE, cosC, cosCraw, cosCc, hog float64
	for fl := 0; fl < 2; fl++ {
		flip := fl == 1
		var hAniso float64
		if flip {
			hAniso = dot32(va.hog[:], vb.hogF[:])
		} else {
			hAniso = dot32(va.hog[:], vb.hog[:])
		}
		for dy := -1; dy <= 1; dy++ {
			yStart := 0
			if -dy > yStart {
				yStart = -dy
			}
			yEnd := visualGridSide
			if visualGridSide-dy < yEnd {
				yEnd = visualGridSide - dy
			}
			for dx := -1; dx <= 1; dx++ {
				var xStart, xEnd int
				if !flip {
					xStart = max(0, -dx)
					xEnd = min(visualGridSide, visualGridSide-dx)
				} else {
					// bx = 11 - x + dx in [0, 11] => x in [dx, 11+dx]
					xStart = max(0, dx)
					xEnd = min(visualGridSide, visualGridSide+dx)
				}
				if yStart >= yEnd || xStart >= xEnd {
					continue
				}
				var sLa, sLb, sLa2, sLb2, sLab float64
				var sEa, sEb, sEa2, sEb2, sEab float64
				var cd, ca2, cb2 float64
				var rcd, rca2, rcb2 float64

				n := float64((yEnd - yStart) * (xEnd - xStart))
				for y := yStart; y < yEnd; y++ {
					rowA := y * visualGridSide
					rowB := (y + dy) * visualGridSide
					if !flip {
						bBase := rowB + dx
						for x := xStart; x < xEnd; x++ {
							ia := rowA + x
							ib := bBase + x
							la, lb := float64(va.lBlur[ia]), float64(vb.lBlur[ib])
							sLa += la
							sLb += lb
							sLa2 += la * la
							sLb2 += lb * lb
							sLab += la * lb

							ea, eb := float64(va.eBlur[ia]), float64(vb.eBlur[ib])
							sEa += ea
							sEb += eb
							sEa2 += ea * ea
							sEb2 += eb * eb
							sEab += ea * eb

							a1, b1 := float64(va.aBlur[ia]), float64(va.bBlur[ia])
							a2, b2 := float64(vb.aBlur[ib]), float64(vb.bBlur[ib])
							cd += a1*a2 + b1*b2
							ca2 += a1*a1 + b1*b1
							cb2 += a2*a2 + b2*b2

							ra1, rb1 := float64(va.aRaw[ia]), float64(va.bRaw[ia])
							ra2, rb2 := float64(vb.aRaw[ib]), float64(vb.bRaw[ib])
							rcd += ra1*ra2 + rb1*rb2
							rca2 += ra1*ra1 + rb1*rb1
							rcb2 += ra2*ra2 + rb2*rb2
						}
					} else {
						bBase := rowB + visualGridSide - 1 + dx
						for x := xStart; x < xEnd; x++ {
							ia := rowA + x
							ib := bBase - x
							la, lb := float64(va.lBlur[ia]), float64(vb.lBlur[ib])
							sLa += la
							sLb += lb
							sLa2 += la * la
							sLb2 += lb * lb
							sLab += la * lb

							ea, eb := float64(va.eBlur[ia]), float64(vb.eBlur[ib])
							sEa += ea
							sEb += eb
							sEa2 += ea * ea
							sEb2 += eb * eb
							sEab += ea * eb

							a1, b1 := float64(va.aBlur[ia]), float64(va.bBlur[ia])
							a2, b2 := float64(vb.aBlur[ib]), float64(vb.bBlur[ib])
							cd += a1*a2 + b1*b2
							ca2 += a1*a1 + b1*b1
							cb2 += a2*a2 + b2*b2

							ra1, rb1 := float64(va.aRaw[ia]), float64(va.bRaw[ia])
							ra2, rb2 := float64(vb.aRaw[ib]), float64(vb.bRaw[ib])
							rcd += ra1*ra2 + rb1*rb2
							rca2 += ra1*ra1 + rb1*rb1
							rcb2 += ra2*ra2 + rb2*rb2
						}
					}
				}

				// Separate branch-free loop for the strictly symmetric core 6×6 region.
				cyStart := max(3, 3-dy)
				cyEnd := min(9, 9-dy)
				var cxStart, cxEnd int
				if !flip {
					cxStart = max(3, 3-dx)
					cxEnd = min(9, 9-dx)
				} else {
					// bx = 11 - x + dx in [3, 8] => x in [3+dx, 8+dx]
					cxStart = max(3, 3+dx)
					cxEnd = min(9, 9+dx)
				}
				if cyStart >= cyEnd || cxStart >= cxEnd {
					continue
				}
				cn := float64((cyEnd - cyStart) * (cxEnd - cxStart))
				var cLa, cLb, cLa2, cLb2, cLab float64
				var ccd, cca2, ccb2 float64
				for y := cyStart; y < cyEnd; y++ {
					rowA := y * visualGridSide
					rowB := (y + dy) * visualGridSide
					if !flip {
						bBase := rowB + dx
						for x := cxStart; x < cxEnd; x++ {
							ia := rowA + x
							ib := bBase + x
							la, lb := float64(va.lBlur[ia]), float64(vb.lBlur[ib])
							cLa += la
							cLb += lb
							cLa2 += la * la
							cLb2 += lb * lb
							cLab += la * lb
							ra1, rb1 := float64(va.aRaw[ia]), float64(va.bRaw[ia])
							ra2, rb2 := float64(vb.aRaw[ib]), float64(vb.bRaw[ib])
							ccd += ra1*ra2 + rb1*rb2
							cca2 += ra1*ra1 + rb1*rb1
							ccb2 += ra2*ra2 + rb2*rb2
						}
					} else {
						bBase := rowB + visualGridSide - 1 + dx
						for x := cxStart; x < cxEnd; x++ {
							ia := rowA + x
							ib := bBase - x
							la, lb := float64(va.lBlur[ia]), float64(vb.lBlur[ib])
							cLa += la
							cLb += lb
							cLa2 += la * la
							cLb2 += lb * lb
							cLab += la * lb
							ra1, rb1 := float64(va.aRaw[ia]), float64(va.bRaw[ia])
							ra2, rb2 := float64(vb.aRaw[ib]), float64(vb.bRaw[ib])
							ccd += ra1*ra2 + rb1*rb2
							cca2 += ra1*ra1 + rb1*rb1
							ccb2 += ra2*ra2 + rb2*rb2
						}
					}
				}
				cL := pearsonStats(n, sLa, sLb, sLa2, sLb2, sLab, 1e-5)
				cLc := pearsonStats(cn, cLa, cLb, cLa2, cLb2, cLab, 1e-5)
				cE := pearsonStats(n, sEa, sEb, sEa2, sEb2, sEab, 1e-6)
				var cC, cCraw, cCc float64
				if ca2 < 0.005 && cb2 < 0.005 {
					cC, cCraw, cCc = 0.88, 0.88, 0.88
				} else {
					cC = cd / (math.Sqrt(ca2*cb2) + 1e-4)
					cCraw = rcd / (math.Sqrt(rca2*rcb2) + 1e-4)
					if cca2 < 0.003 && ccb2 < 0.003 {
						cCc = 0.80
					} else {
						cCc = ccd / (math.Sqrt(cca2*ccb2) + 1e-4)
					}
				}
				shift := dx
				if shift < 0 {
					shift = -shift
				}
				dyAbs := dy
				if dyAbs < 0 {
					dyAbs = -dyAbs
				}
				shift += dyAbs
				obj := 0.25*cC + 0.15*cCraw + 0.25*cL + 0.15*cE + 0.10*cCc + 0.10*hAniso - 0.01*float64(shift)
				if obj > bestObj {
					bestObj = obj
					corrL, corrLc, corrE = cL, cLc, cE
					cosC, cosCraw, cosCc = cC, cCraw, cCc
					hog = hAniso
				}
			}
		}
	}

	spatial := 0.30*cosC + 0.15*cosCraw + 0.25*corrL + 0.15*corrE + 0.15*cosCc
	palette := 0.35*hueG + 0.25*hueC + 0.20*okG + 0.20*okC
	score := 0.55*spatial + 0.45*palette

	if !broad {
		ok := corrL >= 0.62 && corrLc >= 0.52 &&
			corrE >= 0.48 && hog >= 0.10 &&
			cosC >= 0.86 && cosCraw >= 0.80 && cosCc >= 0.80 &&
			hueG >= 0.70 && hueC >= 0.60 && hueT >= 0.64 &&
			okG >= 0.74 && okC >= 0.68 &&
			score >= 0.81
		return ok, score
	}

	okMain := corrL >= 0.48 && corrLc >= 0.38 &&
		corrE >= 0.35 && hog >= 0.02 &&
		cosC >= 0.76 && cosCraw >= 0.70 && cosCc >= 0.70 &&
		hueG >= 0.66 && hueC >= 0.52 && hueT >= 0.55 &&
		okG >= 0.70 && okC >= 0.64 &&
		score >= 0.75
	okSparse := corrL >= 0.65 && corrLc >= 0.60 &&
		corrE >= 0.50 && hog >= 0.25 &&
		cosC >= 0.68 && cosCraw >= 0.52 && cosCc >= 0.55 &&
		hueG >= 0.60 && hueC >= 0.45 &&
		okG >= 0.72 && okC >= 0.64
	return okMain || okSparse, score
}

func pearsonStats(n, sa, sb, saa, sbb, sab, minVar float64) float64 {
	ma := sa / n
	mb := sb / n
	va := saa/n - ma*ma
	vb := sbb/n - mb*mb
	if va <= minVar || vb <= minVar {
		return 0
	}
	return (sab/n - ma*mb) / math.Sqrt(va*vb)
}

func sampleRGB48(img image.Image, out *[visualSampleSide * visualSampleSide * 3]uint8) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	switch src := img.(type) {
	case *image.RGBA:
		sampleRGB48RGBA(src, b, w, h, out)
		return
	case *image.NRGBA:
		sampleRGB48NRGBA(src, b, w, h, out)
		return
	case *image.YCbCr:
		sampleRGB48YCbCr(src, b, w, h, out)
		return
	case *image.Gray:
		sampleRGB48Gray(src, b, w, h, out)
		return
	}
	for gy := 0; gy < visualSampleSide; gy++ {
		y0 := b.Min.Y + gy*h/visualSampleSide
		y1 := min(b.Max.Y, max(y0+1, b.Min.Y+(gy+1)*h/visualSampleSide))
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := b.Min.X + gx*w/visualSampleSide
			x1 := min(b.Max.X, max(x0+1, b.Min.X+(gx+1)*w/visualSampleSide))
			var sr, sg, sb, n uint64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, bl, _ := img.At(x, y).RGBA()
					sr += uint64(r >> 8)
					sg += uint64(g >> 8)
					sb += uint64(bl >> 8)
					n++
				}
			}
			if n > 0 {
				dst := (gy*visualSampleSide + gx) * 3
				out[dst] = uint8(sr / n)
				out[dst+1] = uint8(sg / n)
				out[dst+2] = uint8(sb / n)
			}
		}
	}
}

func sampleRGB48RGBA(src *image.RGBA, b image.Rectangle, w, h int, out *[visualSampleSide * visualSampleSide * 3]uint8) {
	for gy := 0; gy < visualSampleSide; gy++ {
		y0 := b.Min.Y + gy*h/visualSampleSide
		y1 := min(b.Max.Y, max(y0+1, b.Min.Y+(gy+1)*h/visualSampleSide))
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := b.Min.X + gx*w/visualSampleSide
			x1 := min(b.Max.X, max(x0+1, b.Min.X+(gx+1)*w/visualSampleSide))
			var sr, sg, sb, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					off := row + (x-src.Rect.Min.X)*4
					sr += uint64(src.Pix[off])
					sg += uint64(src.Pix[off+1])
					sb += uint64(src.Pix[off+2])
					n++
				}
			}
			if n > 0 {
				dst := (gy*visualSampleSide + gx) * 3
				out[dst] = uint8(sr / n)
				out[dst+1] = uint8(sg / n)
				out[dst+2] = uint8(sb / n)
			}
		}
	}
}

func sampleRGB48NRGBA(src *image.NRGBA, b image.Rectangle, w, h int, out *[visualSampleSide * visualSampleSide * 3]uint8) {
	for gy := 0; gy < visualSampleSide; gy++ {
		y0 := b.Min.Y + gy*h/visualSampleSide
		y1 := min(b.Max.Y, max(y0+1, b.Min.Y+(gy+1)*h/visualSampleSide))
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := b.Min.X + gx*w/visualSampleSide
			x1 := min(b.Max.X, max(x0+1, b.Min.X+(gx+1)*w/visualSampleSide))
			var sr, sg, sb, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					off := row + (x-src.Rect.Min.X)*4
					a := uint32(src.Pix[off+3])
					if a == 0xff {
						sr += uint64(src.Pix[off])
						sg += uint64(src.Pix[off+1])
						sb += uint64(src.Pix[off+2])
					} else if a > 0 {
						sr += uint64(((uint32(src.Pix[off]) * 0x101 * a) / 0xff) >> 8)
						sg += uint64(((uint32(src.Pix[off+1]) * 0x101 * a) / 0xff) >> 8)
						sb += uint64(((uint32(src.Pix[off+2]) * 0x101 * a) / 0xff) >> 8)
					}
					n++
				}
			}
			if n > 0 {
				dst := (gy*visualSampleSide + gx) * 3
				out[dst] = uint8(sr / n)
				out[dst+1] = uint8(sg / n)
				out[dst+2] = uint8(sb / n)
			}
		}
	}
}

func sampleRGB48YCbCr(src *image.YCbCr, b image.Rectangle, w, h int, out *[visualSampleSide * visualSampleSide * 3]uint8) {
	for gy := 0; gy < visualSampleSide; gy++ {
		y0 := b.Min.Y + gy*h/visualSampleSide
		y1 := min(b.Max.Y, max(y0+1, b.Min.Y+(gy+1)*h/visualSampleSide))
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := b.Min.X + gx*w/visualSampleSide
			x1 := min(b.Max.X, max(x0+1, b.Min.X+(gx+1)*w/visualSampleSide))
			var sr, sg, sb, n uint64
			for y := y0; y < y1; y++ {
				yiBase := src.YOffset(x0, y)
				for x := x0; x < x1; x++ {
					ci := src.COffset(x, y)
					r, g, bl := color.YCbCrToRGB(src.Y[yiBase+x-x0], src.Cb[ci], src.Cr[ci])
					sr += uint64(r)
					sg += uint64(g)
					sb += uint64(bl)
					n++
				}
			}
			if n > 0 {
				dst := (gy*visualSampleSide + gx) * 3
				out[dst] = uint8(sr / n)
				out[dst+1] = uint8(sg / n)
				out[dst+2] = uint8(sb / n)
			}
		}
	}
}

func sampleRGB48Gray(src *image.Gray, b image.Rectangle, w, h int, out *[visualSampleSide * visualSampleSide * 3]uint8) {
	for gy := 0; gy < visualSampleSide; gy++ {
		y0 := b.Min.Y + gy*h/visualSampleSide
		y1 := min(b.Max.Y, max(y0+1, b.Min.Y+(gy+1)*h/visualSampleSide))
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := b.Min.X + gx*w/visualSampleSide
			x1 := min(b.Max.X, max(x0+1, b.Min.X+(gx+1)*w/visualSampleSide))
			var sum, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					sum += uint64(src.Pix[row+x-src.Rect.Min.X])
					n++
				}
			}
			if n > 0 {
				v := uint8(sum / n)
				dst := (gy*visualSampleSide + gx) * 3
				out[dst], out[dst+1], out[dst+2] = v, v, v
			}
		}
	}
}
