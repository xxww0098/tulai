// Package dedup 找出重复图片，把不重复的那份复制到新文件夹。
//
// 判重分两级，都不看文件名和元数据：
//   - 解码后的尺寸和像素的 SHA-256 都相同，就是同一张图（换个编码、改个名也算）；
//   - 否则按 pHash（32×32 灰度做 DCT 取低频 8×8）的汉明距离判近似，差得越少越像。
//     pHash 只看灰度轮廓，白底上居中的蓝色圆和黄色六边形也可能只差几位，
//     所以近似图还要过一道 8×8 色块布局比较，颜色分布对不上的不算重复。
//   - 打开 Options.Scene 时，pHash 差得远的同一场景不同拍摄（换角度、远近、取景）
//     还能靠局部角点几何对齐认出来，见 scene.go。
//
// 分组时先按分辨率从大到小排，每张图只并进和「保留的那张」直接相像的组。
// 组里每张重复图都和保留图相像，不会因为 A 像 B、B 像 C 就把差得很远的 A 和 C 并成一组。
package dedup

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/xxww0098/tulai/internal/images"
)

// 报告文件名。和图片一起放在输出目录里，方便回头核对删了什么。
const ReportName = "重复报告.csv"

// 采样网格与低频块。32×32 进 DCT，取左上 8×8 的低频系数，去掉直流项后是 63 位。
const (
	sampleSide = 32
	lowFreq    = 8
)

// flatVariance 是「几乎没有纹理」的灰度方差门槛。纯色底、纯白底这种图在这里翻不过去。
const flatVariance = 4

// flatColorGap 是两张都平坦时允许的平均色差。纯白底和纯黑底差 255，必须挡住。
const flatColorGap = 48

// 色块布局：整图切成 8×8 格，每格记平均色，用来挡住灰度轮廓相近、颜色分布不同的两张图。
//
// 门槛按本机一批 32 张白底水彩色块洗图（10 种形状和颜色）和重存、缩放、压暗、提亮、
// 裁 2%～4% 的副本实测：同一张图最多 3 格的单通道差超过 32，不同图至少 7 格。
const (
	layoutSide = 8
	layoutLen  = layoutSide * layoutSide * 3
	// layoutCellGap 是一格算「颜色不同」的单通道差。
	layoutCellGap = 32
	// layoutMaxCells 是最多允许几格颜色不同，给角标、轻微裁剪留余量。
	layoutMaxCells = 3
	// layoutMaxGain 是亮度对齐时最多把暗图放大几倍，再暗就不硬拉了。
	layoutMaxGain = 4.0
)

// Signature 是一张图的判重指纹。
type Signature struct {
	Path   string
	Width  int
	Height int
	Bytes  int64
	// Pixels 是解码后 RGBA 字节的 SHA-256。同图不同编码时它相等，Hash 可能差几位。
	Pixels string
	// Hash 是 pHash：32×32 灰度做二维 DCT，取左上 8×8 低频按中位数取位，共 63 位。
	Hash uint64
	// MeanR/MeanG/MeanB 是缩放前的平均色，只用来挡住「纯白底 vs 纯黑底」这种平坦图。
	MeanR, MeanG, MeanB uint8
	// Flat 表示这张图几乎没有纹理（纯色、纯白底、纯黑底）。
	Flat bool
	// Layout 是 8×8 格的平均色，按行排列，每格 R、G、B 三个字节。
	// 为 nil 时不做布局比较：PerceptualHashImage 不算它，边长不到 8 像素的图也不算。
	Layout []uint8
	// scene 是同场景判定用的角点，只有 Options.Scene 时 Run 才算，分完组就丢掉。
	scene *sceneSig
	// visual 是多尺度 OKLab 色彩与结构指纹，用于宽松档和同场景档识别 AI 裂变/微调变体，分完组就丢掉。
	visual *visualSig
}

// VisualMode 控制多尺度 OKLab 视觉近似匹配的力度。
type VisualMode int

const (
	// VisualOff 关闭视觉近似，仅按像素摘要与 pHash+8×8 色块判重（宽松/仅同图档）。
	VisualOff VisualMode = iota
	// VisualBalanced 均衡视觉近似：识别高置信同构图 AI 微调与水平镜像变体。
	VisualBalanced
	// VisualStrict 严格视觉近似：覆盖更宽的 AI 多轮重绘、光影变化与稀疏剪影同构图。
	VisualStrict
)

// Options 是一次去重的口径。
type Options struct {
	// MaxDistance 是汉明距离上限。0 只认像素完全一致的图。
	MaxDistance int
	// IgnoreFlatColor 关掉平坦图的配色护栏：纯白底和纯黑底也会判成同一张。
	IgnoreFlatColor bool
	// Visual 控制多尺度 OKLab 与结构近似判定，能认出 AI 重绘/微调变体和水平镜像，仍拦下同款不同色或换主体图。
	Visual VisualMode
	// Scene 打开同场景判定：在 VisualStrict 之上再用局部角点对齐认同一场景不同取景。
	Scene bool
}

