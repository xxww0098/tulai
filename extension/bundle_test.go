package extbundle

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedFSExcludesTestsAndDocs(t *testing.T) {
	if RefuseJS() == "" || DoubaoRawJS() == "" || DoubaoPageJS() == "" || DoubaoSourceMapJS() == "" {
		t.Fatal("embedded helper scripts must be non-empty")
	}
	err := fs.WalkDir(packed, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, "_test.js") || strings.EqualFold(filepath.Base(p), "README.md") || strings.HasSuffix(p, ".go") {
			t.Errorf("embedded FS must not contain %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
