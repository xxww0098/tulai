package imageedit

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	"golang.org/x/image/bmp"
)

// encodeImage 按目标格式编码。JPEG 先铺白底，透明区域不会变黑。
func encodeImage(img *image.NRGBA, format string, quality int) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		// stdlib image/jpeg has a fast path for *image.RGBA but falls back to per-pixel
		// heap-allocating img.At(x,y) for *image.NRGBA.
		err = jpeg.Encode(&buf, nrgbaAsRGBA(flattenWhite(img)), &jpeg.Options{Quality: quality})
	case "png":
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	case "bmp":
		err = bmp.Encode(&buf, nrgbaAsRGBA(flattenWhite(img)))
	case "pdf":
		return encodePDF(img, quality)
	case "gif":
		err = gif.Encode(&buf, img, nil)
	case "webp":
		err = webp.Encode(&buf, img, webp.Options{Quality: quality, Method: 4})
	case "avif":
		err = avif.Encode(&buf, img, avif.Options{Quality: quality, Speed: 10})
	default:
		return nil, fmt.Errorf("imageedit: unsupported output format %q", format)
	}
	if err != nil {
		return nil, fmt.Errorf("imageedit: encode %s: %w", format, err)
	}
	return buf.Bytes(), nil
}
