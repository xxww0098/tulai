package kernel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxBundleSize = 512 << 20

type runtimeBundleManifest struct {
	Format   int    `json:"format"`
	Platform string `json:"platform"`
	Node     string `json:"node"`
	Launcher string `json:"launcher"`
	Lock     string `json:"lock_sha256"`
}

func canonicalLock(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func expectedBundleManifest(platform string) runtimeBundleManifest {
	lock, _ := driver.ReadFile("driver/package-lock.json")
	digest := sha256.Sum256(canonicalLock(lock))
	return runtimeBundleManifest{Format: 1, Platform: platform, Node: nodeVersion, Launcher: driverVersion, Lock: hex.EncodeToString(digest[:])}
}

// The distributable contains only the Node launcher and the locked driver.
func allowedBundleFile(name string) bool {
	switch name {
	case "manifest.json", "node/node.exe", "node/LICENSE":
		return true
	}
	if !strings.HasPrefix(name, "node_modules/playwright-core/") {
		return false
	}
	lower := strings.ToLower(name)
	switch path.Base(lower) {
	case "chromium", "chrome", "chrome.exe", "chrome.dll":
		return false
	}
	return !strings.Contains(lower, "moltskin-kernel-") && !strings.Contains(lower, ".app/")
}

func unpackRuntimeBundle(ctx context.Context, source io.ReaderAt, size int64, dest, platform string) error {
	archive, err := zip.NewReader(source, size)
	if err != nil {
		return fmt.Errorf("读取内置启动环境: %w", err)
	}
	var manifest *zip.File
	seen := make(map[string]bool, len(archive.File))
	var total uint64
	for _, file := range archive.File {
		name := file.Name
		clean := strings.TrimSuffix(name, "/")
		key := strings.ToLower(clean)
		if name == "" || strings.Contains(name, `\`) || path.Clean(clean) != clean || !filepath.IsLocal(filepath.FromSlash(name)) || seen[key] {
			return errors.New("内置启动环境包含无效或重复的路径")
		}
		seen[key] = true
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() || !allowedBundleFile(name) {
			return errors.New("内置启动环境包含不允许的文件")
		}
		if file.UncompressedSize64 > maxBundleSize-total {
			return errors.New("内置启动环境解压大小超限")
		}
		total += file.UncompressedSize64
		if name == "manifest.json" {
			manifest = file
		}
	}
	if manifest == nil || manifest.UncompressedSize64 > 8192 {
		return errors.New("内置启动环境缺少有效的版本信息")
	}
	manifestReader, err := manifest.Open()
	if err != nil {
		return err
	}
	data, err := io.ReadAll(manifestReader)
	err = errors.Join(err, manifestReader.Close())
	var got runtimeBundleManifest
	if err != nil || json.Unmarshal(data, &got) != nil || got != expectedBundleManifest(platform) {
		return errors.New("内置启动环境版本或依赖锁不匹配")
	}
	for _, file := range archive.File {
		if file.Name == "manifest.json" || file.FileInfo().IsDir() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(file.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		input, err := file.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, err = io.Copy(output, &contextReader{ctx: ctx, reader: input})
		err = errors.Join(err, input.Close(), output.Close())
		if err != nil {
			return fmt.Errorf("解压内置启动环境 %s: %w", file.Name, err)
		}
	}
	for _, name := range []string{
		"node/node.exe",
		"node_modules/playwright-core/package.json",
	} {
		info, err := os.Stat(filepath.Join(dest, filepath.FromSlash(name)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("内置启动环境缺少 %s", name)
		}
	}
	if got := nodePackageVersion(dest, "playwright-core"); got != driverVersion {
		return errors.New("内置启动环境的驱动版本不匹配")
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader *contextReader) Read(data []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(data)
}
