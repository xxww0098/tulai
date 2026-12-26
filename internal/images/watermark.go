package images

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

//go:embed watermarks
var watermarkFiles embed.FS

type watermarkStyle struct {
	file, platform string
	ref, x, y      int
	topLeft        bool
}

var watermarkStyles = []watermarkStyle{
	{"doubao.png", "豆包", 1536, 31, 27, false},
	{"qwen.png", "千问", 2048, 62, 63, false},
	{"qwen-label.png", "千问", 2048, 57, 57, true},
	{"qwen-intl.png", "千问国际", 1536, 44, 44, false},
	{"qwen-intl-1792.png", "千问国际", 1792, 51, 51, false},
	{"jimeng-label.png", "即梦", 2048, 46, 45, true},
	{"qwen-label.png", "即梦", 2048, 57, 57, true},
}

var (
	watermarkTplOnce sync.Once
	watermarkTplMap  map[string]image.Image
	watermarkTplErr  error
	watermarkHPCache sync.Map // key: tplHPKey -> cachedTemplateHP
)

type tplHPKey struct {
	tpl    image.Image
	tw, th int
}

type cachedTemplateHP struct {
	hp    []float64
	total float64
}

func getTemplateHP(template image.Image, tw, th int) ([]float64, float64) {
	key := tplHPKey{tpl: template, tw: tw, th: th}
	if v, ok := watermarkHPCache.Load(key); ok {
		c := v.(cachedTemplateHP)
		return c.hp, c.total
	}
	tp := watermarkHighPass(resize(template, tw, th))
	total := 0.0
	for _, v := range tp {
		total += v * v
	}
	watermarkHPCache.Store(key, cachedTemplateHP{hp: tp, total: total})
	return tp, total
}

func loadWatermarkTemplate(file string) (image.Image, error) {
	watermarkTplOnce.Do(func() {
		watermarkTplMap = make(map[string]image.Image, len(watermarkStyles))
		for _, s := range watermarkStyles {
			if _, ok := watermarkTplMap[s.file]; ok {
				continue
			}
			data, err := watermarkFiles.ReadFile("watermarks/" + s.file)
			if err != nil {
				watermarkTplErr = fmt.Errorf("读取水印模板: %w", err)
				return
			}
			tpl, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				watermarkTplErr = fmt.Errorf("解析水印模板: %w", err)
				return
			}
			watermarkTplMap[s.file] = tpl
		}
	})
	if watermarkTplErr != nil {
		return nil, watermarkTplErr
	}
	tpl, ok := watermarkTplMap[file]
	if !ok {
		return nil, fmt.Errorf("读取水印模板: 未知模板 %s", file)
	}
	return tpl, nil
}

// RemoveWatermark 匹配已校准的角落水印并局部修复；原图不变，未匹配时不返回处理版。
func RemoveWatermark(ctx context.Context, src image.Image, platform string) (image.Image, bool, error) {
	return removeWatermark(ctx, src, platform, false)
}

// RemoveWashWatermark includes the calibrated domestic and international Qwen editor marks.
func RemoveWashWatermark(ctx context.Context, src image.Image, platform string) (image.Image, bool, error) {
	return removeWatermark(ctx, src, platform, true)
}

func cloneToNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	w, h := b.Dx(), b.Dy()
	switch s := src.(type) {
	case *image.NRGBA:
		if s.Stride == dst.Stride && s.Rect == b {
			copy(dst.Pix, s.Pix)
			return dst
		}
		rowBytes := w * 4
		for y := 0; y < h; y++ {
			sOff := (y+b.Min.Y-s.Rect.Min.Y)*s.Stride + (b.Min.X-s.Rect.Min.X)*4
			dOff := y * dst.Stride
			copy(dst.Pix[dOff:dOff+rowBytes], s.Pix[sOff:sOff+rowBytes])
		}
		return dst
	case *image.RGBA:
		for y := 0; y < h; y++ {
			sOff := (y+b.Min.Y-s.Rect.Min.Y)*s.Stride + (b.Min.X-s.Rect.Min.X)*4
			dOff := y * dst.Stride
			sRow := s.Pix[sOff : sOff+w*4]
			dRow := dst.Pix[dOff : dOff+w*4]
			for x := 0; x < w*4; x += 4 {
				a := sRow[x+3]
				if a == 255 {
					dRow[x] = sRow[x]
					dRow[x+1] = sRow[x+1]
					dRow[x+2] = sRow[x+2]
					dRow[x+3] = 255
				} else if a == 0 {
					dRow[x] = 0
					dRow[x+1] = 0
					dRow[x+2] = 0
					dRow[x+3] = 0
				} else {
					a32 := uint32(a)
					dRow[x] = uint8(((uint32(sRow[x]) * 0xffff) / a32) >> 8)
					dRow[x+1] = uint8(((uint32(sRow[x+1]) * 0xffff) / a32) >> 8)
					dRow[x+2] = uint8(((uint32(sRow[x+2]) * 0xffff) / a32) >> 8)
					dRow[x+3] = a
				}
			}
		}
		return dst
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			dOff := (y - b.Min.Y) * dst.Stride
			for x := b.Min.X; x < b.Max.X; x++ {
				yi := s.YOffset(x, y)
				ci := s.COffset(x, y)
				r, g, bl := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
				dst.Pix[dOff] = r
				dst.Pix[dOff+1] = g
				dst.Pix[dOff+2] = bl
				dst.Pix[dOff+3] = 255
				dOff += 4
			}
		}
		return dst
	default:
		draw.Draw(dst, b, src, b.Min, draw.Src)
		return dst
	}
}

func cloneToNRGBA64(src image.Image) *image.NRGBA64 {
	b := src.Bounds()
	dst := image.NewNRGBA64(b)
	if s, ok := src.(*image.NRGBA64); ok {
		if s.Stride == dst.Stride && s.Rect == b {
			copy(dst.Pix, s.Pix)
			return dst
		}
		rowBytes := b.Dx() * 8
		for y := 0; y < b.Dy(); y++ {
			sOff := (y+b.Min.Y-s.Rect.Min.Y)*s.Stride + (b.Min.X-s.Rect.Min.X)*8
			dOff := y * dst.Stride
			copy(dst.Pix[dOff:dOff+rowBytes], s.Pix[sOff:sOff+rowBytes])
		}
		return dst
	}
	draw.Draw(dst, b, src, b.Min, draw.Src)
	return dst
}

