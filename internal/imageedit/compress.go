package imageedit

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math"
)

// encodeOutput enforces a size budget on the actual final bytes, including
// overlays. Prefer quality changes over downsampling. Lossless formats keep
// their original encoding, even when meeting the limit requires fewer pixels.
func encodeOutput(ctx context.Context, img *image.NRGBA, target string, quality int, t *BatchTools) ([]byte, *image.NRGBA, error) {
	mode, limit := "", 0
	if t != nil {
		mode, limit = t.Compress, t.TargetKB*1024
	}
	// OCR must see the fully rendered, full-resolution page only once. A size
	// limit can reduce the embedded image, but must not lose editable text.
	office := target == "docx" || target == "xlsx"
	var rows [][]string
	if office {
		if err := checkContext(ctx); err != nil {
			return nil, nil, err
		}
		lines, _ := recognizeText(img) // Keep the scan on systems without OCR.
		rows = recognizedRows(lines)
	}
	encode := func(q int) ([]byte, error) {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if office {
			return officeDocument(img, rows, target)
		}
		if target == "png" && mode != "" {
			var b bytes.Buffer
			err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
			return b.Bytes(), err
		}
		return encodeImage(img, target, q)
	}
	switch mode {
	case "small":
		quality = min(quality, 62)
	case "clear":
		quality = min(quality, 88)
	}
	adjustable := target == "jpeg" || target == "webp" || target == "avif" || target == "pdf"
	for {
		data, err := encode(quality)
		if err != nil || mode != "limit" || len(data) < limit {
			return data, img, err
		}
		if adjustable && quality > 35 {
			low, high := 35, quality-1
			var best []byte
			for low <= high {
				mid := (low + high) / 2
				test, err := encode(mid)
				if err != nil {
					return nil, img, err
				}
				if len(test) < limit {
					best = test
					low = mid + 1
				} else {
					data = test
					high = mid - 1
				}
			}
			if best != nil {
				return best, img, nil
			}
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w <= 1 && h <= 1 {
			return nil, img, errors.New("该格式无法达到指定大小，请增大上限或改用 JPG")
		}
		factor := math.Min(.88, .94*math.Sqrt(float64(limit)/float64(len(data))))
		img = resizeImage(img, max(1, int(float64(w)*factor)), max(1, int(float64(h)*factor)))
	}
}
