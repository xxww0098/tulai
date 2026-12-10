package tasks

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeNoisyPNG(t *testing.T, dir, name string, w, h int, seed uint64) (string, []byte) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewPCG(seed, 19))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			v := rnd.Uint32()
			img.Pix[off+x*4+0] = byte(v)
			img.Pix[off+x*4+1] = byte(v >> 8)
			img.Pix[off+x*4+2] = byte(v >> 16)
			img.Pix[off+x*4+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, buf.Bytes()
}

func makeExifOrientationAPP1(orientation uint16, bigEndian bool) []byte {
	var order binary.ByteOrder = binary.LittleEndian
	endianTag := "II"
	if bigEndian {
		order = binary.BigEndian
		endianTag = "MM"
	}
	tiff := make([]byte, 8+2+12+4)
	copy(tiff[0:2], endianTag)
	order.PutUint16(tiff[2:4], 42)
	order.PutUint32(tiff[4:8], 8)
	order.PutUint16(tiff[8:10], 1)
	entry := tiff[10:22]
	order.PutUint16(entry[0:2], 0x0112)
	order.PutUint16(entry[2:4], 3)
	order.PutUint32(entry[4:8], 1)
	order.PutUint16(entry[8:10], orientation)

	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 4+len(payload))
	seg[0] = 0xff
	seg[1] = 0xe1
	binary.BigEndian.PutUint16(seg[2:4], uint16(2+len(payload)))
	copy(seg[4:], payload)
	return seg
}

func TestPrepareFissionUploadsCompressesOversizedAndPreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	oversizedPNG, oversizedOrig := writeNoisyPNG(t, dir, "mother_big.png", 2400, 1800, 1)
	largeSmallDimPNG, largeSmallDimOrig := writeNoisyPNG(t, dir, "mother_dense.png", 1600, 1200, 2)
	if len(largeSmallDimOrig) <= fissionUploadMaxOtherBytes {
		t.Fatalf("fixture should exceed %d bytes, got %d", fissionUploadMaxOtherBytes, len(largeSmallDimOrig))
	}

	smallImg := image.NewRGBA(image.Rect(0, 0, 512, 512))
	var smallJPGBuf, smallPNGBuf bytes.Buffer
	if err := jpeg.Encode(&smallJPGBuf, smallImg, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&smallPNGBuf, smallImg); err != nil {
		t.Fatal(err)
	}
	smallJPG := filepath.Join(dir, "small.jpg")
	smallPNG := filepath.Join(dir, "small.png")
	if err := os.WriteFile(smallJPG, smallJPGBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(smallPNG, smallPNGBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	task := &Task{
		Index:  1,
		Images: []string{oversizedPNG, largeSmallDimPNG, smallJPG, smallPNG},
	}
	files, cleanup, err := prepareFissionUploads(task)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		cleanup()
		t.Fatalf("prepared len = %d, want 4", len(files))
	}

	// Oversized PNG -> <= 2048px JPEG, smaller than original.
	if files[0] == oversizedPNG || filepath.Ext(files[0]) != ".jpg" {
		cleanup()
		t.Fatalf("oversized PNG not compressed to temp jpeg: %s", files[0])
	}
	comp0, err := os.ReadFile(files[0])
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	cfg0, fmt0, err := image.DecodeConfig(bytes.NewReader(comp0))
	if err != nil || fmt0 != "jpeg" || cfg0.Width != 2048 || cfg0.Height != 1536 || len(comp0) >= len(oversizedOrig) {
		cleanup()
		t.Fatalf("compressed oversized PNG = (%v, %s, %d bytes), orig %d bytes, err=%v", cfg0, fmt0, len(comp0), len(oversizedOrig), err)
	}

	// <= 2048px but > 512 KiB PNG -> same dimensions JPEG, smaller than original.
	if files[1] == largeSmallDimPNG || filepath.Ext(files[1]) != ".jpg" {
		cleanup()
		t.Fatalf("dense PNG not compressed to temp jpeg: %s", files[1])
	}
	comp1, err := os.ReadFile(files[1])
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	cfg1, fmt1, err := image.DecodeConfig(bytes.NewReader(comp1))
	if err != nil || fmt1 != "jpeg" || cfg1.Width != 1600 || cfg1.Height != 1200 || len(comp1) >= len(largeSmallDimOrig) {
		cleanup()
		t.Fatalf("compressed dense PNG = (%v, %s, %d bytes), orig %d bytes, err=%v", cfg1, fmt1, len(comp1), len(largeSmallDimOrig), err)
	}

	// Small JPEG & small PNG stay untouched.
	if files[2] != smallJPG || files[3] != smallPNG {
		cleanup()
		t.Fatalf("small files unexpectedly rewritten: %v", files[2:])
	}

	tempDir0 := filepath.Dir(files[0])
	tempDir1 := filepath.Dir(files[1])
	cleanup()

	if _, err := os.Stat(tempDir0); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp dir 0 not cleaned up: %v", err)
	}
	if _, err := os.Stat(tempDir1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp dir 1 not cleaned up: %v", err)
	}
	if got0, err := os.ReadFile(oversizedPNG); err != nil || !bytes.Equal(got0, oversizedOrig) {
		t.Fatalf("original oversized PNG changed: err=%v", err)
	}
	if got1, err := os.ReadFile(largeSmallDimPNG); err != nil || !bytes.Equal(got1, largeSmallDimOrig) {
		t.Fatalf("original dense PNG changed: err=%v", err)
	}
}