func removeWatermark(ctx context.Context, src image.Image, platform string, wash bool) (image.Image, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if src == nil {
		return nil, false, fmt.Errorf("去水印: 无有效图片")
	}
	b := src.Bounds()
	if b.Dx() < 128 || b.Dy() < 128 || int64(b.Dx()) > (32*1024*1024)/int64(b.Dy()) {
		return nil, false, nil
	}
	if platform != "豆包" && platform != "千问" && platform != "千问国际" && platform != "即梦" {
		return nil, false, nil
	}
	isQwen := platform == "千问" || platform == "千问国际"
	isJimeng := platform == "即梦"
	stylePlatform := platform
	intlWash := wash && platform == "千问国际"
	if isQwen && !intlWash {
		stylePlatform = "千问"
	}
	rectangularQwenWash := wash && platform == "千问" && b.Dx() != b.Dy()
	if isQwen && b.Dx() != b.Dy() && !rectangularQwenWash && !intlWash {
		return nil, false, nil
	}
	is16Bit := false
	switch src.ColorModel() {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		is16Bit = true
	}
	short := min(b.Dx(), b.Dy())
	maxEdge, threshold := 2048, 0.85
	if isQwen {
		// 千问在不同输出尺寸重新栅格化「AI生成」字形，缩小后比较轮廓可减轻像素相位差。
		maxEdge, threshold = 768, 0.60
		if rectangularQwenWash {
			maxEdge = 1280 // 保留竖版洗图中字框的细笔画。
		}
	} else if isJimeng {
		// 即梦使用局部对比度归一化高频匹配，可覆盖明暗反差背景与 16 位高精度原图。
		maxEdge, threshold = 768, 0.42
	}
	workScale := math.Min(1, float64(maxEdge)/float64(max(b.Dx(), b.Dy())))
	w, h := int(math.Round(float64(b.Dx())*workScale)), int(math.Round(float64(b.Dy())*workScale))
	var dst8 *image.NRGBA
	var dst16 *image.NRGBA64
	destination := func() draw.Image {
		if is16Bit {
			if dst16 == nil {
				dst16 = cloneToNRGBA64(src)
			}
			return dst16
		}
		if dst8 == nil {
			dst8 = cloneToNRGBA(src)
		}
		return dst8
	}
	nativeRect := func(area image.Rectangle) image.Rectangle {
		return image.Rect(
			b.Min.X+int(math.Round(float64(area.Min.X)/workScale)),
			b.Min.Y+int(math.Round(float64(area.Min.Y)/workScale)),
			b.Min.X+int(math.Round(float64(area.Max.X)/workScale)),
			b.Min.Y+int(math.Round(float64(area.Max.Y)/workScale)),
		)
	}
	applyRepair := func(style watermarkStyle, template image.Image, area image.Rectangle) error {
		destination()
		mapped := nativeRect(area)
		if isJimeng {
			refined, pillDelta, glyphDelta, refineErr := refineJimengMatch(ctx, src, template, mapped)
			if refineErr != nil {
				return refineErr
			}
			return repairJimengWatermark(ctx, newRepairTarget(dst8, dst16), template, refined, pillDelta, glyphDelta)
		}
		radius := max(1, int(math.Ceil(float64(short)/float64(style.ref))))
		if isQwen {
			radius = max(2, int(math.Ceil(5*float64(short)/float64(style.ref))))
		}
		useTexture := !(wash && platform == "千问" && style.topLeft)
		return repairWatermark(ctx, newRepairTarget(dst8, dst16), template, mapped, radius, useTexture)
	}
	var bestJimengStyle watermarkStyle
	var bestJimengTpl image.Image
	var bestJimengArea image.Rectangle
	var bestJimengScore float64
	for _, style := range watermarkStyles {
		legacySquare := intlWash && b.Dx() == b.Dy() && style.platform == "千问"
		if style.platform != stylePlatform && !legacySquare {
			continue
		}
		if style.platform == "千问国际" && (short == 1792) != (style.ref == 1792) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		template, err := loadWatermarkTemplate(style.file)
		if err != nil {
			return nil, false, err
		}
		var (
			area  image.Rectangle
			score float64
		)
		if isJimeng {
			area, score, err = matchJimengTopLeftWatermark(ctx, src, w, h, template, style)
		} else {
			area, score, err = matchWatermarkInCorner(ctx, src, w, h, template, style)
		}
		if err != nil {
			return nil, false, err
		}
		minScore := threshold
		if style.platform == "千问国际" && short == style.ref && score >= 0.35 {
			// Shadows can obscure the mark in the downscaled view. Confirm its native glyph edges at the same location.
			exact, confidence, err := matchQwenIntlNative(ctx, src, template, style)
			if err != nil {
				return nil, false, err
			}
			projected := image.Pt(int(math.Round(float64(exact.Min.X)*workScale)), int(math.Round(float64(exact.Min.Y)*workScale)))
			if confidence >= 0.45 && area.Min.Sub(projected).In(image.Rect(-3, -3, 4, 4)) {
				destination()
				if err := undoQwenIntlOverlay(ctx, newRepairTarget(dst8, dst16), template, exact.Add(b.Min)); err != nil {
					return nil, false, err
				}
				continue
			}
		}
		if rectangularQwenWash && !style.topLeft && score >= 0.44 && score < threshold && max(w, h) > 768 {
			// 浅色底上的千问徽标只剩轮廓。在第二个分辨率确认同一位置，保留原尺寸蒙版。
			scale := 768.0 / float64(max(w, h))
			small, confidence, err := matchWatermarkInCorner(ctx, src, int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale)), template, style)
			if err != nil {
				return nil, false, err
			}
			expected := image.Pt(int(math.Round(float64(area.Min.X)*scale)), int(math.Round(float64(area.Min.Y)*scale)))
			if confidence >= 0.55 && small.Min.Sub(expected).In(image.Rect(-3, -3, 4, 4)) {
				minScore = 0.44
			}
		}
		if wash && platform == "千问" && style.topLeft && score >= 0.28 {
			// 在近白纯底上，浅灰字框有时只剩轮廓，必须同时确认整块背景和四边的颜色。
			patch := nativeRect(area).Inset(-max(3, short/180)).Intersect(b)
			if bg := paleWashLabelBackground(src, patch); bg != nil {
				draw.Draw(destination(), patch, image.NewUniform(bg), image.Point{}, draw.Src)
				continue
			}
		}
		if rectangularQwenWash && style.topLeft && (dst8 != nil || dst16 != nil) {
			// 已确认右下徽标时，可以识别浅色画面中只剩轮廓的左上标签。
			minScore = 0.36
		}
		if score < minScore {
			continue
		}
		if isJimeng {
			if score > bestJimengScore {
				bestJimengStyle, bestJimengTpl, bestJimengArea, bestJimengScore = style, template, area, score
			}
			continue
		}
		if err := applyRepair(style, template, area); err != nil {
			return nil, false, err
		}
	}
	if isJimeng && bestJimengScore >= threshold {
		if err := applyRepair(bestJimengStyle, bestJimengTpl, bestJimengArea); err != nil {
			return nil, false, err
		}
	}
	if dst16 != nil {
		return dst16, true, nil
	}
	if dst8 != nil {
		return dst8, true, nil
	}
	return nil, false, nil
}

func paleWashLabelBackground(src image.Image, rect image.Rectangle) color.Color {
	if rect.Empty() {
		return nil
	}
	r0, g0, b0, _ := src.At(rect.Min.X, rect.Min.Y).RGBA()
	var sumR, sumG, sumB, n uint64
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			r, g, b, a := src.At(x, y).RGBA()
			if a != 65535 || min(r, g, b) < 205*257 {
				return nil
			}
			if x != rect.Min.X && x != rect.Max.X-1 && y != rect.Min.Y && y != rect.Max.Y-1 {
				continue
			}
			if min(r, g, b) < 235*257 || max(r, r0)-min(r, r0) > 6*257 ||
				max(g, g0)-min(g, g0) > 6*257 || max(b, b0)-min(b, b0) > 6*257 {
				return nil
			}
			sumR, sumG, sumB, n = sumR+uint64(r), sumG+uint64(g), sumB+uint64(b), n+1
		}
	}
	return color.RGBA64{R: uint16(sumR / n), G: uint16(sumG / n), B: uint16(sumB / n), A: 65535}
}

// extractGrayBuffer 提取任意 image.Image 的 [0,1] 归一化灰度数组，对常见像素格式走零接口拆箱快路径。
func extractGrayBuffer(src image.Image, rect image.Rectangle) []float64 {
	w, h := rect.Dx(), rect.Dy()
	gray := make([]float64, w*h)
	const inv255x3 = 1.0 / (3.0 * 255.0)
	const inv65535x3 = 1.0 / (3.0 * 65535.0)
	switch img := src.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			rowOff := (rect.Min.Y+y-img.Rect.Min.Y)*img.Stride + (rect.Min.X-img.Rect.Min.X)*4
			dstOff := y * w
			for x := 0; x < w; x++ {
				i := rowOff + x*4
				a := float64(img.Pix[i+3])
				if a == 255 {
					gray[dstOff+x] = float64(int(img.Pix[i])+int(img.Pix[i+1])+int(img.Pix[i+2])) * inv255x3
				} else if a > 0 {
					// 与 NRGBA.RGBA() 预乘语义保持一致
					scale := a / (255.0 * 255.0 * 3.0)
					gray[dstOff+x] = float64(int(img.Pix[i])+int(img.Pix[i+1])+int(img.Pix[i+2])) * scale
				}
			}
		}
		return gray
	case *image.RGBA:
		for y := 0; y < h; y++ {
			rowOff := (rect.Min.Y+y-img.Rect.Min.Y)*img.Stride + (rect.Min.X-img.Rect.Min.X)*4
			dstOff := y * w
			for x := 0; x < w; x++ {
				i := rowOff + x*4
				gray[dstOff+x] = float64(int(img.Pix[i])+int(img.Pix[i+1])+int(img.Pix[i+2])) * inv255x3
			}
		}
		return gray
	case *image.Gray:
		for y := 0; y < h; y++ {
			rowOff := (rect.Min.Y+y-img.Rect.Min.Y)*img.Stride + (rect.Min.X - img.Rect.Min.X)
			dstOff := y * w
			for x := 0; x < w; x++ {
				gray[dstOff+x] = float64(img.Pix[rowOff+x]) / 255.0
			}
		}
		return gray
	case *image.YCbCr:
		for y := 0; y < h; y++ {
			sy := rect.Min.Y + y
			dstOff := y * w
			for x := 0; x < w; x++ {
				sx := rect.Min.X + x
				yi := img.YOffset(sx, sy)
				ci := img.COffset(sx, sy)
				r, g, bl := color.YCbCrToRGB(img.Y[yi], img.Cb[ci], img.Cr[ci])
				gray[dstOff+x] = float64(int(r)+int(g)+int(bl)) * inv255x3
			}
		}
		return gray
	case *image.RGBA64:
		for y := 0; y < h; y++ {
			rowOff := (rect.Min.Y+y-img.Rect.Min.Y)*img.Stride + (rect.Min.X-img.Rect.Min.X)*8
			dstOff := y * w
			for x := 0; x < w; x++ {
				i := rowOff + x*8
				r := int(img.Pix[i])<<8 | int(img.Pix[i+1])
				g := int(img.Pix[i+2])<<8 | int(img.Pix[i+3])
				bl := int(img.Pix[i+4])<<8 | int(img.Pix[i+5])
				gray[dstOff+x] = float64(r+g+bl) * inv65535x3
			}
		}
		return gray
	case *image.NRGBA64:
		for y := 0; y < h; y++ {
			rowOff := (rect.Min.Y+y-img.Rect.Min.Y)*img.Stride + (rect.Min.X-img.Rect.Min.X)*8
			dstOff := y * w
			for x := 0; x < w; x++ {
				i := rowOff + x*8
				a := float64(int(img.Pix[i+6])<<8 | int(img.Pix[i+7]))
				if a == 65535 {
					r := int(img.Pix[i])<<8 | int(img.Pix[i+1])
					g := int(img.Pix[i+2])<<8 | int(img.Pix[i+3])
					bl := int(img.Pix[i+4])<<8 | int(img.Pix[i+5])
					gray[dstOff+x] = float64(r+g+bl) * inv65535x3
				} else if a > 0 {
					r := int(img.Pix[i])<<8 | int(img.Pix[i+1])
					g := int(img.Pix[i+2])<<8 | int(img.Pix[i+3])
					bl := int(img.Pix[i+4])<<8 | int(img.Pix[i+5])
					scale := a / (65535.0 * 65535.0 * 3.0)
					gray[dstOff+x] = float64(r+g+bl) * scale
				}
			}
		}
		return gray
	default:
		for y := 0; y < h; y++ {
			dstOff := y * w
			for x := 0; x < w; x++ {
				r, g, bl, _ := src.At(rect.Min.X+x, rect.Min.Y+y).RGBA()
				gray[dstOff+x] = float64(r+g+bl) * inv65535x3
			}
		}
		return gray
	}
}

