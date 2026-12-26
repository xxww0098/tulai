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
	"math/bits"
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
	return hashFileWithOpts(path, true, scene)
}

func hashFileWithOpts(path string, needVisual, needScene bool) (Signature, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Signature{}, err
	}
	img, _, err := images.Decode(data)
	if err != nil {
		return Signature{}, fmt.Errorf("解码 %s: %w", filepath.Base(path), err)
	}
	sig := hashImageFused(img, needVisual, true)
	sig.Path = path
	sig.Bytes = int64(len(data))
	if needScene {
		sig.scene = sceneFeatures(img)
	}
	return sig, nil
}

// HashImage 直接对已解码的图像计算感知哈希、平均色、色块布局、视觉指纹与平坦度，不读盘也不算整图像素 SHA-256。
func HashImage(img image.Image) Signature {
	return hashImageFused(img, true, false)
}

func hashImageFused(img image.Image, needVisual, needDigest bool) Signature {
	if img == nil {
		return Signature{Flat: true}
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	sig := Signature{Width: w, Height: h}
	if w <= 0 || h <= 0 {
		sig.Flat = true
		if needDigest {
			sum := sha256.Sum256(nil)
			sig.Pixels = hex.EncodeToString(sum[:])
		}
		return sig
	}
	var gray [sampleSide * sampleSide]uint8
	var px48 [visualSampleSide * visualSampleSide * 3]uint8
	wantVisual := needVisual && min(w, h) >= visualMinDim
	if fusedScan(img, gray[:], &sig, &px48, wantVisual, needDigest) {
		sig.Flat = variance(gray[:]) < flatVariance
		sig.Hash = phash(gray[:])
		if wantVisual {
			sig.visual = visualFeaturesFromRGB48(w, h, &px48)
		}
		return sig
	}
	sampleGray(img, gray[:])
	sig.Flat = variance(gray[:]) < flatVariance
	sig.Hash = phash(gray[:])
	sig.MeanR, sig.MeanG, sig.MeanB, sig.Layout = colorStats(img)
	if wantVisual {
		sig.visual = visualFeatures(img)
	}
	if needDigest {
		sig.Pixels = pixelDigest(img)
	}
	return sig
}

// ycbcrShifts returns bit shifts for YCbCr subsampling ratio, or ok=false for exotic ratios.
func ycbcrShifts(ratio image.YCbCrSubsampleRatio) (xShift, yShift uint, ok bool) {
	switch ratio {
	case image.YCbCrSubsampleRatio444:
		return 0, 0, true
	case image.YCbCrSubsampleRatio422:
		return 1, 0, true
	case image.YCbCrSubsampleRatio420:
		return 1, 1, true
	case image.YCbCrSubsampleRatio440:
		return 0, 1, true
	case image.YCbCrSubsampleRatio411:
		return 2, 0, true
	case image.YCbCrSubsampleRatio410:
		return 2, 1, true
	default:
		return 0, 0, false
	}
}

// fusedScan computes sampleGray (32×32), colorStats (8×8 + mean), optional sampleRGB48 (48×48),
// and optional pixelDigest (streaming SHA-256) in a single L1-resident row sweep.
func fusedScan(img image.Image, gray []uint8, sig *Signature, px48 *[visualSampleSide * visualSampleSide * 3]uint8, wantVisual, wantDigest bool) bool {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// Verify supported concrete type up front.
	var (
		srcRGBA  *image.RGBA
		srcNRGBA *image.NRGBA
		srcYCbCr *image.YCbCr
		srcGray  *image.Gray
		xShift   uint
		yShift   uint
	)
	switch s := img.(type) {
	case *image.RGBA:
		srcRGBA = s
	case *image.NRGBA:
		srcNRGBA = s
	case *image.YCbCr:
		xs, ys, ok := ycbcrShifts(s.SubsampleRatio)
		if !ok {
			return false
		}
		srcYCbCr, xShift, yShift = s, xs, ys
	case *image.Gray:
		srcGray = s
	default:
		return false
	}

	// Precompute column -> layout cell index.
	var cellXStack [4096]int
	var cellX []int
	if w <= len(cellXStack) {
		cellX = cellXStack[:w]
	} else {
		cellX = make([]int, w)
	}
	for x := 0; x < w; x++ {
		cellX[x] = x * layoutSide / w
	}

	// Precompute exact 32×32 sampleGray X and Y boundaries (matches sampleGray* identically).
	var gx0, gx1 [sampleSide]int
	var gy0, gy1 [sampleSide]int
	for gx := 0; gx < sampleSide; gx++ {
		x0 := gx * w / sampleSide
		x1 := (gx + 1) * w / sampleSide
		if x1 <= x0 {
			x1 = x0 + 1
		}
		gx0[gx], gx1[gx] = x0, x1
	}
	for gy := 0; gy < sampleSide; gy++ {
		y0 := gy * h / sampleSide
		y1 := (gy + 1) * h / sampleSide
		if y1 <= y0 {
			y1 = y0 + 1
		}
		gy0[gy], gy1[gy] = y0, y1
	}

	// Precompute exact 48×48 sampleRGB48 X and Y boundaries (matches sampleRGB48* identically).
	var vx0, vx1 [visualSampleSide]int
	var vy0, vy1 [visualSampleSide]int
	if wantVisual {
		for gx := 0; gx < visualSampleSide; gx++ {
			x0 := gx * w / visualSampleSide
			x1 := min(w, max(x0+1, (gx+1)*w/visualSampleSide))
			vx0[gx], vx1[gx] = x0, x1
		}
		for gy := 0; gy < visualSampleSide; gy++ {
			y0 := gy * h / visualSampleSide
			y1 := min(h, max(y0+1, (gy+1)*h/visualSampleSide))
			vy0[gy], vy1[gy] = y0, y1
		}
	}

	var sha = sha256.New()
	var rowBuf []byte
	if wantDigest {
		var dims [8]byte
		binary.BigEndian.PutUint32(dims[:4], uint32(w))
		binary.BigEndian.PutUint32(dims[4:], uint32(h))
		sha.Write(dims[:])
		if srcRGBA == nil {
			rowBuf = make([]byte, w*4)
		}
	}

	// Accumulators for colorStats (8×8), sampleGray (32×32 rows), and sampleRGB48 (48×48 rows).
	var sums [layoutSide * layoutSide][3]uint64
	// Fast column map for layout when w >= 8; row index in active g/v bins.
	// Note: for images smaller than 32 (or 48), multiple output bins overlap the same source pixel,
	// so we use the exact fallback for tiny images where w < 48 || h < 48.
	if w < sampleSide || h < sampleSide || (wantVisual && (w < visualSampleSide || h < visualSampleSide)) {
		return false
	}

	// For w >= sampleSide && h >= sampleSide, every source pixel belongs to EXACTLY ONE gx bin
	// (because floor((gx+1)*w/32) > floor(gx*w/32) strictly!). Same for gy, vx, vy when >= 48!
	var gColStack [4096]uint8
	var gCol []uint8
	if w <= len(gColStack) {
		gCol = gColStack[:w]
	} else {
		gCol = make([]uint8, w)
	}
	for gx := 0; gx < sampleSide; gx++ {
		for x := gx0[gx]; x < gx1[gx]; x++ {
			gCol[x] = uint8(gx)
		}
	}
	var vColStack [4096]uint8
	var vCol []uint8
	if wantVisual {
		if w <= len(vColStack) {
			vCol = vColStack[:w]
		} else {
			vCol = make([]uint8, w)
		}
		for gx := 0; gx < visualSampleSide; gx++ {
			for x := vx0[gx]; x < vx1[gx]; x++ {
				vCol[x] = uint8(gx)
			}
		}
	}

	// For w*h >= 256*256 && !wantDigest, scan horizontal strips in parallel and reduce
	// the tiny fixed-size accumulators deterministically for bit-for-bit parity.
	if !wantDigest && w*h >= 256*256 {
		workers := min(runtime.GOMAXPROCS(0), 8, h/32)
		if workers >= 2 {
			type stripAcc struct {
				sums    [layoutSide * layoutSide][3]uint64
				gSum    [sampleSide * sampleSide]uint64
				gCnt    [sampleSide * sampleSide]uint64
				vSumR   [visualSampleSide * visualSampleSide]uint64
				vSumG   [visualSampleSide * visualSampleSide]uint64
				vSumB   [visualSampleSide * visualSampleSide]uint64
				vCnt    [visualSampleSide * visualSampleSide]uint64
			}
			// Build row -> gy / vy bin maps (for h >= 48 every row belongs to one bin).
			var gRowMapStack [4096]uint8
			var gRowMap []uint8
			if h <= len(gRowMapStack) {
				gRowMap = gRowMapStack[:h]
			} else {
				gRowMap = make([]uint8, h)
			}
			for gy := 0; gy < sampleSide; gy++ {
				for y := gy0[gy]; y < gy1[gy]; y++ {
					gRowMap[y] = uint8(gy)
				}
			}
			var vRowMapStack [4096]uint8
			var vRowMap []uint8
			if wantVisual {
				if h <= len(vRowMapStack) {
					vRowMap = vRowMapStack[:h]
				} else {
					vRowMap = make([]uint8, h)
				}
				for gy := 0; gy < visualSampleSide; gy++ {
					for y := vy0[gy]; y < vy1[gy]; y++ {
						vRowMap[y] = uint8(gy)
					}
				}
			}
			accs := make([]stripAcc, workers)
			rowsPer := (h + workers - 1) / workers
			var wg sync.WaitGroup
			for wi := 0; wi < workers; wi++ {
				y0 := wi * rowsPer
				if y0 >= h {
					break
				}
				y1 := min(h, y0+rowsPer)
				wg.Add(1)
				go func(wi, y0, y1 int) {
					defer wg.Done()
					acc := &accs[wi]
					for y := y0; y < y1; y++ {
						sy := b.Min.Y + y
						cRow := (y * layoutSide / h) * layoutSide
						gBase := int(gRowMap[y]) * sampleSide
						var vBase int
						if wantVisual {
							vBase = int(vRowMap[y]) * visualSampleSide
						}
						if srcYCbCr != nil {
							cy := (sy >> yShift) - (srcYCbCr.Rect.Min.Y >> yShift)
							cbRow := srcYCbCr.Cb[cy*srcYCbCr.CStride:]
							crRow := srcYCbCr.Cr[cy*srcYCbCr.CStride:]
							yOff := (sy-srcYCbCr.Rect.Min.Y)*srcYCbCr.YStride + (b.Min.X - srcYCbCr.Rect.Min.X)
							yPix := srcYCbCr.Y[yOff : yOff+w]
							cxBase := srcYCbCr.Rect.Min.X >> xShift
							bxMin := b.Min.X
							for x := 0; x < w; x++ {
								ci := ((bxMin + x) >> xShift) - cxBase
								yy1 := int32(yPix[x]) * 0x10101
								cb1 := int32(cbRow[ci]) - 128
								cr1 := int32(crRow[ci]) - 128
								ri := yy1 + 91881*cr1
								if uint32(ri)&0xff000000 == 0 {
									ri >>= 16
								} else {
									ri = ^(ri >> 31)
								}
								gi := yy1 - 22554*cb1 - 46802*cr1
								if uint32(gi)&0xff000000 == 0 {
									gi >>= 16
								} else {
									gi = ^(gi >> 31)
								}
								bi := yy1 + 116130*cb1
								if uint32(bi)&0xff000000 == 0 {
									bi >>= 16
								} else {
									bi = ^(bi >> 31)
								}
								r, g, bl := uint8(ri), uint8(gi), uint8(bi)
								s := &acc.sums[cRow+cellX[x]]
								s[0] += uint64(r)
								s[1] += uint64(g)
								s[2] += uint64(bl)
								gx := gBase + int(gCol[x])
								acc.gSum[gx] += gray16FromRGB8(r, g, bl)
								acc.gCnt[gx]++
								if wantVisual {
									vx := vBase + int(vCol[x])
									acc.vSumR[vx] += uint64(r)
									acc.vSumG[vx] += uint64(g)
									acc.vSumB[vx] += uint64(bl)
									acc.vCnt[vx]++
								}
							}
						} else if srcRGBA != nil {
							off := (sy-srcRGBA.Rect.Min.Y)*srcRGBA.Stride + (b.Min.X-srcRGBA.Rect.Min.X)*4
							pix := srcRGBA.Pix[off : off+w*4]
							for x := 0; x < w; x++ {
								i := x * 4
								r, g, bl := pix[i], pix[i+1], pix[i+2]
								s := &acc.sums[cRow+cellX[x]]
								s[0] += uint64(r)
								s[1] += uint64(g)
								s[2] += uint64(bl)
								gx := gBase + int(gCol[x])
								acc.gSum[gx] += gray16FromRGB8(r, g, bl)
								acc.gCnt[gx]++
								if wantVisual {
									vx := vBase + int(vCol[x])
									acc.vSumR[vx] += uint64(r)
									acc.vSumG[vx] += uint64(g)
									acc.vSumB[vx] += uint64(bl)
									acc.vCnt[vx]++
								}
							}
						} else if srcNRGBA != nil {
							off := (sy-srcNRGBA.Rect.Min.Y)*srcNRGBA.Stride + (b.Min.X-srcNRGBA.Rect.Min.X)*4
							pix := srcNRGBA.Pix[off : off+w*4]
							for x := 0; x < w; x++ {
								i := x * 4
								a := uint32(pix[i+3])
								var r, g, bl uint8
								if a == 255 {
									r, g, bl = pix[i], pix[i+1], pix[i+2]
								} else if a > 0 {
									r = uint8(((uint32(pix[i]) * 0x101 * a) / 0xff) >> 8)
									g = uint8(((uint32(pix[i+1]) * 0x101 * a) / 0xff) >> 8)
									bl = uint8(((uint32(pix[i+2]) * 0x101 * a) / 0xff) >> 8)
								}
								s := &acc.sums[cRow+cellX[x]]
								s[0] += uint64(r)
								s[1] += uint64(g)
								s[2] += uint64(bl)
								gx := gBase + int(gCol[x])
								if a == 255 {
									acc.gSum[gx] += gray16FromRGB8(r, g, bl)
								} else if a > 0 {
									r16 := (uint32(pix[i]) * 0x101 * a) / 0xff
									g16 := (uint32(pix[i+1]) * 0x101 * a) / 0xff
									b16 := (uint32(pix[i+2]) * 0x101 * a) / 0xff
									acc.gSum[gx] += uint64((19595*r16 + 38470*g16 + 7471*b16 + 1<<15) >> 16)
								}
								acc.gCnt[gx]++
								if wantVisual {
									vx := vBase + int(vCol[x])
									acc.vSumR[vx] += uint64(r)
									acc.vSumG[vx] += uint64(g)
									acc.vSumB[vx] += uint64(bl)
									acc.vCnt[vx]++
								}
							}
						} else {
							off := (sy-srcGray.Rect.Min.Y)*srcGray.Stride + (b.Min.X - srcGray.Rect.Min.X)
							pix := srcGray.Pix[off : off+w]
							for x, v := range pix {
								s := &acc.sums[cRow+cellX[x]]
								s[0] += uint64(v)
								s[1] += uint64(v)
								s[2] += uint64(v)
								gx := gBase + int(gCol[x])
								acc.gSum[gx] += uint64(v) * 0x101
								acc.gCnt[gx]++
								if wantVisual {
									vx := vBase + int(vCol[x])
									acc.vSumR[vx] += uint64(v)
									acc.vCnt[vx]++
								}
							}
						}
					}
				}(wi, y0, y1)
			}
			wg.Wait()
			var gSum [sampleSide * sampleSide]uint64
			var gCnt [sampleSide * sampleSide]uint64
			var vSumR, vSumG, vSumB [visualSampleSide * visualSampleSide]uint64
			var vCnt [visualSampleSide * visualSampleSide]uint64
			for wi := range accs {
				a := &accs[wi]
				for c := range sums {
					sums[c][0] += a.sums[c][0]
					sums[c][1] += a.sums[c][1]
					sums[c][2] += a.sums[c][2]
				}
				for i := range gSum {
					gSum[i] += a.gSum[i]
					gCnt[i] += a.gCnt[i]
				}
				if wantVisual {
					for i := range vSumR {
						vSumR[i] += a.vSumR[i]
						vSumG[i] += a.vSumG[i]
						vSumB[i] += a.vSumB[i]
						vCnt[i] += a.vCnt[i]
					}
				}
			}
			for i := range gSum {
				if n := gCnt[i]; n > 0 {
					gray[i] = uint8(gSum[i] / n >> 8)
				}
			}
			if wantVisual {
				if srcGray != nil {
					for i := range vSumR {
						if n := vCnt[i]; n > 0 {
							v := uint8(vSumR[i] / n)
							dst := i * 3
							px48[dst], px48[dst+1], px48[dst+2] = v, v, v
						}
					}
				} else {
					for i := range vSumR {
						if n := vCnt[i]; n > 0 {
							dst := i * 3
							px48[dst] = uint8(vSumR[i] / n)
							px48[dst+1] = uint8(vSumG[i] / n)
							px48[dst+2] = uint8(vSumB[i] / n)
						}
					}
				}
			}
			var total [3]uint64
			for _, s := range sums {
				total[0] += s[0]
				total[1] += s[1]
				total[2] += s[2]
			}
			n := uint64(w) * uint64(h)
			sig.MeanR, sig.MeanG, sig.MeanB = uint8(total[0]/n), uint8(total[1]/n), uint8(total[2]/n)
			if w >= layoutSide && h >= layoutSide {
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
						layout[cell*3] = uint8(sums[cell][0] / count)
						layout[cell*3+1] = uint8(sums[cell][1] / count)
						layout[cell*3+2] = uint8(sums[cell][2] / count)
					}
				}
				sig.Layout = layout
			}
			return true
		}
	}

	var gRowSum [sampleSide]uint64
	var gRowCnt [sampleSide]uint64
	var vRowR, vRowG, vRowB [visualSampleSide]uint64
	var vRowCnt [visualSampleSide]uint64
	gyCur, vyCur := 0, 0

	// Precompute cRow/cX base offsets for YCbCr if needed.
	var cbRow, crRow []uint8
	for y := 0; y < h; y++ {
		sy := b.Min.Y + y
		cRow := (y * layoutSide / h) * layoutSide
		var pix []byte
		if srcYCbCr != nil {
			cy := (sy >> yShift) - (srcYCbCr.Rect.Min.Y >> yShift)
			cbRow = srcYCbCr.Cb[cy*srcYCbCr.CStride:]
			crRow = srcYCbCr.Cr[cy*srcYCbCr.CStride:]
			yOff := (sy-srcYCbCr.Rect.Min.Y)*srcYCbCr.YStride + (b.Min.X - srcYCbCr.Rect.Min.X)
			yPix := srcYCbCr.Y[yOff : yOff+w]
			cxBase := srcYCbCr.Rect.Min.X >> xShift
			bxMin := b.Min.X
			if wantVisual {
				for x := 0; x < w; x++ {
					ci := ((bxMin + x) >> xShift) - cxBase
					r, g, bl := color.YCbCrToRGB(yPix[x], cbRow[ci], crRow[ci])
					if wantDigest {
						i := x * 4
						rowBuf[i], rowBuf[i+1], rowBuf[i+2], rowBuf[i+3] = r, g, bl, 255
					}
					s := &sums[cRow+cellX[x]]
					s[0] += uint64(r)
					s[1] += uint64(g)
					s[2] += uint64(bl)
					gx := gCol[x]
					gRowSum[gx] += gray16FromRGB8(r, g, bl)
					gRowCnt[gx]++
					vx := vCol[x]
					vRowR[vx] += uint64(r)
					vRowG[vx] += uint64(g)
					vRowB[vx] += uint64(bl)
					vRowCnt[vx]++
				}
			} else {
				for x := 0; x < w; x++ {
					ci := ((bxMin + x) >> xShift) - cxBase
					r, g, bl := color.YCbCrToRGB(yPix[x], cbRow[ci], crRow[ci])
					if wantDigest {
						i := x * 4
						rowBuf[i], rowBuf[i+1], rowBuf[i+2], rowBuf[i+3] = r, g, bl, 255
					}
					s := &sums[cRow+cellX[x]]
					s[0] += uint64(r)
					s[1] += uint64(g)
					s[2] += uint64(bl)
					gx := gCol[x]
					gRowSum[gx] += gray16FromRGB8(r, g, bl)
					gRowCnt[gx]++
				}
			}
			if wantDigest {
				sha.Write(rowBuf)
			}
		} else if srcRGBA != nil {
			off := (sy-srcRGBA.Rect.Min.Y)*srcRGBA.Stride + (b.Min.X-srcRGBA.Rect.Min.X)*4
			pix = srcRGBA.Pix[off : off+w*4]
			if wantDigest {
				sha.Write(pix)
			}
			if wantVisual {
				for x := 0; x < w; x++ {
					i := x * 4
					r, g, bl := pix[i], pix[i+1], pix[i+2]
					s := &sums[cRow+cellX[x]]
					s[0] += uint64(r)
					s[1] += uint64(g)
					s[2] += uint64(bl)
					gx := gCol[x]
					gRowSum[gx] += gray16FromRGB8(r, g, bl)
					gRowCnt[gx]++
					vx := vCol[x]
					vRowR[vx] += uint64(r)
					vRowG[vx] += uint64(g)
					vRowB[vx] += uint64(bl)
					vRowCnt[vx]++
				}
			} else {
				for x := 0; x < w; x++ {
					i := x * 4
					r, g, bl := pix[i], pix[i+1], pix[i+2]
					s := &sums[cRow+cellX[x]]
					s[0] += uint64(r)
					s[1] += uint64(g)
					s[2] += uint64(bl)
					gx := gCol[x]
					gRowSum[gx] += gray16FromRGB8(r, g, bl)
					gRowCnt[gx]++
				}
			}
		} else if srcNRGBA != nil {
			off := (sy-srcNRGBA.Rect.Min.Y)*srcNRGBA.Stride + (b.Min.X-srcNRGBA.Rect.Min.X)*4
			pix = srcNRGBA.Pix[off : off+w*4]
			opaqueRow := true
			if wantDigest {
				for i := 3; i < len(pix); i += 4 {
					if pix[i] != 255 {
						opaqueRow = false
						break
					}
				}
				if opaqueRow {
					sha.Write(pix)
				}
			}
			for x := 0; x < w; x++ {
				i := x * 4
				a := uint32(pix[i+3])
				var r, g, bl uint8
				if a == 255 {
					r, g, bl = pix[i], pix[i+1], pix[i+2]
				} else if a > 0 {
					r = uint8(((uint32(pix[i]) * 0x101 * a) / 0xff) >> 8)
					g = uint8(((uint32(pix[i+1]) * 0x101 * a) / 0xff) >> 8)
					bl = uint8(((uint32(pix[i+2]) * 0x101 * a) / 0xff) >> 8)
				}
				if wantDigest && !opaqueRow {
					rowBuf[i], rowBuf[i+1], rowBuf[i+2], rowBuf[i+3] = r, g, bl, byte(a)
				}
				s := &sums[cRow+cellX[x]]
				s[0] += uint64(r)
				s[1] += uint64(g)
				s[2] += uint64(bl)
				gx := gCol[x]
				if a == 255 {
					gRowSum[gx] += gray16FromRGB8(r, g, bl)
				} else if a > 0 {
					r16 := (uint32(pix[i]) * 0x101 * a) / 0xff
					g16 := (uint32(pix[i+1]) * 0x101 * a) / 0xff
					b16 := (uint32(pix[i+2]) * 0x101 * a) / 0xff
					gRowSum[gx] += uint64((19595*r16 + 38470*g16 + 7471*b16 + 1<<15) >> 16)
				}
				gRowCnt[gx]++
				if wantVisual {
					vx := vCol[x]
					vRowR[vx] += uint64(r)
					vRowG[vx] += uint64(g)
					vRowB[vx] += uint64(bl)
					vRowCnt[vx]++
				}
			}
			if wantDigest && !opaqueRow {
				sha.Write(rowBuf)
			}
		} else {
			off := (sy-srcGray.Rect.Min.Y)*srcGray.Stride + (b.Min.X - srcGray.Rect.Min.X)
			pix = srcGray.Pix[off : off+w]
			for x, v := range pix {
				if wantDigest {
					i := x * 4
					rowBuf[i], rowBuf[i+1], rowBuf[i+2], rowBuf[i+3] = v, v, v, 255
				}
				s := &sums[cRow+cellX[x]]
				s[0] += uint64(v)
				s[1] += uint64(v)
				s[2] += uint64(v)
				gx := gCol[x]
				gRowSum[gx] += uint64(v) * 0x101
				gRowCnt[gx]++
				if wantVisual {
					vx := vCol[x]
					vRowR[vx] += uint64(v)
					vRowCnt[vx]++
				}
			}
			if wantDigest {
				sha.Write(rowBuf)
			}
		}

		// Flush 32×32 gray bin row when reaching gy1[gyCur].
		if y+1 == gy1[gyCur] {
			rowOff := gyCur * sampleSide
			for gx := 0; gx < sampleSide; gx++ {
				if n := gRowCnt[gx]; n > 0 {
					gray[rowOff+gx] = uint8(gRowSum[gx] / n >> 8)
				}
			}
			gRowSum = [sampleSide]uint64{}
			gRowCnt = [sampleSide]uint64{}
			gyCur++
		}
		// Flush 48×48 RGB bin row when reaching vy1[vyCur].
		if wantVisual && y+1 == vy1[vyCur] {
			base := vyCur * visualSampleSide * 3
			if srcGray != nil {
				for gx := 0; gx < visualSampleSide; gx++ {
					if n := vRowCnt[gx]; n > 0 {
						v := uint8(vRowR[gx] / n)
						dst := base + gx*3
						px48[dst], px48[dst+1], px48[dst+2] = v, v, v
					}
				}
			} else {
				for gx := 0; gx < visualSampleSide; gx++ {
					if n := vRowCnt[gx]; n > 0 {
						dst := base + gx*3
						px48[dst] = uint8(vRowR[gx] / n)
						px48[dst+1] = uint8(vRowG[gx] / n)
						px48[dst+2] = uint8(vRowB[gx] / n)
					}
				}
			}
			vRowR = [visualSampleSide]uint64{}
			vRowG = [visualSampleSide]uint64{}
			vRowB = [visualSampleSide]uint64{}
			vRowCnt = [visualSampleSide]uint64{}
			vyCur++
		}
	}

	if wantDigest {
		sig.Pixels = hex.EncodeToString(sha.Sum(nil))
	}
	var total [3]uint64
	for _, s := range sums {
		total[0] += s[0]
		total[1] += s[1]
		total[2] += s[2]
	}
	n := uint64(w) * uint64(h)
	sig.MeanR, sig.MeanG, sig.MeanB = uint8(total[0]/n), uint8(total[1]/n), uint8(total[2]/n)
	if w >= layoutSide && h >= layoutSide {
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
				layout[cell*3] = uint8(sums[cell][0] / count)
				layout[cell*3+1] = uint8(sums[cell][1] / count)
				layout[cell*3+2] = uint8(sums[cell][2] / count)
			}
		}
		sig.Layout = layout
	}
	return true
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

