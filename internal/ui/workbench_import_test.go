package ui

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

func writeImportPNG(t *testing.T, path string, c color.NRGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, makeTestPNG(t, 8, 8, c), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExpandWorkbenchImagePathsIncludesNestedFolders(t *testing.T) {
	root := t.TempDir()
	top := filepath.Join(root, "top.png")
	nested := filepath.Join(root, "album", "nested.png")
	hidden := filepath.Join(root, ".skip", "hidden.png")
	writeImportPNG(t, top, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	writeImportPNG(t, nested, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	writeImportPNG(t, hidden, color.NRGBA{R: 70, G: 80, B: 90, A: 255})

	shallow := expandImagePaths([]string{root})
	if len(shallow) != 1 || shallow[0] != top {
		t.Fatalf("one-level expand = %v, want [%s]", shallow, top)
	}

	deep := expandWorkbenchImagePaths([]string{root})
	if len(deep) != 2 {
		t.Fatalf("nested expand = %v, want top and nested images", deep)
	}
	got := map[string]bool{}
	for _, p := range deep {
		got[p] = true
	}
	if !got[top] || !got[nested] {
		t.Fatalf("nested expand = %v, want %s and %s", deep, top, nested)
	}
	if got[hidden] {
		t.Fatalf("nested expand included hidden folder image %s", hidden)
	}
}

func TestWorkbenchFolderAndFileUnderSameParentSymlinkDeduplicate(t *testing.T) {
	target := t.TempDir()
	writeImportPNG(t, filepath.Join(target, "album", "sail.png"), color.NRGBA{R: 10, A: 255})
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	folder := filepath.Join(link, "album")
	file := filepath.Join(folder, "sail.png")
	if got := expandWorkbenchImagePaths([]string{folder, file}); len(got) != 1 || got[0] != file {
		t.Fatalf("folder and file via same alias = %v, want [%s]", got, file)
	}
}

func TestExpandWorkbenchImagePathsFollowsSelectedDirectorySymlink(t *testing.T) {
	target := t.TempDir()
	img := filepath.Join(target, "album", "linked.png")
	writeImportPNG(t, img, color.NRGBA{R: 1, G: 2, B: 3, A: 255})

	link := filepath.Join(t.TempDir(), "linked-folder")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}

	got := expandWorkbenchImagePaths([]string{link})
	want, err := filepath.EvalSymlinks(img)
	if err != nil {
		want = img
	}
	if len(got) != 1 || filepath.Clean(got[0]) != filepath.Clean(want) {
		t.Fatalf("symlink folder expand = %v, want [%s]", got, want)
	}
}

func newImportTestApp(t *testing.T) (*App, *stubDesktopHost, func()) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	bm := browser.NewManager()
	eng := tasks.NewEngine(st, bm, nil, dir)
	a := NewApp(st, bm, eng, dir)
	host := &stubDesktopHost{}
	a.BindHost(host)
	a.StartActor()
	return a, host, func() {
		a.StopActor()
		eng.Shutdown()
		_ = st.Close()
	}
}

func TestPickWorkbenchFolderImportsNestedImagesAfterCanceledCall(t *testing.T) {
	a, host, cleanup := newImportTestApp(t)
	defer cleanup()

	root := t.TempDir()
	nested := filepath.Join(root, "album", "nested.png")
	writeImportPNG(t, nested, color.NRGBA{R: 12, G: 34, B: 56, A: 255})
	host.pickDirs = []string{root}

	ctx, cancel := context.WithCancel(context.Background())
	host.onPick = cancel

	svc := &WorkbenchService{app: a}
	if err := svc.PickWorkbenchFolder(ctx); err != nil {
		t.Fatalf("PickWorkbenchFolder: %v", err)
	}

	wb := svc.GetWorkbenchState(context.Background())
	if wb.SourcesTotal != 1 || len(wb.Sources) != 1 || wb.Sources[0].Path != nested {
		t.Fatalf("imported sources = %+v total=%d, want nested image %s", wb.Sources, wb.SourcesTotal, nested)
	}
}

func TestPickWorkbenchFilesKeepsSelectionAfterCanceledCall(t *testing.T) {
	a, host, cleanup := newImportTestApp(t)
	defer cleanup()

	img := filepath.Join(t.TempDir(), "picked.png")
	writeImportPNG(t, img, color.NRGBA{R: 90, G: 80, B: 70, A: 255})
	host.pickFiles = []string{img}

	ctx, cancel := context.WithCancel(context.Background())
	host.onPick = cancel

	svc := &WorkbenchService{app: a}
	if err := svc.PickWorkbenchFiles(ctx); err != nil {
		t.Fatalf("PickWorkbenchFiles: %v", err)
	}

	wb := svc.GetWorkbenchState(context.Background())
	if wb.SourcesTotal != 1 || len(wb.Sources) != 1 || wb.Sources[0].Path != img {
		t.Fatalf("imported sources = %+v total=%d, want %s", wb.Sources, wb.SourcesTotal, img)
	}
}

func TestPickWorkbenchFolderToastsWhenNoImagesFound(t *testing.T) {
	a, host, cleanup := newImportTestApp(t)
	defer cleanup()

	empty := t.TempDir()
	host.pickDirs = []string{empty}

	svc := &WorkbenchService{app: a}
	if err := svc.PickWorkbenchFolder(context.Background()); err != nil {
		t.Fatalf("PickWorkbenchFolder: %v", err)
	}
	if a.toastText != "没有找到可导入的图片" {
		t.Fatalf("toast = %q, want empty-import error", a.toastText)
	}
	wb := svc.GetWorkbenchState(context.Background())
	if wb.SourcesTotal != 0 {
		t.Fatalf("empty folder imported %d sources", wb.SourcesTotal)
	}
}