func boxMean(arr []float64, w, h, rad int) []float64 {
	stride := w + 1
	integral := make([]float64, stride*(h+1))
	for y := 0; y < h; y++ {
		row := 0.0
		srcOff := y * w
		prevRow := y * stride
		curRow := (y + 1) * stride
		for x := 0; x < w; x++ {
			row += arr[srcOff+x]
			integral[curRow+x+1] = integral[prevRow+x+1] + row
		}
	}
	out := make([]float64, w*h)
	for y := 0; y < h; y++ {
		y0, y1 := max(0, y-rad), min(h, y+rad+1)
		i0, i1 := y0*stride, y1*stride
		rowOff := y * w
		for x := 0; x < w; x++ {
			x0, x1 := max(0, x-rad), min(w, x+rad+1)
			sum := integral[i1+x1] - integral[i0+x1] - integral[i1+x0] + integral[i0+x0]
			out[rowOff+x] = sum / float64((x1-x0)*(y1-y0))
		}
	}
	return out
}

func highPassWithRad(gray []float64, w, h, rad int) []float64 {
	mean := boxMean(gray, w, h, rad)
	hp := make([]float64, w*h)
	for i := range gray {
		hp[i] = gray[i] - mean[i]
	}
	return hp
}

func highPassFromGray(gray []float64, w, h int) []float64 {
	return highPassWithRad(gray, w, h, 3)
}

func localNormHighPassWithRad(gray []float64, w, h, hpRad, normRad int) []float64 {
	hp := highPassWithRad(gray, w, h, hpRad)
	sq := make([]float64, len(hp))
	for i, v := range hp {
		sq[i] = v * v
	}
	msq := boxMean(sq, w, h, normRad)
	const epsSq = 0.004 * 0.004
	out := make([]float64, len(hp))
	for i, v := range hp {
		out[i] = v / math.Sqrt(msq[i]+epsSq)
	}
	return out
}

func localNormHighPass(gray []float64, w, h int) []float64 {
	return localNormHighPassWithRad(gray, w, h, 3, 7)
}

func watermarkHighPass(src image.Image) []float64 {
	b := src.Bounds()
	return highPassFromGray(extractGrayBuffer(src, b), b.Dx(), b.Dy())
}

// extractWorkROIGray 仅对工作分辨率下角落 ROI 区域采样并提取灰度，避免对整幅 2K/4K 大图做缩放与高通滤波。
func extractWorkROIGray(src image.Image, w, h int, roi image.Rectangle) []float64 {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == w && sh == h {
		return extractGrayBuffer(src, roi.Add(b.Min))
	}
	rw, rh := roi.Dx(), roi.Dy()
	gray := make([]float64, rw*rh)
	// 先裁剪包含 ROI 所需的源图子块，用 x/image/draw 双线性直接缩放到 ROI 尺寸。
	sx0 := max(0, int(math.Floor(float64(roi.Min.X)*float64(sw)/float64(w))))
	sy0 := max(0, int(math.Floor(float64(roi.Min.Y)*float64(sh)/float64(h))))
	sx1 := min(sw, int(math.Ceil(float64(roi.Max.X)*float64(sw)/float64(w))))
	sy1 := min(sh, int(math.Ceil(float64(roi.Max.Y)*float64(sh)/float64(h))))
	if sx1 <= sx0 || sy1 <= sy0 {
		return gray
	}
	// 使用精确像素中心双线性映射到源图灰度，与全图 resize(src, w, h) 在 ROI 内保持一致。
	subRect := image.Rect(b.Min.X+sx0, b.Min.Y+sy0, b.Min.X+sx1, b.Min.Y+sy1)
	subGray := extractGrayBuffer(src, subRect)
	subW, subH := subRect.Dx(), subRect.Dy()
	fsw, fsh := float64(sw), float64(sh)
	fw, fh := float64(w), float64(h)
	for ry := 0; ry < rh; ry++ {
		fy := (float64(roi.Min.Y+ry)+0.5)*fsh/fh - 0.5 - float64(sy0)
		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		y1 := y0 + 1
		if y0 < 0 {
			y0, ty = 0, 0
		} else if y0 >= subH {
			y0, ty = subH-1, 0
		}
		if y1 < 0 {
			y1 = 0
		} else if y1 >= subH {
			y1 = subH - 1
		}
		row0, row1 := y0*subW, y1*subW
		dstOff := ry * rw
		for rx := 0; rx < rw; rx++ {
			fx := (float64(roi.Min.X+rx)+0.5)*fsw/fw - 0.5 - float64(sx0)
			x0 := int(math.Floor(fx))
			tx := fx - float64(x0)
			x1 := x0 + 1
			if x0 < 0 {
				x0, tx = 0, 0
			} else if x0 >= subW {
				x0, tx = subW-1, 0
			}
			if x1 < 0 {
				x1 = 0
			} else if x1 >= subW {
				x1 = subW - 1
			}
			top := subGray[row0+x0]*(1-tx) + subGray[row0+x1]*tx
			bot := subGray[row1+x0]*(1-tx) + subGray[row1+x1]*tx
			gray[dstOff+rx] = top*(1-ty) + bot*ty
		}
	}
	return gray
}

func matchWatermarkInCorner(ctx context.Context, src image.Image, w, h int, template image.Image, style watermarkStyle) (image.Rectangle, float64, error) {
	scale := float64(min(w, h)) / float64(style.ref)
	factors := []float64{0.96, 0.98, 1, 1.02, 1.04}
	shift := 4
	maxFactor := 1.04
	if w != h {
		factors = []float64{0.88, 0.92, 0.96, 0.98, 1, 1.02, 1.04, 1.08, 1.12}
		shift = 8
		maxFactor = 1.12
	}
	maxTW := max(3, int(math.Round(float64(template.Bounds().Dx())*scale*maxFactor)))
	maxTH := max(3, int(math.Round(float64(template.Bounds().Dy())*scale*maxFactor)))
	bx := int(math.Round(float64(style.x) * scale))
	by := int(math.Round(float64(style.y) * scale))
	// 留出 7x7 高通盒滤半径(3) + 位移余量，确保边界像素与全图高通一致。
	const pad = 4
	var roi image.Rectangle
	if style.topLeft {
		roi = image.Rect(max(0, bx-shift-pad), max(0, by-shift-pad), min(w, bx+maxTW+shift+pad), min(h, by+maxTH+shift+pad))
	} else {
		roi = image.Rect(max(0, w-bx-maxTW-shift-pad), max(0, h-by-maxTH-shift-pad), min(w, w-bx+shift+pad), min(h, h-by+shift+pad))
	}
	if roi.Empty() {
		return image.Rectangle{}, 0, nil
	}
	roiGray := extractWorkROIGray(src, w, h, roi)
	hp := highPassFromGray(roiGray, roi.Dx(), roi.Dy())
	return matchWatermarkWindow(ctx, hp, roi, w, h, template, style, factors, shift)
}

func matchWatermark(ctx context.Context, hp []float64, w, h int, template image.Image, style watermarkStyle) (image.Rectangle, float64, error) {
	factors := []float64{0.96, 0.98, 1, 1.02, 1.04}
	shift := 4
	if w != h {
		factors = []float64{0.88, 0.92, 0.96, 0.98, 1, 1.02, 1.04, 1.08, 1.12}
		shift = 8
	}
	return matchWatermarkWindow(ctx, hp, image.Rect(0, 0, w, h), w, h, template, style, factors, shift)
}

