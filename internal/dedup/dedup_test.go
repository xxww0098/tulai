package dedup

import (
	"encoding/csv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	xdraw "golang.org/x/image/draw"
)

// writePNG 画一张带渐变和色块的图，压成 png 存盘。
func writePNG(t *testing.T, path string, w, h int, seed uint8) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{
				R: uint8(x * 255 / max(1, w-1)),
				G: uint8(y * 255 / max(1, h-1)),
				B: seed,
				A: 255,
			}
			// 右上角一块深色，让 dHash 有位可翻。
			if x > w*2/3 && y < h/3 {
				c = color.RGBA{R: 12, G: 18, B: 24, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("创建 %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("编码 %s: %v", path, err)
	}
}

func TestHamming(t *testing.T) {
	if got := Hamming(0, 0); got != 0 {
		t.Fatalf("Hamming(0,0) = %d", got)
	}
	if got := Hamming(0b1011, 0b0010); got != 2 {
		t.Fatalf("Hamming(0b1011,0b0010) = %d, want 2", got)
	}
	if got := Hamming(^uint64(0), 0); got != 64 {
		t.Fatalf("Hamming(all,0) = %d", got)
	}
}

func TestHashIsStableAndPixelDigestSurvivesReEncode(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.png")
	b := filepath.Join(dir, "b.png")
	writePNG(t, a, 64, 48, 200)
	writePNG(t, b, 64, 48, 200)

	sa, err := Hash(a)
	if err != nil {
		t.Fatalf("Hash(a): %v", err)
	}
	sa2, err := Hash(a)
	if err != nil {
		t.Fatalf("Hash(a) 第二次: %v", err)
	}
	if sa.Hash != sa2.Hash || sa.Pixels != sa2.Pixels {
		t.Fatalf("同一文件两次指纹不同: %+v vs %+v", sa, sa2)
	}
	sb, err := Hash(b)
	if err != nil {
		t.Fatalf("Hash(b): %v", err)
	}
	if sa.Pixels != sb.Pixels {
		t.Fatalf("像素相同的两张图摘要不同: %s vs %s", sa.Pixels, sb.Pixels)
	}
	if sa.Width != 64 || sa.Height != 48 {
		t.Fatalf("尺寸 = %dx%d", sa.Width, sa.Height)
	}
	if !Similar(sa, sb, Options{MaxDistance: 0}) {
		t.Fatal("像素相同的两张图在阈值 0 下应判为重复")
	}
}

func TestSimilarNearDuplicateByContent(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.png")
	b := filepath.Join(dir, "b.png")
	c := filepath.Join(dir, "c.png")
	writePNG(t, a, 200, 150, 30)
	writePNG(t, b, 200, 150, 30)
	writePNG(t, c, 200, 150, 30)
	// b 换一种内容：左下角补一块亮的，dHash 会差几位但不是全差。
	img, err := os.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(img)
	img.Close()
	if err != nil {
		t.Fatal(err)
	}
	patched := image.NewRGBA(decoded.Bounds())
	for y := 0; y < decoded.Bounds().Dy(); y++ {
		for x := 0; x < decoded.Bounds().Dx(); x++ {
			patched.Set(x, y, decoded.At(x, y))
		}
	}
	for y := 120; y < 150; y++ {
		for x := 0; x < 60; x++ {
			patched.Set(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
		}
	}
	out, err := os.Create(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, patched); err != nil {
		t.Fatal(err)
	}
	out.Close()
	// c 换整体亮度，dHash 应当不受影响。
	bright, err := png.Decode(mustOpen(t, c))
	if err != nil {
		t.Fatal(err)
	}
	shifted := image.NewRGBA(bright.Bounds())
	for y := 0; y < bright.Bounds().Dy(); y++ {
		for x := 0; x < bright.Bounds().Dx(); x++ {
			r, g, bb, _ := bright.At(x, y).RGBA()
			shifted.Set(x, y, color.RGBA{R: uint8(r >> 9), G: uint8(g >> 9), B: uint8(bb >> 9), A: 255})
		}
	}
	cw, err := os.Create(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(cw, shifted); err != nil {
		t.Fatal(err)
	}
	cw.Close()

	sa, err := Hash(a)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := Hash(b)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Hash(c)
	if err != nil {
		t.Fatal(err)
	}
	if d := Hamming(sa.Hash, sc.Hash); d > 4 {
		t.Fatalf("整体压暗后 dHash 差 %d 位，应基本不变", d)
	}
	if Hamming(sa.Hash, sb.Hash) == 0 {
		t.Fatal("加了色块的图 dHash 完全没变，采样有问题")
	}
}

func mustOpen(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestGroupIntoPicksLargest(t *testing.T) {
	sigs := []Signature{
		{Path: "/x/small.png", Width: 40, Height: 40, Bytes: 100, Pixels: "p1", Hash: 0x00},
		{Path: "/x/big.png", Width: 400, Height: 400, Bytes: 300, Pixels: "p1", Hash: 0x00},
		{Path: "/x/near.png", Width: 40, Height: 40, Bytes: 120, Pixels: "p2", Hash: 0x03},
		{Path: "/x/other.png", Width: 40, Height: 40, Bytes: 120, Pixels: "p3", Hash: ^uint64(0)},
	}
	groups := GroupInto(sigs, Options{MaxDistance: 2})
	if len(groups) != 1 {
		t.Fatalf("组数 = %d, want 1: %+v", len(groups), groups)
	}
	g := groups[0]
	if sigs[g.Keep].Path != "/x/big.png" {
		t.Fatalf("保留的是 %s，应留分辨率最大的", sigs[g.Keep].Path)
	}
	if len(g.Dups) != 2 {
		t.Fatalf("重复数 = %d, want 2", len(g.Dups))
	}
	// 阈值 2 时 other（差 64 位）不该被并进来。
	if len(GroupInto(sigs, Options{MaxDistance: 0})) != 1 {
		t.Fatal("阈值 0 时也应保留像素完全相同的那一组")
	}
}

// TestGroupIntoDoesNotChain 是回归测试：早先用并查集，A 像 B、B 像 C 就三张同组，
// 宽松档下一批 32 张不同形状的洗图塌成了 25 张一组。现在每张重复图都必须直接像保留图。
func TestGroupIntoDoesNotChain(t *testing.T) {
	sigs := []Signature{
		{Path: "/x/a.png", Width: 800, Height: 800, Pixels: "a", Hash: 0b0000},
		{Path: "/x/b.png", Width: 400, Height: 400, Pixels: "b", Hash: 0b0011},
		{Path: "/x/c.png", Width: 200, Height: 200, Pixels: "c", Hash: 0b1111},
	}
	groups := GroupInto(sigs, Options{MaxDistance: 2})
	if len(groups) != 1 {
		t.Fatalf("组数 = %d, want 1: %+v", len(groups), groups)
	}
	if g := groups[0]; g.Keep != 0 || len(g.Dups) != 1 || g.Dups[0] != 1 || g.Distance != 2 {
		t.Fatalf("分组 = %+v, want a 留下、只并进 b", g)
	}
	// 中间那张最大时，a、c 都直接像它，三张同组没问题。
	sigs[1].Width, sigs[1].Height = 1600, 1600
	groups = GroupInto(sigs, Options{MaxDistance: 2})
	if len(groups) != 1 || groups[0].Keep != 1 || len(groups[0].Dups) != 2 {
		t.Fatalf("分组 = %+v, want b 留下、a 和 c 都是重复", groups)
	}
	for _, g := range groups {
		if g.Distance > 2 {
			t.Fatalf("组内离保留图最远 %d 位，超过阈值 2", g.Distance)
		}
	}
}

// TestGroupIntoJoinsNearestKeep 一张图同时像两张保留图时，并进差得少的那组。
func TestGroupIntoJoinsNearestKeep(t *testing.T) {
	sigs := []Signature{
		{Path: "/x/far.png", Width: 900, Height: 900, Pixels: "f", Hash: 0b000000},
		{Path: "/x/near.png", Width: 800, Height: 800, Pixels: "n", Hash: 0b111100},
		{Path: "/x/q.png", Width: 100, Height: 100, Pixels: "q", Hash: 0b111000},
	}
	groups := GroupInto(sigs, Options{MaxDistance: 3})
	if len(groups) != 1 || groups[0].Keep != 1 || len(groups[0].Dups) != 1 || groups[0].Dups[0] != 2 {
		t.Fatalf("分组 = %+v, want q 并进 near（差 1 位）而不是 far（差 3 位）", groups)
	}
}

func TestRunCopiesUniqueAndWritesReport(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(src, "a.png")
	b := filepath.Join(src, "b.png")
	c := filepath.Join(src, "c.png")
	writePNG(t, a, 200, 200, 10)
	writePNG(t, b, 200, 200, 10) // 和 a 像素完全一致
	writePNG(t, c, 80, 60, 90)   // 另一张
	broken := filepath.Join(src, "broken.png")
	if err := os.WriteFile(broken, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out")
	var lastDone, lastTotal int
	rep, err := Run([]string{a, b, c, broken, a}, out, Options{MaxDistance: 0}, func(done, total int) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if lastTotal != 4 || lastDone != 4 {
		t.Fatalf("进度 = %d/%d, want 4/4", lastDone, lastTotal)
	}
	if rep.Scanned != 3 {
		t.Fatalf("Scanned = %d, want 3", rep.Scanned)
	}
	if len(rep.Failed) != 1 {
		t.Fatalf("Failed = %v, want 1 条解码失败", rep.Failed)
	}
	if len(rep.Groups) != 1 || rep.Duplicates != 1 {
		t.Fatalf("Groups = %+v, Duplicates = %d", rep.Groups, rep.Duplicates)
	}
	if rep.Unique != 2 {
		t.Fatalf("Unique = %d, want 2", rep.Unique)
	}
	for _, name := range []string{"a.png", "c.png", ReportName} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Fatalf("输出缺少 %s: %v", name, err)
		}
	}
	f, err := os.Open(filepath.Join(out, ReportName))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("报告行数 = %d, want 表头 + 1 组: %v", len(rows), rows)
	}
}

func TestCopyFileNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "keep.png")
	writePNG(t, src, 16, 16, 1)
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	// 输出目录里已经有同名文件，复制后要改名，原文件内容不动。
	existing := filepath.Join(out, "keep.png")
	if err := os.WriteFile(existing, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	if err := copyFile(src, out, used); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(existing); err != nil || string(got) != "old" {
		t.Fatalf("已有文件被覆盖: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(out, "keep_2.png")); err != nil {
		t.Fatalf("没有改名成 keep_2.png: %v", err)
	}
}

// TestDifferentStructureIsNotGrouped 是回归测试：早先的 dHash 实现里，
// 「左边一道竖条」和「整幅竖渐变」都算不出任何位，两张不相干的图被判成同一组。
func TestDifferentStructureIsNotGrouped(t *testing.T) {
	dir := t.TempDir()
	band := filepath.Join(dir, "band.png")
	grad := filepath.Join(dir, "grad.png")
	bandImg := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 320; x++ {
			c := color.NRGBA{R: 250, G: 236, B: 214, A: 255}
			if x < 320/3 {
				c = color.NRGBA{R: 226, G: 74, B: 74, A: 255}
			}
			bandImg.Set(x, y, c)
		}
	}
	gradImg := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 320; x++ {
			gradImg.Set(x, y, color.NRGBA{R: 40, G: uint8(120 + 100*y/240), B: 210, A: 255})
		}
	}
	for name, img := range map[string]image.Image{band: bandImg, grad: gradImg} {
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	sb, err := Hash(band)
	if err != nil {
		t.Fatal(err)
	}
	sg, err := Hash(grad)
	if err != nil {
		t.Fatal(err)
	}
	if sb.Hash == sg.Hash {
		t.Fatalf("两张结构不同的图指纹相同: %016x", sb.Hash)
	}
	if got := len(GroupInto([]Signature{sb, sg}, Options{MaxDistance: dedupTestThreshold})); got != 0 {
		t.Fatalf("不该分出一组，得到 %d 组", got)
	}
}

// dedupTestThreshold 是回归测试用的阈值，和界面默认值一致。
const dedupTestThreshold = 8

// TestFlatColorGuardCanBeTurnedOff 盯住纯色底这一条：默认挡住纯白底和纯黑底，
// 关掉护栏后两张平坦图才会并到一组。
func TestFlatColorGuardCanBeTurnedOff(t *testing.T) {
	white := Signature{Path: "/a/white.png", Width: 500, Height: 500, Bytes: 1, Pixels: "w", Hash: 0x00, MeanR: 255, MeanG: 255, MeanB: 255, Flat: true}
	black := Signature{Path: "/a/black.png", Width: 500, Height: 500, Bytes: 1, Pixels: "b", Hash: 0x00, MeanR: 3, MeanG: 3, MeanB: 4, Flat: true}
	if Similar(white, black, Options{MaxDistance: 8}) {
		t.Fatal("纯白底和纯黑底默认不该判重复")
	}
	if got := len(GroupInto([]Signature{white, black}, Options{MaxDistance: 8})); got != 0 {
		t.Fatalf("默认分组 = %d 组, want 0", got)
	}
	if !Similar(white, black, Options{MaxDistance: 8, IgnoreFlatColor: true}) {
		t.Fatal("关掉护栏后应判重复")
	}
	if got := len(GroupInto([]Signature{white, black}, Options{MaxDistance: 8, IgnoreFlatColor: true})); got != 1 {
		t.Fatalf("关掉护栏后分组 = %d 组, want 1", got)
	}
}

// TestFlatGuardKeepsBrightnessShiftedCopy 是护栏不能误伤的场景：
// 同一张照片整体压暗后两张都不算平坦，照样要判成重复。
func TestFlatGuardKeepsBrightnessShiftedCopy(t *testing.T) {
	a := Signature{Path: "/a/orig.png", Width: 400, Height: 300, Pixels: "x", Hash: 0x1234, MeanR: 180, MeanG: 160, MeanB: 140}
	b := Signature{Path: "/a/dark.png", Width: 400, Height: 300, Pixels: "y", Hash: 0x1234, MeanR: 90, MeanG: 80, MeanB: 70}
	if !Similar(a, b, Options{MaxDistance: 8}) {
		t.Fatal("有纹理的图压暗后应判重复")
	}
}

type genericImage struct{ image.Image }

func TestPerceptualHashMatchesGenericFallbackAcrossModels(t *testing.T) {
	const w, h = 129, 97
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	gray := image.NewGray(image.Rect(0, 0, w, h))
	ycbcr := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8((x + y) % 256)
			a := uint8(255)
			if (x+y)%7 == 0 {
				a = 128
			}
			rgba.SetRGBA(x, y, color.RGBA{R: r / 2, G: g / 2, B: b / 2, A: 255})
			nrgba.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
			gray.SetGray(x, y, color.Gray{Y: uint8((int(r) + int(g) + int(b)) / 3)})
			yy, cb, cr := color.RGBToYCbCr(r, g, b)
			ycbcr.Y[ycbcr.YOffset(x, y)] = yy
			ci := ycbcr.COffset(x, y)
			ycbcr.Cb[ci] = cb
			ycbcr.Cr[ci] = cr
		}
	}
	for _, tc := range []struct {
		name string
		img  image.Image
	}{
		{"RGBA", rgba},
		{"NRGBA", nrgba},
		{"Gray", gray},
		{"YCbCr", ycbcr},
	} {
		fast := PerceptualHashImage(tc.img)
		slow := PerceptualHashImage(genericImage{tc.img})
		if fast.Hash != slow.Hash || fast.Flat != slow.Flat {
			t.Fatalf("%s fast path mismatch: fast=%+v slow=%+v", tc.name, fast, slow)
		}
		if fast.Pixels != "" || fast.MeanR != 0 || fast.MeanG != 0 || fast.MeanB != 0 {
			t.Fatalf("%s PerceptualHashImage must skip pixel digest and mean color: %+v", tc.name, fast)
		}
	}
	p := filepath.Join(t.TempDir(), "sample.png")
	writePNG(t, p, 128, 96, 42)
	full, err := Hash(p)
	if err != nil {
		t.Fatal(err)
	}
	light, err := PerceptualHashFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if light.Hash != full.Hash || light.Flat != full.Flat || light.Pixels != "" {
		t.Fatalf("PerceptualHashFile mismatch: light=%+v full=%+v", light, full)
	}
}

