package browser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/kernel"
)

func TestOnlyManagedChromiumCanLaunch(t *testing.T) {
	dir := fakeLauncherRuntime(t)
	if _, ok := kernel.Installed(dir); !ok {
		t.Fatal("valid Chromium runtime was not detected")
	}
	// Even a complete runtime and its activation marker in the old location
	// must not satisfy the launcher's preflight.
	root := filepath.Join(dir, "runtime")
	if err := os.Rename(filepath.Join(root, "chromium"), filepath.Join(root, "fingerprint")); err != nil {
		t.Fatal(err)
	}
	if _, ok := kernel.Installed(dir); ok {
		t.Fatal("runtime found outside the managed Chromium directory")
	}
	if err := NewManagerWithConfig(dir).CheckLauncher(t.Context()); err == nil {
		t.Fatal("missing Chromium kernel accepted")
	}
	if rel, err := AvailableRuntimeUpdate(t.Context(), dir); err != nil || rel != nil {
		t.Fatalf("no installed kernel should mean no online update, got %+v, %v", rel, err)
	}
}