func matchWatermarkWindow(ctx context.Context, hp []float64, roi image.Rectangle, w, h int, template image.Image, style watermarkStyle, factors []float64, shift int) (image.Rectangle, float64, error) {
	best := 0.0
	var area image.Rectangle
	scale := float64(min(w, h)) / float64(style.ref)
	rw, rh := roi.Dx(), roi.Dy()
	useFFT := shift >= 4 && len(factors) >= 3 && rw > 0 && rh > 0 && rw <= 1024 && rh <= 1024
	var plan *fft2DPlan
	if useFFT {
		plan = newFFT2DPlan(hp, rw, rh)
		defer plan.release()
	}
	type factorRes struct {
		area image.Rectangle
		best float64
		err  error
	}
	evalOne := func(factor float64, sc *fft2DScratch) factorRes {
		tw := max(3, int(math.Round(float64(template.Bounds().Dx())*scale*factor)))
		th := max(3, int(math.Round(float64(template.Bounds().Dy())*scale*factor)))
		tp, total := getTemplateHP(template, tw, th)
		if total < 0.001 {
			return factorRes{}
		}
		x := int(math.Round(float64(style.x) * scale))
		y := int(math.Round(float64(style.y) * scale))
		if !style.topLeft {
			x, y = w-x-tw, h-y-th
		}
		var res factorRes
		if plan != nil && tw <= rw && th <= rh {
			if err := ctx.Err(); err != nil {
				return factorRes{err: err}
			}
			corr := plan.correlate(sc, tp, tw, th)
			fw := plan.fw
			for dy := -shift; dy <= shift; dy++ {
				for dx := -shift; dx <= shift; dx++ {
					x0, y0 := x+dx, y+dy
					if x0 < 1 || y0 < 1 || x0+tw >= w || y0+th >= h {
						continue
					}
					if x0 < roi.Min.X || y0 < roi.Min.Y || x0+tw > roi.Max.X || y0+th > roi.Max.Y {
						continue
					}
					rx0, ry0 := x0-roi.Min.X, y0-roi.Min.Y
					yy := plan.windowEnergy(rx0, ry0, tw, th)
					if yy <= 0 {
						continue
					}
					xy := corr[(ry0+th-1)*fw+(rx0+tw-1)]
					score := math.Abs(xy) / math.Sqrt(total*yy)
					if score > res.best {
						res.best, res.area = score, image.Rect(x0, y0, x0+tw, y0+th)
					}
				}
			}
			return res
		}
		for dy := -shift; dy <= shift; dy++ {
			if err := ctx.Err(); err != nil {
				return factorRes{err: err}
			}
			for dx := -shift; dx <= shift; dx++ {
				x0, y0 := x+dx, y+dy
				if x0 < 1 || y0 < 1 || x0+tw >= w || y0+th >= h {
					continue
				}
				if x0 < roi.Min.X || y0 < roi.Min.Y || x0+tw > roi.Max.X || y0+th > roi.Max.Y {
					continue
				}
				rx0, ry0 := x0-roi.Min.X, y0-roi.Min.Y
				xy, yy := 0.0, 0.0
				for row := 0; row < th; row++ {
					tpRow := tp[row*tw : (row+1)*tw]
					hpRow := hp[(ry0+row)*rw+rx0 : (ry0+row)*rw+rx0+tw]
					for col := 0; col < tw; col++ {
						a, v := tpRow[col], hpRow[col]
						xy += a * v
						yy += v * v
					}
				}
				if yy == 0 {
					continue
				}
				score := math.Abs(xy) / math.Sqrt(total*yy)
				if score > res.best {
					res.best, res.area = score, image.Rect(x0, y0, x0+tw, y0+th)
				}
			}
		}
		return res
	}
	if plan != nil && len(factors) >= 4 && len(factors)*plan.fw*plan.fh >= 262144 {
		results := make([]factorRes, len(factors))
		workers := min(runtime.NumCPU(), 4, (len(factors)+1)/2)
		var next atomic.Int32
		n := plan.fw * plan.fh
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				sc := acquireFFT2DScratch(n)
				defer releaseFFT2DScratch(sc)
				for {
					i := int(next.Add(1) - 1)
					if i >= len(factors) {
						return
					}
					results[i] = evalOne(factors[i], sc)
				}
			})
		}
		wg.Wait()
		for _, r := range results {
			if r.err != nil {
				return area, best, r.err
			}
			if r.best > best {
				best, area = r.best, r.area
			}
		}
		return area, best, nil
	}
	var sc *fft2DScratch
	if plan != nil {
		sc = acquireFFT2DScratch(plan.fw * plan.fh)
		defer releaseFFT2DScratch(sc)
	}
	for _, factor := range factors {
		r := evalOne(factor, sc)
		if r.err != nil {
			return area, best, r.err
		}
		if r.best > best {
			best, area = r.best, r.area
		}
	}
	return area, best, nil
}

func signedHighPassCorr(tp []float64, tw int, hp []float64, rw, x0, y0, ix0, iy0, ix1, iy1 int) float64 {
	xy, tt, yy := 0.0, 0.0, 0.0
	for row := iy0; row < iy1; row++ {
		tpRow := tp[row*tw:]
		hpRow := hp[(y0+row)*rw+x0:]
		for col := ix0; col < ix1; col++ {
			a, v := tpRow[col], hpRow[col]
			xy += a * v
			tt += a * a
			yy += v * v
		}
	}
	if tt < 1e-6 || yy < 1e-6 {
		return 0
	}
	return xy / math.Sqrt(tt*yy)
}

// matchJimengTopLeftWatermark 匹配即梦左上角「AI生成」圆角标签水印。
// 即梦在不同画幅（如 3:4、4:3、16:9、9:16、1:1）下会按长边、几何均值或短边缩放该标识，
// 因此同时覆盖三组基准尺度，并用「整框 + 内部字形同极性」双重相关拦截空白方框误报。
func matchJimengTopLeftWatermark(ctx context.Context, src image.Image, w, h int, template image.Image, style watermarkStyle) (image.Rectangle, float64, error) {
	tplW := float64(template.Bounds().Dx())
	tplH := float64(template.Bounds().Dy())
	ref := float64(style.ref)
	longEdge := float64(max(w, h))
	shortEdge := float64(min(w, h))
	baseScales := []float64{shortEdge / ref, math.Sqrt(float64(w*h)) / ref, longEdge / ref}
	factors := []float64{0.90, 0.95, 1.00, 1.05, 1.10}
	if w == h {
		baseScales = []float64{shortEdge / ref}
		factors = []float64{0.92, 0.96, 1.00, 1.04, 1.08}
	}
	seenTW := make(map[int]bool, len(baseScales)*len(factors))
	widths := make([]int, 0, len(baseScales)*len(factors))
	maxTW, maxTH := 0, 0
	for _, bs := range baseScales {
		for _, f := range factors {
			tw := max(16, int(math.Round(tplW*bs*f)))
			if seenTW[tw] || seenTW[tw-1] || seenTW[tw+1] {
				continue
			}
			th := max(8, int(math.Round(float64(tw)*tplH/tplW)))
			if tw+4 >= w || th+4 >= h {
				continue
			}
			seenTW[tw] = true
			widths = append(widths, tw)
			if tw > maxTW {
				maxTW = tw
			}
			if th > maxTH {
				maxTH = th
			}
		}
	}
	if len(widths) == 0 {
		return image.Rectangle{}, 0, nil
	}
	maxOff := max(12, int(math.Round(0.055*longEdge)))
	const pad = 4
	roi := image.Rect(0, 0, min(w, maxOff+maxTW+pad), min(h, maxOff+maxTH+pad))
	if roi.Empty() {
		return image.Rectangle{}, 0, nil
	}
	roiGray := extractWorkROIGray(src, w, h, roi)
	rw, rh := roi.Dx(), roi.Dy()
	hp := localNormHighPass(roiGray, rw, rh)

	type scaleRes struct {
		area image.Rectangle
		rank float64
		out  float64
		err  error
	}
	plan := newFFT2DPlan(hp, rw, rh)
	defer plan.release()
	fw := plan.fw
	results := make([]scaleRes, len(widths))
	evalScale := func(tw int, sc *fft2DScratch) scaleRes {
		if err := ctx.Err(); err != nil {
			return scaleRes{err: err}
		}
		th := max(8, int(math.Round(float64(tw)*tplH/tplW)))
		if tw+2 >= rw || th+2 >= rh {
			return scaleRes{}
		}
		tp, total := getTemplateHP(template, tw, th)
		if total < 0.001 {
			return scaleRes{}
		}
		limX := min(maxOff, rw-tw-2)
		limY := min(maxOff, rh-th-2)
		if limX < 1 || limY < 1 {
			return scaleRes{}
		}
		ix0 := max(1, int(math.Round(float64(tw)*0.12)))
		ix1 := min(tw-1, int(math.Round(float64(tw)*0.88)))
		iy0 := max(1, int(math.Round(float64(th)*0.20)))
		iy1 := min(th-1, int(math.Round(float64(th)*0.80)))
		corr := plan.correlate(sc, tp, tw, th)
		var res scaleRes
		for y0 := 1; y0 <= limY; y0++ {
			cRow := (y0 + th - 1) * fw
			for x0 := 1; x0 <= limX; x0++ {
				yy := plan.windowEnergy(x0, y0, tw, th)
				if yy < 1e-6 {
					continue
				}
				xy := corr[cRow+x0+tw-1]
				fullS := xy / math.Sqrt(total*yy)
				absFull := math.Abs(fullS)
				if absFull < 0.36 {
					continue
				}
				innerS := signedHighPassCorr(tp, tw, hp, rw, x0, y0, ix0, iy0, ix1, iy1)
				if fullS*innerS <= 0 {
					continue
				}
				absInner := math.Abs(innerS)
				valid := (absFull >= 0.42 && absInner >= 0.28) || (absFull >= 0.36 && absInner >= 0.40)
				if !valid {
					continue
				}
				rank := 0.6*absFull + 0.4*absInner
				if rank > res.rank {
					res.rank = rank
					res.out = math.Max(absFull, absInner)
					res.area = image.Rect(x0, y0, x0+tw, y0+th)
				}
			}
		}
		return res
	}
	if len(widths) >= 4 && len(widths)*plan.fw*plan.fh >= 262144 {
		workers := min(runtime.NumCPU(), 4, (len(widths)+1)/2)
		var next atomic.Int32
		n := plan.fw * plan.fh
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				sc := acquireFFT2DScratch(n)
				defer releaseFFT2DScratch(sc)
				for {
					i := int(next.Add(1) - 1)
					if i >= len(widths) {
						return
					}
					results[i] = evalScale(widths[i], sc)
				}
			})
		}
		wg.Wait()
	} else {
		sc := acquireFFT2DScratch(plan.fw * plan.fh)
		defer releaseFFT2DScratch(sc)
		for i, tw := range widths {
			results[i] = evalScale(tw, sc)
		}
	}
	var bestArea image.Rectangle
	bestRank := 0.0
	bestOut := 0.0
	for _, r := range results {
		if r.err != nil {
			return bestArea, bestOut, r.err
		}
		if r.rank > bestRank {
			bestRank = r.rank
			bestOut = r.out
			bestArea = r.area
		}
	}
	return bestArea, bestOut, nil
}

