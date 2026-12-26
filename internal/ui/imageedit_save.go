package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/imageedit"
	"golang.org/x/sync/semaphore"
)

type EditSaveDTO struct {
	Mode      string `json:"mode"`
	Subfolder bool   `json:"subfolder"`
}

type editDestination struct {
	ctx              context.Context
	pixels           *semaphore.Weighted
	mode             string
	directory        string
	subfolder        string
	suffix           string
	sequence         []int
	overwriteOptions *editSnapshot
}

func (st *imageEditState) outputDirectory() string {
	if st.lastDir != "" {
		return st.lastDir
	}
	return strings.TrimSpace(st.outDir)
}

func (a *App) editDestination() (editDestination, error) {
	st := &a.edit
	d := editDestination{mode: st.save.Mode, directory: strings.TrimSpace(st.outDir), suffix: strings.TrimSpace(st.suffix)}
	switch d.mode {
	case "", "custom":
	case "desktop":
		home, err := os.UserHomeDir()
		if err != nil {
			return d, err
		}
		d.directory = filepath.Join(home, "Desktop")
	case "copy", "overwrite":
		d.directory = ""
	default:
		return d, errors.New("请选择保存路径")
	}
	if d.mode == "overwrite" {
		o := a.editEffOptions()
		if (o.Format != "" && o.Format != "original") || (o.Tools != nil && o.Tools.Rename) || d.suffix != "" {
			return d, errors.New("覆盖原图时请先关闭格式转换、重命名并清空后缀，或选择存为副本")
		}
	} else if st.save.Subfolder {
		d.subfolder = "批处理_" + time.Now().Format("20060102_150405")
	}
	d.suffix = strings.Map(func(r rune) rune {
		if strings.ContainsRune("/\\:*?\"<>|", r) || r < 32 {
			return -1
		}
		return r
	}, d.suffix)
	return d, nil
}

func (d editDestination) dirFor(path string) string {
	dir := d.directory
	if d.mode == "copy" || d.mode == "overwrite" {
		dir = filepath.Dir(path)
	}
	return filepath.Join(dir, d.subfolder)
}

func (d editDestination) stemFor(path string, t *imageedit.BatchTools, index int) string {
	if t != nil && t.Rename {
		if index >= 0 && index < len(d.sequence) {
			index = d.sequence[index]
		}
		return fmt.Sprintf("%s%0*d%s", t.Prefix, t.Digits, t.Start+index, d.suffix)
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + d.suffix
}

func replaceEditedOriginal(path string, out *imageedit.Result, original os.FileInfo) error {
	if out.Format != out.SourceFormat {
		return errors.New("目标格式与原图不同，请存为副本")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if original == nil || !os.SameFile(info, original) || info.Size() != original.Size() || !info.ModTime().Equal(original.ModTime()) {
		return errors.New("原图已被其他程序更改，请重新检查后保存")
	}
	if !info.Mode().IsRegular() {
		return errors.New("只能覆盖普通图片文件")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tulai-batch-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(info.Mode().Perm()); err == nil {
		_, err = f.Write(out.Data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Confirm outside the actor. Re-check both the selected paths and active
// settings when the modal returns, before ever authorizing replacement.
func (s *ImageEditService) runExport(ctx context.Context, retry bool) {
	a := s.app
	if a == nil {
		return
	}
	targets := func() []int {
		if retry {
			return a.editFailedIndices()
		}
		return a.editTargetIndices()
	}
	paths := func() []string {
		var result []string
		for _, idx := range targets() {
			result = append(result, a.edit.files[idx].Path)
		}
		return result
	}
	needDir, err := callValue(a, ctx, func() bool {
		return !a.edit.running && (a.edit.save.Mode == "" || a.edit.save.Mode == "custom") && strings.TrimSpace(a.edit.outDir) == "" && len(targets()) > 0
	})
	if err != nil {
		return
	}
	if needDir {
		if err := s.EditPickOutDir(ctx); err != nil {
			return
		}
	}
	var before []string
	var parameters editSnapshot
	if err := a.call(ctx, func() {
		if a.edit.running {
			return
		}
		if a.edit.save.Mode != "overwrite" {
			a.editStartBatch(targets(), retry)
			a.emit("imageedit")
			return
		}
		if _, err := a.editDestination(); err != nil {
			a.edit.notice = err.Error()
			a.emit("imageedit")
			return
		}
		before = paths()
		parameters = a.edit.snapshot()
	}); err != nil || len(before) == 0 {
		return
	}
	if a.desktopHost() == nil || !a.confirmAlert("覆盖原图", fmt.Sprintf("即将替换 %d 张原图，操作无法撤销。建议先备份。", len(before)), "覆盖原图") {
		return
	}
	_ = a.call(ctx, func() {
		if a.edit.save.Mode != "overwrite" || !slices.Equal(before, paths()) || !reflect.DeepEqual(a.edit.snapshot(), parameters) {
			a.edit.notice = "图片或设置已更改，请重新确认保存"
		} else {
			a.editStartBatch(targets(), retry)
		}
		a.emit("imageedit")
	})
}
