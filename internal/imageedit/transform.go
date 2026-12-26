package imageedit

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// toNRGBA 统一成 8 位 RGBA，后面的处理都在它上面做。对 *image.YCbCr 和 *image.RGBA 走直接切片快路径，避免逐像素接口拆箱。
func toNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok {
		return n
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch s := src.(type) {
	case *image.RGBA:
		copyOpaqueOrUnpremulRGBA(dst, s, b)
		return dst
	case *image.YCbCr:
		var xShift, yShift uint
		ok := true
		switch s.SubsampleRatio {
		case image.YCbCrSubsampleRatio444:
			xShift, yShift = 0, 0
		case image.YCbCrSubsampleRatio422:
			xShift, yShift = 1, 0
		case image.YCbCrSubsampleRatio420:
			xShift, yShift = 1, 1
		case image.YCbCrSubsampleRatio440:
			xShift, yShift = 0, 1
		case image.YCbCrSubsampleRatio411:
			xShift, yShift = 2, 0
		case image.YCbCrSubsampleRatio410:
			xShift, yShift = 2, 1
		default:
			ok = false
		}
		if ok {
			cxBase := s.Rect.Min.X >> xShift
			bxMin := b.Min.X
			apply := func(y0, y1 int) {
				for y := y0; y < y1; y++ {
					sy := b.Min.Y + y
					cy := (sy >> yShift) - (s.Rect.Min.Y >> yShift)
					cbRow := s.Cb[cy*s.CStride:]
					crRow := s.Cr[cy*s.CStride:]
					yOff := (sy-s.Rect.Min.Y)*s.YStride + (bxMin - s.Rect.Min.X)
					yPix := s.Y[yOff : yOff+w]
					dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
					for x := 0; x < w; x++ {
						ci := ((bxMin + x) >> xShift) - cxBase
						r, g, bl := color.YCbCrToRGB(yPix[x], cbRow[ci], crRow[ci])
						i := x * 4
						dRow[i] = r
						dRow[i+1] = g
						dRow[i+2] = bl
						dRow[i+3] = 255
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
	case *image.Gray:
		for y := 0; y < h; y++ {
			sRow := s.Pix[(b.Min.Y+y-s.Rect.Min.Y)*s.Stride+(b.Min.X-s.Rect.Min.X):]
			dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			for x := 0; x < w; x++ {
				v := sRow[x]
				i := x * 4
				dRow[i], dRow[i+1], dRow[i+2], dRow[i+3] = v, v, v, 255
			}
		}
		return dst
	}
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func copyOpaqueOrUnpremulRGBA(dst *image.NRGBA, s *image.RGBA, b image.Rectangle) {
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		sOff := (b.Min.Y+y-s.Rect.Min.Y)*s.Stride + (b.Min.X-s.Rect.Min.X)*4
		sRow := s.Pix[sOff : sOff+w*4]
		dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
		opaqueRow := true
		for i := 3; i < len(sRow); i += 4 {
			if sRow[i] != 255 {
				opaqueRow = false
				break
			}
		}
		if opaqueRow {
			copy(dRow, sRow)
			continue
		}
		for i := 0; i < len(sRow); i += 4 {
			a := uint32(sRow[i+3])
			if a == 255 {
				dRow[i], dRow[i+1], dRow[i+2], dRow[i+3] = sRow[i], sRow[i+1], sRow[i+2], 255
			} else if a == 0 {
				dRow[i], dRow[i+1], dRow[i+2], dRow[i+3] = 0, 0, 0, 0
			} else {
				dRow[i] = uint8(min(255, (uint32(sRow[i])*255)/a))
				dRow[i+1] = uint8(min(255, (uint32(sRow[i+1])*255)/a))
				dRow[i+2] = uint8(min(255, (uint32(sRow[i+2])*255)/a))
				dRow[i+3] = uint8(a)
			}
		}
	}
}

// nrgbaAsRGBA 零拷贝共享底层 Pix 给仅接受 *image.RGBA 快路径的 stdlib jpeg.Encode。
// 调用方必须保证 src 已是不透明（alpha 全为 255）的 *image.NRGBA，且编码器不会修改像素。
func nrgbaAsRGBA(src *image.NRGBA) *image.RGBA {
	return &image.RGBA{
		Pix:    src.Pix,
		Stride: src.Stride,
		Rect:   src.Rect,
	}
}

func cropImage(src *image.NRGBA, x, y, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), src, image.Pt(x, y), draw.Src)
	return dst
}

// rotateImage 顺时针旋转。90/270 使用 32×32 分块并行转置以消除缓存未命中。
func rotateImage(src *image.NRGBA, deg int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	const tile = 32
	switch deg {
	case 90:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		tileRows := (w + tile - 1) / tile
		apply := func(t0, t1 int) {
			for tr := t0; tr < t1; tr++ {
				dy0 := tr * tile
				dy1 := min(w, dy0+tile)
				for dx0 := 0; dx0 < h; dx0 += tile {
					dx1 := min(h, dx0+tile)
					for dy := dy0; dy < dy1; dy++ {
						dBase := dy * dst.Stride
						sCol := dy * 4
						for dx := dx0; dx < dx1; dx++ {
							si := (h-1-dx)*src.Stride + sCol
							di := dBase + dx*4
							dst.Pix[di] = src.Pix[si]
							dst.Pix[di+1] = src.Pix[si+1]
							dst.Pix[di+2] = src.Pix[si+2]
							dst.Pix[di+3] = src.Pix[si+3]
						}
					}
				}
			}
		}
		if w*h >= parallelPixelThreshold {
			parallelRows(tileRows, apply)
		} else {
			apply(0, tileRows)
		}
		return dst
	case 180:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		apply := func(y0, y1 int) {
			for dy := y0; dy < y1; dy++ {
				sRow := (h - 1 - dy) * src.Stride
				dRow := dy * dst.Stride
				for dx := 0; dx < w; dx++ {
					si := sRow + (w-1-dx)*4
					di := dRow + dx*4
					dst.Pix[di] = src.Pix[si]
					dst.Pix[di+1] = src.Pix[si+1]
					dst.Pix[di+2] = src.Pix[si+2]
					dst.Pix[di+3] = src.Pix[si+3]
				}
			}
		}
		if w*h >= parallelPixelThreshold {
			parallelRows(h, apply)
		} else {
			apply(0, h)
		}
		return dst
	case 270:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		tileRows := (w + tile - 1) / tile
		apply := func(t0, t1 int) {
			for tr := t0; tr < t1; tr++ {
				dy0 := tr * tile
				dy1 := min(w, dy0+tile)
				for dx0 := 0; dx0 < h; dx0 += tile {
					dx1 := min(h, dx0+tile)
					for dy := dy0; dy < dy1; dy++ {
						dBase := dy * dst.Stride
						sCol := (w - 1 - dy) * 4
						for dx := dx0; dx < dx1; dx++ {
							si := dx*src.Stride + sCol
							di := dBase + dx*4
							dst.Pix[di] = src.Pix[si]
							dst.Pix[di+1] = src.Pix[si+1]
							dst.Pix[di+2] = src.Pix[si+2]
							dst.Pix[di+3] = src.Pix[si+3]
						}
					}
				}
			}
		}
		if w*h >= parallelPixelThreshold {
			parallelRows(tileRows, apply)
		} else {
			apply(0, tileRows)
		}
		return dst
	default:
		return src
	}
}

// flipHorizontal 左右镜像；flipVertical 上下镜像。
func flipHorizontal(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := y * src.Stride
			for x := 0; x < w; x++ {
				si := row + (w-1-x)*4
				di := row + x*4
				dst.Pix[di] = src.Pix[si]
				dst.Pix[di+1] = src.Pix[si+1]
				dst.Pix[di+2] = src.Pix[si+2]
				dst.Pix[di+3] = src.Pix[si+3]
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

func flipVertical(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		si := (h - 1 - y) * src.Stride
		di := y * dst.Stride
		copy(dst.Pix[di:di+w*4], src.Pix[si:si+w*4])
	}
	return dst
}

func grayscaleImage(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	apply := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			sRow := src.Pix[y*src.Stride : y*src.Stride+w*4]
			dRow := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
			for i := 0; i < len(sRow); i += 4 {
				r, g, b := int(sRow[i]), int(sRow[i+1]), int(sRow[i+2])
				v := uint8((2126*r + 7152*g + 722*b + 5000) / 10000)
				dRow[i] = v
				dRow[i+1] = v
				dRow[i+2] = v
				dRow[i+3] = sRow[i+3]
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

type cubicTap struct {
	start int
	w     []int32 // Q14 weights
}

func catmullRomWeight(t float64) float64 {
	t = math.Abs(t)
	if t >= 2 {
		return 0
	}
	if t < 1 {
		return 1.5*t*t*t - 2.5*t*t + 1
	}
	return -0.5*t*t*t + 2.5*t*t - 4*t + 2
}

func buildCubicTaps(srcLen, dstLen int) ([]cubicTap, []int32) {
	scale := float64(srcLen) / float64(dstLen)
	support := 2.0
	invScale := 1.0
	if scale > 1.0 {
		support *= scale
		invScale = 1.0 / scale
	}
	maxK := int(math.Ceil(support*2)) + 2
	taps := make([]cubicTap, dstLen)
	pool := make([]int32, 0, dstLen*maxK)
	const q = 1 << 14
	fw := make([]float64, 0, maxK)
	for i := 0; i < dstLen; i++ {
		center := (float64(i)+0.5)*scale - 0.5
		left := int(math.Floor(center - support))
		right := int(math.Ceil(center + support))
		if left < 0 {
			left = 0
		}
		if right >= srcLen {
			right = srcLen - 1
		}
		fw = fw[:0]
		var sum float64
		for s := left; s <= right; s++ {
			wt := catmullRomWeight((float64(s) - center) * invScale)
			fw = append(fw, wt)
			sum += wt
		}
		startOff := len(pool)
		var isum int32
		maxIdx := 0
		maxAbs := -1.0
		for k, wt := range fw {
			norm := wt
			if sum != 0 {
				norm = wt / sum
			}
			if math.Abs(norm) > maxAbs {
				maxAbs = math.Abs(norm)
				maxIdx = k
			}
			iw := int32(math.Round(norm * q))
			pool = append(pool, iw)
			isum += iw
		}
		if len(fw) > 0 && isum != q {
			pool[startOff+maxIdx] += q - isum
		}
		taps[i] = cubicTap{start: left, w: pool[startOff:]}
	}
	return taps, pool
}

func resizeImage(src *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw == w && sh == h {
		return src
	}
	if w*h < 16384 && sw*sh < 16384 {
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		return dst
	}
	opaque := isOpaqueNRGBA(src)
	xTaps, _ := buildCubicTaps(sw, w)
	yTaps, _ := buildCubicTaps(sh, h)
	tmp := image.NewNRGBA(image.Rect(0, 0, w, sh))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	const round = 1 << 13

	// Horizontal pass (parallel over source rows).
	parallelRows(sh, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			sRow := src.Pix[y*src.Stride:]
			tRow := tmp.Pix[y*tmp.Stride:]
			for dx := 0; dx < w; dx++ {
				tap := xTaps[dx]
				var r, g, b, a int32
				si := tap.start * 4
				for _, wt := range tap.w {
					r += int32(sRow[si]) * wt
					g += int32(sRow[si+1]) * wt
					b += int32(sRow[si+2]) * wt
					if !opaque {
						a += int32(sRow[si+3]) * wt
					}
					si += 4
				}
				di := dx * 4
				tRow[di] = clampInt32Byte((r + round) >> 14)
				tRow[di+1] = clampInt32Byte((g + round) >> 14)
				tRow[di+2] = clampInt32Byte((b + round) >> 14)
				if opaque {
					tRow[di+3] = 255
				} else {
					tRow[di+3] = clampInt32Byte((a + round) >> 14)
				}
			}
		}
	})

	// Vertical pass (parallel over dest rows, row-major accumulator).
	parallelRows(h, func(y0, y1 int) {
		acc := make([]int32, w*4)
		for dy := y0; dy < y1; dy++ {
			tap := yTaps[dy]
			clear(acc)
			for k, wt := range tap.w {
				tRow := tmp.Pix[(tap.start+k)*tmp.Stride : (tap.start+k)*tmp.Stride+w*4]
				if opaque {
					for i := 0; i < len(tRow); i += 4 {
						acc[i] += int32(tRow[i]) * wt
						acc[i+1] += int32(tRow[i+1]) * wt
						acc[i+2] += int32(tRow[i+2]) * wt
					}
				} else {
					for i := 0; i < len(tRow); i += 4 {
						acc[i] += int32(tRow[i]) * wt
						acc[i+1] += int32(tRow[i+1]) * wt
						acc[i+2] += int32(tRow[i+2]) * wt
						acc[i+3] += int32(tRow[i+3]) * wt
					}
				}
			}
			dRow := dst.Pix[dy*dst.Stride : dy*dst.Stride+w*4]
			if opaque {
				for i := 0; i < len(dRow); i += 4 {
					dRow[i] = clampInt32Byte((acc[i] + round) >> 14)
					dRow[i+1] = clampInt32Byte((acc[i+1] + round) >> 14)
					dRow[i+2] = clampInt32Byte((acc[i+2] + round) >> 14)
					dRow[i+3] = 255
				}
			} else {
				for i := 0; i < len(dRow); i += 4 {
					dRow[i] = clampInt32Byte((acc[i] + round) >> 14)
					dRow[i+1] = clampInt32Byte((acc[i+1] + round) >> 14)
					dRow[i+2] = clampInt32Byte((acc[i+2] + round) >> 14)
					dRow[i+3] = clampInt32Byte((acc[i+3] + round) >> 14)
				}
			}
		}
	})
	return dst
}

// containImage 等比缩进目标画布并居中，空出来的地方铺白色。
func containImage(src *image.NRGBA, w, h int, upscale bool) *image.NRGBA {
	return containWithColor(src, w, h, upscale, color.NRGBA{255, 255, 255, 255})
}

func containWithColor(src *image.NRGBA, w, h int, upscale bool, bg color.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	fillNRGBA(dst, bg)
	nw, nh := containedSize(src.Bounds().Dx(), src.Bounds().Dy(), w, h)
	if upscale {
		scale := min(float64(w)/float64(src.Bounds().Dx()), float64(h)/float64(src.Bounds().Dy()))
		nw = max(1, int(math.Round(float64(src.Bounds().Dx())*scale)))
		nh = max(1, int(math.Round(float64(src.Bounds().Dy())*scale)))
	}
	x := (w - nw) / 2
	y := (h - nh) / 2
	scaled := resizeImage(src, nw, nh)
	draw.Draw(dst, image.Rect(x, y, x+nw, y+nh), scaled, scaled.Bounds().Min, draw.Over)
	return dst
}

// flattenWhite 把透明区域铺到白底上，JPEG 输出前使用；不透明图直接返回零拷贝。
func flattenWhite(src *image.NRGBA) *image.NRGBA {
	if isOpaqueNRGBA(src) {
		return src
	}
	dst := image.NewNRGBA(src.Bounds())
	fillNRGBA(dst, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	return dst
}

func fillNRGBA(dst *image.NRGBA, c color.NRGBA) {
	row := make([]byte, dst.Stride)
	for x := 0; x < dst.Bounds().Dx(); x++ {
		row[x*4] = c.R
		row[x*4+1] = c.G
		row[x*4+2] = c.B
		row[x*4+3] = c.A
	}
	for y := 0; y < dst.Bounds().Dy(); y++ {
		copy(dst.Pix[y*dst.Stride:(y+1)*dst.Stride], row)
	}
}
