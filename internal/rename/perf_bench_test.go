package rename

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func benchCreateFiles(b *testing.B, count int) []string {
	b.Helper()
	dir := b.TempDir()
	paths := make([]string, count)
	for i := range count {
		p := filepath.Join(dir, fmt.Sprintf("商品主图_%04d_v1_raw.png", i+1))
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			b.Fatal(err)
		}
		paths[i] = p
	}
	return paths
}

func BenchmarkPreviewRegex2000(b *testing.B) {
	paths := benchCreateFiles(b, 2000)
	opts := Options{
		Mode: Replace,
		Replacements: []Replacement{
			{Find: `/_(\d{4})_v1/g`, With: "-$1-final"},
			{Find: `/raw$/i`, With: "clean"},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Preview(paths, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPreviewNumber2000(b *testing.B) {
	paths := benchCreateFiles(b, 2000)
	opts := Options{
		Mode: Number,
		Numbering: Numbering{
			Start:  1,
			Width:  4,
			Format: "阿拉伯数字",
			Prefix: "SKU_",
			Suffix: "_A",
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Preview(paths, opts); err != nil {
			b.Fatal(err)
		}
	}
}