func TestPixelDigestAndMeanColorFastPathsMatchGeneric(t *testing.T) {
	const w, h = 41, 29
	rgba := image.NewRGBA(image.Rect(3, 5, 3+w, 5+h))
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	gray := image.NewGray(image.Rect(0, 0, w, h))
	ycbcr := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8((x*7 + y*13) % 256)
			g := uint8((x*11 + y*5) % 256)
			b := uint8((x*3 + y*19) % 256)
			a := uint8(120 + (x+y)%136)
			rgba.SetRGBA(x+3, y+5, color.RGBA{R: r / 2, G: g / 2, B: b / 2, A: 200})
			nrgba.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
			gray.SetGray(x, y, color.Gray{Y: uint8((int(r) + int(g) + int(b)) / 3)})
			yy, cb, cr := color.RGBToYCbCr(r, g, b)
			ycbcr.Y[ycbcr.YOffset(x, y)] = yy
			ci := ycbcr.COffset(x, y)
			ycbcr.Cb[ci] = cb
			ycbcr.Cr[ci] = cr
		}
	}
	for _, tc := range []struct {
		name string
		img  image.Image
	}{
		{"RGBA", rgba},
		{"NRGBA", nrgba},
		{"Gray", gray},
		{"YCbCr", ycbcr},
	} {
		if got, want := pixelDigest(tc.img), pixelDigest(genericImage{tc.img}); got != want {
			t.Fatalf("%s pixelDigest fast path mismatch: got=%s want=%s", tc.name, got, want)
		}
		gr, gg, gb, gl := colorStats(tc.img)
		wr, wg, wb, wl := colorStats(genericImage{tc.img})
		if gr != wr || gg != wg || gb != wb {
			t.Fatalf("%s colorStats mean fast path mismatch: got=(%d,%d,%d) want=(%d,%d,%d)", tc.name, gr, gg, gb, wr, wg, wb)
		}
		if len(gl) != layoutLen || len(wl) != layoutLen {
			t.Fatalf("%s colorStats layout len = %d/%d, want %d", tc.name, len(gl), len(wl), layoutLen)
		}
		for i := range gl {
			if d := int(gl[i]) - int(wl[i]); d < -1 || d > 1 {
				t.Fatalf("%s colorStats layout[%d] fast=%d generic=%d", tc.name, i, gl[i], wl[i])
			}
		}
	}
}

