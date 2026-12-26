package imageedit

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
)

// Result 是一张图处理后的编码结果。
type Result struct {
	Data         []byte
	Format       string // jpeg / png / gif / webp / avif
	Width        int
	Height       int
	SourceFormat string
}

// Process 解码 source，按 options 处理并编码。
func Process(ctx context.Context, source []byte, options Options) (*Result, error) {
	img, sourceFormat, err := render(ctx, source, options)
	if err != nil {
		return nil, err
	}
	return finalizeProcessed(ctx, img, sourceFormat, options)
}

// ProcessImage 直接对已解码的 image.Image 按 options 处理并编码，省去重复编码与解码。
func ProcessImage(ctx context.Context, decoded image.Image, sourceFormat string, options Options) (*Result, error) {
	img, format, err := renderImage(ctx, decoded, sourceFormat, options)
	if err != nil {
		return nil, err
	}
	return finalizeProcessed(ctx, img, format, options)
}

func finalizeProcessed(ctx context.Context, img *image.NRGBA, sourceFormat string, options Options) (*Result, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	n, err := Normalize(options)
	if err != nil {
		return nil, err
	}
	target := n.Format
	if target == "original" {
		target = sourceFormat
	}
	if n.Format == "original" && options.Tools != nil && (options.Tools.Background == "transparent" || (n.ResizeMode == "contain" && options.Tools.PadColor == "transparent")) && (target == "jpeg" || target == "bmp") {
		target = "png"
	}
	data, img, err := encodeOutput(ctx, img, target, n.JPEGQuality, options.Tools)
	if err != nil {
		return nil, err
	}
	return &Result{
		Data:         data,
		Format:       target,
		Width:        img.Bounds().Dx(),
		Height:       img.Bounds().Dy(),
		SourceFormat: sourceFormat,
	}, nil
}

// Preview 生成界面预览，按选项处理后等比缩到 maxSide 内。
// 和 moza 的预览一致，不放大。
func Preview(ctx context.Context, source []byte, options Options, maxSide int) ([]byte, error) {
	if maxSide <= 0 {
		maxSide = 1000
	}
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	img, format, err := LoadDecoded(source)
	if err != nil {
		return nil, err
	}
	return PreviewDecoded(ctx, img, format, options, maxSide)
}

// PreviewDecodedWithSize 返回缩放预览和完整输出尺寸。带透明通道时使用 PNG。
func PreviewDecodedWithSize(ctx context.Context, decoded *image.NRGBA, sourceFormat string, options Options, maxSide int) ([]byte, int, int, error) {
	return PreviewDecodedWithLayout(ctx, decoded, sourceFormat, options, maxSide, nil)
}

// PreviewDecodedWithLayout records the exact width/height of each unrotated
// stamp while painting it, avoiding another font rasterization or asset decode.
func PreviewDecodedWithLayout(ctx context.Context, decoded *image.NRGBA, sourceFormat string, options Options, maxSide int, aspects []float64) ([]byte, int, int, error) {
	if maxSide <= 0 {
		maxSide = 1000
	}
	if err := checkContext(ctx); err != nil {
		return nil, 0, 0, err
	}
	if decoded == nil {
		return nil, 0, 0, errors.New("imageedit: nil image")
	}
	n, err := Normalize(options)
	if err != nil {
		return nil, 0, 0, err
	}
	box, err := cropBounds(options, n, decoded.Rect.Dx(), decoded.Rect.Dy())
	if err != nil {
		return nil, 0, 0, err
	}
	w, h, err := outputSize(n, box)
	if err != nil {
		return nil, 0, 0, err
	}
	pw, ph := containedSize(w, h, maxSide, maxSide)
	// Preserve the source crop even when the final width and height are
	// rounded to fit the preview. Effects run on the scaled canvas.
	if (pw != w || ph != h) && (n.ResizeMode != "contain" || n.ResizeUpscale) {
		options.CropWidth, options.CropHeight = box.Dx(), box.Dy()
		options.CropLeft, options.CropTop = Int(box.Min.X), Int(box.Min.Y)
		options.CropRefWidth, options.CropRefHeight, options.CropRatio = 0, 0, ""
		options.ResizeWidth, options.ResizeHeight = pw, ph
		if n.ResizeMode != "contain" {
			options.ResizeMode = "fill"
		}
		if options.Blur > 0 {
			options.Blur = math.Max(.3, options.Blur*float64(max(pw, ph))/float64(max(w, h)))
		}
	}
	img, _, err := renderWithLayout(ctx, decoded, sourceFormat, options, aspects)
	if err != nil {
		return nil, 0, 0, err
	}
	if img.Rect.Dx() != pw || img.Rect.Dy() != ph {
		img = resizeImage(img, pw, ph)
	}
	if err := checkContext(ctx); err != nil {
		return nil, 0, 0, err
	}
	previewFormat := "jpeg"
	if n.Format != "jpeg" && n.Format != "bmp" && !isOpaqueNRGBA(img) {
		previewFormat = "png"
	}
	data, err := encodeImage(img, previewFormat, 86)
	if err != nil {
		return nil, 0, 0, err
	}
	return data, w, h, nil
}

