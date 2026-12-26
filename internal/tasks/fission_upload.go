package tasks

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"

	"github.com/xxww0098/tulai/internal/images"
	"github.com/xxww0098/tulai/internal/logging"
)

const (
	fissionUploadMaxSide       = 2048
	fissionUploadJPEGQuality   = 90
	fissionUploadMaxJPEGBytes  = 1536 << 10
	fissionUploadMaxOtherBytes = 512 << 10
	fissionUploadReadLimit     = 64 << 20
)

type fissionUploadResult struct {
	data         []byte
	origSize     int64
	origW, origH int
	newW, newH   int
}

// 同一轮的各个方向独立发送，但可以共用一份只读的母图压缩文件。
// 源图被替换时保留旧文件到所有上传结束，避免删掉其他账号仍在读取的文件。
type fissionUploadCache struct {
	mu       sync.Mutex
	source   string
	info     os.FileInfo
	jpeg     string
	cleanups []func()
}

func (c *fissionUploadCache) prepare(t *Task) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var info os.FileInfo
	if len(t.Images) == 1 {
		src := t.Images[0]
		info, _ = os.Stat(src)
		if src == c.source && info != nil && c.info != nil && os.SameFile(info, c.info) &&
			info.Size() == c.info.Size() && info.ModTime().Equal(c.info.ModTime()) {
			if tmp, err := os.Stat(c.jpeg); err == nil && tmp.Mode().IsRegular() && tmp.Size() > 0 {
				return []string{c.jpeg}, nil
			}
		}
	}
	files, cleanup, err := prepareFissionUploads(t)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(files, t.Images) {
		c.cleanups = append(c.cleanups, cleanup)
		if info != nil {
			c.source, c.info, c.jpeg = t.Images[0], info, files[0]
		}
	}
	return files, nil
}

func (c *fissionUploadCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, cleanup := range c.cleanups {
		cleanup()
	}
	c.source, c.info, c.jpeg, c.cleanups = "", nil, "", nil
}

// prepareFissionUploads 把过大的裂变母图缩放到不超过 2048px 并转成 JPEG 临时文件供上传；
// 原文件、任务队列路径、输出命名与 pHash 比较均保持原始母图不变。
func prepareFissionUploads(t *Task) ([]string, func(), error) {
	if t == nil || len(t.Images) == 0 {
		return nil, func() {}, nil
	}
	files := slices.Clone(t.Images)
	var dirs []string
	cleanup := func() {
		for _, dir := range dirs {
			_ = os.RemoveAll(dir)
		}
	}
	for i, path := range t.Images {
		res, ok := compressFissionUpload(path)
		if !ok {
			continue
		}
		dir, err := os.MkdirTemp("", "tulai-fission-upload-")
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		dirs = append(dirs, dir)
		name := filepath.Base(path)
		stem := strings.Trim(strings.TrimSuffix(name, filepath.Ext(name)), " .")
		if stem == "" || stem == ".." {
			stem = "mother"
		}
		dest := filepath.Join(dir, stem+".jpg")
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, writeErr := f.Write(res.data)
			err = errors.Join(writeErr, f.Close())
		}
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("准备裂变参考图 %s: %w", name, err)
		}
		files[i] = dest
		logging.Log.Info("#%d 裂变母图上传前压缩 %s：%d×%d（%s）→ %d×%d（%s）",
			t.Index, name, res.origW, res.origH, formatUploadBytes(res.origSize),
			res.newW, res.newH, formatUploadBytes(int64(len(res.data))))
	}
	return files, cleanup, nil
}

