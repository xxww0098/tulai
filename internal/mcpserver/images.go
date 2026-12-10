package mcpserver

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xxww0098/tulai/internal/images"
)

// Reference image limits for one request.
const (
	MaxImages     = 6        // 即梦单次最多 6 张，也是各网页端常见上限
	MaxImageBytes = 20 << 20 // 单张参考图解码后上限
)

// ImageInput is one reference image supplied by the agent: either a local path or inline data.
type ImageInput struct {
	Path     string `json:"path,omitempty" jsonschema:"Absolute path of a local PNG, JPEG, WebP or GIF file. Use either path or data."`
	Data     string `json:"data,omitempty" jsonschema:"Base64-encoded image bytes, or a data URL such as data:image/png;base64,.... Use either path or data."`
	MIMEType string `json:"mimeType,omitempty" jsonschema:"Optional MIME type of data. The actual format is detected from the bytes."`
}

// stageImages validates every input and copies it into dir as a standalone file,
// so the job keeps working even if the agent deletes its originals while queued.
func stageImages(dir string, inputs []ImageInput) ([]string, error) {
	if len(inputs) == 0 {
		return []string{}, nil
	}
	if len(inputs) > MaxImages {
		return nil, fmt.Errorf("一次最多传入 %d 张参考图（当前 %d 张）", MaxImages, len(inputs))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建参考图目录: %w", err)
	}
	paths := make([]string, 0, len(inputs))
	for i, in := range inputs {
		data, stem, err := readImageInput(in)
		if err != nil {
			return nil, fmt.Errorf("第 %d 张参考图: %w", i+1, err)
		}
		name := fmt.Sprintf("%02d-%s%s", i+1, stem, imageExt(data))
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, fmt.Errorf("第 %d 张参考图写入失败: %w", i+1, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func readImageInput(in ImageInput) ([]byte, string, error) {
	path := strings.TrimSpace(in.Path)
	raw := strings.TrimSpace(in.Data)
	switch {
	case path != "" && raw != "":
		return nil, "", errors.New("path 与 data 只能填一个")
	case path != "":
		return readImagePath(path)
	case raw != "":
		data, err := decodeImageData(raw)
		if err != nil {
			return nil, "", err
		}
		return data, "ref", nil
	default:
		return nil, "", errors.New("缺少 path 或 data")
	}
}

func readImagePath(path string) ([]byte, string, error) {
	if !filepath.IsAbs(path) {
		return nil, "", fmt.Errorf("path 必须是绝对路径: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", fmt.Errorf("打开文件: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("读取文件信息: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("不是普通文件: %s", path)
	}
	if info.Size() > MaxImageBytes {
		return nil, "", fmt.Errorf("图片超过 %d MiB", MaxImageBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxImageBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取文件: %w", err)
	}
	if err := checkImageBytes(data); err != nil {
		return nil, "", err
	}
	return data, safeStem(path), nil
}

func decodeImageData(raw string) ([]byte, error) {
	if strings.HasPrefix(raw, "data:") {
		comma := strings.IndexByte(raw, ',')
		if comma < 0 || !strings.Contains(raw[:comma], ";base64") {
			return nil, errors.New("data URL 必须是 base64 编码")
		}
		raw = raw[comma+1:]
	}
	raw = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, raw)
	if base64.StdEncoding.DecodedLen(len(raw)) > MaxImageBytes+3 {
		return nil, fmt.Errorf("图片超过 %d MiB", MaxImageBytes>>20)
	}
	var data []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if data, err = enc.DecodeString(raw); err == nil {
			break
		}
	}
	if err != nil {
		return nil, errors.New("data 不是有效的 base64")
	}
	if len(data) > MaxImageBytes {
		return nil, fmt.Errorf("图片超过 %d MiB", MaxImageBytes>>20)
	}
	if err := checkImageBytes(data); err != nil {
		return nil, err
	}
	return data, nil
}

func checkImageBytes(data []byte) error {
	if !images.IsValidImageBytes(data) {
		return errors.New("只支持 PNG、JPEG、WebP、GIF 图片")
	}
	return nil
}

func imageExt(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		return ".png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	case bytes.HasPrefix(data, []byte("GIF")):
		return ".gif"
	default:
		return ".webp"
	}
}

// safeStem keeps the original file name readable in result names while dropping
// characters that are invalid on Windows or confusing in provider upload dialogs.
func safeStem(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var b strings.Builder
	for _, r := range base {
		switch {
		case r < 32, strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	stem := strings.Trim(b.String(), " .")
	if rs := []rune(stem); len(rs) > 40 {
		stem = strings.Trim(string(rs[:40]), " .")
	}
	if stem == "" {
		return "ref"
	}
	return stem
}