type repairTarget struct {
	bounds    image.Rectangle
	maxVal    float64
	texCap    float64
	changeTol float64
	getRGB    func(x, y int) (float64, float64, float64)
	setRGB    func(x, y int, r, g, b float64)
}

func newRepairTarget(dst8 *image.NRGBA, dst16 *image.NRGBA64) repairTarget {
	if dst16 != nil {
		b := dst16.Bounds()
		pix := dst16.Pix
		stride := dst16.Stride
		return repairTarget{
			bounds:    b,
			maxVal:    65535.0,
			texCap:    18.0 * 257.0,
			changeTol: 0.02 * 257.0,
			getRGB: func(x, y int) (float64, float64, float64) {
				i := (y-b.Min.Y)*stride + (x-b.Min.X)*8
				return float64(uint16(pix[i])<<8 | uint16(pix[i+1])),
					float64(uint16(pix[i+2])<<8 | uint16(pix[i+3])),
					float64(uint16(pix[i+4])<<8 | uint16(pix[i+5]))
			},
			setRGB: func(x, y int, r, g, bl float64) {
				i := (y-b.Min.Y)*stride + (x-b.Min.X)*8
				rv := uint16(math.Round(math.Max(0, math.Min(65535, r))))
				gv := uint16(math.Round(math.Max(0, math.Min(65535, g))))
				bv := uint16(math.Round(math.Max(0, math.Min(65535, bl))))
				pix[i], pix[i+1] = byte(rv>>8), byte(rv)
				pix[i+2], pix[i+3] = byte(gv>>8), byte(gv)
				pix[i+4], pix[i+5] = byte(bv>>8), byte(bv)
			},
		}
	}
	b := dst8.Bounds()
	pix := dst8.Pix
	stride := dst8.Stride
	return repairTarget{
		bounds:    b,
		maxVal:    255.0,
		texCap:    18.0,
		changeTol: 0.02,
		getRGB: func(x, y int) (float64, float64, float64) {
			i := (y-b.Min.Y)*stride + (x-b.Min.X)*4
			return float64(pix[i]), float64(pix[i+1]), float64(pix[i+2])
		},
		setRGB: func(x, y int, r, g, bl float64) {
			i := (y-b.Min.Y)*stride + (x-b.Min.X)*4
			pix[i] = uint8(math.Round(math.Max(0, math.Min(255, r))))
			pix[i+1] = uint8(math.Round(math.Max(0, math.Min(255, g))))
			pix[i+2] = uint8(math.Round(math.Max(0, math.Min(255, bl))))
		},
	}
}

func resizeGrayBuffer(src []float64, sw, sh, dw, dh int) []float64 {
	if sw == dw && sh == dh {
		out := make([]float64, len(src))
		copy(out, src)
		return out
	}
	out := make([]float64, dw*dh)
	for y := 0; y < dh; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		y0 := max(0, min(sh-1, int(math.Floor(fy))))
		y1 := min(sh-1, y0+1)
		ty := math.Max(0, math.Min(1, fy-float64(y0)))
		row0, row1 := y0*sw, y1*sw
		dstOff := y * dw
		for x := 0; x < dw; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			x0 := max(0, min(sw-1, int(math.Floor(fx))))
			x1 := min(sw-1, x0+1)
			tx := math.Max(0, math.Min(1, fx-float64(x0)))
			top := src[row0+x0]*(1-tx) + src[row0+x1]*tx
			bot := src[row1+x0]*(1-tx) + src[row1+x1]*tx
			out[dstOff+x] = top*(1-ty) + bot*ty
		}
	}
	return out
}

func bestCorrInWindow(ctx context.Context, hp, yyInt []float64, roi image.Rectangle, tp []float64, tw, th, hpRad, baseX, baseY, shiftX, shiftY, step int) (bestScore float64, bestDX, bestDY int, ok bool, err error) {
	thp := highPassWithRad(tp, tw, th, hpRad)
	tt := 0.0
	for _, v := range thp {
		tt += v * v
	}
	if tt < 1e-6 {
		return 0, 0, 0, false, nil
	}
	rw := roi.Dx()
	bestScore = -1.0
	for dy := -shiftY; dy <= shiftY; dy += step {
		if err := ctx.Err(); err != nil {
			return 0, 0, 0, false, err
		}
		y0 := baseY + dy
		if y0 < roi.Min.Y || y0+th > roi.Max.Y {
			continue
		}
		ry0 := y0 - roi.Min.Y
		for dx := -shiftX; dx <= shiftX; dx += step {
			x0 := baseX + dx
			if x0 < roi.Min.X || x0+tw > roi.Max.X {
				continue
			}
			rx0 := x0 - roi.Min.X
			var xy, yy float64
			if yyInt != nil {
				yy = windowEnergyIntegral(yyInt, rw, rx0, ry0, tw, th)
				if yy < 1e-6 {
					continue
				}
				for row := 0; row < th; row++ {
					tpRow := thp[row*tw : (row+1)*tw]
					hpRow := hp[(ry0+row)*rw+rx0 : (ry0+row)*rw+rx0+tw]
					col := 0
					for ; col+3 < tw; col += 4 {
						xy += tpRow[col]*hpRow[col] + tpRow[col+1]*hpRow[col+1] + tpRow[col+2]*hpRow[col+2] + tpRow[col+3]*hpRow[col+3]
					}
					for ; col < tw; col++ {
						xy += tpRow[col] * hpRow[col]
					}
				}
			} else {
				for row := 0; row < th; row++ {
					tpRow := thp[row*tw : (row+1)*tw]
					hpRow := hp[(ry0+row)*rw+rx0 : (ry0+row)*rw+rx0+tw]
					for col := 0; col < tw; col++ {
						a, v := tpRow[col], hpRow[col]
						xy += a * v
						yy += v * v
					}
				}
				if yy < 1e-6 {
					continue
				}
			}
			s := xy / math.Sqrt(tt*yy)
			if !ok || s > bestScore {
				bestScore, bestDX, bestDY, ok = s, dx, dy, true
			}
		}
	}
	return bestScore, bestDX, bestDY, ok, nil
}

