package imageedit

import (
	"context"
	"errors"
	"image"
	"image/draw"
)

// FilterSheet renders all swatches from one square decode using the export
// grading path. Six columns keep the sheet within common GPU texture limits.
func FilterSheet(ctx context.Context, source []byte, names []string) (*image.NRGBA, error) {
	const tile, cols = 128, 6
	if len(names) == 0 || len(names) > len(filterStyles) {
		return nil, errors.New("滤镜数量无效")
	}
	for _, name := range names {
		if _, ok := filterStyles[name]; !ok {
			return nil, errors.New("未知滤镜")
		}
	}
	if len(source) == 0 {
		source = filterExample
	}
	base, err := Thumbnail(source, tile)
	if err != nil {
		return nil, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, tile*cols, tile*((len(names)+cols-1)/cols)))
	for i, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		swatch := cropImage(base, 0, 0, tile, tile)
		grade(swatch, &BatchTools{Filter: name, Strength: 100})
		pos := image.Pt(i%cols*tile, i/cols*tile)
		draw.Draw(dst, swatch.Rect.Add(pos), swatch, image.Point{}, draw.Src)
	}
	return dst, nil
}