// dctTableLow 是仅取低频 0..lowFreq-1 行的预归一化余弦表，算一次就够。
var dctTableLow = sync.OnceValue(func() [lowFreq][sampleSide]float64 {
	var t [lowFreq][sampleSide]float64
	c0 := math.Sqrt(1.0 / float64(sampleSide))
	ck := math.Sqrt(2.0 / float64(sampleSide))
	for k := 0; k < lowFreq; k++ {
		scale := ck
		if k == 0 {
			scale = c0
		}
		for i := 0; i < sampleSide; i++ {
			t[k][i] = scale * math.Cos(math.Pi*float64((2*i+1)*k)/float64(2*sampleSide))
		}
	}
	return t
})

// phash 先对 32×32 灰度做截断二维 DCT（仅算左上 8×8 低频系数，零堆分配），
// 再以中位数为界取 63 位（不含直流项）。
func phash(gray []uint8) uint64 {
	tab := dctTableLow()
	var rowDCT [sampleSide][lowFreq]float64
	for y := 0; y < sampleSide; y++ {
		gRow := gray[y*sampleSide : (y+1)*sampleSide]
		for k := 0; k < lowFreq; k++ {
			tk := &tab[k]
			var sum float64
			for x := 0; x < sampleSide; x++ {
				sum += float64(gRow[x]) * tk[x]
			}
			rowDCT[y][k] = sum
		}
	}
	var values [lowFreq*lowFreq - 1]float64
	idx := 0
	for ky := 0; ky < lowFreq; ky++ {
		tky := &tab[ky]
		for kx := 0; kx < lowFreq; kx++ {
			if kx == 0 && ky == 0 {
				continue
			}
			var sum float64
			for y := 0; y < sampleSide; y++ {
				sum += rowDCT[y][kx] * tky[y]
			}
			values[idx] = sum
			idx++
		}
	}
	sorted := values
	sort.Float64s(sorted[:])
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
	return bits.OnesCount64(a ^ b)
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
				if cells > layoutMaxCells {
					return true
				}
				break
			}
		}
	}
	return false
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
	var keepHashes []uint64
	exact := make(map[string]int, n)
	maxDist := opts.MaxDistance
	for _, i := range order {
		si := sigs[i]
		p := si.Pixels
		if p != "" {
			if k, ok := exact[p]; ok {
				keepOf[i] = k
				continue
			}
		}
		best, bestDist := -1, maxDist+1
		if maxDist > 0 {
			hi := si.Hash
			for x, kh := range keepHashes {
				d := bits.OnesCount64(kh ^ hi)
				if d >= bestDist {
					continue
				}
				k := keeps[x]
				sk := sigs[k]
				if sk.Flat && si.Flat {
					if !opts.IgnoreFlatColor && colorGap(sk, si) > flatColorGap {
						continue
					}
				} else if layoutDiffers(sk.Layout, si.Layout) {
					continue
				}
				best, bestDist = k, d
				if bestDist == 0 {
					break
				}
			}
		}
		if best < 0 {
			best = i
			keeps = append(keeps, i)
			keepHashes = append(keepHashes, si.Hash)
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
		if !opts.Scene {
			// pHash pass with flat POPCNT array + edge-sorted visual sweep window.
			canonHashes := make([]uint64, m)
			for i, idx := range canon {
				canonHashes[i] = sigs[idx].Hash
			}
			vm := effectiveVisual(opts)
			broad := vm >= VisualStrict
			edgeOrder := make([]int, 0, m)
			for i, idx := range canon {
				s := sigs[idx]
				if !s.Flat && s.visual != nil {
					edgeOrder = append(edgeOrder, i)
				}
			}
			sort.Slice(edgeOrder, func(i, j int) bool {
				return sigs[canon[edgeOrder[i]]].visual.edge < sigs[canon[edgeOrder[j]]].visual.edge
			})
			edgeLimit := make([]int, len(edgeOrder))
			for pos, c := range edgeOrder {
				maxEdge := float32(float64(sigs[canon[c]].visual.edge) / 0.62)
				hi := pos + 1
				for hi < len(edgeOrder) && sigs[canon[edgeOrder[hi]]].visual.edge <= maxEdge {
					hi++
				}
				edgeLimit[pos] = hi
			}
			edgeWorkers := min(runtime.NumCPU(), 8, max(1, m/32))
			pHashEdges := make([][]adjEdge, m)
			var wg sync.WaitGroup
			for w := 0; w < edgeWorkers; w++ {
				wg.Go(func() {
					maxDist := opts.MaxDistance
					if maxDist <= 0 {
						return
					}
					for a := w; a < m; a += edgeWorkers {
						sa := sigs[canon[a]]
						ha := canonHashes[a]
						for b := a + 1; b < m; b++ {
							d := bits.OnesCount64(ha ^ canonHashes[b])
							if d > maxDist {
								continue
							}
							sb := sigs[canon[b]]
							if sa.Flat && sb.Flat {
								if !opts.IgnoreFlatColor && colorGap(sa, sb) > flatColorGap {
									continue
								}
							} else if layoutDiffers(sa.Layout, sb.Layout) {
								continue
							}
							pHashEdges[a] = append(pHashEdges[a], adjEdge{to: b, weight: 1.5 - float64(d)/100.0})
						}
					}
				})
			}
			wg.Wait()
			// Build fast lookup for already-matched pHash edges only when visual pass is active.
			for a := 0; a < m; a++ {
				if len(pHashEdges[a]) > 0 {
					upper[a] = pHashEdges[a]
				}
			}
			if vm != VisualOff && len(edgeOrder) >= 2 {
				type fullEdge struct {
					from, to int
					weight   float64
				}
				visualEdges := make([][]fullEdge, len(edgeOrder))
				vWorkers := min(runtime.NumCPU(), 8, max(1, len(edgeOrder)/16))
				var vwg sync.WaitGroup
				for w := 0; w < vWorkers; w++ {
					vwg.Go(func() {
						for pa := w; pa < len(edgeOrder); pa += vWorkers {
							a := edgeOrder[pa]
							sa := sigs[canon[a]]
							hi := edgeLimit[pa]
							for pb := pa + 1; pb < hi; pb++ {
								b := edgeOrder[pb]
								lo, hiIdx := a, b
								if b < a {
									lo, hiIdx = b, a
								}
								// Skip pairs already linked by the pHash pass.
								already := false
								for _, e := range pHashEdges[lo] {
									if e.to == hiIdx {
										already = true
										break
									}
								}
								if already {
									continue
								}
								if ok, sc := visualMatch(sa, sigs[canon[b]], broad); ok {
									visualEdges[pa] = append(visualEdges[pa], fullEdge{from: lo, to: hiIdx, weight: sc})
								}
							}
						}
					})
				}
				vwg.Wait()
				for _, es := range visualEdges {
					for _, e := range es {
						upper[e.from] = append(upper[e.from], adjEdge{to: e.to, weight: e.weight})
					}
				}
			}
		} else {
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
	}

	adj := make([][]adjEdge, m)
	for a := 0; a < m; a++ {
		for _, e := range upper[a] {
			adj[a] = append(adj[a], e)
			adj[e.to] = append(adj[e.to], adjEdge{to: a, weight: e.weight})
		}
	}

	assigned := make([]bool, m)
	deg := make([]int, m)
	wsum := make([]float64, m)
	for u := 0; u < m; u++ {
		deg[u] = len(adj[u])
		var ws float64
		for _, e := range adj[u] {
			ws += e.weight
		}
		wsum[u] = ws
	}
	markAssigned := func(u int) {
		assigned[u] = true
		for _, e := range adj[u] {
			v := e.to
			if !assigned[v] {
				deg[v]--
				wsum[v] -= e.weight
			}
		}
	}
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
			if assigned[u] || deg[u] <= 0 {
				continue
			}
			d, ws := deg[u], wsum[u]
			if d > bestDeg || (d == bestDeg && (ws > bestW || (ws == bestW && better(sigs[canon[u]], sigs[canon[bestU]])))) {
				bestU, bestDeg, bestW = u, d, ws
			}
		}
		if bestU < 0 {
			break
		}
		markAssigned(bestU)
		all := append([]int(nil), canonCopies[bestU]...)
		for _, e := range adj[bestU] {
			if !assigned[e.to] {
				markAssigned(e.to)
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
	needVisual := effectiveVisual(opts) != VisualOff
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				sig, err := hashFileWithOpts(files[i], needVisual, opts.Scene)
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
	type copyJob struct {
		src, dst string
	}
	var copyJobs []copyJob
	for i := range kept {
		if dupOf[i] {
			continue
		}
		dst := reserveDest(kept[i].Path, outDir, used)
		copyJobs = append(copyJobs, copyJob{src: kept[i].Path, dst: dst})
	}
	if len(copyJobs) > 0 {
		copyWorkers := min(workers, len(copyJobs))
		if copyWorkers <= 1 {
			for _, cj := range copyJobs {
				if err := copyFileTo(cj.src, cj.dst); err != nil {
					rep.Failed = append(rep.Failed, err.Error())
					rep.Unique--
				}
			}
		} else {
			copyErrs := make([]error, len(copyJobs))
			cjCh := make(chan int, len(copyJobs))
			for i := range copyJobs {
				cjCh <- i
			}
			close(cjCh)
			var cwg sync.WaitGroup
			for range copyWorkers {
				cwg.Go(func() {
					for i := range cjCh {
						copyErrs[i] = copyFileTo(copyJobs[i].src, copyJobs[i].dst)
					}
				})
			}
			cwg.Wait()
			for _, err := range copyErrs {
				if err != nil {
					rep.Failed = append(rep.Failed, err.Error())
					rep.Unique--
				}
			}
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

// reserveDest picks a non-colliding destination path and records it in used.
func reserveDest(src, dir string, used map[string]bool) string {
	base := filepath.Base(src)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for n := 2; used[name] || exists(filepath.Join(dir, name)); n++ {
		name = fmt.Sprintf("%s_%d%s", stem, n, ext)
	}
	used[name] = true
	return filepath.Join(dir, name)
}

func copyFileTo(src, dst string) error {
	base := filepath.Base(src)
	name := filepath.Base(dst)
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
	return nil
}

// copyFile 复制一张图，重名时加 _2、_3，不覆盖输出目录里已有的文件。
func copyFile(src, dir string, used map[string]bool) error {
	return copyFileTo(src, reserveDest(src, dir, used))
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
