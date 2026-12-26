package imageedit

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"image"
	"image/color"
	"image/draw"
	"io"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
)

func batchTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fillNRGBA(img, color.NRGBA{250, 250, 250, 255})
	draw.Draw(img, image.Rect(w/4, h/4, 3*w/4, 3*h/4), image.NewUniform(color.NRGBA{24, 130, 212, 255}), image.Point{}, draw.Src)
	return img
}

func TestBatchLayerPlacementAndPreviewIsolation(t *testing.T) {
	img := batchTestImage(512, 384)
	pixels := bytes.Clone(img.Pix)
	mark := Layer{Kind: "text", Text: "TulAi", Color: "#ff0000", Size: 32, Opacity: 100, X: .7, Y: .7}
	opts := Options{Format: "png", Tools: &BatchTools{Layers: []Layer{mark}, Tuning: map[string]int{"exposure": 20, "hue4": 15}}}
	layout := make([]float64, 1)
	for range 2 {
		_, _, _, err := PreviewDecodedWithLayout(context.Background(), img, "png", opts, 1600, layout)
		if err != nil {
			t.Fatal(err)
		}
		stamp, err := layerStamp(mark, img.Rect.Dx()*mark.Size/100)
		if err != nil || layout[0] != float64(stamp.Rect.Dx())/float64(stamp.Rect.Dy()) {
			t.Fatalf("preview handle aspect does not match the rendered stamp: %v, %v", layout, err)
		}
		if !bytes.Equal(pixels, img.Pix) {
			t.Fatal("preview modified shared source")
		}
	}
	res, _, err := renderImage(context.Background(), img, "png", opts)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for y := range 384 {
		for x := range 512 {
			p := res.NRGBAAt(x, y)
			if p.R > 238 && p.G < 25 && p.B < 25 {
				if x < 245 || x > 470 || y < 184 || y > 350 {
					t.Fatal("wrong text position")
				}
				count++
			}
		}
	}
	if count < 100 || res.NRGBAAt(128, 180) == img.NRGBAAt(128, 180) {
		t.Fatal("text/effect missing")
	}
	mark.Angle = -34
	mark.Tile = true
	mark.Opacity = 50
	if err := drawLayer(img, mark, nil); err != nil || bytes.Equal(img.Pix, pixels) {
		t.Fatalf("tiled mark: %v", err)
	}
}

func TestBatchMatteEraseAndColor(t *testing.T) {
	img := batchTestImage(120, 100)
	img.SetNRGBA(60, 50, color.NRGBA{250, 250, 250, 255})
	tools := &BatchTools{Background: "transparent", Tolerance: 8}
	res, err := ProcessImage(context.Background(), img, "jpeg", Options{Tools: tools})
	if err != nil || res.Format != "png" {
		t.Fatalf("transparent output: %v", err)
	}
	got, _, err := LoadDecoded(res.Data)
	if err != nil || got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(60, 50).A != 255 {
		t.Fatal("lost enclosed white detail")
	}
	tools.Background = "#ef4050"
	tools.Erase = []Region{{.48, .47, .05, .06}}
	out, _, err := renderImage(context.Background(), img, "png", Options{Tools: tools})
	if err != nil || out.NRGBAAt(0, 0) != (color.NRGBA{239, 64, 80, 255}) || out.NRGBAAt(60, 50) != img.NRGBAAt(59, 50) {
		t.Fatalf("erase/background: %v", err)
	}
	for name := range filterStyles {
		out, _, err = renderImage(context.Background(), img, "png", Options{Tools: &BatchTools{Filter: name, Strength: 100}})
		if err != nil || bytes.Equal(out.Pix, img.Pix) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBatchCompressionAndDocumentEncoding(t *testing.T) {
	img := batchTestImage(500, 500)
	for i := range img.Pix {
		if i%4 < 3 {
			img.Pix[i] = uint8(i*179 + i/57)
		}
	}
	for _, format := range []string{"jpeg", "png", "bmp", "pdf"} {
		res, err := ProcessImage(context.Background(), img, "png", Options{Format: format, Tools: &BatchTools{Compress: "limit", TargetKB: 16}})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if len(res.Data) >= 16384 || res.Width > 500 || res.Height != res.Width {
			t.Fatalf("%s = %d bytes %dx%d", format, len(res.Data), res.Width, res.Height)
		}
		switch format {
		case "bmp":
			cfg, err := bmp.DecodeConfig(bytes.NewReader(res.Data))
			if err != nil || cfg.Width != res.Width {
				t.Fatal("invalid BMP")
			}
		case "pdf":
			if !bytes.HasPrefix(res.Data, []byte("%PDF-")) || !bytes.HasSuffix(res.Data, []byte("%%EOF\n")) {
				t.Fatal("invalid PDF")
			}
		}
	}
	for _, format := range []string{"docx", "xlsx"} {
		d, err := officeDocument(img, [][]string{{"图来 & 编辑", "=3+1"}, {"<test>"}}, format)
		if err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(d), int64(len(d)))
		if err != nil {
			t.Fatal(err)
		}
		hasText, hasImage := false, false
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(f.Name, ".png") {
				imageData, err := io.ReadAll(r)
				r.Close()
				if err != nil {
					t.Fatal(err)
				}
				kind, w, h, err := Info(imageData)
				if kind != "png" || w != 500 || h != 500 || err != nil {
					t.Fatalf("invalid document image %dx%d %s %v", w, h, kind, err)
				}
				hasImage = true
				continue
			}
			dec := xml.NewDecoder(r)
			for {
				tok, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s: %v", f.Name, err)
				}
				if ch, ok := tok.(xml.CharData); ok && strings.Contains(string(ch), "图来 & 编辑") {
					hasText = true
				}
			}
			r.Close()
		}
		if !hasText || !hasImage {
			t.Fatal("missing editable content")
		}
	}
}

