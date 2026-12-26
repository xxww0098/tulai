package imageedit

import (
	"embed"
	"errors"
	"image"
	"io/fs"
	"strings"
)

//go:embed backdrops/*.webp
var backdrops embed.FS

//go:embed samples/portrait.webp
var filterExample []byte

func backdropPath(id string) string {
	if id == "" || len(id) > 32 || strings.Trim(id, "abcdefghijklmnopqrstuvwxyz") != "" {
		return ""
	}
	return "backdrops/" + id + ".webp"
}

// Backdrop exposes only the embedded artwork, never a caller-specified path.
func Backdrop(id string) ([]byte, error) {
	return backdrops.ReadFile(backdropPath(id))
}

func backdropImage(t *BatchTools) (*image.NRGBA, error) {
	if t.Background == "image" {
		return readAsset(t.Backdrop)
	}
	data, err := Backdrop(t.Backdrop)
	if err != nil {
		return nil, errors.New("所选背景不可用")
	}
	return Load(data)
}

func (t *BatchTools) validateBackground() error {
	switch t.Background {
	case "", "transparent":
	case "preset":
		if _, err := fs.Stat(backdrops, backdropPath(t.Backdrop)); err != nil {
			return errors.New("请选择有效的背景素材")
		}
	case "image":
		if strings.TrimSpace(t.Backdrop) == "" || len(t.Backdrop) > 4096 {
			return errors.New("请选择本地背景图片")
		}
	default:
		if len(t.Background) != 7 || t.Background[0] != '#' || strings.Trim(t.Background[1:], "0123456789abcdefABCDEF") != "" {
			return errors.New("背景颜色无效")
		}
	}
	return nil
}
