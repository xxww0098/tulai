package dedup

import (
	"image"
	"math"
	"math/bits"
	"math/cmplx"
	"math/rand/v2"
	"sort"
	"sync"

	xdraw "golang.org/x/image/draw"
)

// 同场景判定：同一场景换角度、远近、取景拍的两张图，pHash 差得远，局部角点却还能一一对上。
// 做法是简化的 ORB：多尺度 Harris 角点加 256 位 BRIEF 描述子，暴力匹配做比值检验，
// 再用两点相似变换跑 RANSAC。几何上对得上的点够多、对应点的颜色也接近，才算同一场景。
const (
	sceneSide      = 480  // 长边先缩到这么大再找角点
	sceneLevels    = 4    // 金字塔层数，覆盖约 2.5 倍的远近变化
	sceneLevelStep = 1.35 // 每层缩小的倍数
	sceneMaxPoints = 400  // 一张图最多留多少个角点
	sceneMargin    = 16   // BRIEF 取样窗 31×31，离边太近的角点不要
	sceneMinRel    = 0.01 // 角点响应低于本层最强的 1% 就当噪声
	sceneMaxDesc   = 64   // 描述子差超过 64 位（共 256 位）不算匹配
	sceneRatio     = 0.8  // 最近邻要比次近邻明显更近
	sceneIters     = 400  // RANSAC 次数
	sceneTol       = 0.03 // 变换后离对应点不超过长边的 3% 算对上
	sceneMinScale  = 1.0 / 3
	sceneMaxScale  = 3.0
	sceneMaxTurn   = 0.35 // 约 20°，同场景照片基本是正的
	// sceneMinInliers 是几何上对得上的点至少要有几个。
	sceneMinInliers = 20
	// sceneMinCorr 是对齐后构图缩略图至少要有多相关。
	sceneMinCorr = 0.5
)

// sceneThumbSide 是构图校验用的灰度缩略图长边。
const sceneThumbSide = 32

// sceneSig 是一张图的同场景指纹：角点，加一张很小的灰度缩略图。
// 像素画、碎花这类满屏重复纹理，不同主体也能凑出几十个几何一致的角点；
// 缩略图只剩大块明暗构图，用找到的对齐关系叠上去一比就露馅。
type sceneSig struct {
	feats []sceneFeature
	thumb *image.Gray
}

// sceneFeature 是一个角点：坐标按工作图长边归一化到 0～1，desc 是 BRIEF 位串，rgb 是角点附近的平均色。
type sceneFeature struct {
	x, y float64
	desc [4]uint64
	rgb  [3]uint8
}

// briefPattern 是 256 对取样点，固定种子生成，两张图必须用同一套。
var briefPattern = sync.OnceValue(func() [256][4]int {
	rng := rand.New(rand.NewPCG(0x7475, 0x6c6169))
	var p [256][4]int
	for i := range p {
		for k := range p[i] {
			p[i][k] = int(max(-13, min(13, math.Round(rng.NormFloat64()*31/5))))
		}
	}
	return p
})