func effectiveVisual(opts Options) VisualMode {
	if opts.Scene && opts.Visual < VisualStrict {
		return VisualStrict
	}
	return opts.Visual
}

// Pixels 一张图的像素数，挑保留哪张时先比它。
func (s Signature) Pixels64() int64 { return int64(s.Width) * int64(s.Height) }

// Hash 算一张图的指纹。解不开的图返回错误，由调用方决定是跳过还是记下来。
func Hash(path string) (Signature, error) { return hashFile(path, false) }

// hashFile 和 Hash 一样，scene 为 true 时顺带算同场景角点，省一次解码。
func hashFile(path string, scene bool) (Signature, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Signature{}, err
	}
	img, _, err := images.Decode(data)
	if err != nil {
		return Signature{}, fmt.Errorf("解码 %s: %w", filepath.Base(path), err)
	}
	sig := HashImage(img)
	sig.Path = path
	sig.Bytes = int64(len(data))
	sig.Pixels = pixelDigest(img)
	if scene {
		sig.scene = sceneFeatures(img)
	}
	return sig, nil
}

// HashImage 直接对已解码的图像计算感知哈希、平均色、色块布局、视觉指纹与平坦度，不读盘也不算整图像素 SHA-256。
func HashImage(img image.Image) Signature {
	sig := PerceptualHashImage(img)
	if img == nil {
		return sig
	}
	sig.MeanR, sig.MeanG, sig.MeanB, sig.Layout = colorStats(img)
	sig.visual = visualFeatures(img)
	return sig
}

// PerceptualHashImage 仅计算洗图质检所需的 32×32 感知哈希与平坦度，跳过全图平均色与像素 SHA-256。
func PerceptualHashImage(img image.Image) Signature {
	if img == nil {
		return Signature{Flat: true}
	}
	b := img.Bounds()
	sig := Signature{
		Width:  b.Dx(),
		Height: b.Dy(),
	}
	var gray [sampleSide * sampleSide]uint8
	sampleGray(img, gray[:])
	sig.Flat = variance(gray[:]) < flatVariance
	sig.Hash = phash(gray[:])
	return sig
}

// PerceptualHashFile 解码本地图片并仅计算感知哈希与平坦度，不分配整图 RGBA 缓冲也不算像素 SHA-256。
func PerceptualHashFile(path string) (Signature, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Signature{}, err
	}
	img, _, err := images.Decode(data)
	if err != nil {
		return Signature{}, fmt.Errorf("解码 %s: %w", filepath.Base(path), err)
	}
	sig := PerceptualHashImage(img)
	sig.Path = path
	sig.Bytes = int64(len(data))
	return sig, nil
}

// pixelDigest 按行流式计算尺寸加整图像素 RGBA 的摘要，避免为 2K/4K 大图分配数十 MB 临时缓冲与逐像素接口拆箱。
// 尺寸要算进去：同色的 100×200 和 200×100 纯色图像素字节一模一样，却不是同一张图。
func pixelDigest(img image.Image) string {
	b := img.Bounds()
	w := b.Dx()
	if w <= 0 || b.Dy() <= 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:])
	}
	h := sha256.New()
	var dims [8]byte
	binary.BigEndian.PutUint32(dims[:4], uint32(w))
	binary.BigEndian.PutUint32(dims[4:], uint32(b.Dy()))
	h.Write(dims[:])
	rowBuf := make([]byte, w*4)
	switch src := img.(type) {
	case *image.RGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X-src.Rect.Min.X)*4
			h.Write(src.Pix[off : off+w*4])
		}
		return hex.EncodeToString(h.Sum(nil))
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X-src.Rect.Min.X)*4
			pix := src.Pix[off : off+w*4]
			opaqueRow := true
			for i := 3; i < len(pix); i += 4 {
				if pix[i] != 255 {
					opaqueRow = false
					break
				}
			}
			if opaqueRow {
				h.Write(pix)
				continue
			}
			for x := 0; x < w; x++ {
				i := x * 4
				a := uint32(pix[i+3])
				r := (uint32(pix[i]) * 0x101 * a) / 0xff
				g := (uint32(pix[i+1]) * 0x101 * a) / 0xff
				bl := (uint32(pix[i+2]) * 0x101 * a) / 0xff
				rowBuf[i] = byte(r >> 8)
				rowBuf[i+1] = byte(g >> 8)
				rowBuf[i+2] = byte(bl >> 8)
				rowBuf[i+3] = byte(a)
			}
			h.Write(rowBuf)
		}
		return hex.EncodeToString(h.Sum(nil))
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := 0; x < w; x++ {
				sx := b.Min.X + x
				yi := src.YOffset(sx, y)
				ci := src.COffset(sx, y)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				i := x * 4
				rowBuf[i] = r
				rowBuf[i+1] = g
				rowBuf[i+2] = bl
				rowBuf[i+3] = 255
			}
			h.Write(rowBuf)
		}
		return hex.EncodeToString(h.Sum(nil))
	case *image.Gray:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X - src.Rect.Min.X)
			pix := src.Pix[off : off+w]
			for x, v := range pix {
				i := x * 4
				rowBuf[i], rowBuf[i+1], rowBuf[i+2], rowBuf[i+3] = v, v, v, 255
			}
			h.Write(rowBuf)
		}
		return hex.EncodeToString(h.Sum(nil))
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, a := img.At(b.Min.X+x, y).RGBA()
				i := x * 4
				rowBuf[i] = byte(r >> 8)
				rowBuf[i+1] = byte(g >> 8)
				rowBuf[i+2] = byte(bl >> 8)
				rowBuf[i+3] = byte(a >> 8)
			}
			h.Write(rowBuf)
		}
		return hex.EncodeToString(h.Sum(nil))
	}
}

