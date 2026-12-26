package imageedit

import (
	"image"
	"math"
	"runtime"
	"sync"
)

const parallelPixelThreshold = 1 << 16 // 64K pixels

func parallelWorkers(n int) int {
	w := runtime.GOMAXPROCS(0)
	if w > 12 {
		w = 12
	}
	if w < 1 {
		w = 1
	}
	if n < w {
		return n
	}
	return w
}

func parallelRows(h int, fn func(y0, y1 int)) {
	if h <= 0 {
		return
	}
	workers := parallelWorkers(h)
	if workers <= 1 {
		fn(0, h)
		return
	}
	var wg sync.WaitGroup
	rowsPer := (h + workers - 1) / workers
	for w := 0; w < workers; w++ {
		y0 := w * rowsPer
		if y0 >= h {
			break
		}
		y1 := min(h, y0+rowsPer)
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			fn(y0, y1)
		}(y0, y1)
	}
	wg.Wait()
}

func isOpaqueNRGBA(src *image.NRGBA) bool {
	if src == nil {
		return true
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	pix := src.Pix
	stride := src.Stride
	if stride == w*4 {
		for i := 3; i < len(pix); i += 4 {
			if pix[i] != 255 {
				return false
			}
		}
		return true
	}
	for y := 0; y < h; y++ {
		row := pix[y*stride : y*stride+w*4]
		for i := 3; i < len(row); i += 4 {
			if row[i] != 255 {
				return false
			}
		}
	}
	return true
}

func clampInt32Byte(v int32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

// adjustTone 依次应用亮度、饱和度、对比度。数值都是 -100..100，0 不变。
func adjustTone(src *image.NRGBA, brightness, contrast, saturation int) {
	if brightness == 0 && contrast == 0 && saturation == 0 {
		return
	}
	bf := 1 + float64(brightness)/100
	sf := 1 + float64(saturation)/100
	gain := 1 + float64(contrast)/100
	offset := 128 * (1 - gain)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()

	// Fast 1D LUT path when saturation == 0.
	if saturation == 0 {
		var lut [256]uint8
		for i := 0; i < 256; i++ {
			v := float64(i)
			if brightness != 0 {
				v *= bf
			}
			if contrast != 0 {
				v = v*gain + offset
			}
			lut[i] = clampByte(v)
		}
		apply := func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				row := src.Pix[y*src.Stride : y*src.Stride+w*4]
				for i := 0; i < len(row); i += 4 {
					row[i] = lut[row[i]]
					row[i+1] = lut[row[i+1]]
					row[i+2] = lut[row[i+2]]
				}
			}
		}
		if w*h >= parallelPixelThreshold {
			parallelRows(h, apply)
		} else {
			apply(0, h)
		}
		return
	}

	// Compose brightness -> saturation -> contrast into exact fixed-point 3x3 affine LUTs (1<<16 scale).
	// For channel c in {r,g,b}:
	//   r' = gain * bf * ( (0.2126 + 0.7874*sf)*r + (0.7152 - 0.7152*sf)*g + (0.0722 - 0.0722*sf)*b ) + offset
	const fpScale = 1 << 16
	const fpHalf = 1 << 15
	k := bf * gain
	m00 := k * (0.2126 + 0.7874*sf)
	m01 := k * (0.7152 - 0.7152*sf)
	m02 := k * (0.0722 - 0.0722*sf)
	m10 := k * (0.2126 - 0.2126*sf)
	m11 := k * (0.7152 + 0.2848*sf)
	m12 := k * (0.0722 - 0.0722*sf)
	m20 := k * (0.2126 - 0.2126*sf)
	m21 := k * (0.7152 - 0.7152*sf)
	m22 := k * (0.0722 + 0.9278*sf)
	offFP := int32(math.Round(offset*fpScale)) + fpHalf

	var t00, t01, t02, t10, t11, t12, t20, t21, t22 [256]int32
	for i := 0; i < 256; i++ {
		fi := float64(i) * fpScale
		t00[i] = int32(math.Round(m00 * fi))
		t01[i] = int32(math.Round(m01 * fi))
		t02[i] = int32(math.Round(m02 * fi))
		t10[i] = int32(math.Round(m10 * fi))
		t11[i] = int32(math.Round(m11 * fi))
		t12[i] = int32(math.Round(m12 * fi))
		t20[i] = int32(math.Round(m20 * fi))
		t21[i] = int32(math.Round(m21 * fi))
		t22[i] = int32(math.Round(m22 * fi))
	}
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := src.Pix[y*src.Stride : y*src.Stride+w*4]
			for i := 0; i < len(row); i += 4 {
				r, g, b := row[i], row[i+1], row[i+2]
				row[i] = clampInt32Byte((t00[r] + t01[g] + t02[b] + offFP) >> 16)
				row[i+1] = clampInt32Byte((t10[r] + t11[g] + t12[b] + offFP) >> 16)
				row[i+2] = clampInt32Byte((t20[r] + t21[g] + t22[b] + offFP) >> 16)
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
}

// blurImage 高斯模糊。小半径用精确卷积，大半径用三次盒式模糊近似，
// 这样 sigma 50 也不会慢到不可用。颜色按预乘 alpha 处理，透明边缘不发黑。
func blurImage(src *image.NRGBA, sigma float64) *image.NRGBA {
	if sigma <= 0 {
		return src
	}
	opaque := isOpaqueNRGBA(src)
	work := src
	if !opaque {
		work = premultiply(src)
	}
	var out *image.NRGBA
	if sigma < 2 {
		out = gaussianBlur(work, sigma, opaque)
	} else {
		radius := int(math.Round((math.Sqrt(4*sigma*sigma+1) - 1) / 2))
		if radius < 1 {
			radius = 1
		}
		bufA := image.NewNRGBA(src.Bounds())
		bufB := image.NewNRGBA(src.Bounds())
		in := work
		for i := 0; i < 3; i++ {
			boxBlurHorizontal(in, bufA, radius, opaque)
			boxBlurVertical(bufA, bufB, radius, opaque)
			in = bufB
			if i < 2 {
				// Next pass reads bufB -> writes bufA -> writes bufB (or ping-pong with bufB always final!).
				// Already bufA is scratch and bufB holds the result after each H+V pair.
			}
		}
		out = bufB
	}
	if !opaque {
		return unpremultiply(out)
	}
	return out
}

// sharpenImage 用 unsharp mask 提清晰度：原图加上与原图减模糊图的差，融合进纵向卷积省去整幅模糊缓冲。
func sharpenImage(src *image.NRGBA) *image.NRGBA {
	const sigma = 1.0
	kernel, radius := buildFixedGaussKernel(sigma)
	tmp := image.NewNRGBA(src.Bounds())
	dst := image.NewNRGBA(src.Bounds())
	opaque := isOpaqueNRGBA(src)
	gaussHorizontal(src, tmp, kernel, radius, opaque)
	gaussVerticalFused(tmp, src, dst, kernel, radius, true, opaque)
	return dst
}

func buildFixedGaussKernel(sigma float64) ([]uint32, int) {
	radius := int(math.Ceil(sigma * 3))
	if radius < 1 {
		radius = 1
	}
	fk := make([]float64, radius*2+1)
	var sum float64
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		fk[i+radius] = v
		sum += v
	}
	const q = 1 << 15
	ik := make([]uint32, len(fk))
	var isum uint32
	for i, v := range fk {
		w := uint32(math.Round(v / sum * q))
		ik[i] = w
		isum += w
	}
	if isum != q {
		ik[radius] += q - isum
	}
	return ik, radius
}