func TestPrepareFissionUploadsFlattensTransparentPNGToWhite(t *testing.T) {
	dir := t.TempDir()
	const w, h = 2200, 2200
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewPCG(77, 99))
	for y := 200; y < h-200; y++ {
		off := y * img.Stride
		for x := 200; x < w-200; x++ {
			v := rnd.Uint32()
			img.Pix[off+x*4+0] = byte(v % 24)
			img.Pix[off+x*4+1] = byte((v >> 8) % 24)
			img.Pix[off+x*4+2] = byte((v >> 16) % 24)
			img.Pix[off+x*4+3] = 255
		}
	}
	var raw bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(dir, "transparent_art.png")
	if err := os.WriteFile(srcPath, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	files, cleanup, err := prepareFissionUploads(&Task{Index: 2, Images: []string{srcPath}})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if files[0] == srcPath {
		t.Fatalf("transparent oversized PNG was not compressed")
	}
	compBytes, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(compBytes))
	if err != nil {
		t.Fatal(err)
	}
	corner := color.RGBAModel.Convert(decoded.At(10, 10)).(color.RGBA)
	if corner.R < 245 || corner.G < 245 || corner.B < 245 {
		t.Fatalf("transparent corner should flatten to white, got %+v", corner)
	}
	center := color.RGBAModel.Convert(decoded.At(decoded.Bounds().Dx()/2, decoded.Bounds().Dy()/2)).(color.RGBA)
	if center.R > 60 || center.G > 60 || center.B > 60 {
		t.Fatalf("opaque dark center altered unexpectedly: %+v", center)
	}
}

func TestPrepareFissionUploadsRespectsExifOrientation(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 2200, 1600))
	rnd := rand.New(rand.NewPCG(13, 37))
	for y := 0; y < 1600; y++ {
		off := y * img.Stride
		for x := 0; x < 2200; x++ {
			v := rnd.Uint32()
			img.Pix[off+x*4+0] = byte(v)
			img.Pix[off+x*4+1] = byte(v >> 8)
			img.Pix[off+x*4+2] = byte(v >> 16)
			img.Pix[off+x*4+3] = 255
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	base := jpgBuf.Bytes()
	if len(base) < 2 || base[0] != 0xff || base[1] != 0xd8 {
		t.Fatalf("unexpected jpeg header")
	}

	withOrient := func(orient uint16, bigEndian bool) []byte {
		var out bytes.Buffer
		out.Write(base[:2])
		out.Write(makeExifOrientationAPP1(orient, bigEndian))
		out.Write(base[2:])
		return out.Bytes()
	}

	rot6Path := filepath.Join(dir, "rotated.jpg")
	normPath := filepath.Join(dir, "normal.jpg")
	if err := os.WriteFile(rot6Path, withOrient(6, false), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(normPath, withOrient(1, true), 0o600); err != nil {
		t.Fatal(err)
	}

	files, cleanup, err := prepareFissionUploads(&Task{Index: 3, Images: []string{rot6Path, normPath}})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if files[0] != rot6Path {
		t.Fatalf("EXIF orientation=6 JPEG must be skipped untouched, got %s", files[0])
	}
	if files[1] == normPath || filepath.Ext(files[1]) != ".jpg" {
		t.Fatalf("EXIF orientation=1 oversized JPEG should be compressed, got %s", files[1])
	}
	comp, err := os.ReadFile(files[1])
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(comp))
	if err != nil || cfg.Width != 2048 || cfg.Height != 1489 {
		t.Fatalf("compressed normal JPEG size = %+v, err=%v", cfg, err)
	}
}

func TestSubmitFissionCompressesAttachmentAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	srcPath, origBytes := writeNoisyPNG(t, dir, "mother_submit.png", 2400, 1800, 5)
	uploadErr := errors.New("upload failed")

	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"upload error", uploadErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &Task{
				Index:    1,
				Platform: "Gemini",
				Images:   []string{srcPath},
			}
			var uploaded []string
			s := &inspectUploadStrategy{upload: func(paths []string) error {
				uploaded = slices.Clone(paths)
				if len(paths) != 1 {
					t.Fatalf("unexpected uploaded paths: %v", paths)
				}
				if paths[0] == srcPath || !strings.HasSuffix(paths[0], ".jpg") {
					t.Fatalf("expected compressed .jpg upload path, got %s", paths[0])
				}
				if _, err := os.Stat(paths[0]); err != nil {
					t.Fatalf("temp upload file missing during UploadFiles: %v", err)
				}
				return tc.err
			}}
			err := (&Engine{opts: Options{Fission: true}}).submitOnce(task, s, nil)
			if !errors.Is(err, tc.err) {
				t.Fatalf("submitOnce err = %v, want %v", err, tc.err)
			}
			if len(uploaded) != 1 || !slices.Equal(task.Images, []string{srcPath}) {
				t.Fatalf("task.Images mutated: %v, uploaded=%v", task.Images, uploaded)
			}
			if got, err := os.ReadFile(srcPath); err != nil || !bytes.Equal(got, origBytes) {
				t.Fatalf("original file changed: err=%v", err)
			}
			if _, err := os.Stat(filepath.Dir(uploaded[0])); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("temporary upload dir remains: %v", err)
			}
		})
	}
}