// colorStats 一次遍历算出整图平均色和 8×8 色块布局，对常见像素格式走直接切片读取快路径。
// 边长不到 8 像素的图分不满格子，布局返回 nil。
func colorStats(img image.Image) (uint8, uint8, uint8, []uint8) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	n := uint64(w) * uint64(h)
	if n == 0 {
		return 0, 0, 0, nil
	}
	// cellX[x] 是第 x 列落在哪一格，按行加上 cellRow 就是格子下标。
	cellX := make([]int, w)
	for x := range cellX {
		cellX[x] = x * layoutSide / w
	}
	cellRow := func(y int) int { return (y - b.Min.Y) * layoutSide / h * layoutSide }
	var sums [layoutSide * layoutSide][3]uint64
	switch src := img.(type) {
	case *image.RGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := cellRow(y)
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X-src.Rect.Min.X)*4
			pix := src.Pix[off : off+w*4]
			for x := 0; x < w; x++ {
				i, s := x*4, &sums[row+cellX[x]]
				s[0] += uint64(pix[i])
				s[1] += uint64(pix[i+1])
				s[2] += uint64(pix[i+2])
			}
		}
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := cellRow(y)
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X-src.Rect.Min.X)*4
			pix := src.Pix[off : off+w*4]
			for x := 0; x < w; x++ {
				i, s := x*4, &sums[row+cellX[x]]
				a := uint32(pix[i+3])
				if a == 255 {
					s[0] += uint64(pix[i])
					s[1] += uint64(pix[i+1])
					s[2] += uint64(pix[i+2])
				} else if a > 0 {
					s[0] += uint64(((uint32(pix[i]) * 0x101 * a) / 0xff) >> 8)
					s[1] += uint64(((uint32(pix[i+1]) * 0x101 * a) / 0xff) >> 8)
					s[2] += uint64(((uint32(pix[i+2]) * 0x101 * a) / 0xff) >> 8)
				}
			}
		}
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := cellRow(y)
			for x := b.Min.X; x < b.Max.X; x++ {
				yi := src.YOffset(x, y)
				ci := src.COffset(x, y)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				s := &sums[row+cellX[x-b.Min.X]]
				s[0] += uint64(r)
				s[1] += uint64(g)
				s[2] += uint64(bl)
			}
		}
	case *image.Gray:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := cellRow(y)
			off := (y-src.Rect.Min.Y)*src.Stride + (b.Min.X - src.Rect.Min.X)
			pix := src.Pix[off : off+w]
			for x, v := range pix {
				s := &sums[row+cellX[x]]
				s[0] += uint64(v)
				s[1] += uint64(v)
				s[2] += uint64(v)
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := cellRow(y)
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				s := &sums[row+cellX[x-b.Min.X]]
				s[0] += uint64(r >> 8)
				s[1] += uint64(g >> 8)
				s[2] += uint64(bl >> 8)
			}
		}
	}
	var total [3]uint64
	for _, s := range sums {
		total[0] += s[0]
		total[1] += s[1]
		total[2] += s[2]
	}
	meanR, meanG, meanB := uint8(total[0]/n), uint8(total[1]/n), uint8(total[2]/n)
	if w < layoutSide || h < layoutSide {
		return meanR, meanG, meanB, nil
	}
	// 每格的像素数等于落进这一格的列数乘行数。
	var cols, rows [layoutSide]uint64
	for _, c := range cellX {
		cols[c]++
	}
	for y := 0; y < h; y++ {
		rows[y*layoutSide/h]++
	}
	layout := make([]uint8, layoutLen)
	for cy := 0; cy < layoutSide; cy++ {
		for cx := 0; cx < layoutSide; cx++ {
			cell := cy*layoutSide + cx
			count := cols[cx] * rows[cy]
			for c := 0; c < 3; c++ {
				layout[cell*3+c] = uint8(sums[cell][c] / count)
			}
		}
	}
	return meanR, meanG, meanB, layout
}