func TestBatchRejectsInvalidSettings(t *testing.T) {
	for _, tools := range []*BatchTools{{Compress: "limit"}, {Rename: true, Prefix: "../../dest"}, {Tuning: map[string]int{"contrast": 135}}, {Layers: []Layer{{Kind: "text", Size: -1}}}, {Erase: []Region{{.5, .5, 1, 1}}}} {
		if _, err := Normalize(Options{Tools: tools}); err == nil {
			t.Errorf("accepted %+v", tools)
		}
	}
	_, err := ProcessImage(context.Background(), batchTestImage(16, 16), "png", Options{ResizeWidth: 65535, ResizeHeight: 65535, ResizeMode: "fill"})
	if err == nil {
		t.Fatal("oversized resize allowed")
	}
}

func TestBatchTargetDimensionsOnMixedSources(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ w, h, rotate, tw, th int }{
		{400, 200, 0, 600, 400}, {80, 144, 90, 400, 600}, {1350, 900, 180, 600, 400},
	} {
		opts := Options{ResizeMode: "cover", ResizeWidth: 600, ResizeHeight: 400, Rotate: tc.rotate}
		img := batchTestImage(tc.w, tc.h)
		result, err := ProcessImage(ctx, img, "png", opts)
		if err != nil {
			t.Fatal(err)
		}
		if result.Width != tc.tw || result.Height != tc.th {
			t.Fatalf("source %+v: got %dx%d", tc, result.Width, result.Height)
		}
		preview, w, h, err := PreviewDecodedWithSize(ctx, img, "png", opts, 120)
		if err != nil {
			t.Fatal(err)
		}
		_, pw, ph, err := Info(preview)
		if err != nil || w != result.Width || h != result.Height || max(pw, ph) != 120 || pw*h != ph*w {
			t.Fatalf("preview %dx%d canvas %dx%d, result %dx%d (%v)", pw, ph, w, h, result.Width, result.Height, err)
		}
	}
	b, err := CropBounds(Options{CropHeight: 40, CropWidth: 40, CropLeft: Int(60), CropTop: Int(10), CropRefWidth: 100, CropRefHeight: 100}, 400, 200)
	if err != nil || b != image.Rect(280, 20, 360, 100) {
		t.Fatalf("relative crop %+v (%v)", b, err)
	}
	if _, err := CropBounds(Options{CropWidth: 401}, 400, 200); err == nil {
		t.Fatal("invalid legacy crop accepted")
	}
}

func TestBatchPreservesTransparencyAndPresetArtwork(t *testing.T) {
	img := batchTestImage(180, 220)
	img.SetNRGBA(0, 0, color.NRGBA{})
	before := bytes.Clone(img.Pix)
	preview, w, h, err := PreviewDecodedWithSize(context.Background(), img, "png", Options{}, 900)
	if err != nil {
		t.Fatal(err)
	}
	out, kind, err := LoadDecoded(preview)
	if err != nil || kind != "png" || out.NRGBAAt(0, 0).A != 0 || w != 180 || h != 220 {
		t.Fatalf("lost alpha %s %dx%d %v", kind, w, h, err)
	}
	ids, err := backdrops.ReadDir("backdrops")
	if err != nil || len(ids) < 10 {
		t.Fatal("missing backdrop artwork")
	}
	for _, entry := range ids {
		id := strings.TrimSuffix(entry.Name(), ".webp")
		tools := &BatchTools{Background: "preset", Backdrop: id}
		if err := tools.Validate(); err != nil {
			t.Fatal(err)
		}
		data, err := Backdrop(id)
		if err != nil {
			t.Fatal(err)
		}
		kind, w, h, err := Info(data)
		if err != nil || kind != "webp" || w != 1024 || h != 1024 {
			t.Errorf("preset %s %s %dx%d (%v)", id, kind, w, h, err)
		}
	}
	out, _, err = renderImage(context.Background(), img, "png", Options{Tools: &BatchTools{Background: "preset", Backdrop: "studio"}})
	if err != nil || out.NRGBAAt(0, 0).A != 255 || out.NRGBAAt(95, 102) != img.NRGBAAt(95, 102) || !bytes.Equal(img.Pix, before) {
		t.Fatalf("background did not preserve foreground or source %v", err)
	}
	for _, bad := range []BatchTools{{Background: "preset", Backdrop: "../samples/portrait"}, {Background: "image"}, {Background: "unknown"}, {AutoErase: []string{"unknown"}}} {
		if err := bad.Validate(); err == nil {
			t.Errorf("invalid tools accepted %+v", bad)
		}
	}
	sheet, err := FilterSheet(context.Background(), nil, []string{"自然", "黑白色"})
	if err != nil || sheet.Bounds().Dx() != 768 || sheet.NRGBAAt(64, 64) == sheet.NRGBAAt(192, 64) {
		t.Fatalf("missing filter sample %v", err)
	}
}