func BenchmarkPixelDigest2048(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 2048, 2048))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pixelDigest(img)
	}
}

// shapeOnWhite 画白底上居中的一块带明暗的色块，模拟白底商品主图。
func shapeOnWhite(w, h int, c color.RGBA, circle bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			in := (fx > 0.3 && fx < 0.7 && fy > 0.25 && fy < 0.85) || (fy > 0.25 && fy < 0.45 && fx > 0.15 && fx < 0.85)
			if circle {
				dx, dy := fx-0.5, fy-0.55
				in = dx*dx+dy*dy < 0.09
			}
			if !in {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
				continue
			}
			k := 0.8 + 0.2*fy
			img.SetRGBA(x, y, color.RGBA{R: uint8(float64(c.R) * k), G: uint8(float64(c.G) * k), B: uint8(float64(c.B) * k), A: 255})
		}
	}
	return img
}

// TestColorVariantsAreNotDuplicates 是回归测试：pHash 只看灰度，白底上同一款式的红色和蓝色
// 只差 2 位，严格档都会判成同一张；色块布局要把它们分开。
func TestColorVariantsAreNotDuplicates(t *testing.T) {
	red := HashImage(shapeOnWhite(300, 400, color.RGBA{R: 200, G: 30, B: 30, A: 255}, false))
	blue := HashImage(shapeOnWhite(300, 400, color.RGBA{R: 30, G: 60, B: 200, A: 255}, false))
	if d := Hamming(red.Hash, blue.Hash); d > 6 {
		t.Fatalf("前提不成立：红蓝两款 pHash 差 %d 位，本该很近", d)
	}
	if Similar(red, blue, Options{MaxDistance: 12}) {
		t.Fatal("同款不同色不该判重复")
	}
	if got := len(GroupInto([]Signature{red, blue}, Options{MaxDistance: 12})); got != 0 {
		t.Fatalf("同款不同色分出 %d 组, want 0", got)
	}
}