// sceneFeatures 找出一张图的角点和构图缩略图。图太小（短边不到 64 像素）时返回 nil，这张图不参与同场景判定。
func sceneFeatures(img image.Image) *sceneSig {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if min(w, h) < 64 {
		return nil
	}
	if long := max(w, h); long > sceneSide {
		w, h = max(1, w*sceneSide/long), max(1, h*sceneSide/long)
	}
	base := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(base, base.Bounds(), img, b, xdraw.Src, nil)
	gray0 := image.NewGray(base.Bounds())
	for i, j := 0, 0; i < len(base.Pix); i, j = i+4, j+1 {
		gray0.Pix[j] = uint8((299*int(base.Pix[i]) + 587*int(base.Pix[i+1]) + 114*int(base.Pix[i+2])) / 1000)
	}
	long := float64(max(w, h))
	thumb := image.NewGray(image.Rect(0, 0, max(1, w*sceneThumbSide/max(w, h)), max(1, h*sceneThumbSide/max(w, h))))
	xdraw.BiLinear.Scale(thumb, thumb.Bounds(), gray0, gray0.Bounds(), xdraw.Src, nil)
	levels := []*image.Gray{gray0}
	area := float64(w * h)
	for k := 1; k < sceneLevels; k++ {
		f := math.Pow(sceneLevelStep, float64(k))
		lw, lh := int(float64(w)/f), int(float64(h)/f)
		if min(lw, lh) <= 2*sceneMargin {
			break
		}
		g := image.NewGray(image.Rect(0, 0, lw, lh))
		xdraw.BiLinear.Scale(g, g.Bounds(), gray0, gray0.Bounds(), xdraw.Src, nil)
		levels = append(levels, g)
		area += float64(lw * lh)
	}
	var out []sceneFeature
	for _, g := range levels {
		gw, gh := g.Rect.Dx(), g.Rect.Dy()
		quota := int(sceneMaxPoints * float64(gw*gh) / area)
		sx, sy := float64(w)/float64(gw), float64(h)/float64(gh)
		integral := integralGray(g)
		for _, c := range harrisCorners(g, quota) {
			f := sceneFeature{x: float64(c.X) * sx / long, y: float64(c.Y) * sy / long}
			f.desc = brief(integral, gw+1, c.X, c.Y)
			f.rgb = meanAround(base, int(float64(c.X)*sx), int(float64(c.Y)*sy), int(math.Round(4*sx)))
			out = append(out, f)
		}
	}
	return &sceneSig{feats: out, thumb: thumb}
}

// harrisCorners 在一层灰度图上找最强的 quota 个角点（5×5 窗口的 Harris 响应，5×5 内取极大值）。
func harrisCorners(g *image.Gray, quota int) []image.Point {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	if quota <= 0 || w <= 2*sceneMargin || h <= 2*sceneMargin {
		return nil
	}
	xx := make([]float64, w*h)
	yy := make([]float64, w*h)
	xy := make([]float64, w*h)
	px := func(x, y int) float64 { return float64(g.Pix[y*g.Stride+x]) }
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			ix := px(x+1, y-1) + 2*px(x+1, y) + px(x+1, y+1) - px(x-1, y-1) - 2*px(x-1, y) - px(x-1, y+1)
			iy := px(x-1, y+1) + 2*px(x, y+1) + px(x+1, y+1) - px(x-1, y-1) - 2*px(x, y-1) - px(x+1, y-1)
			i := y*w + x
			xx[i], yy[i], xy[i] = ix*ix, iy*iy, ix*iy
		}
	}
	xx, yy, xy = boxBlur(xx, w, h, 2), boxBlur(yy, w, h, 2), boxBlur(xy, w, h, 2)
	resp := make([]float64, w*h)
	peak := 0.0
	for i := range resp {
		tr := xx[i] + yy[i]
		resp[i] = xx[i]*yy[i] - xy[i]*xy[i] - 0.04*tr*tr
		peak = max(peak, resp[i])
	}
	if peak <= 0 {
		return nil
	}
	type corner struct {
		p image.Point
		r float64
	}
	var cs []corner
	for y := sceneMargin; y < h-sceneMargin; y++ {
		for x := sceneMargin; x < w-sceneMargin; x++ {
			r := resp[y*w+x]
			if r < peak*sceneMinRel || !localMax(resp, w, x, y, r) {
				continue
			}
			cs = append(cs, corner{image.Pt(x, y), r})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].r > cs[j].r })
	out := make([]image.Point, 0, min(quota, len(cs)))
	for _, c := range cs[:min(quota, len(cs))] {
		out = append(out, c.p)
	}
	return out
}

func localMax(resp []float64, w, x, y int, r float64) bool {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if (dx != 0 || dy != 0) && resp[(y+dy)*w+x+dx] >= r {
				return false
			}
		}
	}
	return true
}

// boxBlur 是半径 r 的方框求和（先横后竖），边上按已有像素算。
func boxBlur(src []float64, w, h, r int) []float64 {
	tmp := make([]float64, len(src))
	for y := 0; y < h; y++ {
		row := src[y*w : (y+1)*w]
		for x := 0; x < w; x++ {
			var s float64
			for k := max(0, x-r); k <= min(w-1, x+r); k++ {
				s += row[k]
			}
			tmp[y*w+x] = s
		}
	}
	out := make([]float64, len(src))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var s float64
			for k := max(0, y-r); k <= min(h-1, y+r); k++ {
				s += tmp[k*w+x]
			}
			out[y*w+x] = s
		}
	}
	return out
}

