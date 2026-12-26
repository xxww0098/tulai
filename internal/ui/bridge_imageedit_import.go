package ui

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xxww0098/tulai/internal/imageedit"
)

// EditImportImage materializes pasted images and PDF pages for the file-based
// editor. The caller never supplies an output path, nor the trusted extension.
func (s *ImageEditService) EditImportImage(ctx context.Context, name, encoded string) (EditAssetDTO, error) {
	if s.app == nil {
		return EditAssetDTO{}, errors.New("图来尚未就绪")
	}
	if err := ctx.Err(); err != nil {
		return EditAssetDTO{}, err
	}
	path, err := writeEditImport(filepath.Join(mustWd(), "BatchImports"), name, encoded)
	if err != nil {
		return EditAssetDTO{}, err
	}
	return EditAssetDTO{Name: filepath.Base(path), Path: path, Folder: filepath.Dir(path), FileURL: s.app.ensureMedia().FileURLCached(path)}, nil
}

func writeEditImport(dir, name, encoded string) (string, error) {
	if len(encoded) > 64<<20 {
		return "", errors.New("导入图片大于 48 MB，请缩小尺寸后再试")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("图片数据无效")
	}
	format, _, _, err := imageedit.Info(data)
	if err != nil {
		return "", err
	}
	if format == "jpeg" {
		format = "jpg"
	}
	if !editIsImage("image." + format) {
		return "", errors.New("暂不支持该图片格式")
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '-'
		}
		return r
	}, strings.Trim(name, ". "))
	if name == "" {
		name = "粘贴图片"
	}
	if len([]rune(name)) > 48 {
		// Keep the page number in long PDF names.
		runes := []rune(name)
		name = string(runes[:40]) + string(runes[len(runes)-8:])
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if !filepath.IsLocal(name + "." + format) {
		name = "_" + name
	}
	var f *os.File
	for i := 0; ; i++ {
		if i > 10000 {
			return "", errors.New("导入文件同名过多，请更换名称")
		}
		stem := name
		if i > 0 {
			stem = fmt.Sprintf("%s-%d", name, i)
		}
		f, err = os.OpenFile(filepath.Join(dir, stem+"."+format), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
