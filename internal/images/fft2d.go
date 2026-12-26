package images

import (
	"math"
	"sync"
)

// nextPow2 returns the smallest power of two >= n (minimum 1).
func nextPow2(n int) int {
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

type fftTwiddles struct {
	bitRev []int
	// stageW holds cos/sin pairs per butterfly size (size = 2, 4, ..., n).
	cos [][]float64
	sin [][]float64
}

var twiddleCache sync.Map // key: int (size) -> *fftTwiddles

func getTwiddles(n int) *fftTwiddles {
	if v, ok := twiddleCache.Load(n); ok {
		return v.(*fftTwiddles)
	}
	bitRev := make([]int, n)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		bitRev[i] = j
	}
	var cStages, sStages [][]float64
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		cs := make([]float64, half)
		sn := make([]float64, half)
		angle := -2.0 * math.Pi / float64(size)
		for k := 0; k < half; k++ {
			cs[k] = math.Cos(angle * float64(k))
			sn[k] = math.Sin(angle * float64(k))
		}
		cStages = append(cStages, cs)
		sStages = append(sStages, sn)
	}
	tw := &fftTwiddles{bitRev: bitRev, cos: cStages, sin: sStages}
	twiddleCache.Store(n, tw)
	return tw
}

// fft1d computes an in-place iterative radix-2 Cooley-Tukey FFT using cached twiddles.
func fft1d(re, im []float64, tw *fftTwiddles, inverse bool) {
	n := len(re)
	if n <= 1 {
		return
	}
	bitRev := tw.bitRev
	for i := 0; i < n; i++ {
		j := bitRev[i]
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	stage := 0
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		cs := tw.cos[stage]
		sn := tw.sin[stage]
		stage++
		if !inverse {
			for start := 0; start < n; start += size {
				reU := re[start : start+half]
				imU := im[start : start+half]
				reV := re[start+half : start+size]
				imV := im[start+half : start+size]
				for k := 0; k < half; k++ {
					wr, wi := cs[k], sn[k]
					vr, vi := reV[k], imV[k]
					tr := wr*vr - wi*vi
					ti := wr*vi + wi*vr
					reV[k] = reU[k] - tr
					imV[k] = imU[k] - ti
					reU[k] += tr
					imU[k] += ti
				}
			}
		} else {
			for start := 0; start < n; start += size {
				reU := re[start : start+half]
				imU := im[start : start+half]
				reV := re[start+half : start+size]
				imV := im[start+half : start+size]
				for k := 0; k < half; k++ {
					wr, wi := cs[k], -sn[k]
					vr, vi := reV[k], imV[k]
					tr := wr*vr - wi*vi
					ti := wr*vi + wi*vr
					reV[k] = reU[k] - tr
					imV[k] = imU[k] - ti
					reU[k] += tr
					imU[k] += ti
				}
			}
		}
	}
	if inverse {
		inv := 1.0 / float64(n)
		for i := range re {
			re[i] *= inv
			im[i] *= inv
		}
	}
}

// transposeTiled transposes src (w×h) into dst (h×w) in 16×16 cache tiles.
func transposeTiled(src, dst []float64, w, h int) {
	const tile = 16
	for y0 := 0; y0 < h; y0 += tile {
		y1 := min(h, y0+tile)
		for x0 := 0; x0 < w; x0 += tile {
			x1 := min(w, x0+tile)
			for y := y0; y < y1; y++ {
				sOff := y * w
				for x := x0; x < x1; x++ {
					dst[x*h+y] = src[sOff+x]
				}
			}
		}
	}
}

// fft2d computes an in-place 2D FFT on row-major arrays of dimensions fw × fh (powers of two)
// using tiled transpose so both row and column FFTs stream sequentially through cache.
func fft2d(re, im, tmpR, tmpI []float64, fw, fh int, inverse bool) {
	twX := getTwiddles(fw)
	for y := 0; y < fh; y++ {
		off := y * fw
		fft1d(re[off:off+fw], im[off:off+fw], twX, inverse)
	}
	if fh <= 1 {
		return
	}
	transposeTiled(re, tmpR, fw, fh)
	transposeTiled(im, tmpI, fw, fh)
	twY := getTwiddles(fh)
	for x := 0; x < fw; x++ {
		off := x * fh
		fft1d(tmpR[off:off+fh], tmpI[off:off+fh], twY, inverse)
	}
	transposeTiled(tmpR, re, fh, fw)
	transposeTiled(tmpI, im, fh, fw)
}

