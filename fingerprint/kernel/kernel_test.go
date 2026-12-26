package kernel

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func offlineRelease(t *testing.T, version string) (Release, string) {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "offline.bin")
	exe := testExecutable(t)
	writeTestZip(t, archive, map[string]string{"browser/" + exe: "fixture executable", "browser/locales/en.pak": "english"})
	raw, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	return Release{Version: version, build: kernelBuild{
		File: "fixture.zip", SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), RelExe: exe,
	}}, archive
}

func TestActivationPreservesPreviousReleaseOnFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	writeTestRuntime(t, dir)
	before, ok := activeKernel(dir)
	if !ok {
		t.Fatal("missing initial browser")
	}
	candidate, archive := offlineRelease(t, "501.0.1.0")
	refused := errors.New("probe refused candidate")
	for _, tc := range []string{"checksum", "probe", "cancel", "below-minimum"} {
		t.Run(tc, func(t *testing.T) {
			release := candidate
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch tc {
			case "checksum":
				release.build.SHA256 = strings.Repeat("0", 64)
			case "below-minimum":
				release.Version = "1.0.0.0"
			}
			probed := false
			_, err := installKernel(ctx, dir, release, "", archive, nil, func(_ context.Context, rt Runtime) error {
				probed = true
				if active, ok := activeKernel(dir); !ok || active != before || rt.Executable == before.Executable {
					t.Fatalf("unverified browser became active: %+v", active)
				}
				if tc == "cancel" {
					cancel()
					return nil
				}
				return refused
			})
			if err == nil || (tc == "probe" && !errors.Is(err, refused)) || (tc == "cancel" && !errors.Is(err, context.Canceled)) {
				t.Fatalf("unexpected result %v", err)
			}
			if probed != (tc == "probe" || tc == "cancel") {
				t.Errorf("probed=%t", probed)
			}
			if active, ok := activeKernel(dir); !ok || active != before {
				t.Fatalf("lost previous release %+v", active)
			}
			if versions, err := os.ReadDir(filepath.Join(dir, "kernels", "versions")); err != nil || len(versions) != 1 {
				t.Fatalf("unpublished releases remain: %v, %v", versions, err)
			}
		})
	}
	if err := verifyArchive(t.Context(), archive, candidate.build.SHA256); err != nil {
		t.Fatalf("offline input was altered: %v", err)
	}
}

func TestConcurrentKernelActivationAndOlderPreview(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	writeTestRuntime(t, dir)
	previous, ok := activeKernel(dir)
	if !ok {
		t.Fatal("missing initial browser")
	}
	release, archive := offlineRelease(t, "502.0.0.3")
	var probes atomic.Int32
	probe := func(_ context.Context, candidate Runtime) error {
		probes.Add(1)
		raw, err := os.ReadFile(candidate.Executable)
		if err != nil || string(raw) != "fixture executable" {
			return fmt.Errorf("probe got %q, %v", raw, err)
		}
		return nil
	}
	result := make(chan error, 5)
	for range cap(result) {
		go func() {
			rt, err := installKernel(t.Context(), dir, release, "", archive, nil, probe)
			if err == nil && rt.Version != release.Version {
				err = fmt.Errorf("returned %v", rt)
			}
			result <- err
		}()
	}
	for range cap(result) {
		if err := <-result; err != nil {
			t.Error(err)
		}
	}
	active, ok := activeKernel(dir)
	if !ok || active.Version != release.Version || active.Executable == previous.Executable {
		t.Fatalf("incorrect activation: %+v", active)
	}
	if _, err := os.Stat(previous.Executable); err != nil {
		t.Fatalf("a running session lost its executable: %v", err)
	}
	release.Version = "502.0.0.2"
	got, err := installKernel(t.Context(), dir, release, "", "missing-archive", nil, probe)
	if err != nil || got != active || probes.Load() != 1 {
		t.Fatalf("outdated preview caused reinstallation: %+v, %v, probes=%d", got, err, probes.Load())
	}
}

func TestActivationRejectsInvalidMarkerAndSymlinks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	writeTestRuntime(t, dir)
	kernels := filepath.Join(dir, "kernels")
	marker := filepath.Join(kernels, "active.json")
	exe := testExecutable(t)
	prefix := "versions/" + Version() + "/"
	for _, item := range []activation{
		{"", prefix + exe}, {"1.0.0.0", prefix + exe}, {Version(), "versions/../" + prefix + exe},
		{Version(), "versions/./" + Version() + "/" + exe}, {Version(), prefix + "other"}, {Version(), strings.ReplaceAll(prefix+exe, "/", `\`)},
	} {
		if err := os.WriteFile(marker, []byte(fmt.Sprintf(`{"version":%q,"path":%q}`, item.Version, item.Path)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := activeKernel(dir); ok {
			t.Fatalf("accepted marker %+v", item)
		}
	}
	writeTestRuntime(t, dir)
	target := filepath.Join(kernels, "versions", Version())
	outside := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(target, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, target); err != nil {
		t.Skip(err)
	}
	if _, ok := activeKernel(dir); ok {
		t.Fatal("accepted directory symlink")
	}
}

func TestManagedKernelProbe(t *testing.T) {
	dir := os.Getenv("TULAI_FINGERPRINT_TEST_DATA")
	if testing.Short() || dir == "" {
		t.Skip("requires a dedicated test runtime")
	}
	rt, ok := Installed(dir)
	if !ok {
		t.Fatal("incomplete test runtime")
	}
	if err := writeDriver(rt.Dir); err != nil {
		t.Fatal(err)
	}
	if err := probeKernel(t.Context(), rt); err != nil {
		t.Fatal(err)
	}
	// Check a mismatched patch within the same major. The page UA only has the major.
	parts, _ := versionParts(rt.Version)
	rt.Version = fmt.Sprintf("%d.%d.%d.%d", parts[0], parts[1], parts[2], parts[3]+1)
	if err := probeKernel(t.Context(), rt); err == nil || !strings.Contains(err.Error(), rt.Version) {
		t.Fatalf("probe missed version mismatch: %v", err)
	}
}

func TestOfflineArchiveRejectsNonFilesAndInvalidSizesBeforeCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "download.bin")
	dest := filepath.Join(dir, "install.zip")
	check := func(source string) {
		t.Helper()
		if err := obtainArchive(t.Context(), dir, dest, source, "", Release{}, nil); err == nil {
			t.Fatalf("accepted invalid offline input %q", source)
		}
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created staging file for a rejected input: %v", err)
		}
	}
	check(dir)
	check(os.DevNull)
	check(filepath.Join(dir, "missing"))
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check(path)
	if err := os.Truncate(path, maxArchiveSize+1); err != nil {
		t.Fatal(err)
	}
	check(path)
}