// sampleGray 按面积平均把图缩到 32×32 灰度。区域平均比最近邻稳，缩放和压缩噪声不容易翻位。
func sampleGray(img image.Image, out []uint8) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	switch src := img.(type) {
	case *image.NRGBA:
		sampleGrayNRGBA(src, b, w, h, out)
		return
	case *image.RGBA:
		sampleGrayRGBA(src, b, w, h, out)
		return
	case *image.YCbCr:
		sampleGrayYCbCr(src, b, w, h, out)
		return
	case *image.Gray:
		sampleGray8(src, b, w, h, out)
		return
	}
	for gy := 0; gy < sampleSide; gy++ {
		y0 := b.Min.Y + gy*h/sampleSide
		y1 := b.Min.Y + (gy+1)*h/sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for gx := 0; gx < sampleSide; gx++ {
			x0 := b.Min.X + gx*w/sampleSide
			x1 := b.Min.X + (gx+1)*w/sampleSide
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sum, n uint64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					c := color.Gray16Model.Convert(img.At(x, y)).(color.Gray16)
					sum += uint64(c.Y)
					n++
				}
			}
			if n == 0 {
				continue
			}
			out[gy*sampleSide+gx] = uint8(sum / n >> 8)
		}
	}
}

func gray16FromRGB8(r, g, b uint8) uint64 {
	r16 := uint32(r) * 0x101
	g16 := uint32(g) * 0x101
	b16 := uint32(b) * 0x101
	return uint64((19595*r16 + 38470*g16 + 7471*b16 + 1<<15) >> 16)
}

func sampleGrayRGBA(src *image.RGBA, b image.Rectangle, w, h int, out []uint8) {
	for gy := 0; gy < sampleSide; gy++ {
		y0 := b.Min.Y + gy*h/sampleSide
		y1 := b.Min.Y + (gy+1)*h/sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for gx := 0; gx < sampleSide; gx++ {
			x0 := b.Min.X + gx*w/sampleSide
			x1 := b.Min.X + (gx+1)*w/sampleSide
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sum, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					off := row + (x-src.Rect.Min.X)*4
					sum += gray16FromRGB8(src.Pix[off], src.Pix[off+1], src.Pix[off+2])
					n++
				}
			}
			if n > 0 {
				out[gy*sampleSide+gx] = uint8(sum / n >> 8)
			}
		}
	}
}

func sampleGrayNRGBA(src *image.NRGBA, b image.Rectangle, w, h int, out []uint8) {
	for gy := 0; gy < sampleSide; gy++ {
		y0 := b.Min.Y + gy*h/sampleSide
		y1 := b.Min.Y + (gy+1)*h/sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for gx := 0; gx < sampleSide; gx++ {
			x0 := b.Min.X + gx*w/sampleSide
			x1 := b.Min.X + (gx+1)*w/sampleSide
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sum, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					off := row + (x-src.Rect.Min.X)*4
					a := uint32(src.Pix[off+3])
					if a == 0xff {
						sum += gray16FromRGB8(src.Pix[off], src.Pix[off+1], src.Pix[off+2])
					} else if a > 0 {
						r16 := (uint32(src.Pix[off]) * 0x101 * a) / 0xff
						g16 := (uint32(src.Pix[off+1]) * 0x101 * a) / 0xff
						b16 := (uint32(src.Pix[off+2]) * 0x101 * a) / 0xff
						sum += uint64((19595*r16 + 38470*g16 + 7471*b16 + 1<<15) >> 16)
					}
					n++
				}
			}
			if n > 0 {
				out[gy*sampleSide+gx] = uint8(sum / n >> 8)
			}
		}
	}
}

func sampleGrayYCbCr(src *image.YCbCr, b image.Rectangle, w, h int, out []uint8) {
	for gy := 0; gy < sampleSide; gy++ {
		y0 := b.Min.Y + gy*h/sampleSide
		y1 := b.Min.Y + (gy+1)*h/sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for gx := 0; gx < sampleSide; gx++ {
			x0 := b.Min.X + gx*w/sampleSide
			x1 := b.Min.X + (gx+1)*w/sampleSide
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sum, n uint64
			for y := y0; y < y1; y++ {
				yiBase := src.YOffset(x0, y)
				for x := x0; x < x1; x++ {
					ci := src.COffset(x, y)
					r, g, bl, _ := color.YCbCr{Y: src.Y[yiBase+x-x0], Cb: src.Cb[ci], Cr: src.Cr[ci]}.RGBA()
					sum += uint64((19595*r + 38470*g + 7471*bl + 1<<15) >> 16)
					n++
				}
			}
			if n > 0 {
				out[gy*sampleSide+gx] = uint8(sum / n >> 8)
			}
		}
	}
}