// TestLayoutKeepsBrightnessShiftedAndResizedCopy 是布局比较不能误伤的场景：
// 同一张图整体压暗一半、缩小一半，照样判成重复。
func TestLayoutKeepsBrightnessShiftedAndResizedCopy(t *testing.T) {
	src := shapeOnWhite(400, 400, color.RGBA{R: 40, G: 90, B: 210, A: 255}, true)
	dark := image.NewRGBA(src.Bounds())
	for i := range src.Pix {
		dark.Pix[i] = src.Pix[i]
		if i%4 != 3 {
			dark.Pix[i] = src.Pix[i] / 2
		}
	}
	small := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			small.Set(x, y, src.At(2*x, 2*y))
		}
	}
	orig := HashImage(src)
	for name, img := range map[string]image.Image{"压暗": dark, "缩小": small} {
		sig := HashImage(img)
		if !Similar(orig, sig, Options{MaxDistance: 6}) {
			t.Fatalf("%s后的同一张图没判成重复：pHash 差 %d 位", name, Hamming(orig.Hash, sig.Hash))
		}
	}
}

// TestPixelDigestIncludesSize 同色纯色图换个宽高，像素字节一样，摘要也必须不同。
func TestPixelDigestIncludesSize(t *testing.T) {
	tall := image.NewGray(image.Rect(0, 0, 100, 200))
	wide := image.NewGray(image.Rect(0, 0, 200, 100))
	if pixelDigest(tall) == pixelDigest(wide) {
		t.Fatal("100×200 和 200×100 的纯色图像素摘要相同")
	}
}