// integralGray 是灰度积分图，宽高各多一格，BRIEF 用它取 5×5 方块的和。
func integralGray(g *image.Gray) []int32 {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	s := make([]int32, (w+1)*(h+1))
	for y := 0; y < h; y++ {
		var row int32
		for x := 0; x < w; x++ {
			row += int32(g.Pix[y*g.Stride+x])
			s[(y+1)*(w+1)+x+1] = s[y*(w+1)+x+1] + row
		}
	}
	return s
}

// brief 比较 256 对 5×5 方块的亮度，得到 256 位描述子。方块求和本身就起到平滑作用，压缩噪声不容易翻位。
func brief(s []int32, stride, x, y int) [4]uint64 {
	box := func(cx, cy int) int32 {
		x0, y0, x1, y1 := cx-2, cy-2, cx+3, cy+3
		return s[y1*stride+x1] - s[y0*stride+x1] - s[y1*stride+x0] + s[y0*stride+x0]
	}
	var d [4]uint64
	for i, p := range briefPattern() {
		if box(x+p[0], y+p[1]) < box(x+p[2], y+p[3]) {
			d[i/64] |= 1 << uint(i%64)
		}
	}
	return d
}

// meanAround 是 (cx, cy) 周围半径 r 内的平均色。
func meanAround(img *image.RGBA, cx, cy, r int) [3]uint8 {
	b := img.Bounds()
	var sum [3]int
	n := 0
	for y := max(b.Min.Y, cy-r); y <= min(b.Max.Y-1, cy+r); y++ {
		for x := max(b.Min.X, cx-r); x <= min(b.Max.X-1, cx+r); x++ {
			i := img.PixOffset(x, y)
			sum[0] += int(img.Pix[i])
			sum[1] += int(img.Pix[i+1])
			sum[2] += int(img.Pix[i+2])
			n++
		}
	}
	if n == 0 {
		return [3]uint8{}
	}
	return [3]uint8{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n)}
}

func hamming256(a, b [4]uint64) int {
	return bits.OnesCount64(a[0]^b[0]) + bits.OnesCount64(a[1]^b[1]) + bits.OnesCount64(a[2]^b[2]) + bits.OnesCount64(a[3]^b[3])
}

// sceneMatch 判断两张图是不是拍的同一个场景。
//
// 门槛按本机 83 张图（白底商品图、水彩色块、像素画洗图、商品详情图）和用户给的一对实拍校准：
//   - 对得上的角点至少 sceneMinInliers 个；
//   - 按整体亮度对齐后，对应点颜色差得远的不超过四分之一：同款不同色的商品图角点位置一样，
//     颜色却对不上（实测同一场景最多 20%，红蓝互换的合成图 45%）；
//   - 对齐后构图缩略图相关系数不低于 sceneMinCorr；
//   - 对上的点铺开至少 3 格（3×3），且中心格也有：像素画洗图常是同一圈花边配不同主体，
//     角点全落在花边上，中心的蝴蝶和猫对不上，不能算同一场景。
func sceneMatch(a, b *sceneSig) bool {
	r := sceneScore(a, b)
	return r.inliers >= sceneMinInliers && r.colorOff*4 <= r.inliers && r.corr >= sceneMinCorr && r.center && r.cover >= 3
}

// sceneResult 是两张图的比对结果。
type sceneResult struct {
	inliers  int     // 几何上对得上的角点数
	colorOff int     // 其中按整体亮度对齐后颜色仍差得远的有几个
	corr     float64 // 按对齐关系叠起来后，重叠区缩略图的相关系数，-1～1
	cover    int     // A 切成 3×3 格，有几格里至少有 2 个对上的角点
	center   bool    // 中心格里有没有至少 2 个对上的角点
}

