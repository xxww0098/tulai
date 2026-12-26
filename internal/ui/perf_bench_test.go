package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/xxww0098/tulai/internal/imageedit"
	"github.com/xxww0098/tulai/internal/tasks"
)

func benchNoiseImage(w, h int, seed uint64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(seed, 0xabcdef))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			v := rng.Uint32()
			img.Pix[off+x*4] = uint8((x*255/max(1, w) + int(v&0x1f)) & 0xff)
			img.Pix[off+x*4+1] = uint8((y*255/max(1, h) + int((v>>8)&0x1f)) & 0xff)
			img.Pix[off+x*4+2] = uint8(v >> 16)
			img.Pix[off+x*4+3] = 255
		}
	}
	return img
}

func BenchmarkMediaThumbnailColdAndWarm(b *testing.B) {
	dir := b.TempDir()
	img := benchNoiseImage(2048, 2048, 1)
	pngPath := filepath.Join(dir, "big.png")
	jpgPath := filepath.Join(dir, "big.jpg")
	{
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(pngPath, buf.Bytes(), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	{
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(jpgPath, buf.Bytes(), 0o600); err != nil {
			b.Fatal(err)
		}
	}

	b.Run("PNG_Cold", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			b.StopTimer()
			app := NewApp(nil, nil, nil, b.TempDir())
			h := app.ensureMedia()
			u, _ := url.Parse(h.FileURL(pngPath))
			reqURI := u.RequestURI() + "&w=240"
			b.StartTimer()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI, nil))
			if rec.Code != http.StatusOK {
				b.Fatalf("status=%d", rec.Code)
			}
		}
	})

	b.Run("JPEG_Cold", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			b.StopTimer()
			app := NewApp(nil, nil, nil, b.TempDir())
			h := app.ensureMedia()
			u, _ := url.Parse(h.FileURL(jpgPath))
			reqURI := u.RequestURI() + "&w=240"
			b.StartTimer()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI, nil))
			if rec.Code != http.StatusOK {
				b.Fatalf("status=%d", rec.Code)
			}
		}
	})

	b.Run("Warm_MemoryLRU", func(b *testing.B) {
		app := NewApp(nil, nil, nil, dir)
		h := app.ensureMedia()
		u, _ := url.Parse(h.FileURL(jpgPath))
		reqURI := u.RequestURI() + "&w=240"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI, nil))
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI, nil))
			if rec.Code != http.StatusOK {
				b.Fatalf("status=%d", rec.Code)
			}
		}
	})

	b.Run("Warm_DiskCache", func(b *testing.B) {
		cacheRoot := b.TempDir()
		warmApp := NewApp(nil, nil, nil, cacheRoot)
		warmH := warmApp.ensureMedia()
		u, _ := url.Parse(warmH.FileURL(jpgPath))
		reqURI := u.RequestURI() + "&w=240"
		rec := httptest.NewRecorder()
		warmH.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI, nil))
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			b.StopTimer()
			// Fresh MediaHandler with empty in-memory LRU sharing the same disk cache root.
			coldMemApp := NewApp(nil, nil, nil, cacheRoot)
			h := coldMemApp.ensureMedia()
			u2, _ := url.Parse(h.FileURL(jpgPath))
			reqURI2 := u2.RequestURI() + "&w=240"
			b.StartTimer()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqURI2, nil))
			if rec.Code != http.StatusOK {
				b.Fatalf("status=%d", rec.Code)
			}
		}
	})
}

func BenchmarkBuildWorkbenchState1000(b *testing.B) {
	dir := b.TempDir()
	a := NewApp(nil, nil, nil, dir)
	a.statePage = pageWash
	const n = 1000
	a.sources = make([]sourceImage, n)
	a.queue = make([]tasks.Task, n)
	sample := filepath.Join(dir, "sample.png")
	_ = os.WriteFile(sample, []byte("x"), 0o600)
	for i := range n {
		p := filepath.Join(dir, fmt.Sprintf("img_%04d.png", i))
		_ = os.WriteFile(p, []byte("x"), 0o600)
		a.sources[i] = sourceImage{Path: p, Washed: true, WashOutput: sample}
		a.queue[i] = tasks.Task{
			Index:    i + 1,
			Platform: "豆包",
			Prompt:   "商业棚拍主图",
			Images:   []string{p},
			Results:  []string{sample},
			Status:   tasks.StatusSuccess,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = a.buildWorkbenchState()
	}
}

func BenchmarkEditRenderPreviewRepeated(b *testing.B) {
	dir := b.TempDir()
	img := benchNoiseImage(2048, 2048, 5)
	p := filepath.Join(dir, "preview.jpg")
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		b.Fatal(err)
	}
	a := NewApp(nil, nil, nil, dir)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for step := range 10 {
			a.edit.previewGen = step + 1
			a.editRenderPreview(p, imageedit.Options{
				Brightness: step * 2,
				Contrast:   10,
				Saturation: -5,
			}, step+1)
		}
	}
}

func BenchmarkRenameSortName2000(b *testing.B) {
	a := NewApp(nil, nil, nil, b.TempDir())
	a.fileRename.init()
	a.fileRename.sortBy = "名称升序"
	a.fileRename.items = make([]renameItem, 2000)
	rng := rand.New(rand.NewPCG(7, 13))
	prefixes := []string{"商品主图", "海报设计", "夏季新品", "白底图", "详情页", "场景展示"}
	for i := range a.fileRename.items {
		p := fmt.Sprintf("/tmp/%s_%d_%04d.png", prefixes[rng.IntN(len(prefixes))], rng.IntN(999), i)
		a.fileRename.items[i] = renameItem{path: p, draft: filepath.Base(p)}
	}
	base := append([]renameItem(nil), a.fileRename.items...)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		copy(a.fileRename.items, base)
		a.renameSort()
	}
}