// sceneImage 画一张铺满随机色块的「场景」，seed 不同就是不同的场景。
func sceneImage(w, h int, seed uint64) *image.RGBA {
	rng := rand.New(rand.NewPCG(seed, 1))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{R: 200, G: 200, B: 190, A: 255}}, image.Point{}, draw.Src)
	for i := 0; i < 220; i++ {
		x, y := rng.IntN(w), rng.IntN(h)
		c := color.RGBA{R: uint8(rng.IntN(256)), G: uint8(rng.IntN(256)), B: uint8(rng.IntN(256)), A: 255}
		draw.Draw(img, image.Rect(x, y, x+8+rng.IntN(w/6), y+8+rng.IntN(h/6)), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	return img
}

// reshoot 从场景里截一块再缩放到 outW 宽，模拟换远近、换取景重拍。
func reshoot(src image.Image, r image.Rectangle, outW int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, outW, outW*r.Dy()/r.Dx()))
	xdraw.BiLinear.Scale(out, out.Bounds(), src, r, xdraw.Src, nil)
	return out
}

func sceneSigOf(img image.Image) Signature {
	sig := HashImage(img)
	sig.scene = sceneFeatures(img)
	return sig
}

// TestSceneMatchesReshotScene 是用户反馈的场景：同一处换远近和取景重拍，pHash 差 20 多位，
// 宽松档认不出；同场景档要认出来，但不同场景、同模板换主体、换配色都不能并。
func TestSceneMatchesReshotScene(t *testing.T) {
	base := sceneImage(900, 1200, 1)
	orig := sceneSigOf(base)
	loose := Options{MaxDistance: 12}
	scene := Options{MaxDistance: 12, Scene: true}
	for name, img := range map[string]image.Image{
		"拉近": reshoot(base, image.Rect(120, 150, 840, 1110), 900),
		"偏下": reshoot(base, image.Rect(0, 200, 700, 1133), 600),
	} {
		shot := sceneSigOf(img)
		if Similar(orig, shot, loose) {
			t.Fatalf("前提不成立：%s的重拍宽松档就能认出（pHash 差 %d 位）", name, Hamming(orig.Hash, shot.Hash))
		}
		if !Similar(orig, shot, scene) {
			t.Fatalf("%s的重拍在同场景档没认出：%+v", name, sceneScore(orig.scene, shot.scene))
		}
	}

	if other := sceneSigOf(sceneImage(900, 1200, 2)); Similar(orig, other, scene) {
		t.Fatal("两个不同的场景被判成同一场景")
	}

	// 同一圈背景配不同主体，角点大多落在相同的背景上。
	tplA, tplB := sceneImage(900, 1200, 3), sceneImage(900, 1200, 3)
	draw.Draw(tplA, image.Rect(250, 330, 650, 870), sceneImage(400, 540, 4), image.Point{}, draw.Src)
	draw.Draw(tplB, image.Rect(250, 330, 650, 870), sceneImage(400, 540, 5), image.Point{}, draw.Src)
	if Similar(sceneSigOf(tplA), sceneSigOf(tplB), scene) {
		t.Fatal("同一背景模板配不同主体被判成同一场景")
	}

	// 红蓝通道互换：轮廓一模一样，颜色全变了。
	swapped := image.NewRGBA(base.Bounds())
	for i := 0; i < len(base.Pix); i += 4 {
		swapped.Pix[i], swapped.Pix[i+1], swapped.Pix[i+2], swapped.Pix[i+3] = base.Pix[i+2], base.Pix[i+1], base.Pix[i], 255
	}
	if Similar(orig, sceneSigOf(swapped), scene) {
		t.Fatal("换了配色的同一构图被判成同一场景")
	}
}