// fft2dInverseReal computes an inverse 2D FFT where only the real output re is needed,
// skipping the final transpose of the discarded imaginary plane.
func fft2dInverseReal(re, im, tmpR, tmpI []float64, fw, fh int) {
	twX := getTwiddles(fw)
	for y := 0; y < fh; y++ {
		off := y * fw
		fft1d(re[off:off+fw], im[off:off+fw], twX, true)
	}
	if fh <= 1 {
		return
	}
	transposeTiled(re, tmpR, fw, fh)
	transposeTiled(im, tmpI, fw, fh)
	twY := getTwiddles(fh)
	for x := 0; x < fw; x++ {
		off := x * fh
		fft1d(tmpR[off:off+fh], tmpI[off:off+fh], twY, true)
	}
	transposeTiled(tmpR, re, fh, fw)
}

var (
	fftScratchPools sync.Map // key: int (n) -> *sync.Pool (*fft2DScratch)
	fftBufPools     sync.Map // key: int (n) -> *sync.Pool (*[]float64)
)

func getFFTSlicePool(m *sync.Map, n int) *sync.Pool {
	if p, ok := m.Load(n); ok {
		return p.(*sync.Pool)
	}
	p, _ := m.LoadOrStore(n, &sync.Pool{})
	return p.(*sync.Pool)
}

func acquireFFT2DBuf(n int) []float64 {
	if n <= 0 {
		return nil
	}
	pool := getFFTSlicePool(&fftBufPools, n)
	if v := pool.Get(); v != nil {
		buf := *(v.(*[]float64))
		if cap(buf) >= n {
			buf = buf[:n]
			clear(buf)
			return buf
		}
	}
	return make([]float64, n)
}

func releaseFFT2DBuf(buf []float64) {
	if len(buf) == 0 {
		return
	}
	n := len(buf)
	b := buf
	getFFTSlicePool(&fftBufPools, n).Put(&b)
}

func acquireFFT2DScratch(n int) *fft2DScratch {
	pool := getFFTSlicePool(&fftScratchPools, n)
	if v := pool.Get(); v != nil {
		return v.(*fft2DScratch)
	}
	return &fft2DScratch{
		workRe: make([]float64, n),
		workIm: make([]float64, n),
		tmpR:   make([]float64, n),
		tmpI:   make([]float64, n),
	}
}

func releaseFFT2DScratch(sc *fft2DScratch) {
	if sc == nil {
		return
	}
	n := len(sc.workRe)
	if n == 0 {
		return
	}
	getFFTSlicePool(&fftScratchPools, n).Put(sc)
}

func buildSquaredIntegral(hp []float64, rw, rh int) []float64 {
	stride := rw + 1
	yyInt := make([]float64, stride*(rh+1))
	for y := 0; y < rh; y++ {
		row := 0.0
		srcOff := y * rw
		prevRow := y * stride
		curRow := (y + 1) * stride
		for x := 0; x < rw; x++ {
			v := hp[srcOff+x]
			row += v * v
			yyInt[curRow+x+1] = yyInt[prevRow+x+1] + row
		}
	}
	return yyInt
}

func windowEnergyIntegral(yyInt []float64, rw, rx0, ry0, tw, th int) float64 {
	stride := rw + 1
	i0 := ry0 * stride
	i1 := (ry0 + th) * stride
	rx1 := rx0 + tw
	return yyInt[i1+rx1] - yyInt[i0+rx1] - yyInt[i1+rx0] + yyInt[i0+rx0]
}

type tplFFTKey struct {
	tpPtr  *float64
	tw, th int
	fw, fh int
}

type cachedTplFFT struct {
	re []float64
	im []float64
}