func sampleGray8(src *image.Gray, b image.Rectangle, w, h int, out []uint8) {
	for gy := 0; gy < sampleSide; gy++ {
		y0 := b.Min.Y + gy*h/sampleSide
		y1 := b.Min.Y + (gy+1)*h/sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for gx := 0; gx < sampleSide; gx++ {
			x0 := b.Min.X + gx*w/sampleSide
			x1 := b.Min.X + (gx+1)*w/sampleSide
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sum, n uint64
			for y := y0; y < y1; y++ {
				row := (y - src.Rect.Min.Y) * src.Stride
				for x := x0; x < x1; x++ {
					sum += uint64(src.Pix[row+x-src.Rect.Min.X]) * 0x101
					n++
				}
			}
			if n > 0 {
				out[gy*sampleSide+gx] = uint8(sum / n >> 8)
			}
		}
	}
}

// variance 是灰度方差，用来判断这张图有没有内容。
func variance(gray []uint8) float64 {
	if len(gray) == 0 {
		return 0
	}
	var sum float64
	for _, v := range gray {
		sum += float64(v)
	}
	mean := sum / float64(len(gray))
	var acc float64
	for _, v := range gray {
		d := float64(v) - mean
		acc += d * d
	}
	return acc / float64(len(gray))
}

// cosTable 是 DCT 的余弦表，算一次就够。k 行 i 列是 cos(π(2i+1)k/2N)。
var cosTable = sync.OnceValue(func() [sampleSide][sampleSide]float64 {
	var t [sampleSide][sampleSide]float64
	for k := 0; k < sampleSide; k++ {
		for i := 0; i < sampleSide; i++ {
			t[k][i] = math.Cos(math.Pi * float64((2*i+1)*k) / float64(2*sampleSide))
		}
	}
	return t
})

// dct1d 就地做一维 DCT-II，用正交归一化系数。
func dct1d(v []float64) {
	tab := cosTable()
	out := make([]float64, len(v))
	for k := range v {
		var sum float64
		row := tab[k]
		for i := range v {
			sum += v[i] * row[i]
		}
		c := math.Sqrt(2.0 / float64(len(v)))
		if k == 0 {
			c = math.Sqrt(1.0 / float64(len(v)))
		}
		out[k] = c * sum
	}
	copy(v, out)
}

// phash 先对 32×32 灰度做二维 DCT，再取左上 8×8 的低频系数（不含直流项），
// 以中位数为界取 63 位。频域表示对整体亮度、对比度和压缩噪声都不敏感。
func phash(gray []uint8) uint64 {
	field := make([][]float64, sampleSide)
	flat := make([]float64, sampleSide*sampleSide)
	for y := 0; y < sampleSide; y++ {
		field[y] = flat[y*sampleSide : (y+1)*sampleSide]
		for x := 0; x < sampleSide; x++ {
			field[y][x] = float64(gray[y*sampleSide+x])
		}
	}
	for y := 0; y < sampleSide; y++ {
		dct1d(field[y])
	}
	col := make([]float64, sampleSide)
	for x := 0; x < sampleSide; x++ {
		for y := 0; y < sampleSide; y++ {
			col[y] = field[y][x]
		}
		dct1d(col)
		for y := 0; y < sampleSide; y++ {
			field[y][x] = col[y]
		}
	}
	// 左上 8×8 是低频，直流项 (0,0) 只反映平均亮度，丢掉。
	values := make([]float64, 0, lowFreq*lowFreq-1)
	for y := 0; y < lowFreq; y++ {
		for x := 0; x < lowFreq; x++ {
			if x == 0 && y == 0 {
				continue
			}
			values = append(values, field[y][x])
		}
	}
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	var h uint64
	for i, v := range values {
		if v > median {
			h |= 1 << uint(i)
		}
	}
	return h
}

// Hamming 两个指纹差几位，0 到 63。
func Hamming(a, b uint64) int {
	x := a ^ b
	n := 0
	for x != 0 {
		x &= x - 1
		n++
	}
	return n
}

// Similar 两张图算不算重复。
//
// 两张都是平坦图（纯色、纯白底、纯黑底）时，除非 opts.IgnoreFlatColor，
// 否则还要求平均色接近：平坦图的低频系数本来就相同，不加这一条，
// 纯白底主图和纯黑底主图会互相判重复。
//
// 其余情况 pHash 够近之后还要比色块布局：pHash 只看灰度轮廓，
// 同样白底、同样位置的蓝色圆和黄色六边形可能只差几位。
//
// 打开 opts.Visual 或 opts.Scene 时再比多尺度 OKLab 色彩与结构指纹；
// 仍不算时，opts.Scene 再按局部角点判一次是不是同一场景。
func Similar(a, b Signature, opts Options) bool {
	ok, _ := pairMatch(a, b, opts)
	return ok
}