// TestRunSceneGroupsReshots 走一遍 Run：同场景档把重拍并成一组，宽松档不并，分完组丢掉角点。
func TestRunSceneGroupsReshots(t *testing.T) {
	dir := t.TempDir()
	base := sceneImage(900, 1200, 7)
	paths := []string{filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png"), filepath.Join(dir, "c.png")}
	// 重拍那张分辨率小一些，保留的应是原图。
	for i, img := range []image.Image{base, reshoot(base, image.Rect(120, 150, 840, 1110), 600), sceneImage(900, 1200, 8)} {
		f, err := os.Create(paths[i])
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	rep, err := Run(paths, filepath.Join(dir, "loose"), Options{MaxDistance: 12}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Groups) != 0 {
		t.Fatalf("宽松档分出 %d 组, want 0", len(rep.Groups))
	}
	rep, err = Run(paths, filepath.Join(dir, "scene"), Options{MaxDistance: 12, Scene: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Groups) != 1 || len(rep.Groups[0].Dups) != 1 || rep.Unique != 2 {
		t.Fatalf("同场景档分组 = %+v, Unique = %d, want a、b 一组，c 单独", rep.Groups, rep.Unique)
	}
	if g := rep.Groups[0]; rep.Signatures[g.Keep].Path != paths[0] || rep.Signatures[g.Dups[0]].Path != paths[1] {
		t.Fatalf("保留 %s、重复 %s，want 保留原图 a、重复 b", rep.Signatures[g.Keep].Path, rep.Signatures[g.Dups[0]].Path)
	}
	for _, sig := range rep.Signatures {
		if sig.scene != nil {
			t.Fatalf("%s 分完组还留着角点", sig.Path)
		}
		if sig.visual != nil {
			t.Fatalf("%s 分完组还留着视觉指纹", sig.Path)
		}
	}
}

func TestVisualFeaturesFastPathsMatchGeneric(t *testing.T) {
	const w, h = 97, 83
	rgba := image.NewRGBA(image.Rect(3, 5, 3+w, 5+h))
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	gray := image.NewGray(image.Rect(0, 0, w, h))
	ycbcr := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8((x*7 + y*13) % 256)
			g := uint8((x*11 + y*5) % 256)
			b := uint8((x*3 + y*19) % 256)
			a := uint8(120 + (x+y)%136)
			rgba.SetRGBA(x+3, y+5, color.RGBA{R: r / 2, G: g / 2, B: b / 2, A: 200})
			nrgba.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
			gray.SetGray(x, y, color.Gray{Y: uint8((int(r) + int(g) + int(b)) / 3)})
			yy, cb, cr := color.RGBToYCbCr(r, g, b)
			ycbcr.Y[ycbcr.YOffset(x, y)] = yy
			ci := ycbcr.COffset(x, y)
			ycbcr.Cb[ci] = cb
			ycbcr.Cr[ci] = cr
		}
	}
	for _, tc := range []struct {
		name string
		img  image.Image
	}{
		{"RGBA", rgba},
		{"NRGBA", nrgba},
		{"Gray", gray},
		{"YCbCr", ycbcr},
	} {
		var fastBuf, slowBuf [visualSampleSide * visualSampleSide * 3]uint8
		sampleRGB48(tc.img, &fastBuf)
		sampleRGB48(genericImage{tc.img}, &slowBuf)
		if fastBuf != slowBuf {
			t.Fatalf("%s sampleRGB48 fast path mismatch", tc.name)
		}
		fastSig := visualFeatures(tc.img)
		slowSig := visualFeatures(genericImage{tc.img})
		if !reflect.DeepEqual(fastSig, slowSig) {
			t.Fatalf("%s visualFeatures fast path mismatch", tc.name)
		}
	}
	if got := visualFeatures(image.NewRGBA(image.Rect(0, 0, 12, 64))); got != nil {
		t.Fatalf("too-small image should return nil visualFeatures, got %+v", got)
	}
}

// vaseFlowerImage 画一幅带背景窗光、花瓶和花朵的合成构图，seed 控制花瓣位置与明暗纹理扰动，模拟 AI 裂变变体。
func vaseFlowerImage(w, h int, variant int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	shiftX := float64(variant) * 0.025
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			// 暖米色背景 + 左侧略暗、右侧窗光
			bg := 208.0 + 30.0*fx - 18.0*fy
			if variant != 0 {
				bg += 14.0*math.Sin(fx*10.0+float64(variant)) - 10.0*fy
			}
			r, g, b := bg, bg-10, bg-28

			// 底部深橄榄花瓶
			dxV := (fx - (0.50 + shiftX*0.3)) / 0.14
			dyV := (fy - 0.78) / 0.20
			if dxV*dxV+dyV*dyV < 1.0 {
				sh := 0.75 + 0.25*math.Sin(fx*40)
				r, g, b = 88*sh, 78*sh, 46*sh
			}

			// 中下部深绿枝叶
			dxL := (fx - (0.50 + shiftX*0.4)) / 0.26
			dyL := (fy - 0.48) / 0.18
			if dxL*dxL+dyL*dyL < 1.0 {
				r, g, b = 62, 84, 42
			}

			// 上中部橙黄花朵群（不同 variant 微调花朵位置与数量，造成 pHash 显著变化但构图配色一致）
			blossoms := [][3]float64{
				{0.34 + shiftX, 0.28, 0.085},
				{0.48 - shiftX*0.5, 0.20 + float64(variant)*0.015, 0.095},
				{0.64 + shiftX*0.5, 0.29, 0.085},
				{0.42 + shiftX*0.7, 0.38, 0.080},
				{0.58 - shiftX*0.7, 0.37, 0.082},
			}
			for k, c := range blossoms {
				dx := fx - c[0]
				dy := fy - c[1]
				if dx*dx+dy*dy < c[2]*c[2] {
					tone := 1.0 - 0.12*float64((k+variant)%3)
					r, g, b = 238*tone, 146*tone, 52*tone
				}
			}

			clamp := func(v float64) uint8 {
				return uint8(max(0, min(255, int(math.Round(v)))))
			}
			img.SetRGBA(x, y, color.RGBA{R: clamp(r), G: clamp(g), B: clamp(b), A: 255})
		}
	}
	return img
}