var tplFFTCache sync.Map // key: tplFFTKey -> cachedTplFFT

func getTemplateFFT(tp []float64, tw, th, fw, fh int) ([]float64, []float64) {
	key := tplFFTKey{tpPtr: &tp[0], tw: tw, th: th, fw: fw, fh: fh}
	if v, ok := tplFFTCache.Load(key); ok {
		c := v.(cachedTplFFT)
		return c.re, c.im
	}
	n := fw * fh
	re := make([]float64, n)
	im := make([]float64, n)
	sc := acquireFFT2DScratch(n)
	defer releaseFFT2DScratch(sc)
	for y := 0; y < th; y++ {
		srcRow := tp[y*tw : (y+1)*tw]
		dstOff := (th - 1 - y) * fw
		for x := 0; x < tw; x++ {
			re[dstOff+(tw-1-x)] = srcRow[x]
		}
	}
	fft2d(re, im, sc.tmpR, sc.tmpI, fw, fh, false)
	tplFFTCache.Store(key, cachedTplFFT{re: re, im: im})
	return re, im
}

// fft2DPlan holds a pre-transformed ROI buffer and its squared integral image.
// Uses tight dimensions nextPow2(rw) × nextPow2(rh) with zero aliasing for all valid shifts [0..rw-tw] × [0..rh-th].
type fft2DPlan struct {
	rw, rh int
	fw, fh int
	roiRe  []float64
	roiIm  []float64
	yyInt  []float64 // stride = rw + 1
}

type fft2DScratch struct {
	workRe []float64
	workIm []float64
	tmpR   []float64
	tmpI   []float64
}

func (p *fft2DPlan) release() {
	if p == nil {
		return
	}
	releaseFFT2DBuf(p.roiRe)
	releaseFFT2DBuf(p.roiIm)
	p.roiRe = nil
	p.roiIm = nil
}

func newFFT2DPlan(hp []float64, rw, rh int) *fft2DPlan {
	fw := nextPow2(rw)
	fh := nextPow2(rh)
	n := fw * fh
	roiRe := acquireFFT2DBuf(n)
	roiIm := acquireFFT2DBuf(n)
	sc := acquireFFT2DScratch(n)
	for y := 0; y < rh; y++ {
		copy(roiRe[y*fw:y*fw+rw], hp[y*rw:y*rw+rw])
	}
	fft2d(roiRe, roiIm, sc.tmpR, sc.tmpI, fw, fh, false)
	releaseFFT2DScratch(sc)

	yyInt := buildSquaredIntegral(hp, rw, rh)
	return &fft2DPlan{
		rw:    rw,
		rh:    rh,
		fw:    fw,
		fh:    fh,
		roiRe: roiRe,
		roiIm: roiIm,
		yyInt: yyInt,
	}
}

// windowEnergy returns sum(hp^2) over [rx0, rx0+tw) × [ry0, ry0+th) in O(1).
func (p *fft2DPlan) windowEnergy(rx0, ry0, tw, th int) float64 {
	return windowEnergyIntegral(p.yyInt, p.rw, rx0, ry0, tw, th)
}

// correlate computes the exact 2D cross-correlation using cached FFT(flipped tp).
// Value at valid top-left offset (rx0, ry0) is out[(ry0+th-1)*p.fw + (rx0+tw-1)].
// Safe for concurrent callers provided each goroutine uses its own fft2DScratch.
func (p *fft2DPlan) correlate(sc *fft2DScratch, tp []float64, tw, th int) []float64 {
	tRe, tIm := getTemplateFFT(tp, tw, th, p.fw, p.fh)
	rr, ri := p.roiRe, p.roiIm
	wr, wi := sc.workRe, sc.workIm
	for i := range wr {
		ar, ai := rr[i], ri[i]
		br, bi := tRe[i], tIm[i]
		wr[i] = ar*br - ai*bi
		wi[i] = ar*bi + ai*br
	}
	fft2dInverseReal(wr, wi, sc.tmpR, sc.tmpI, p.fw, p.fh)
	return wr
}