func premultiply(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			for i := 0; i < len(row); i += 4 {
				a := uint32(row[i+3])
				if a == 255 {
					continue
				}
				row[i] = uint8((uint32(row[i]) * a) / 255)
				row[i+1] = uint8((uint32(row[i+1]) * a) / 255)
				row[i+2] = uint8((uint32(row[i+2]) * a) / 255)
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
	return dst
}

func unpremultiply(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := src.Pix[y*src.Stride : y*src.Stride+w*4]
			for i := 0; i < len(row); i += 4 {
				a := uint32(row[i+3])
				if a == 0 {
					row[i], row[i+1], row[i+2] = 0, 0, 0
					continue
				}
				if a == 255 {
					continue
				}
				r := (uint32(row[i]) * 255) / a
				g := (uint32(row[i+1]) * 255) / a
				b := (uint32(row[i+2]) * 255) / a
				if r > 255 {
					r = 255
				}
				if g > 255 {
					g = 255
				}
				if b > 255 {
					b = 255
				}
				row[i], row[i+1], row[i+2] = uint8(r), uint8(g), uint8(b)
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
	return src
}

// gaussianBlur 并行定点可分离高斯卷积（行主序缓存友好）。
func gaussianBlur(src *image.NRGBA, sigma float64, opaque bool) *image.NRGBA {
	kernel, radius := buildFixedGaussKernel(sigma)
	tmp := image.NewNRGBA(src.Bounds())
	dst := image.NewNRGBA(src.Bounds())
	gaussHorizontal(src, tmp, kernel, radius, opaque)
	gaussVerticalFused(tmp, nil, dst, kernel, radius, false, opaque)
	return dst
}

func gaussHorizontal(src, dst *image.NRGBA, kernel []uint32, radius int, opaque bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	const round = 1 << 14
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			sRow := src.Pix[y*src.Stride : y*src.Stride+w*4]
			dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			leftEnd := min(w, radius)
			for x := 0; x < leftEnd; x++ {
				var a0, a1, a2, a3 uint32
				for k := -radius; k <= radius; k++ {
					sx := clampInt(x+k, 0, w-1) * 4
					wt := kernel[k+radius]
					a0 += uint32(sRow[sx]) * wt
					a1 += uint32(sRow[sx+1]) * wt
					a2 += uint32(sRow[sx+2]) * wt
					if !opaque {
						a3 += uint32(sRow[sx+3]) * wt
					}
				}
				di := x * 4
				dRow[di] = uint8((a0 + round) >> 15)
				dRow[di+1] = uint8((a1 + round) >> 15)
				dRow[di+2] = uint8((a2 + round) >> 15)
				if opaque {
					dRow[di+3] = 255
				} else {
					dRow[di+3] = uint8((a3 + round) >> 15)
				}
			}
			rightStart := max(leftEnd, w-radius)
			for x := leftEnd; x < rightStart; x++ {
				var a0, a1, a2, a3 uint32
				base := (x - radius) * 4
				for ki, wt := range kernel {
					sx := base + ki*4
					a0 += uint32(sRow[sx]) * wt
					a1 += uint32(sRow[sx+1]) * wt
					a2 += uint32(sRow[sx+2]) * wt
					if !opaque {
						a3 += uint32(sRow[sx+3]) * wt
					}
				}
				di := x * 4
				dRow[di] = uint8((a0 + round) >> 15)
				dRow[di+1] = uint8((a1 + round) >> 15)
				dRow[di+2] = uint8((a2 + round) >> 15)
				if opaque {
					dRow[di+3] = 255
				} else {
					dRow[di+3] = uint8((a3 + round) >> 15)
				}
			}
			for x := rightStart; x < w; x++ {
				var a0, a1, a2, a3 uint32
				for k := -radius; k <= radius; k++ {
					sx := clampInt(x+k, 0, w-1) * 4
					wt := kernel[k+radius]
					a0 += uint32(sRow[sx]) * wt
					a1 += uint32(sRow[sx+1]) * wt
					a2 += uint32(sRow[sx+2]) * wt
					if !opaque {
						a3 += uint32(sRow[sx+3]) * wt
					}
				}
				di := x * 4
				dRow[di] = uint8((a0 + round) >> 15)
				dRow[di+1] = uint8((a1 + round) >> 15)
				dRow[di+2] = uint8((a2 + round) >> 15)
				if opaque {
					dRow[di+3] = 255
				} else {
					dRow[di+3] = uint8((a3 + round) >> 15)
				}
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
}

func gaussVerticalFused(tmp, orig, dst *image.NRGBA, kernel []uint32, radius int, sharpen, opaque bool) {
	w, h := tmp.Bounds().Dx(), tmp.Bounds().Dy()
	const round = 1 << 14
	apply := func(y0, y1 int) {
		acc := make([]uint32, w*4)
		for y := y0; y < y1; y++ {
			clear(acc)
			for k := -radius; k <= radius; k++ {
				sy := clampInt(y+k, 0, h-1)
				sRow := tmp.Pix[sy*tmp.Stride : sy*tmp.Stride+w*4]
				wt := kernel[k+radius]
				if opaque {
					for i := 0; i < len(sRow); i += 4 {
						acc[i] += uint32(sRow[i]) * wt
						acc[i+1] += uint32(sRow[i+1]) * wt
						acc[i+2] += uint32(sRow[i+2]) * wt
					}
				} else {
					for i := 0; i < len(sRow); i += 4 {
						acc[i] += uint32(sRow[i]) * wt
						acc[i+1] += uint32(sRow[i+1]) * wt
						acc[i+2] += uint32(sRow[i+2]) * wt
						acc[i+3] += uint32(sRow[i+3]) * wt
					}
				}
			}
			dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			if sharpen {
				oRow := orig.Pix[y*orig.Stride : y*orig.Stride+w*4]
				for i := 0; i < len(dRow); i += 4 {
					br := int32((acc[i] + round) >> 15)
					bg := int32((acc[i+1] + round) >> 15)
					bb := int32((acc[i+2] + round) >> 15)
					dRow[i] = clampInt32Byte(2*int32(oRow[i]) - br)
					dRow[i+1] = clampInt32Byte(2*int32(oRow[i+1]) - bg)
					dRow[i+2] = clampInt32Byte(2*int32(oRow[i+2]) - bb)
					dRow[i+3] = oRow[i+3]
				}
			} else if opaque {
				for i := 0; i < len(dRow); i += 4 {
					dRow[i] = uint8((acc[i] + round) >> 15)
					dRow[i+1] = uint8((acc[i+1] + round) >> 15)
					dRow[i+2] = uint8((acc[i+2] + round) >> 15)
					dRow[i+3] = 255
				}
			} else {
				for i := 0; i < len(dRow); i += 4 {
					dRow[i] = uint8((acc[i] + round) >> 15)
					dRow[i+1] = uint8((acc[i+1] + round) >> 15)
					dRow[i+2] = uint8((acc[i+2] + round) >> 15)
					dRow[i+3] = uint8((acc[i+3] + round) >> 15)
				}
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
}

// boxBlurHorizontal 并行横向盒式模糊，滑动窗口 + 乘法逆元替代整除。
func boxBlurHorizontal(src, dst *image.NRGBA, radius int, opaque bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	window := uint32(radius*2 + 1)
	inv := (uint64(1) << 24) / uint64(window)
	if inv*uint64(window) < (uint64(1) << 24) {
		inv++
	}
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			sRow := src.Pix[y*src.Stride : y*src.Stride+w*4]
			dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			var a0, a1, a2, a3 int32
			for k := -radius; k <= radius; k++ {
				i := clampInt(k, 0, w-1) * 4
				a0 += int32(sRow[i])
				a1 += int32(sRow[i+1])
				a2 += int32(sRow[i+2])
				if !opaque {
					a3 += int32(sRow[i+3])
				}
			}
			for x := 0; x < w; x++ {
				di := x * 4
				dRow[di] = uint8((uint64(a0) * inv) >> 24)
				dRow[di+1] = uint8((uint64(a1) * inv) >> 24)
				dRow[di+2] = uint8((uint64(a2) * inv) >> 24)
				if opaque {
					dRow[di+3] = 255
				} else {
					dRow[di+3] = uint8((uint64(a3) * inv) >> 24)
				}
				xo := x - radius
				if xo < 0 {
					xo = 0
				}
				xn := x + radius + 1
				if xn >= w {
					xn = w - 1
				}
				io := xo * 4
				in := xn * 4
				a0 += int32(sRow[in]) - int32(sRow[io])
				a1 += int32(sRow[in+1]) - int32(sRow[io+1])
				a2 += int32(sRow[in+2]) - int32(sRow[io+2])
				if !opaque {
					a3 += int32(sRow[in+3]) - int32(sRow[io+3])
				}
			}
		}
	}
	if w*h >= parallelPixelThreshold {
		parallelRows(h, apply)
	} else {
		apply(0, h)
	}
}

// boxBlurVertical 按 64 像素宽条带分块并行做行主序纵向滑动窗口模糊，彻底消除列主序缓存未命中。
func boxBlurVertical(src, dst *image.NRGBA, radius int, opaque bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	window := uint32(radius*2 + 1)
	inv := (uint64(1) << 24) / uint64(window)
	if inv*uint64(window) < (uint64(1) << 24) {
		inv++
	}
	const stripW = 64
	numStrips := (w + stripW - 1) / stripW
	run := func(s0, s1 int) {
		var acc [stripW * 4]int32
		for s := s0; s < s1; s++ {
			x0 := s * stripW
			sw := min(stripW, w-x0)
			swBytes := sw * 4
			clear(acc[:swBytes])
			for k := -radius; k <= radius; k++ {
				sy := clampInt(k, 0, h-1)
				sRow := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x0*4+swBytes]
				if opaque {
					for i := 0; i < swBytes; i += 4 {
						acc[i] += int32(sRow[i])
						acc[i+1] += int32(sRow[i+1])
						acc[i+2] += int32(sRow[i+2])
					}
				} else {
					for i := 0; i < swBytes; i += 4 {
						acc[i] += int32(sRow[i])
						acc[i+1] += int32(sRow[i+1])
						acc[i+2] += int32(sRow[i+2])
						acc[i+3] += int32(sRow[i+3])
					}
				}
			}
			for y := 0; y < h; y++ {
				dRow := dst.Pix[y*dst.Stride+x0*4 : y*dst.Stride+x0*4+swBytes]
				if opaque {
					for i := 0; i < swBytes; i += 4 {
						dRow[i] = uint8((uint64(acc[i]) * inv) >> 24)
						dRow[i+1] = uint8((uint64(acc[i+1]) * inv) >> 24)
						dRow[i+2] = uint8((uint64(acc[i+2]) * inv) >> 24)
						dRow[i+3] = 255
					}
				} else {
					for i := 0; i < swBytes; i += 4 {
						dRow[i] = uint8((uint64(acc[i]) * inv) >> 24)
						dRow[i+1] = uint8((uint64(acc[i+1]) * inv) >> 24)
						dRow[i+2] = uint8((uint64(acc[i+2]) * inv) >> 24)
						dRow[i+3] = uint8((uint64(acc[i+3]) * inv) >> 24)
					}
				}
				yo := y - radius
				if yo < 0 {
					yo = 0
				}
				yn := y + radius + 1
				if yn >= h {
					yn = h - 1
				}
				oRow := src.Pix[yo*src.Stride+x0*4 : yo*src.Stride+x0*4+swBytes]
				nRow := src.Pix[yn*src.Stride+x0*4 : yn*src.Stride+x0*4+swBytes]
				if opaque {
					for i := 0; i < swBytes; i += 4 {
						acc[i] += int32(nRow[i]) - int32(oRow[i])
						acc[i+1] += int32(nRow[i+1]) - int32(oRow[i+1])
						acc[i+2] += int32(nRow[i+2]) - int32(oRow[i+2])
					}
				} else {
					for i := 0; i < swBytes; i += 4 {
						acc[i] += int32(nRow[i]) - int32(oRow[i])
						acc[i+1] += int32(nRow[i+1]) - int32(oRow[i+1])
						acc[i+2] += int32(nRow[i+2]) - int32(oRow[i+2])
						acc[i+3] += int32(nRow[i+3]) - int32(oRow[i+3])
					}
				}
			}
		}
	}
	if w*h >= parallelPixelThreshold && numStrips > 1 {
		parallelRows(numStrips, run)
	} else {
		run(0, numStrips)
	}
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
