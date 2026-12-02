package tasks

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xxww0098/tulai/internal/images"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/prompts"
)

func fullBleedWashPrompt(prompt string) bool {
	switch strings.TrimSpace(prompt) {
	case prompts.DoubaoWashPrompt, prompts.JimengWashPrompt, prompts.QwenIntlWashPrompt, prompts.DefaultWashPrompt:
		return true
	}
	return false
}

// Only the browser sees the temporary paths. Task history, source matching,
// output names and retries keep the original paths.
func prepareWashUploads(t *Task) ([]string, func(), error) {
	files := slices.Clone(t.Images)
	selectArtwork := fullBleedWashPrompt(t.Prompt)
	var dirs []string
	cleanup := func() {
		for _, dir := range dirs {
			_ = os.RemoveAll(dir)
		}
	}
	for i, path := range t.Images {
		source := washCropSource(path)
		if source == nil {
			continue
		}
		bounds := source.Bounds()
		crop := images.WhiteSideCrop(source)
		if crop == bounds && selectArtwork {
			crop = images.CatalogTileCrop(source)
		}
		if selectArtwork {
			crop = images.ArtworkFrameCrop(source.SubImage(crop))
		}
		if crop == bounds {
			continue
		}
		dir, err := os.MkdirTemp("", "tulai-wash-crop-")
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		dirs = append(dirs, dir)
		name := filepath.Base(path)
		dest := filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name))+".png")
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			encoder := png.Encoder{CompressionLevel: png.BestSpeed}
			err = errors.Join(encoder.Encode(f, source.SubImage(crop)), f.Close())
		}
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("准备洗图附件 %s: %w", name, err)
		}
		files[i] = dest
		logging.Log.Info("#%d 洗图附件取景 %s：左 %d、右 %d、上 %d、下 %d 像素，%d×%d → %d×%d", t.Index, name,
			crop.Min.X-bounds.Min.X, bounds.Max.X-crop.Max.X, crop.Min.Y-bounds.Min.Y, bounds.Max.Y-crop.Max.Y,
			bounds.Dx(), bounds.Dy(), crop.Dx(), crop.Dy())
	}
	return files, cleanup, nil
}

type washSubImage interface {
	image.Image
	SubImage(image.Rectangle) image.Image
}

func washCropSource(path string) washSubImage {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width < 16 || cfg.Height < 16 || cfg.Width > maxResultPixels/cfg.Height {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	const maxBytes = 64 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(data) > maxBytes || !watermarkStaticImage(data, format) {
		return nil
	}
	// Preserve display orientation and embedded colour profiles when a PNG
	// copy would discard the metadata needed to render the original.
	if bytes.Contains(data, []byte("Exif\x00\x00")) || bytes.Contains(data, []byte("ICC_PROFILE\x00")) ||
		(format == "png" && (bytes.Contains(data, []byte("eXIf")) || bytes.Contains(data, []byte("iCCP")))) ||
		(format == "webp" && (bytes.Contains(data, []byte("EXIF")) || bytes.Contains(data, []byte("ICCP")))) {
		return nil
	}
	img, _, err := images.Decode(data)
	if err != nil {
		return nil
	}
	sub, _ := img.(washSubImage)
	return sub
}