// pairMatch 是判重单一真源，返回是否重复及用于聚类排序的相似度权重。
func pairMatch(a, b Signature, opts Options) (bool, float64) {
	if a.Pixels != "" && a.Pixels == b.Pixels {
		return true, 2.0
	}
	if opts.MaxDistance > 0 {
		if d := Hamming(a.Hash, b.Hash); d <= opts.MaxDistance {
			if a.Flat && b.Flat {
				if opts.IgnoreFlatColor || colorGap(a, b) <= flatColorGap {
					return true, 1.5 - float64(d)/100.0
				}
			} else if !layoutDiffers(a.Layout, b.Layout) {
				return true, 1.5 - float64(d)/100.0
			}
		}
	}
	if vm := effectiveVisual(opts); vm != VisualOff {
		if ok, sc := visualMatch(a, b, vm >= VisualStrict); ok {
			return true, sc
		}
	}
	// 同场景判定一对约 0.1 毫秒，比上面贵两个数量级，放最后。
	if opts.Scene && sceneMatch(a.scene, b.scene) {
		return true, 0.70
	}
	return false, 0
}

// layoutDiffers 比较两张图 8×8 格的平均色，任一张没有布局时不拦。
//
// 先按平均亮度把暗的那张提到和亮的一样（最多放大 layoutMaxGain 倍），
// 整体压暗、提亮的同一张图就不会被挡；再数有几格某个通道差超过 layoutCellGap，
// 超过 layoutMaxCells 格就算两张不同的图。
func layoutDiffers(a, b []uint8) bool {
	if len(a) != layoutLen || len(b) != layoutLen {
		return false
	}
	return colorDiffCount(a, b) > layoutMaxCells
}

// colorDiffCount 逐个比较两串等长的 RGB 色块，先按整体平均亮度对齐，再数有几块颜色差得多。
func colorDiffCount(a, b []uint8) int {
	ka, kb := 1.0, 1.0
	switch la, lb := layoutLuma(a), layoutLuma(b); {
	case la > lb && lb > 0:
		kb = min(la/lb, layoutMaxGain)
	case lb > la && la > 0:
		ka = min(lb/la, layoutMaxGain)
	}
	cells := 0
	for i := 0; i+2 < len(a); i += 3 {
		for c := i; c < i+3; c++ {
			if math.Abs(min(float64(a[c])*ka, 255)-min(float64(b[c])*kb, 255)) > layoutCellGap {
				cells++
				break
			}
		}
	}
	return cells
}

// layoutLuma 是布局各格的平均亮度（BT.601 加权）。
func layoutLuma(layout []uint8) float64 {
	var sum float64
	for i := 0; i < len(layout); i += 3 {
		sum += 0.299*float64(layout[i]) + 0.587*float64(layout[i+1]) + 0.114*float64(layout[i+2])
	}
	return sum / float64(len(layout)/3)
}

// colorGap 是两张图平均色差的最大通道值。
func colorGap(a, b Signature) int {
	gap := func(x, y uint8) int {
		if x > y {
			return int(x) - int(y)
		}
		return int(y) - int(x)
	}
	return max(gap(a.MeanR, b.MeanR), gap(a.MeanG, b.MeanG), gap(a.MeanB, b.MeanB))
}

// Group 一组重复的图。Keep 是留下的那张在输入里的下标，Dups 是同一组的其余下标。
type Group struct {
	Keep int
	Dups []int
	// Distance 是组内离 Keep 最远的汉明距离，报告里写它。每张重复图都和 Keep 直接比过，
	// 不超过阈值；同场景档按角点并进来的图除外，它们的 pHash 本来就可能差得远。
	Distance int
}

// GroupInto 把指纹分组。
//
// 先按 better 从好到差排好，每张图依次找和它直接相像的「保留图」，有几个就并进差得最少的那组，
// 一个都不像就自己当一组的保留图。这样组里每张重复图都和保留图直接相像，Distance 不会超过阈值；
// 并查集式的传递合并会让 A 像 B、B 像 C 时把差得很远的 A 和 C 并到一起，宽松档下一整批图能塌成一组。
//
// 每张图只和已有的保留图比，最坏 O(n²)，一次只看异或后的位数，一万张也在毫秒级。
// 同场景档每对多比一次角点（约 0.1 毫秒），一千张不同的图要比约五十万对，多核分摊后十秒上下。
func GroupInto(sigs []Signature, opts Options) []Group {
	if effectiveVisual(opts) != VisualOff || opts.Scene {
		return groupIntoMedoid(sigs, opts)
	}
	n := len(sigs)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool { return better(sigs[order[x]], sigs[order[y]]) })
	keepOf := make([]int, n)
	var keeps []int
	exact := map[string]int{}
	for _, i := range order {
		p := sigs[i].Pixels
		if k, ok := exact[p]; ok && p != "" {
			keepOf[i] = k
			continue
		}
		best, bestDist := -1, 0
		similar := similarToKeeps(sigs, keeps, i, opts)
		for x, k := range keeps {
			if !similar[x] {
				continue
			}
			if d := Hamming(sigs[k].Hash, sigs[i].Hash); best < 0 || d < bestDist {
				best, bestDist = k, d
			}
		}
		if best < 0 {
			best = i
			keeps = append(keeps, i)
		}
		keepOf[i] = best
		if p != "" {
			exact[p] = best
		}
	}
	// 组按组内最小的输入下标排，组内重复图按输入顺序排，报告和界面顺序跟着输入走。
	members := map[int][]int{}
	var roots []int
	for i := 0; i < n; i++ {
		k := keepOf[i]
		if _, ok := members[k]; !ok {
			roots = append(roots, k)
		}
		members[k] = append(members[k], i)
	}
	var groups []Group
	for _, keep := range roots {
		if len(members[keep]) < 2 {
			continue
		}
		g := Group{Keep: keep}
		for _, m := range members[keep] {
			if m == keep {
				continue
			}
			g.Dups = append(g.Dups, m)
			if d := Hamming(sigs[keep].Hash, sigs[m].Hash); d > g.Distance {
				g.Distance = d
			}
		}
		groups = append(groups, g)
	}
	return groups
}

