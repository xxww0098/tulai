package images

import (
	"bytes"
	"encoding/binary"
	"image"

	"github.com/gen2brain/webp"
	xwebp "golang.org/x/image/webp"
)

// Decode 解码首帧，返回可直接显示或编码的像素。
func Decode(data []byte) (image.Image, string, error) {
	r := bytes.NewReader(data)
	if !isWebP(data) {
		return image.Decode(r)
	}
	switch webPBitstream(data) {
	case "ANIM":
		// libwebp 对动画首帧直接输出 RGBA，无需解码后续帧。
		img, err := webp.Decode(r)
		return img, "webp", err
	case "VP8L":
		// VP8L 直接解出原始 NRGBA，保留低透明度像素的精确颜色。
		img, err := xwebp.Decode(r)
		return img, "webp", err
	case "VP8 ":
		// 普通 Decode 对静态 VP8 返回有限范围的 YCbCr，白色的 Y 是 235。
		// DecodeAll 让 libwebp 在返回 RGB 前完成色阶转换和色度上采样。
		frames, err := webp.DecodeAll(r)
		if err != nil {
			return nil, "webp", err
		}
		if len(frames.Image) != 1 {
			return nil, "webp", webp.ErrDecode
		}
		return frames.Image[0], "webp", nil
	default:
		return nil, "webp", webp.ErrDecode
	}
}

func isWebP(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

// IsStaticWebP 判断 WebP 是否可以作为静态图处理。
func IsStaticWebP(data []byte) bool {
	kind := webPBitstream(data)
	return kind == "VP8 " || kind == "VP8L"
}

func webPBitstream(data []byte) string {
	if !isWebP(data) {
		return ""
	}
	end := uint64(binary.LittleEndian.Uint32(data[4:8])) + 8
	if end < 12 || end > uint64(len(data)) {
		return ""
	}
	var kind string
	for chunks := data[12:end]; len(chunks) > 0; {
		if len(chunks) < 8 {
			return ""
		}
		size := uint64(binary.LittleEndian.Uint32(chunks[4:8]))
		padded := size + size%2
		if padded > uint64(len(chunks)-8) {
			return ""
		}
		switch tag := string(chunks[:4]); tag {
		case "ANIM", "ANMF":
			return "ANIM"
		case "VP8X":
			if size > 0 && chunks[8]&2 != 0 {
				return "ANIM"
			}
		case "VP8 ", "VP8L":
			kind = tag
		}
		chunks = chunks[8+int(padded):]
	}
	return kind
}