func sceneScore(a, b *sceneSig) sceneResult {
	if a == nil || b == nil || len(a.feats) < sceneMinInliers || len(b.feats) < sceneMinInliers {
		return sceneResult{}
	}
	fa, fb := a.feats, b.feats
	type pair struct{ i, j int }
	var pairs []pair
	for i := range fa {
		best, second, bj := 257, 257, -1
		for j := range fb {
			d := hamming256(fa[i].desc, fb[j].desc)
			if d < best {
				second, best, bj = best, d, j
			} else if d < second {
				second = d
			}
		}
		if best <= sceneMaxDesc && float64(best) < sceneRatio*float64(second) {
			pairs = append(pairs, pair{i, bj})
		}
	}
	if len(pairs) < sceneMinInliers {
		return sceneResult{}
	}
	za := func(p pair) complex128 { return complex(fa[p.i].x, fa[p.i].y) }
	zb := func(p pair) complex128 { return complex(fb[p.j].x, fb[p.j].y) }
	// 固定种子：同样的两张图每次给出同样的结论。
	rng := rand.New(rand.NewPCG(uint64(len(fa)), uint64(len(fb))))
	var best []pair
	var bestS, bestT complex128
	for it := 0; it < sceneIters; it++ {
		p, q := pairs[rng.IntN(len(pairs))], pairs[rng.IntN(len(pairs))]
		dz := za(p) - za(q)
		if cmplx.Abs(dz) < 0.05 {
			continue
		}
		// 两点定一个相似变换 z' = s·z + t：s 管缩放和旋转，t 管平移。
		s := (zb(p) - zb(q)) / dz
		if r := cmplx.Abs(s); r < sceneMinScale || r > sceneMaxScale || math.Abs(cmplx.Phase(s)) > sceneMaxTurn {
			continue
		}
		t := zb(p) - s*za(p)
		var in []pair
		for _, m := range pairs {
			if cmplx.Abs(s*za(m)+t-zb(m)) <= sceneTol {
				in = append(in, m)
			}
		}
		if len(in) > len(best) {
			best, bestS, bestT = in, s, t
		}
	}
	res := sceneResult{inliers: len(best)}
	if res.inliers < sceneMinInliers {
		return res
	}
	ca := make([]uint8, 0, 3*len(best))
	cb := make([]uint8, 0, 3*len(best))
	for _, m := range best {
		ca = append(ca, fa[m.i].rgb[:]...)
		cb = append(cb, fb[m.j].rgb[:]...)
	}
	res.colorOff = colorDiffCount(ca, cb)
	res.corr = thumbCorr(a.thumb, b.thumb, bestS, bestT)
	aw, ah := float64(a.thumb.Rect.Dx()), float64(a.thumb.Rect.Dy())
	la := max(aw, ah)
	var cells [9]int
	for _, m := range best {
		cx := min(2, int(fa[m.i].x*la/aw*3))
		cy := min(2, int(fa[m.i].y*la/ah*3))
		cells[cy*3+cx]++
	}
	for _, c := range cells {
		if c >= 2 {
			res.cover++
		}
	}
	res.center = cells[4] >= 2
	return res
}

// thumbCorr 把 a 的缩略图按 z' = s·z + t 映射到 b 上，算重叠区灰度的相关系数。
// 重叠不到 a 的四分之一时返回 -1：对上的只是一个小角，说明不了是同一场景。
func thumbCorr(a, b *image.Gray, s, t complex128) float64 {
	la := float64(max(a.Rect.Dx(), a.Rect.Dy()))
	lb := float64(max(b.Rect.Dx(), b.Rect.Dy()))
	var n, sa, sb, saa, sbb, sab float64
	for y := 0; y < a.Rect.Dy(); y++ {
		for x := 0; x < a.Rect.Dx(); x++ {
			z := s*complex((float64(x)+0.5)/la, (float64(y)+0.5)/la) + t
			bx, by := int(real(z)*lb), int(imag(z)*lb)
			if bx < 0 || by < 0 || bx >= b.Rect.Dx() || by >= b.Rect.Dy() {
				continue
			}
			va, vb := float64(a.Pix[y*a.Stride+x]), float64(b.Pix[by*b.Stride+bx])
			n++
			sa, sb, saa, sbb, sab = sa+va, sb+vb, saa+va*va, sbb+vb*vb, sab+va*vb
		}
	}
	if n < float64(a.Rect.Dx()*a.Rect.Dy())/4 {
		return -1
	}
	cov := sab/n - sa/n*sb/n
	va, vb := saa/n-sa/n*sa/n, sbb/n-sb/n*sb/n
	if va <= 1 || vb <= 1 {
		return -1
	}
	return cov / math.Sqrt(va*vb)
}