func mirrorHorizontal(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetRGBA(w-1-x, y, src.RGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func TestVisualMatchDetectsAIVariantsAndMirrors(t *testing.T) {
	origImg := vaseFlowerImage(240, 240, 0)
	varImg := vaseFlowerImage(240, 240, 1)
	mirImg := mirrorHorizontal(origImg)
	cropImg := reshoot(origImg, image.Rect(12, 12, 228, 228), 220)

	orig := HashImage(origImg)
	variant := HashImage(varImg)
	mirrored := HashImage(mirImg)
	cropped := HashImage(cropImg)

	// 宽松档（只靠 pHash+8x8 布局）放行结构微调与水平镜像，只清理同图
	loose := Options{MaxDistance: 6}
	if Similar(orig, mirrored, loose) {
		t.Fatal("前提不成立：水平镜像在仅同图档不应匹配")
	}

	balanced := Options{MaxDistance: 12, Visual: VisualBalanced}
	strict := Options{MaxDistance: 12, Visual: VisualStrict}

	if !Similar(orig, mirrored, balanced) || !Similar(mirrored, orig, balanced) {
		t.Fatal("均衡档应双向识别水平镜像变体")
	}
	if !Similar(orig, cropped, balanced) || !Similar(cropped, orig, balanced) {
		t.Fatal("均衡档应双向识别轻微裁剪变体")
	}
	if !Similar(orig, variant, strict) || !Similar(variant, orig, strict) {
		t.Fatalf("严格档应无需角点即双向识别同构图重绘变体（pHash 差 %d 位）", Hamming(orig.Hash, variant.Hash))
	}
}

func TestVisualMatchRejectsAdversarialNegatives(t *testing.T) {
	balanced := Options{MaxDistance: 12, Visual: VisualBalanced}
	strict := Options{MaxDistance: 12, Visual: VisualStrict}
	scene := Options{MaxDistance: 12, Visual: VisualStrict, Scene: true}

	red := HashImage(shapeOnWhite(300, 400, color.RGBA{R: 200, G: 30, B: 30, A: 255}, false))
	blue := HashImage(shapeOnWhite(300, 400, color.RGBA{R: 30, G: 60, B: 200, A: 255}, false))
	for _, opts := range []Options{balanced, strict, scene} {
		if Similar(red, blue, opts) {
			t.Fatalf("同款不同色在 %+v 下不应判重复", opts)
		}
	}

	base := sceneImage(450, 600, 1)
	other := sceneImage(450, 600, 2)
	if Similar(HashImage(base), HashImage(other), scene) {
		t.Fatal("不同随机场景不应判重复")
	}

	// 同背景框架配不同中心主体
	tplA, tplB := sceneImage(450, 600, 3), sceneImage(450, 600, 3)
	draw.Draw(tplA, image.Rect(125, 165, 325, 435), sceneImage(200, 270, 4), image.Point{}, draw.Src)
	draw.Draw(tplB, image.Rect(125, 165, 325, 435), sceneImage(200, 270, 5), image.Point{}, draw.Src)
	if Similar(HashImage(tplA), HashImage(tplB), scene) {
		t.Fatal("同框不同主体不应判重复")
	}

	// 红蓝通道互换
	swapped := image.NewRGBA(base.Bounds())
	for i := 0; i < len(base.Pix); i += 4 {
		swapped.Pix[i], swapped.Pix[i+1], swapped.Pix[i+2], swapped.Pix[i+3] = base.Pix[i+2], base.Pix[i+1], base.Pix[i], 255
	}
	if Similar(HashImage(base), HashImage(swapped), scene) {
		t.Fatal("红蓝互换构图不应判重复")
	}

	// 纯白 vs 纯黑、极端宽高比
	white := HashImage(image.NewRGBA(image.Rect(0, 0, 200, 200)))
	black := HashImage(shapeOnWhite(200, 200, color.RGBA{R: 255, G: 255, B: 255, A: 255}, false))
	if Similar(white, black, scene) {
		t.Fatal("纯黑图与白底图不应判重复")
	}
	// 拉伸后的 1:2 与 2:1 图只测试 visualMatch 的宽高比保护（绕过拉伸不变的 pHash）
	tall := HashImage(vaseFlowerImage(200, 400, 0))
	wide := HashImage(vaseFlowerImage(400, 200, 0))
	if Similar(tall, wide, Options{MaxDistance: 0, Visual: VisualStrict, Scene: true}) {
		t.Fatal("宽高比差异过大（1:2 vs 2:1）不应通过视觉近似匹配")
	}
}

func TestGroupIntoMedoidPreventsFragmentationAndChaining(t *testing.T) {
	// 中心图(index=0, Bytes=100) 与 4 张单比特变体都差 1 位；其中 index=1 文件最大(Bytes=500)但与 index=2..4 差 2 位。
	// 旧的按 Bytes 降序星心会把 index=1 选作保留并拆散其余节点；Medoid 应聚成 1 组并仍保留最大文件的 index=1。
	sigs := []Signature{
		{Path: "/x/center.png", Width: 800, Height: 800, Bytes: 100, Pixels: "c", Hash: 0b0000},
		{Path: "/x/edge_big.png", Width: 800, Height: 800, Bytes: 500, Pixels: "e1", Hash: 0b0001},
		{Path: "/x/edge2.png", Width: 800, Height: 800, Bytes: 120, Pixels: "e2", Hash: 0b0010},
		{Path: "/x/edge3.png", Width: 800, Height: 800, Bytes: 110, Pixels: "e3", Hash: 0b0100},
		{Path: "/x/edge4.png", Width: 800, Height: 800, Bytes: 105, Pixels: "e4", Hash: 0b1000},
	}
	groups := GroupInto(sigs, Options{MaxDistance: 1, Visual: VisualBalanced})
	if len(groups) != 1 {
		t.Fatalf("Medoid 分组数 = %d, want 1: %+v", len(groups), groups)
	}
	if groups[0].Keep != 1 || len(groups[0].Dups) != 4 {
		t.Fatalf("分组 = %+v, want 保留最大字节 index=1 且包含其余 4 张", groups[0])
	}

	// 验证不会传递塌缩：链路 A(0) - B(1) - C(3) - D(7) - E(15)，MaxDistance=1
	chain := []Signature{
		{Path: "/x/a.png", Width: 800, Height: 800, Bytes: 500, Pixels: "a", Hash: 0b0000},
		{Path: "/x/b.png", Width: 800, Height: 800, Bytes: 400, Pixels: "b", Hash: 0b0001},
		{Path: "/x/c.png", Width: 800, Height: 800, Bytes: 300, Pixels: "c", Hash: 0b0011},
		{Path: "/x/d.png", Width: 800, Height: 800, Bytes: 200, Pixels: "d", Hash: 0b0111},
		{Path: "/x/e.png", Width: 800, Height: 800, Bytes: 100, Pixels: "e", Hash: 0b1111},
	}
	chainGroups := GroupInto(chain, Options{MaxDistance: 1, Visual: VisualBalanced})
	if len(chainGroups) < 2 {
		t.Fatalf("链路不应传递塌缩成 1 组: %+v", chainGroups)
	}
}
