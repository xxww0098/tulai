package kernel

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxArchiveSize    = 1 << 30
	maxExtractedSize  = 2 << 30
	maxArchiveEntries = 100000
)

func verifyArchive(ctx context.Context, filename, expected string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(&contextReader{ctx, f}, maxArchiveSize+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxArchiveSize || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return errors.New("Chromium 内核安装包大小或 SHA-256 校验失败")
	}
	return nil
}

// The format is selected by the trusted release record, even for an offline
// archive with an arbitrary name. All extraction targets are fresh directories.
func (b kernelBuild) unpack(ctx context.Context, filename, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	name := strings.ToLower(b.File)
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	a := extractor{ctx: ctx, root: root}
	switch {
	case strings.HasSuffix(name, ".zip"):
		return a.zip(filename)
	case strings.HasSuffix(name, ".tar.gz"):
		// Keep application bundles intact. The Linux and Windows archives
		// have a packaging directory around their installation contents.
		if top, _, ok := strings.Cut(b.RelExe, "/"); ok && strings.HasSuffix(top, ".app") {
			a.top, a.keepTop = top, true
		}
		return a.tarGZ(filename)
	}
	return fmt.Errorf("不支持的内核安装包 %s", b.File)
}

type extractor struct {
	ctx     context.Context
	root    *os.Root
	top     string
	keepTop bool
	size    int64
}

// Official archives have one enclosing directory. Check the entire name
// before stripping it, including path components that Windows treats specially.
func (a *extractor) relative(raw string, directory bool) (string, error) {
	if err := a.ctx.Err(); err != nil {
		return "", err
	}
	name := strings.TrimPrefix(strings.TrimSuffix(raw, "/"), "./")
	top, rel, _ := strings.Cut(name, "/")
	if top == "" || top == "." || top == ".." || strings.ContainsAny(name, "\\:\x00") ||
		path.Clean(name) != name || (a.top != "" && top != a.top) || (!directory && rel == "") ||
		(rel != "" && !filepath.IsLocal(filepath.FromSlash(rel))) {
		return "", fmt.Errorf("浏览器安装包路径无效: %q", raw)
	}
	a.top = top
	if a.keepTop {
		rel = name
	}
	return filepath.FromSlash(rel), nil
}

func (a *extractor) write(name string, size int64, mode os.FileMode, input io.Reader) error {
	if size < 0 || size > maxExtractedSize-a.size {
		return errors.New("浏览器安装包解压大小超限")
	}
	a.size += size
	if err := a.root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := a.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm()&0o755|0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(&contextReader{a.ctx, input}, size+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n != size {
		return errors.New("浏览器安装包文件大小不匹配")
	}
	return nil
}

func (a *extractor) zip(filename string) error {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) == 0 || len(z.File) > maxArchiveEntries {
		return errors.New("浏览器安装包文件数量异常")
	}
	for _, item := range z.File {
		name, err := a.relative(item.Name, item.FileInfo().IsDir())
		if err != nil {
			return err
		}
		if item.FileInfo().IsDir() {
			continue
		}
		if !item.Mode().IsRegular() {
			return errors.New("浏览器 ZIP 包包含非常规文件")
		}
		input, err := item.Open()
		if err != nil {
			return err
		}
		err = a.write(name, int64(item.UncompressedSize64), item.Mode(), input)
		if err = errors.Join(err, input.Close()); err != nil {
			return err
		}
	}
	return nil
}

func (a *extractor) tarGZ(filename string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	stream, err := gzip.NewReader(&contextReader{a.ctx, f})
	if err != nil {
		return err
	}
	defer stream.Close()
	tr := tar.NewReader(stream)
	var links []struct{ name, target string }
	for i := 0; ; i++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			if i == 0 {
				return errors.New("浏览器安装包为空")
			}
			break
		}
		if err != nil {
			return err
		}
		if i >= maxArchiveEntries {
			return errors.New("浏览器安装包文件过多")
		}
		name, err := a.relative(h.Name, h.Typeflag == tar.TypeDir)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if name != "" {
				if err := a.root.MkdirAll(name, 0o700); err != nil {
					return err
				}
			}
		case tar.TypeReg:
			if err := a.write(name, h.Size, os.FileMode(h.Mode), tr); err != nil {
				return err
			}
		case tar.TypeSymlink:
			target := h.Linkname
			if target == "" || path.IsAbs(target) || strings.ContainsAny(target, "\\:\x00") ||
				!filepath.IsLocal(filepath.Join(filepath.Dir(name), target)) {
				return errors.New("浏览器安装包包含越界符号链接")
			}
			if err := a.root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
				return err
			}
			links = append(links, struct{ name, target string }{name, target})
		default:
			return errors.New("浏览器安装包包含不支持的文件类型")
		}
	}
	// A tar end marker can precede gzip's checksum and final padding.
	if n, err := io.Copy(io.Discard, io.LimitReader(stream, 1<<20)); err != nil {
		return err
	} else if n == 1<<20 {
		return errors.New("内核安装包尾部过长")
	}
	// No file is ever written through a link. Root.Stat also checks composed
	// link targets, which lexical validation of individual links cannot do.
	for _, link := range links {
		if err := a.root.Symlink(link.target, link.name); err != nil {
			return err
		}
	}
	for _, link := range links {
		if _, err := a.root.Stat(link.name); err != nil {
			return fmt.Errorf("无效的浏览器符号链接: %w", err)
		}
	}
	return nil
}