// DownscalePreview 返回不超过 maxSide 的等比缩放副本，供交互滑杆缓存复用；未超过时返回原引用。
func DownscalePreview(src *image.NRGBA, maxSide int) *image.NRGBA {
	if src == nil || maxSide <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return src
	}
	nw, nh := containedSize(w, h, maxSide, maxSide)
	return resizeImage(src, nw, nh)
}

// PreviewDecoded 直接从已解码的 *image.NRGBA 生成预览，并在满足条件时先降采样再做色调/模糊/锐化以加速交互滑杆。
// 调用方无需担心 decoded 被修改。
func PreviewDecoded(ctx context.Context, decoded *image.NRGBA, sourceFormat string, options Options, maxSide int) ([]byte, error) {
	data, _, _, err := PreviewDecodedWithSize(ctx, decoded, sourceFormat, options, maxSide)
	return data, err
}

// Thumbnail 生成方形缩略图：短边缩到 box，再居中裁成正方形。
func Thumbnail(source []byte, box int) (*image.NRGBA, error) {
	if box < 1 || box > MaxPixels/box {
		return nil, ErrImageTooLarge
	}
	n, err := Load(source)
	if err != nil {
		return nil, err
	}
	w, h := n.Bounds().Dx(), n.Bounds().Dy()
	// Crop before scaling. A panorama only needs the centered square, and
	// scaling its full width to fit a tiny height can exhaust memory.
	side := min(w, h)
	if w != h {
		n = cropImage(n, (w-side)/2, (h-side)/2, side, side)
	}
	if side != box {
		return resizeImage(n, box, box), nil
	}
	return n, nil
}

// render 跑完整处理流程，返回还没编码的图。
func render(ctx context.Context, source []byte, options Options) (*image.NRGBA, string, error) {
	if err := checkContext(ctx); err != nil {
		return nil, "", err
	}
	n, err := Normalize(options)
	if err != nil {
		return nil, "", err
	}
	meta, err := inspect(source)
	if err != nil {
		return nil, "", err
	}
	srcWidth, srcHeight := meta.width, meta.height
	if srcWidth <= 0 || srcHeight <= 0 || srcWidth > MaxPixels/srcHeight {
		return nil, "", fmt.Errorf("%w: %dx%d", ErrImageTooLarge, srcWidth, srcHeight)
	}
	if _, err := cropBounds(options, n, srcWidth, srcHeight); err != nil {
		return nil, "", err
	}
	decoded, err := decodeSource(source, meta.format)
	if err != nil {
		if errors.Is(err, ErrAnimatedGIF) {
			return nil, "", ErrAnimatedGIF
		}
		return nil, "", fmt.Errorf("imageedit: decode: %w", err)
	}
	return renderImage(ctx, decoded, meta.format, options)
}

func renderImage(ctx context.Context, decoded image.Image, sourceFormat string, options Options) (*image.NRGBA, string, error) {
	return renderWithLayout(ctx, decoded, sourceFormat, options, nil)
}