// similarToKeeps 算第 i 张和每张保留图像不像。同场景判定贵，保留图多时分给几个核一起算。
func similarToKeeps(sigs []Signature, keeps []int, i int, opts Options) []bool {
	out := make([]bool, len(keeps))
	workers := 1
	if opts.Scene {
		workers = min(runtime.NumCPU(), 8, len(keeps)/32+1)
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Go(func() {
			for x := w; x < len(keeps); x += workers {
				out[x] = Similar(sigs[keeps[x]], sigs[i], opts)
			}
		})
	}
	wg.Wait()
	return out
}

// groupIntoMedoid 用中心度最高的未分组图作为非传递星形中心（Medoid），
// 避免宽松/视觉档里因文件大小偶发选到边缘图而把同一簇拆碎，同时保证组内每张图都直接与星心相似、绝不传递塌缩。
// 每组最终仍按 better 选最高分辨率/最大文件保留。
func groupIntoMedoid(sigs []Signature, opts Options) []Group {
	n := len(sigs)
	if n < 2 {
		return nil
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool { return better(sigs[order[x]], sigs[order[y]]) })

	// 先按完全一致的像素摘要折叠，避免重复图片进入 O(m²) 两两图构建。
	var canon []int
	var canonCopies [][]int
	exact := map[string]int{}
	for _, idx := range order {
		p := sigs[idx].Pixels
		if p != "" {
			if c, ok := exact[p]; ok {
				canonCopies[c] = append(canonCopies[c], idx)
				continue
			}
			c := len(canon)
			canon = append(canon, idx)
			canonCopies = append(canonCopies, []int{idx})
			exact[p] = c
			continue
		}
		canon = append(canon, idx)
		canonCopies = append(canonCopies, []int{idx})
	}

	m := len(canon)
	type adjEdge struct {
		to     int
		weight float64
	}
	upper := make([][]adjEdge, m)
	if m >= 2 {
		workers := min(runtime.NumCPU(), 8, m)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Go(func() {
				for a := w; a < m; a += workers {
					sa := sigs[canon[a]]
					for b := a + 1; b < m; b++ {
						if ok, weight := pairMatch(sa, sigs[canon[b]], opts); ok {
							upper[a] = append(upper[a], adjEdge{to: b, weight: weight})
						}
					}
				}
			})
		}
		wg.Wait()
	}

	adj := make([][]adjEdge, m)
	for a := 0; a < m; a++ {
		for _, e := range upper[a] {
			adj[a] = append(adj[a], e)
			adj[e.to] = append(adj[e.to], adjEdge{to: a, weight: e.weight})
		}
	}

	assigned := make([]bool, m)
	type taggedGroup struct {
		minIdx int
		group  Group
	}
	var out []taggedGroup

	emitCluster := func(all []int) {
		if len(all) < 2 {
			return
		}
		keep := all[0]
		minIdx := all[0]
		for _, idx := range all[1:] {
			if idx < minIdx {
				minIdx = idx
			}
			if better(sigs[idx], sigs[keep]) {
				keep = idx
			}
		}
		dups := make([]int, 0, len(all)-1)
		maxDist := 0
		for _, idx := range all {
			if idx == keep {
				continue
			}
			dups = append(dups, idx)
			if d := Hamming(sigs[keep].Hash, sigs[idx].Hash); d > maxDist {
				maxDist = d
			}
		}
		sort.Ints(dups)
		out = append(out, taggedGroup{
			minIdx: minIdx,
			group:  Group{Keep: keep, Dups: dups, Distance: maxDist},
		})
	}

	for {
		bestU, bestDeg, bestW := -1, 0, -1.0
		for u := 0; u < m; u++ {
			if assigned[u] {
				continue
			}
			deg := 0
			var wsum float64
			for _, e := range adj[u] {
				if !assigned[e.to] {
					deg++
					wsum += e.weight
				}
			}
			if deg == 0 {
				continue
			}
			if deg > bestDeg || (deg == bestDeg && (wsum > bestW || (wsum == bestW && better(sigs[canon[u]], sigs[canon[bestU]])))) {
				bestU, bestDeg, bestW = u, deg, wsum
			}
		}
		if bestU < 0 {
			break
		}
		assigned[bestU] = true
		all := append([]int(nil), canonCopies[bestU]...)
		for _, e := range adj[bestU] {
			if !assigned[e.to] {
				assigned[e.to] = true
				all = append(all, canonCopies[e.to]...)
			}
		}
		emitCluster(all)
	}

	for u := 0; u < m; u++ {
		if !assigned[u] && len(canonCopies[u]) >= 2 {
			emitCluster(canonCopies[u])
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].minIdx < out[j].minIdx })
	groups := make([]Group, len(out))
	for i := range out {
		groups[i] = out[i].group
	}
	return groups
}