func compressFissionUpload(path string) (fissionUploadResult, bool) {
	f, err := os.Open(path)
	if err != nil {
		return fissionUploadResult{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > fissionUploadReadLimit {
		return fissionUploadResult{}, false
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width < 16 || cfg.Height < 16 || int64(cfg.Width) > maxResultPixels/int64(cfg.Height) {
		return fissionUploadResult{}, false
	}
	needsResize := max(cfg.Width, cfg.Height) > fissionUploadMaxSide
	maxBytes := int64(fissionUploadMaxOtherBytes)
	if format == "jpeg" {
		maxBytes = fissionUploadMaxJPEGBytes
	}
	if !needsResize && info.Size() <= maxBytes {
		return fissionUploadResult{}, false
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fissionUploadResult{}, false
	}
	data, err := io.ReadAll(io.LimitReader(f, fissionUploadReadLimit+1))
	if err != nil || len(data) > fissionUploadReadLimit || !watermarkStaticImage(data, format) {
		return fissionUploadResult{}, false
	}
	if hasNonNormalExifOrientation(data, format) {
		return fissionUploadResult{}, false
	}
	img, _, err := images.Decode(data)
	if err != nil {
		return fissionUploadResult{}, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return fissionUploadResult{}, false
	}
	nw, nh := w, h
	if maxSide := max(w, h); maxSide > fissionUploadMaxSide {
		scale := float64(fissionUploadMaxSide) / float64(maxSide)
		nw = max(1, int(float64(w)*scale+0.5))
		nh = max(1, int(float64(h)*scale+0.5))
	}
	opaque := false
	if op, ok := img.(interface{ Opaque() bool }); ok {
		opaque = op.Opaque()
	}
	var target image.Image = img
	if nw != w || nh != h {
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		if !opaque {
			draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
			xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		} else {
			xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
		}
		target = dst
	} else if !opaque {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
		target = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, target, &jpeg.Options{Quality: fissionUploadJPEGQuality}); err != nil {
		return fissionUploadResult{}, false
	}
	if int64(buf.Len()) >= int64(len(data)) {
		return fissionUploadResult{}, false
	}
	return fissionUploadResult{
		data:     buf.Bytes(),
		origSize: int64(len(data)),
		origW:    w,
		origH:    h,
		newW:     nw,
		newH:     nh,
	}, true
}

func hasNonNormalExifOrientation(data []byte, format string) bool {
	switch format {
	case "png":
		return pngHasExifChunk(data)
	case "webp":
		return webpHasExifChunk(data)
	case "jpeg":
		return jpegHasNonNormalExifOrientation(data)
	default:
		return false
	}
}

func pngHasExifChunk(data []byte) bool {
	for offset := 8; offset <= len(data)-12; {
		size := uint64(binary.BigEndian.Uint32(data[offset:]))
		tag := string(data[offset+4 : offset+8])
		if size+12 > uint64(len(data)-offset) {
			return true
		}
		if tag == "eXIf" {
			return exifOrientationUnsafe(data[offset+8 : offset+8+int(size)])
		}
		offset += int(size) + 12
	}
	return false
}

func webpHasExifChunk(data []byte) bool {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}
	end := uint64(binary.LittleEndian.Uint32(data[4:8])) + 8
	if end < 12 || end > uint64(len(data)) {
		return true
	}
	for chunks := data[12:end]; len(chunks) > 0; {
		if len(chunks) < 8 {
			return true
		}
		size := uint64(binary.LittleEndian.Uint32(chunks[4:8]))
		padded := size + size%2
		if padded > uint64(len(chunks)-8) {
			return true
		}
		if string(chunks[:4]) == "EXIF" {
			payload := chunks[8 : 8+size]
			payload = bytes.TrimPrefix(payload, []byte("Exif\x00\x00"))
			return exifOrientationUnsafe(payload)
		}
		chunks = chunks[8+int(padded):]
	}
	return false
}

func jpegHasNonNormalExifOrientation(data []byte) bool {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return false
	}
	pos := 2
	for pos < len(data) {
		if data[pos] != 0xff {
			return false
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			return false
		}
		marker := data[pos]
		pos++
		if marker == 0xda || marker == 0xd9 {
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8) {
			continue
		}
		if pos+2 > len(data) {
			return false
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if segLen < 2 || pos+segLen-2 > len(data) {
			return false
		}
		seg := data[pos : pos+segLen-2]
		pos += segLen - 2
		if marker == 0xe1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			if exifOrientationUnsafe(seg[6:]) {
				return true
			}
		}
	}
	return false
}

func exifOrientationUnsafe(tiff []byte) bool {
	if len(tiff) < 8 {
		return true
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return true
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return true
	}
	ifd := uint64(order.Uint32(tiff[4:8]))
	if ifd < 8 || ifd+2 > uint64(len(tiff)) {
		return true
	}
	count := uint64(order.Uint16(tiff[ifd : ifd+2]))
	pos := ifd + 2
	if pos+count*12 > uint64(len(tiff)) {
		return true
	}
	for i := uint64(0); i < count; i, pos = i+1, pos+12 {
		entry := tiff[pos : pos+12]
		if order.Uint16(entry[0:2]) != 0x0112 {
			continue
		}
		if order.Uint16(entry[2:4]) != 3 || order.Uint32(entry[4:8]) != 1 {
			return true
		}
		return order.Uint16(entry[8:10]) != 1
	}
	return false
}

func formatUploadBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