func renderWithLayout(ctx context.Context, decoded image.Image, sourceFormat string, options Options, aspects []float64) (*image.NRGBA, string, error) {
	if err := checkContext(ctx); err != nil {
		return nil, "", err
	}
	if decoded == nil {
		return nil, "", errors.New("imageedit: nil image")
	}
	n, err := Normalize(options)
	if err != nil {
		return nil, "", err
	}
	b := decoded.Bounds()
	srcWidth, srcHeight := b.Dx(), b.Dy()
	if srcWidth <= 0 || srcHeight <= 0 || srcWidth > MaxPixels/srcHeight {
		return nil, "", fmt.Errorf("%w: %dx%d", ErrImageTooLarge, srcWidth, srcHeight)
	}
	box, err := cropBounds(options, n, srcWidth, srcHeight)
	if err != nil {
		return nil, "", err
	}
	tw, th, err := outputSize(n, box)
	if err != nil {
		return nil, "", err
	}
	img := toNRGBA(decoded)
	width, height := box.Dx(), box.Dy()
	if width != srcWidth || height != srcHeight {
		img = cropImage(img, box.Min.X, box.Min.Y, width, height)
	}
	if err := checkContext(ctx); err != nil {
		return nil, "", err
	}

	// 2. 旋转、翻转、灰度。翻转按界面文案的语义：horizontal 是左右镜像。
	if n.Rotate != 0 {
		img = rotateImage(img, n.Rotate)
		if n.Rotate == 90 || n.Rotate == 270 {
			width, height = height, width
		}
	}
	if n.FlipHorizontal {
		img = flipHorizontal(img)
	}
	if n.FlipVertical {
		img = flipVertical(img)
	}
	if n.Grayscale {
		img = grayscaleImage(img)
	}

	// 3. 改尺寸。纯色背景补满画布，其他模式已在 outputSize 计算目标尺寸。
	if n.ResizeMode == "contain" && (n.ResizeWidth > 0 || n.ResizeHeight > 0) {
		bg := color.NRGBA{255, 255, 255, 255}
		if options.Tools != nil {
			bg = parseColor(options.Tools.PadColor, bg)
		}
		img = containWithColor(img, tw, th, n.ResizeUpscale, bg)
	} else if tw != width || th != height {
		img = resizeImage(img, tw, th)
	}
	width, height = tw, th
	if err := checkContext(ctx); err != nil {
		return nil, "", err
	}

	// No-op crop/resize may have returned the cached decoder buffer. Never
	// apply in-place edits to it, even when two previews overlap.
	t := options.Tools
	if img == decoded && (n.Brightness != 0 || n.Contrast != 0 || n.Saturation != 0 || t.Active()) {
		img = cropImage(img, 0, 0, width, height)
	}
	if t != nil {
		if len(t.AutoErase) > 0 {
			if err := eraseDetected(img, t.AutoErase, len(t.Erase) > 0); err != nil {
				return nil, "", err
			}
		}
		for _, area := range t.Erase {
			if err := checkContext(ctx); err != nil {
				return nil, "", err
			}
			healArea(img, area)
		}
		if t.Background != "" {
			img, err = replaceBackground(img, t)
			if err != nil {
				return nil, "", err
			}
		}
		if err := checkContext(ctx); err != nil {
			return nil, "", err
		}
		if len(t.Tuning) > 0 {
			if err := retouch(img, t.Tuning); err != nil {
				return nil, "", err
			}
		}
	}
	// 4. 色调调整放在改尺寸之后，模糊和锐化作用在最终像素上。
	adjustTone(img, n.Brightness, n.Contrast, n.Saturation)
	if t != nil && (t.Filter != "" || t.Enhance != "" || len(t.Tuning) > 0) {
		grade(img, t)
	}
	if n.Blur > 0 {
		img = blurImage(img, n.Blur)
	}
	if n.Sharpen {
		img = sharpenImage(img)
	}
	if err := checkContext(ctx); err != nil {
		return nil, "", err
	}
	if t != nil {
		for i, layer := range t.Layers {
			if err := checkContext(ctx); err != nil {
				return nil, "", err
			}
			var aspect *float64
			if i < len(aspects) {
				aspect = &aspects[i]
			}
			if err := drawLayer(img, layer, aspect); err != nil {
				return nil, "", err
			}
		}
	}
	return img, sourceFormat, nil
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return fmt.Errorf("imageedit: context canceled: %w", ctx.Err())
	default:
		return nil
	}
}
