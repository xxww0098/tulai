package browser

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/store"
)

func TestRemoveProfileDeletesOnlyItsOwnDirectory(t *testing.T) {
	root := t.TempDir()
	keep := store.Browser{Name: "账号1", Platform: "豆包"}
	drop := store.Browser{Name: "账号2", Platform: "千问"}
	keepDir := ProfileDir(root, keep.Name)
	dropDir := ProfileDir(root, drop.Name)
	drop.UserDataDir = dropDir
	if keepDir == dropDir {
		t.Fatal("two account names share one profile directory")
	}
	for _, dir := range []string{keepDir, dropDir} {
		if err := os.MkdirAll(filepath.Join(dir, "Default"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Local State"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveProfile(root, store.Browser{Name: "账号2", UserDataDir: outside}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Fatal("profile cleanup removed a directory outside the data root")
	}
	// The other app has no entry in this process's endpoint registry.
	release, err := kernel.ReserveProfile(dropDir)
	if err != nil {
		t.Fatal(err)
	}
	err = RemoveProfile(root, drop)
	release()
	if !errors.Is(err, kernel.ErrProfileInUse) {
		t.Fatalf("removed an occupied profile: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(dropDir, "Local State")); err != nil || string(body) != "x" {
		t.Fatalf("damaged an occupied profile: %q %v", body, err)
	}
	if err := RemoveProfile(root, drop); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dropDir); !os.IsNotExist(err) {
		t.Fatalf("removed profile still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(keepDir, "Local State")); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveProfileRefusesRootsSiblingTreesAndLinks(t *testing.T) {
	root := t.TempDir()
	dir := ProfileDir(root, "keep")
	other := filepath.Join(root, "settings")
	for _, name := range []string{filepath.Join(dir, "Default"), other} {
		if err := os.MkdirAll(name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	unsafe := []string{filepath.Dir(dir), filepath.Join(dir, "Default"), other}
	alias := ProfileDir(root, "alias")
	if err := os.Symlink(dir, alias); err == nil {
		unsafe = append(unsafe, alias)
	}
	for _, path := range unsafe {
		account := store.Browser{ID: 12, UserDataDir: path}
		if err := RemoveProfile(root, account); err == nil {
			t.Errorf("allowed unrelated profile path %q", path)
		}
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("removed %q: %v", path, err)
		}
	}
}
