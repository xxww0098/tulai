package ui

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xxww0098/tulai/internal/imageedit"
)

func (s *ImageEditService) EditSetTools(ctx context.Context, next imageedit.BatchTools, group string) error {
	if s.app == nil {
		return nil
	}
	if err := next.Validate(); err != nil {
		return err
	}
	// Do not retain mutable maps/slices supplied by a caller. A preview, batch
	// worker or recipe can safely retain the previous immutable options.
	next.Tuning = maps.Clone(next.Tuning)
	next.Layers = slices.Clone(next.Layers)
	next.Erase = slices.Clone(next.Erase)
	next.AutoErase = slices.Clone(next.AutoErase)
	return s.app.call(ctx, func() {
		a := s.app
		st := &a.edit
		before := st.snapshot()
		if next.Active() {
			st.opts.Tools = &next
		} else {
			st.opts.Tools = nil
		}
		st.remember(before, group)
		st.notice = ""
		a.saveImageEditSettings()
		a.editEnsurePreview()
		a.emit("imageedit")
	})
}

func (s *ImageEditService) EditHistory(ctx context.Context, redo bool) {
	if s.app == nil {
		return
	}
	_ = s.app.call(ctx, func() {
		a := s.app
		a.edit.stepHistory(redo)
		a.saveImageEditSettings()
		a.editEnsurePreview()
		a.emit("imageedit")
	})
}

func (s *ImageEditService) EditSetSave(ctx context.Context, save EditSaveDTO, dir, suffix string) error {
	if s.app == nil {
		return nil
	}
	switch save.Mode {
	case "desktop", "copy", "overwrite":
	case "custom", "":
		if !filepath.IsAbs(strings.TrimSpace(dir)) {
			return errors.New("请选择保存文件夹")
		}
	default:
		return errors.New("未知保存方式")
	}
	if len(suffix) > 100 || strings.ContainsAny(suffix, "/\\:*?\"<>|\x00\n\r") {
		return errors.New("文件名后缀包含无效字符或过长")
	}
	return s.app.call(ctx, func() {
		st := &s.app.edit
		st.save, st.outDir, st.suffix = save, strings.TrimSpace(dir), suffix
		st.lastDir, st.notice = "", ""
		s.app.saveImageEditSettings()
		s.app.emit("imageedit")
	})
}

type EditAssetDTO struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	FileURL string `json:"fileUrl"`
	Folder  string `json:"folder"`
}

// EditPickAssets does not mutate the basic editing queue. This lets the
// settings dialog cancel cleanly and keeps product sets and artwork separate.
func (s *ImageEditService) EditPickAssets(ctx context.Context, kind string) ([]EditAssetDTO, error) {
	empty := []EditAssetDTO{}
	if s.app == nil {
		return empty, nil
	}
	var paths []string
	var err error
	switch kind {
	case "directory", "folders":
		paths, err = s.app.pickDirsAsync(ctx, "选择文件夹", kind == "folders")
	case "image", "images":
		paths, err = s.app.pickFilesAsync(ctx, "打开图片", kind == "images", []string{"jpg", "jpeg", "png", "webp", "avif", "bmp", "gif"}, "图片")
	default:
		return empty, errors.New("未知素材类型")
	}
	if err != nil || len(paths) == 0 {
		return empty, err
	}
	if kind == "directory" {
		return []EditAssetDTO{{Name: filepath.Base(paths[0]), Path: paths[0]}}, nil
	}
	return s.EditResolveAssets(ctx, paths), nil
}

func (s *ImageEditService) EditResolveAssets(ctx context.Context, paths []string) []EditAssetDTO {
	out := []EditAssetDTO{}
	if s.app == nil {
		return out
	}
	expanded := editExpandPaths(paths)
	seen := map[string]bool{}
	media := s.app.ensureMedia()
	for _, path := range expanded {
		if ctx.Err() != nil || len(out) >= editMaxFiles {
			break
		}
		if !editIsImage(path) || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, EditAssetDTO{Name: filepath.Base(path), Path: path, FileURL: media.FileURLCached(path), Folder: filepath.Dir(path)})
	}
	return out
}