// refineJimengMatch 在原图全分辨率上细化即梦水印的尺度与位置，再对外框与内部字形分别做 ±2px 独立微调。
func refineJimengMatch(ctx context.Context, src image.Image, template image.Image, mapped image.Rectangle) (area image.Rectangle, pillDelta, glyphDelta image.Point, err error) {
	b := src.Bounds()
	roughW, roughH := mapped.Dx(), mapped.Dy()
	tw0, th0 := template.Bounds().Dx(), template.Bounds().Dy()
	if roughW < 20 || roughH < 10 || tw0 <= 0 || th0 <= 0 || roughW >= b.Dx() || roughH >= b.Dy() {
		return mapped.Intersect(b), image.Point{}, image.Point{}, nil
	}
	scEst := math.Max(0.25, float64(roughH)/float64(th0))
	hpRad := max(3, int(math.Round(5.0*scEst)))
	nmRad := max(5, int(math.Round(9.0*scEst)))
	maxDW := max(4, int(math.Round(10.0*scEst)))
	shift := max(5, int(math.Round(8.0*scEst)))
	margin := shift + maxDW + nmRad + 4

	roi := image.Rect(
		mapped.Min.X-margin,
		mapped.Min.Y-margin,
		mapped.Max.X+margin,
		mapped.Max.Y+margin,
	).Intersect(b)
	rw, rh := roi.Dx(), roi.Dy()
	if rw < roughW+2 || rh < roughH+2 {
		return mapped.Intersect(b), image.Point{}, image.Point{}, nil
	}

	roiGray := extractGrayBuffer(src, roi)
	rhp := localNormHighPassWithRad(roiGray, rw, rh, hpRad, nmRad)
	yyInt := buildSquaredIntegral(rhp, rw, rh)
	tpl0 := extractGrayBuffer(template, template.Bounds())

	bestScore := -1.0
	bestX, bestY, bestW, bestH := mapped.Min.X, mapped.Min.Y, roughW, roughH
	haveBest := false

	// 阶段 1：粗步长（2px）联合搜索尺度与位移，吸收非等比或工作缩放取整误差。
	type stage1Cand struct{ dw, dh int }
	type stage1Res struct {
		s      float64
		dx, dy int
		dw, dh int
		ok     bool
		err    error
	}
	cands := make([]stage1Cand, 0, maxDW+1)
	for dtw := -maxDW; dtw <= maxDW; dtw += 2 {
		dw := roughW + dtw
		dh := int(math.Round(float64(dw) * float64(th0) / float64(tw0)))
		if dw < 20 || dh < 10 || dw >= rw || dh >= rh {
			continue
		}
		cands = append(cands, stage1Cand{dw: dw, dh: dh})
	}
	evalStage1 := func(c stage1Cand) stage1Res {
		rt := resizeGrayBuffer(tpl0, tw0, th0, c.dw, c.dh)
		s, dx, dy, ok, corrErr := bestCorrInWindow(ctx, rhp, yyInt, roi, rt, c.dw, c.dh, hpRad, mapped.Min.X, mapped.Min.Y, shift, shift, 2)
		return stage1Res{s: s, dx: dx, dy: dy, dw: c.dw, dh: c.dh, ok: ok, err: corrErr}
	}
	stage1 := make([]stage1Res, len(cands))
	if len(cands) >= 4 {
		workers := min(runtime.NumCPU(), 4, (len(cands)+1)/2)
		var next atomic.Int32
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for {
					i := int(next.Add(1) - 1)
					if i >= len(cands) {
						return
					}
					stage1[i] = evalStage1(cands[i])
				}
			})
		}
		wg.Wait()
	} else {
		for i, c := range cands {
			stage1[i] = evalStage1(c)
		}
	}
	for _, r := range stage1 {
		if r.err != nil {
			return mapped.Intersect(b), image.Point{}, image.Point{}, r.err
		}
		if r.ok && (!haveBest || r.s > bestScore) {
			bestScore, bestX, bestY, bestW, bestH, haveBest = r.s, mapped.Min.X+r.dx, mapped.Min.Y+r.dy, r.dw, r.dh, true
		}
	}

	// 阶段 2：在胜出尺度附近 1px 精度细化尺度与全局坐标。
	cx, cy, cw0 := bestX, bestY, bestW
	for dtw := -2; dtw <= 2; dtw++ {
		dw := cw0 + dtw
		dh := int(math.Round(float64(dw) * float64(th0) / float64(tw0)))
		if dw < 20 || dh < 10 || dw >= rw || dh >= rh {
			continue
		}
		rt := resizeGrayBuffer(tpl0, tw0, th0, dw, dh)
		s, dx, dy, ok, corrErr := bestCorrInWindow(ctx, rhp, yyInt, roi, rt, dw, dh, hpRad, cx, cy, 2, 2, 1)
		if corrErr != nil {
			return mapped.Intersect(b), image.Point{}, image.Point{}, corrErr
		}
		if ok && (!haveBest || s > bestScore) {
			bestScore, bestX, bestY, bestW, bestH, haveBest = s, cx+dx, cy+dy, dw, dh, true
		}
	}

	// 阶段 3：外框与「AI生成」字形各自在 ±2px 内独立对齐。
	rt := resizeGrayBuffer(tpl0, tw0, th0, bestW, bestH)
	pill0, glyph0 := splitJimengMasks(rt, bestW, bestH)
	if _, dx, dy, ok, corrErr := bestCorrInWindow(ctx, rhp, yyInt, roi, pill0, bestW, bestH, hpRad, bestX, bestY, 2, 2, 1); corrErr != nil {
		return mapped.Intersect(b), image.Point{}, image.Point{}, corrErr
	} else if ok {
		pillDelta = image.Pt(dx, dy)
	}
	if _, dx, dy, ok, corrErr := bestCorrInWindow(ctx, rhp, yyInt, roi, glyph0, bestW, bestH, hpRad, bestX, bestY, 2, 2, 1); corrErr != nil {
		return mapped.Intersect(b), image.Point{}, image.Point{}, corrErr
	} else if ok {
		glyphDelta = image.Pt(dx, dy)
	}

	return image.Rect(bestX, bestY, bestX+bestW, bestY+bestH).Intersect(b), pillDelta, glyphDelta, nil
}

func splitJimengMasks(tplGray []float64, tw, th int) (pill, glyph []float64) {
	n := tw * th
	pill = make([]float64, n)
	glyph = make([]float64, n)
	ix0 := max(1, int(math.Round(float64(tw)*0.12)))
	ix1 := min(tw-1, int(math.Round(float64(tw)*0.88)))
	iy0 := max(1, int(math.Round(float64(th)*0.20)))
	iy1 := min(th-1, int(math.Round(float64(th)*0.80)))

	maxP, maxG := 0.0, 0.0
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			v := tplGray[y*tw+x]
			if x >= ix0 && x < ix1 && y >= iy0 && y < iy1 {
				if v > maxG {
					maxG = v
				}
			} else {
				if v > maxP {
					maxP = v
				}
			}
		}
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			v := tplGray[y*tw+x]
			if x >= ix0 && x < ix1 && y >= iy0 && y < iy1 {
				if maxG > 0.05 {
					glyph[y*tw+x] = v / maxG
				}
			} else {
				if maxP > 0.05 {
					pill[y*tw+x] = v / maxP
				}
			}
		}
	}
	return pill, glyph
}

func estimatePatchBackground(obs [][3]float64, isBg []bool, pw, ph, rad int) ([][3]float64, []float64) {
	stride := pw + 1
	ic := make([]float64, stride*(ph+1))
	ir := make([]float64, stride*(ph+1))
	ig := make([]float64, stride*(ph+1))
	ib := make([]float64, stride*(ph+1))
	il := make([]float64, stride*(ph+1))
	il2 := make([]float64, stride*(ph+1))
	for y := 0; y < ph; y++ {
		var sc, sr, sg, sb, sl, sl2 float64
		srcOff := y * pw
		prevRow := y * stride
		curRow := (y + 1) * stride
		for x := 0; x < pw; x++ {
			if isBg[srcOff+x] {
				c := obs[srcOff+x]
				l := (c[0] + c[1] + c[2]) / 3.0
				sc += 1.0
				sr += c[0]
				sg += c[1]
				sb += c[2]
				sl += l
				sl2 += l * l
			}
			ic[curRow+x+1] = ic[prevRow+x+1] + sc
			ir[curRow+x+1] = ir[prevRow+x+1] + sr
			ig[curRow+x+1] = ig[prevRow+x+1] + sg
			ib[curRow+x+1] = ib[prevRow+x+1] + sb
			il[curRow+x+1] = il[prevRow+x+1] + sl
			il2[curRow+x+1] = il2[prevRow+x+1] + sl2
		}
	}
	bg := make([][3]float64, pw*ph)
	bgStd := make([]float64, pw*ph)
	for y := 0; y < ph; y++ {
		y0, y1 := max(0, y-rad), min(ph, y+rad+1)
		i0, i1 := y0*stride, y1*stride
		rowOff := y * pw
		for x := 0; x < pw; x++ {
			x0, x1 := max(0, x-rad), min(pw, x+rad+1)
			idx := rowOff + x
			cnt := ic[i1+x1] - ic[i0+x1] - ic[i1+x0] + ic[i0+x0]
			if cnt >= 6 {
				bg[idx] = [3]float64{
					(ir[i1+x1] - ir[i0+x1] - ir[i1+x0] + ir[i0+x0]) / cnt,
					(ig[i1+x1] - ig[i0+x1] - ig[i1+x0] + ig[i0+x0]) / cnt,
					(ib[i1+x1] - ib[i0+x1] - ib[i1+x0] + ib[i0+x0]) / cnt,
				}
				ml := (il[i1+x1] - il[i0+x1] - il[i1+x0] + il[i0+x0]) / cnt
				ml2 := (il2[i1+x1] - il2[i0+x1] - il2[i1+x0] + il2[i0+x0]) / cnt
				bgStd[idx] = math.Sqrt(math.Max(0, ml2-ml*ml))
			} else {
				bg[idx] = obs[idx]
				bgStd[idx] = 1.0
			}
		}
	}
	return bg, bgStd
}

