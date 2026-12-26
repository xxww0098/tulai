//go:build darwin

package imageedit

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeBatchVision(t *testing.T) {
	if testing.Short() {
		t.Skip("local Vision integration")
	}
	img := batchTestImage(1200, 680)
	if err := drawLayer(img, Layer{Kind: "text", Text: "图来 BATCH 123", Size: 75, Opacity: 100, X: .5, Y: .12, Color: "#000000"}, nil); err != nil {
		t.Fatal(err)
	}
	lines, err := recognizeText(img)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, line := range lines {
		text += line.text
	}
	if !strings.Contains(text, "123") || !strings.Contains(text, "图来") {
		t.Fatalf("missing OCR result: %q", text)
	}
	if _, err := detectPeople(img, false); err != nil {
		t.Fatal(err)
	}
	if _, err := detectPeople(img, true); err != nil {
		t.Fatal(err)
	}
	if _, err := foregroundMask(img); err != nil {
		t.Fatal(err)
	}
	if err := eraseDetected(img, []string{"text"}, false); err != nil {
		t.Fatal(err)
	}
	if remaining, err := recognizeText(img); err != nil || len(remaining) != 0 {
		t.Fatalf("automatic erase still contains text: %v, %v", remaining, err)
	}
	if err := eraseDetected(img, []string{"text"}, true); err != nil {
		t.Fatalf("no match should not block manual repairs: %v", err)
	}
}

func TestNativeBatchPortrait(t *testing.T) {
	if testing.Short() {
		t.Skip("local Vision integration")
	}
	img, err := Load(filterExample)
	if err != nil {
		t.Fatal(err)
	}
	faces, err := detectPeople(img, false)
	if err != nil || len(faces) != 1 || len(faces[0].features) < 4 {
		t.Fatalf("expected one face with landmarks: %v %v", faces, err)
	}
	f := faces[0]
	t.Logf("portrait features %+v", f)
	for name, pt := range f.features {
		if !(pt.x >= 0 && pt.x <= 1 && pt.y >= 0 && pt.y <= 1) {
			t.Fatalf("%s outside face: %+v", name, pt)
		}
	}
	before := append([]byte(nil), img.Pix...)
	if err = retouch(img, map[string]int{"skin:磨皮": 80, "skin:红润": 60, "eyes:亮眼": 25}); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, img.Pix) {
		t.Fatal("portrait retouch did not change pixels")
	}
	mask, err := foregroundMask(img)
	if err != nil {
		t.Fatal(err)
	}
	if ocClass("VNGenerateForegroundInstanceMaskRequest") != 0 && (mask == nil || mask.GrayAt(512, 512).Y <= 128 || mask.GrayAt(10, 10).Y >= 128) {
		t.Fatal("system segmentation did not separate the portrait")
	}
}