// better 挑保留哪张：先看像素数，再看文件大小，最后按路径排，保证同样的输入给同样的结果。
func better(a, b Signature) bool {
	if ap, bp := a.Pixels64(), b.Pixels64(); ap != bp {
		return ap > bp
	}
	if a.Bytes != b.Bytes {
		return a.Bytes > b.Bytes
	}
	return a.Path < b.Path
}

// Report 是一次去重的结果。Groups 里的下标对应 Run 拿到的 paths（按去重后的顺序）。
type Report struct {
	OutDir     string
	Options    Options
	Scanned    int
	Unique     int
	Duplicates int
	Groups     []Group
	Signatures []Signature
	BytesSaved int64
	Failed     []string
}

// Run 扫描 paths，把不重复的图复制到 outDir，再写一份 csv 报告。
// progress 可以为 nil；给了就一张一张地串行回调（done, total），不会并发进入。
func Run(paths []string, outDir string, opts Options, progress func(done, total int)) (Report, error) {
	rep := Report{OutDir: outDir, Options: opts}
	files := dedupePaths(paths)
	total := len(files)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return rep, fmt.Errorf("创建输出文件夹: %w", err)
	}
	sigs := make([]Signature, total)
	errs := make([]string, total)
	done := 0
	var mu sync.Mutex
	jobs := make(chan int)
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers > total {
		workers = total
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				sig, err := hashFile(files[i], opts.Scene)
				if err != nil {
					errs[i] = err.Error()
				} else {
					sigs[i] = sig
				}
				// 进度回调在锁里串行调用：调用方可以直接写自己的计数变量，不用再包一层。
				mu.Lock()
				done++
				if progress != nil {
					progress(done, total)
				}
				mu.Unlock()
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	// 解不开的文件剔掉，剩下的下标重新连续。
	kept := make([]Signature, 0, total)
	for i := range sigs {
		if errs[i] != "" {
			rep.Failed = append(rep.Failed, errs[i])
			continue
		}
		kept = append(kept, sigs[i])
	}
	rep.Signatures = kept
	rep.Scanned = len(kept)
	rep.Groups = GroupInto(kept, opts)
	// 角点与视觉指纹仅分组时使用，报告会留在界面状态里，分完组立即释放。
	for i := range kept {
		kept[i].scene = nil
		kept[i].visual = nil
	}
	dupOf := map[int]bool{}
	for _, g := range rep.Groups {
		for _, d := range g.Dups {
			dupOf[d] = true
			rep.BytesSaved += kept[d].Bytes
		}
	}
	rep.Duplicates = len(dupOf)
	rep.Unique = len(kept) - rep.Duplicates
	used := map[string]bool{}
	for i := range kept {
		if dupOf[i] {
			continue
		}
		if err := copyFile(kept[i].Path, outDir, used); err != nil {
			rep.Failed = append(rep.Failed, err.Error())
			rep.Unique--
		}
	}
	if err := writeReport(rep); err != nil {
		return rep, err
	}
	return rep, nil
}

// dedupePaths 去掉重复路径，保持原顺序。
func dedupePaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// copyFile 复制一张图，重名时加 _2、_3，不覆盖输出目录里已有的文件。
func copyFile(src, dir string, used map[string]bool) error {
	base := filepath.Base(src)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for n := 2; used[name] || exists(filepath.Join(dir, name)); n++ {
		name = fmt.Sprintf("%s_%d%s", stem, n, ext)
	}
	dst := filepath.Join(dir, name)
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("读取 %s: %w", base, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("写入 %s: %w", name, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("写入 %s: %w", name, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("写入 %s: %w", name, err)
	}
	used[name] = true
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeReport 写一份 csv：每组一行，留下哪张、删掉哪些、差几位。
func writeReport(rep Report) error {
	path := filepath.Join(rep.OutDir, ReportName)
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("写报告: %w", err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	if err := w.Write([]string{"组", "保留", "重复", "差异位数"}); err != nil {
		return err
	}
	for i, g := range rep.Groups {
		var dups []string
		for _, d := range g.Dups {
			dups = append(dups, rep.Signatures[d].Path)
		}
		row := []string{
			fmt.Sprint(i + 1),
			rep.Signatures[g.Keep].Path,
			strings.Join(dups, " | "),
			fmt.Sprint(g.Distance),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return w.Error()
}