func fitJimengShadowOLS(obs, bg [][3]float64, whiteBase, shadowMap, bgStd []float64) float64 {
	var num, den float64
	for i := range obs {
		if whiteBase[i] > 0.05 || bgStd[i] > 0.12 {
			continue
		}
		sm := shadowMap[i]
		if sm < 0.20 {
			continue
		}
		for c := 0; c < 3; c++ {
			b := bg[i][c]
			if b <= 0.12 {
				continue
			}
			xv := sm * b
			yv := b - obs[i][c]
			num += xv * yv
			den += xv * xv
		}
	}
	if den <= 1e-6 {
		return 0
	}
	return math.Max(0, math.Min(0.25, num/den))
}

func fitJimengAlphaPatchOLS(mask, shadowMap, bgStd []float64, obs, bg [][3]float64, ash float64) float64 {
	var num, den float64
	for i, m := range mask {
		if m < 0.75 || bgStd[i] > 0.12 {
			continue
		}
		as := math.Min(0.35, ash*shadowMap[i])
		for c := 0; c < 3; c++ {
			bs := (1.0 - as) * bg[i][c]
			d := m * (1.0 - bs)
			if d <= 0.05 {
				continue
			}
			num += d * (obs[i][c] - bs)
			den += d * d
		}
	}
	if den <= 1e-6 {
		return 0
	}
	return math.Max(0, math.Min(0.99, num/den))
}

// repairJimengWatermark 使用自适应反向 Alpha-阴影混合反演恢复即梦半透明水印，
// 再在 1px 描边环上执行保边双边调和扩散（不跨高反差墨线或书脊边缘模糊）；
// 对不透明/高不透明度合成水印则自动回退到窄带无纹理调和修补。
func repairJimengWatermark(ctx context.Context, target repairTarget, template image.Image, area image.Rectangle, pillDelta, glyphDelta image.Point) error {
	tw, th := area.Dx(), area.Dy()
	if tw <= 0 || th <= 0 {
		return nil
	}
	sc := math.Max(0.25, float64(th)/136.0)
	pad := max(8, int(math.Round(12.0*sc)))
	patch := image.Rect(area.Min.X-pad, area.Min.Y-pad, area.Max.X+pad, area.Max.Y+pad).Intersect(target.bounds)
	pw, ph := patch.Dx(), patch.Dy()
	if pw <= 0 || ph <= 0 {
		return nil
	}

	tpl0 := extractGrayBuffer(template, template.Bounds())
	tplGray := resizeGrayBuffer(tpl0, template.Bounds().Dx(), template.Bounds().Dy(), tw, th)
	pill0, glyph0 := splitJimengMasks(tplGray, tw, th)

	offX, offY := area.Min.X-patch.Min.X, area.Min.Y-patch.Min.Y
	pillP := make([]float64, pw*ph)
	glyphP := make([]float64, pw*ph)
	whiteBase := make([]float64, pw*ph)
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			ti := y*tw + x
			if v := pill0[ti]; v > 0 {
				px, py := offX+pillDelta.X+x, offY+pillDelta.Y+y
				if px >= 0 && px < pw && py >= 0 && py < ph {
					pillP[py*pw+px] = v
				}
			}
			if v := glyph0[ti]; v > 0 {
				gx, gy := offX+glyphDelta.X+x, offY+glyphDelta.Y+y
				if gx >= 0 && gx < pw && gy >= 0 && gy < ph {
					glyphP[gy*pw+gx] = v
				}
			}
		}
	}
	for i := range whiteBase {
		whiteBase[i] = math.Max(pillP[i]*0.85, glyphP[i])
	}

	shadowDY := max(1, int(math.Round(4.0*sc)))
	shadowRad := max(1, int(math.Round(3.0*sc)))
	shifted := make([]float64, pw*ph)
	for y := shadowDY; y < ph; y++ {
		copy(shifted[y*pw:(y+1)*pw], whiteBase[(y-shadowDY)*pw:(y-shadowDY+1)*pw])
	}
	shadowMap := boxMean(shifted, pw, ph, shadowRad)

	obs := make([][3]float64, pw*ph)
	isBg := make([]bool, pw*ph)
	invMax := 1.0 / target.maxVal
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := y*pw + x
			r, g, b := target.getRGB(patch.Min.X+x, patch.Min.Y+y)
			obs[i] = [3]float64{r * invMax, g * invMax, b * invMax}
			isBg[i] = whiteBase[i] < 0.03 && shadowMap[i] < 0.03
		}
	}

	bgRad := max(5, int(math.Round(10.0*sc)))
	bg, bgStd := estimatePatchBackground(obs, isBg, pw, ph, bgRad)
	ash := fitJimengShadowOLS(obs, bg, whiteBase, shadowMap, bgStd)
	ap := fitJimengAlphaPatchOLS(pillP, shadowMap, bgStd, obs, bg, ash)
	ag := fitJimengAlphaPatchOLS(glyphP, shadowMap, bgStd, obs, bg, ash)

	maxAlpha := math.Max(ap, ag)
	if maxAlpha > 0.72 || maxAlpha < 0.05 {
		return repairWatermark(ctx, target, template, area, max(1, int(math.Ceil(2.0*sc))), false)
	}

	out := make([][3]float64, pw*ph)
	copy(out, obs)
	rim := make([]bool, pw*ph)
	modified := make([]bool, pw*ph)
	for i := range obs {
		mp, mg := pillP[i], glyphP[i]
		aw := math.Min(0.88, math.Max(ap*mp, ag*mg))
		as := math.Min(0.35, ash*shadowMap[i])
		if aw < 0.002 && as < 0.002 {
			continue
		}
		denom := math.Max(0.12, (1.0-aw)*(1.0-as))
		for c := 0; c < 3; c++ {
			out[i][c] = math.Max(0, math.Min(1, (obs[i][c]-aw)/denom))
		}
		modified[i] = true
		mc := math.Max(mp, mg)
		if mc > 0.04 && mc < 0.90 {
			rim[i] = true
		}
	}

	// 仅沿 4 邻域十字向外扩展 1px，并通过保边双边权值只融合同类区域像素。
	rimDilated := make([]bool, pw*ph)
	copy(rimDilated, rim)
	cross := [5][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for y := 1; y < ph-1; y++ {
		for x := 1; x < pw-1; x++ {
			if !rim[y*pw+x] {
				continue
			}
			for _, d := range cross {
				ni := (y+d[1])*pw + (x + d[0])
				rimDilated[ni] = true
				modified[ni] = true
			}
		}
	}

	rimPts := make([]int, 0, pw*ph/16)
	for y := 1; y < ph-1; y++ {
		for x := 1; x < pw-1; x++ {
			i := y*pw + x
			if rimDilated[i] {
				rimPts = append(rimPts, i)
			}
		}
	}

	guide := make([][3]float64, len(out))
	copy(guide, out)
	const inv2SigmaSq = 1.0 / (2.0 * 0.15 * 0.15)
	// Precompute normalized 4-neighbor bilateral weights once from immutable guide.
	bilatW := make([][4]float64, len(rimPts))
	for k, i := range rimPts {
		gc := guide[i]
		nbs := [4]int{i - pw, i + pw, i - 1, i + 1}
		var ws [4]float64
		var sw float64
		for d, nb := range nbs {
			nc := guide[nb]
			dr, dg, db := gc[0]-nc[0], gc[1]-nc[1], gc[2]-nc[2]
			w := math.Exp(-(dr*dr + dg*dg + db*db) * inv2SigmaSq)
			if !rimDilated[nb] {
				w *= 1.5
			}
			ws[d] = w
			sw += w
		}
		if sw > 1e-6 {
			invSW := 1.0 / sw
			ws[0] *= invSW
			ws[1] *= invSW
			ws[2] *= invSW
			ws[3] *= invSW
		} else {
			ws = [4]float64{}
		}
		bilatW[k] = ws
	}
	for iter := 0; iter < 35; iter++ {
		if iter%10 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		for k, i := range rimPts {
			ws := bilatW[k]
			if ws[0]+ws[1]+ws[2]+ws[3] == 0 {
				continue
			}
			p0, p1, p2, p3 := out[i-pw], out[i+pw], out[i-1], out[i+1]
			out[i] = [3]float64{
				ws[0]*p0[0] + ws[1]*p1[0] + ws[2]*p2[0] + ws[3]*p3[0],
				ws[0]*p0[1] + ws[1]*p1[1] + ws[2]*p2[1] + ws[3]*p3[1],
				ws[0]*p0[2] + ws[1]*p1[2] + ws[2]*p2[2] + ws[3]*p3[2],
			}
		}
	}

	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := y*pw + x
			if !modified[i] {
				continue
			}
			target.setRGB(patch.Min.X+x, patch.Min.Y+y, out[i][0]*target.maxVal, out[i][1]*target.maxVal, out[i][2]*target.maxVal)
		}
	}
	return nil
}

func matchQwenIntlNative(ctx context.Context, src, template image.Image, style watermarkStyle) (image.Rectangle, float64, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	corner := image.Pt(w-style.x, h-style.y)
	roi := image.Rectangle{Min: corner.Sub(template.Bounds().Size()), Max: corner}.Inset(-7).Intersect(image.Rect(0, 0, w, h))
	hp := highPassFromGray(extractWorkROIGray(src, w, h, roi), roi.Dx(), roi.Dy())
	return matchWatermarkWindow(ctx, hp, roi, w, h, template, style, []float64{1}, 3)
}

// A black sample gives the additive term. Light backgrounds also reveal the attenuation of the grey ink.
const qwenIntlInk = 208.0

func undoQwenIntlOverlay(ctx context.Context, target repairTarget, template image.Image, area image.Rectangle) error {
	for y := range area.Dy() {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := range area.Dx() {
			g, _, _, _ := template.At(x, y).RGBA()
			if g == 0 {
				continue
			}
			blackSample := float64(g) / 65535
			added := target.maxVal * blackSample
			transmission := 1 - blackSample*255/qwenIntlInk
			point := area.Min.Add(image.Pt(x, y))
			r, green, blue := target.getRGB(point.X, point.Y)
			target.setRGB(point.X, point.Y, (r-added)/transmission, (green-added)/transmission, (blue-added)/transmission)
		}
	}
	return nil
}

func repairWatermark(ctx context.Context, target repairTarget, template image.Image, area image.Rectangle, radius int, useTexture bool) error {
	maskImage := resize(template, area.Dx(), area.Dy())
	patch := image.Rect(
		area.Min.X-radius-2,
		area.Min.Y-radius-2,
		area.Max.X+radius+2,
		area.Max.Y+radius+2,
	).Intersect(target.bounds)
	w, h := patch.Dx(), patch.Dy()
	mask0 := make([]bool, w*h)
	aw, ah := area.Dx(), area.Dy()
	ox, oy := area.Min.X-patch.Min.X, area.Min.Y-patch.Min.Y
	mb := maskImage.Bounds()
	switch m := maskImage.(type) {
	case *image.RGBA:
		for y := 0; y < ah; y++ {
			if y%16 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			py := oy + y
			if py < 0 || py >= h {
				continue
			}
			sOff := (y+mb.Min.Y-m.Rect.Min.Y)*m.Stride + (mb.Min.X-m.Rect.Min.X)*4
			rowOff := py * w
			for x := 0; x < aw; x++ {
				px := ox + x
				if px < 0 || px >= w {
					continue
				}
				i := sOff + x*4
				if max(m.Pix[i], m.Pix[i+1], m.Pix[i+2]) >= 8 {
					mask0[rowOff+px] = true
				}
			}
		}
	case *image.NRGBA:
		for y := 0; y < ah; y++ {
			if y%16 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			py := oy + y
			if py < 0 || py >= h {
				continue
			}
			sOff := (y+mb.Min.Y-m.Rect.Min.Y)*m.Stride + (mb.Min.X-m.Rect.Min.X)*4
			rowOff := py * w
			for x := 0; x < aw; x++ {
				px := ox + x
				if px < 0 || px >= w {
					continue
				}
				i := sOff + x*4
				if max(m.Pix[i], m.Pix[i+1], m.Pix[i+2]) >= 8 {
					mask0[rowOff+px] = true
				}
			}
		}
	default:
		for y := 0; y < ah; y++ {
			if y%16 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			py := oy + y
			if py < 0 || py >= h {
				continue
			}
			rowOff := py * w
			for x := 0; x < aw; x++ {
				px := ox + x
				if px < 0 || px >= w {
					continue
				}
				r, g, b, _ := maskImage.At(x, y).RGBA()
				if max(r, g, b) >= 8*257 {
					mask0[rowOff+px] = true
				}
			}
		}
	}
	var mask []bool
	if radius <= 0 {
		mask = mask0
	} else {
		hMask := make([]bool, w*h)
		for y := 0; y < h; y++ {
			rowOff := y * w
			cnt := 0
			initEnd := min(w, radius+1)
			for x := 0; x < initEnd; x++ {
				if mask0[rowOff+x] {
					cnt++
				}
			}
			for x := 0; x < w; x++ {
				if cnt > 0 {
					hMask[rowOff+x] = true
				}
				addX := x + radius + 1
				if addX < w && mask0[rowOff+addX] {
					cnt++
				}
				remX := x - radius
				if remX >= 0 && mask0[rowOff+remX] {
					cnt--
				}
			}
		}
		mask = make([]bool, w*h)
		for x := 0; x < w; x++ {
			cnt := 0
			initEnd := min(h, radius+1)
			for y := 0; y < initEnd; y++ {
				if hMask[y*w+x] {
					cnt++
				}
			}
			for y := 0; y < h; y++ {
				if cnt > 0 {
					mask[y*w+x] = true
				}
				addY := y + radius + 1
				if addY < h && hMask[addY*w+x] {
					cnt++
				}
				remY := y - radius
				if remY >= 0 && hMask[remY*w+x] {
					cnt--
				}
			}
		}
	}
	values := make([][3]float64, w*h)
	var holes []int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			r, g, b := target.getRGB(patch.Min.X+x, patch.Min.Y+y)
			values[i] = [3]float64{r, g, b}
			if mask[i] {
				holes = append(holes, i)
			}
		}
	}
	// 从边界向内初始化，再只在字形蒙版内求离散调和背景，保留框外像素。
	known := make([]bool, len(mask))
	queue := make([]int, 0, len(mask))
	for i := range mask {
		known[i] = !mask[i]
		if known[i] {
			queue = append(queue, i)
		}
	}
	for pos := 0; pos < len(queue); pos++ {
		i := queue[pos]
		y := i / w
		x := i - y*w
		v := values[i]
		if y > 0 {
			j := i - w
			if !known[j] {
				values[j], known[j] = v, true
				queue = append(queue, j)
			}
		}
		if y+1 < h {
			j := i + w
			if !known[j] {
				values[j], known[j] = v, true
				queue = append(queue, j)
			}
		}
		if x > 0 {
			j := i - 1
			if !known[j] {
				values[j], known[j] = v, true
				queue = append(queue, j)
			}
		}
		if x+1 < w {
			j := i + 1
			if !known[j] {
				values[j], known[j] = v, true
				queue = append(queue, j)
			}
		}
	}
	// 预筛选内部洞像素，避免迭代内取模和越界判断，并用 SOR 加速离散调和收敛。
	interiorHoles := make([]int, 0, len(holes))
	for _, i := range holes {
		if i < w || i >= len(mask)-w {
			continue
		}
		x := i % w
		if x == 0 || x == w-1 {
			continue
		}
		interiorHoles = append(interiorHoles, i)
	}
	const sorOmega = 1.75
	for iteration := 0; iteration < 300; iteration++ {
		if iteration&15 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		change := 0.0
		for _, i := range interiorHoles {
			u, d, l, r := values[i-w], values[i+w], values[i-1], values[i+1]
			cur := values[i]
			next0 := cur[0] + sorOmega*((u[0]+d[0]+l[0]+r[0])*0.25-cur[0])
			if diff := math.Abs(next0 - cur[0]); diff > change {
				change = diff
			}
			next1 := cur[1] + sorOmega*((u[1]+d[1]+l[1]+r[1])*0.25-cur[1])
			if diff := math.Abs(next1 - cur[1]); diff > change {
				change = diff
			}
			next2 := cur[2] + sorOmega*((u[2]+d[2]+l[2]+r[2])*0.25-cur[2])
			if diff := math.Abs(next2 - cur[2]); diff > change {
				change = diff
			}
			values[i] = [3]float64{next0, next1, next2}
		}
		if change < target.changeTol {
			break
		}
	}
	textureDY := -patch.Dy() - 8
	if patch.Min.Y+textureDY < target.bounds.Min.Y+2 {
		textureDY = patch.Dy() + 8
	}
	texBounds := target.bounds.Inset(2)
	for _, i := range holes {
		x, y := patch.Min.X+i%w, patch.Min.Y+i/w
		// 邻近未遮挡区域的高频亮度恢复细纹理，避免留下平滑字形轮廓；即梦回退模式关闭跨区纹理借用。
		texture := 0.0
		if useTexture {
			q := image.Pt(x, y+textureDY)
			if q.In(texBounds) {
				mean := 0.0
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						vr, vg, vb := target.getRGB(q.X+dx, q.Y+dy)
						mean += (vr + vg + vb) / 3
					}
				}
				vr, vg, vb := target.getRGB(q.X, q.Y)
				texture = math.Max(-target.texCap, math.Min(target.texCap, (vr+vg+vb)/3-mean/25))
			}
		}
		target.setRGB(x, y, values[i][0]+texture, values[i][1]+texture, values[i][2]+texture)
	}
	return nil
}
