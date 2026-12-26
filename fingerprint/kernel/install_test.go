package kernel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestParseProgressLine(t *testing.T) {
	p, ok := parseProgressLine([]byte(`{"event":"progress","stage":"browser","done":123,"total":456}`))
	if !ok || p.Stage != StageBrowser || p.Done != 123 || p.Total != 456 || p.Text != stageText(StageBrowser) {
		t.Fatalf("progress = %+v ok=%v", p, ok)
	}
	p, ok = parseProgressLine([]byte(`{"event":"progress","stage":"browser","done":456,"total":456}`))
	if !ok || p.Text != stageText(StageUnpack) {
		t.Fatalf("completed progress = %+v ok=%v", p, ok)
	}
	for _, line := range []string{
		`{"downloaded":"/tmp/fingerprint.zip"}`,
		`{"event":"console","text":"hi"}`,
		"not json",
		"",
	} {
		if _, ok := parseProgressLine([]byte(line)); ok {
			t.Fatalf("parsed %q as progress", line)
		}
	}
}

func TestNativeLauncherErrorDistinguishesPolicyAndMissingModule(t *testing.T) {
	for _, msg := range []string{"An Application Control policy has blocked this file.", "应用程序控制策略已阻止此文件。"} {
		if err := launcherComponentError("playwright-core", errors.New(msg)); !errors.Is(err, errApplicationControl) || !strings.Contains(err.Error(), "playwright-core") {
			t.Fatalf("policy reason lost: %v", err)
		}
	}
	err := launcherComponentError("playwright-core", errors.New("Cannot find module"))
	if errors.Is(err, errApplicationControl) || !strings.Contains(err.Error(), "Cannot find module") {
		t.Fatalf("missing module reported as policy: %v", err)
	}
}

func TestProgressReaderReportsBytes(t *testing.T) {
	var calls [][2]int64
	reader := &progressReader{
		r:      strings.NewReader(strings.Repeat("x", 4096)),
		total:  4096,
		report: func(done, total int64) { calls = append(calls, [2]int64{done, total}) },
	}
	if _, err := io.ReadAll(reader); err != nil {
		t.Fatal(err)
	}
	last := calls[len(calls)-1]
	if last[0] != 4096 || last[1] != 4096 {
		t.Fatalf("last report = %v, calls=%v", last, calls)
	}
}

func TestConcurrentDriverRefreshUsesUniqueStagingFiles(t *testing.T) {
	dir := t.TempDir()
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if err := writeDriver(dir); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(bridgeScripts)+2 {
		t.Fatalf("unfinished driver refresh: %v %v", entries, err)
	}
	for _, entry := range entries {
		want, _ := driver.ReadFile("driver/" + entry.Name())
		got, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil || string(got) != string(want) {
			t.Fatalf("partial %s: %v", entry.Name(), err)
		}
	}
}

func TestNodeArchiveCannotEscapeOrInstallLinks(t *testing.T) {
	for _, name := range []string{"node/../../outside", "node/../outside", `node\..\outside`, "node//absolute"} {
		if _, err := archivePath(t.TempDir(), name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	for _, tc := range []struct {
		name string
		mode os.FileMode
		fail bool
	}{{"node/bin/node", 0755, false}, {"node/../../escape", 0755, true}, {"node/bin/node", os.ModeSymlink | 0755, true}} {
		t.Run(tc.name+tc.mode.String(), func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "node.zip")
			f, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			header := &zip.FileHeader{Name: tc.name}
			header.SetMode(tc.mode)
			w, err := z.CreateHeader(header)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte("node"))
			_ = z.Close()
			_ = f.Close()
			root := t.TempDir()
			err = extractNode(archive, root)
			if (err != nil) != tc.fail {
				t.Fatalf("extract err=%v", err)
			}
			if !tc.fail {
				if b, err := os.ReadFile(filepath.Join(root, "bin", "node")); err != nil || string(b) != "node" {
					t.Fatalf("extraction %s %v", b, err)
				}
			}
		})
	}
}

func TestNodeArtifactsMatchPlatform(t *testing.T) {
	for platform, file := range map[string]string{
		"darwin/arm64":  "node-v24.22.2-darwin-arm64.tar.gz",
		"darwin/amd64":  "node-v24.22.2-darwin-x64.tar.gz",
		"windows/amd64": "node-v24.22.2-win-x64.zip",
		"linux/amd64":   "node-v24.22.2-linux-x64.tar.gz",
		"linux/arm64":   "node-v24.22.2-linux-arm64.tar.gz",
	} {
		artifact, ok := nodeArtifacts[platform]
		if !ok || artifact.File != file || len(artifact.SHA256) != 64 {
			t.Errorf("%s: %+v", platform, artifact)
		}
	}
	if Supported("windows", "arm64") {
		t.Fatal("Windows ARM64 has no managed Chromium browser")
	}
	if Supported("darwin", "amd64") {
		t.Fatal("macOS Intel has no managed Chromium browser")
	}
}

func testExecutable(t *testing.T) string {
	t.Helper()
	build, ok := pinnedBuilds[currentPlatform]
	if !ok {
		t.Skip("no managed build for " + currentPlatform)
	}
	return build.RelExe
}

func writeTestRuntime(t *testing.T, dir string) {
	t.Helper()
	relExe := "versions/" + Version() + "/" + testExecutable(t)
	files := map[string][]byte{
		nodePath(dir): []byte("x"),
		filepath.Join(dir, "kernels", "active.json"):                                                []byte(`{"version":"` + Version() + `","path":"` + relExe + `"}`),
		filepath.Join(dir, "kernels", "versions", Version(), filepath.FromSlash(testExecutable(t))): []byte("x"),
		filepath.Join(dir, "node_modules", "playwright-core", "package.json"):                       []byte(`{"version":"` + driverVersion + `"}`),
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeDriver(dir); err != nil {
		t.Fatal(err)
	}
}

func TestPublishRuntimeWithOpenDirectory(t *testing.T) {
	data := t.TempDir()
	final := runtimeMarkerBase(data)
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(filepath.Dir(final), "runtime-")
	if err != nil {
		t.Fatal(err)
	}
	writeTestRuntime(t, dir)
	// On Windows this handle prevents moving the prepared directory until it closes.
	held, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if _, ok := Installed(data); ok {
		t.Fatal("unpublished runtime is visible")
	}
	if _, err := publishRuntime(dir, final); err != nil {
		t.Fatal(err)
	}
	rt, ok := Installed(data)
	if !ok || rt.Dir != dir || rt.Node != nodePath(dir) || rt.Executable != filepath.Join(dir, "kernels", "versions", Version(), filepath.FromSlash(testExecutable(t))) {
		t.Fatalf("published runtime = %+v, found %v, want original directory %s", rt, ok, dir)
	}
	if Supported(runtime.GOOS, runtime.GOARCH) {
		t.Setenv("TULAI_FINGERPRINT_ARCHIVE", filepath.Join(data, "missing.zip"))
		again, err := Ensure(t.Context(), data, "", func(p Progress) {
			t.Errorf("unexpected installation progress on reuse: %+v", p)
		})
		if err != nil || again != rt {
			t.Fatalf("offline reuse = %+v, %v", again, err)
		}
	}
}

func TestFailedRuntimePublicationKeepsLastInstallation(t *testing.T) {
	data := t.TempDir()
	final := runtimeMarkerBase(data)
	writeTestRuntime(t, final)
	dir, err := os.MkdirTemp(filepath.Dir(final), "runtime-")
	if err != nil {
		t.Fatal(err)
	}
	writeTestRuntime(t, dir)
	want, err := publishRuntime(dir, final)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publishRuntime(t.TempDir(), final); err == nil {
		t.Fatal("accepted incomplete runtime")
	}
	if got, ok := Installed(data); !ok || got != want {
		t.Fatalf("failed install changed the active runtime to %+v", got)
	}
	if err := os.Remove(want.Node); err != nil {
		t.Fatal(err)
	}
	if got, ok := Installed(data); ok {
		t.Fatalf("damaged activation must not select an unmarked directory: %+v", got)
	}
}

func TestRuntimeMarkerCannotSelectOutsideDirectory(t *testing.T) {
	data := t.TempDir()
	final := runtimeMarkerBase(data)
	// Both a path containing a separator and the absolute path reach a valid external fixture.
	outside := filepath.Join(data, "outside")
	writeTestRuntime(t, outside)
	if err := os.MkdirAll(filepath.Join(filepath.Dir(final), "runtime-decoy"), 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{"runtime-decoy/../../../outside", outside}
	if err := os.Symlink(outside, filepath.Join(filepath.Dir(final), "runtime-link")); err == nil {
		names = append(names, "runtime-link")
	}
	for _, name := range names {
		if err := os.WriteFile(final+".active", []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if rt, ok := Installed(data); ok {
			t.Fatalf("marker %q selected %+v", name, rt)
		}
	}
}

func TestRuntimeDirectoriesMustNotRedirect(t *testing.T) {
	for _, name := range []string{"runtime", "chromium", "node_modules", "playwright-core"} {
		t.Run(name, func(t *testing.T) {
			data := t.TempDir()
			marker := runtimeMarkerBase(data)
			root := filepath.Dir(marker)
			dir := filepath.Join(root, "runtime-test")
			writeTestRuntime(t, dir)
			if _, err := publishRuntime(dir, marker); err != nil {
				t.Fatal(err)
			}
			target := map[string]string{
				"runtime":         filepath.Dir(root),
				"chromium":        root,
				"node_modules":    filepath.Join(dir, "node_modules"),
				"playwright-core": filepath.Join(dir, "node_modules", "playwright-core"),
			}[name]
			outside := filepath.Join(t.TempDir(), "previous")
			if err := os.Rename(target, outside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, target); err != nil {
				t.Skip(err)
			}
			if _, ok := Installed(data); ok {
				t.Fatal("accepted a runtime through a directory symlink")
			}
			if name == "runtime" || name == "chromium" {
				if _, err := Ensure(t.Context(), data, "", nil); err == nil {
					t.Fatal("installer followed a redirected runtime root")
				}
				if _, err := os.Lstat(filepath.Join(root, ".install.lock")); !os.IsNotExist(err) {
					t.Fatalf("installer wrote outside its managed directory: %v", err)
				}
			}
		})
	}
}

func TestCancelledRuntimeInstallationCleansUp(t *testing.T) {
	if !Supported(runtime.GOOS, runtime.GOARCH) {
		t.Skip("requires a supported runtime")
	}
	data := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := Ensure(ctx, data, "", func(Progress) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled install = %v", err)
	}
	if _, ok := Installed(data); ok {
		t.Fatal("cancelled installation is visible")
	}
	dirs, err := filepath.Glob(filepath.Join(filepath.Dir(runtimeMarkerBase(data)), "runtime-*"))
	if err != nil || len(dirs) != 0 {
		t.Fatalf("unpublished runtime left behind: %v, %v", dirs, err)
	}
}

func TestInstalledRequiresPinnedPlaywrightAndBinary(t *testing.T) {
	root := t.TempDir()
	final := runtimeMarkerBase(root)
	dir := filepath.Join(filepath.Dir(final), "runtime-test")
	writeTestRuntime(t, dir)
	if _, err := publishRuntime(dir, final); err != nil {
		t.Fatal(err)
	}
	activeFile := filepath.Join(dir, "kernels", "active.json")
	exe := filepath.Join(dir, "kernels", "versions", Version(), filepath.FromSlash(testExecutable(t)))
	pwMeta := []byte(`{"version":"` + driverVersion + `"}`)
	if _, ok := Installed(root); !ok {
		t.Fatal("complete Chromium runtime rejected")
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "playwright-core", "package.json"), []byte(`{"version":"0.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Installed(root); ok {
		t.Fatal("mismatched playwright-core version accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "playwright-core", "package.json"), pwMeta, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(activeFile, []byte(`{"version":"`+Version()+`","path":"../escape"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Installed(root); ok {
		t.Fatal("escaping kernel path accepted")
	}
	if err := os.WriteFile(activeFile, []byte(`{"version":"`+Version()+`","path":"versions/`+Version()+`/`+testExecutable(t)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(exe)
	if _, ok := Installed(root); ok {
		t.Fatal("missing browser accepted")
	}
}

func TestRuntimeEnvDropsInheritedMirrorOverride(t *testing.T) {
	t.Setenv("TULAI_FINGERPRINT_MIRROR", "https://leak.example")
	t.Setenv("TULAI_FINGERPRINT_MIRRORS", "https://leak2.example")
	t.Setenv("TULAI_FINGERPRINT_DIRECT_FIRST", "1")
	for _, item := range runtimeEnv("", t.TempDir()) {
		if strings.HasPrefix(item, "TULAI_FINGERPRINT_MIRROR=") ||
			strings.HasPrefix(item, "TULAI_FINGERPRINT_MIRRORS=") ||
			strings.HasPrefix(item, "TULAI_FINGERPRINT_DIRECT_FIRST=") {
			t.Fatalf("inherited mirror override: %q", item)
		}
	}
}

func TestKernelMirrorAttempts(t *testing.T) {
	mirrors, explicit := kernelMirrors()
	if explicit || len(mirrors) != len(kernelMirrorDefaults) || mirrors[0] != kernelMirrorDefaults[0] {
		t.Fatalf("default mirrors = %v explicit=%v", mirrors, explicit)
	}
	defaultCSV := strings.Join(kernelMirrorDefaults, ",")
	if got, want := kernelAttempts(mirrors, false, ""),
		[][]string{{"TULAI_FINGERPRINT_MIRRORS=" + defaultCSV}, nil}; !equalAttempts(got, want) {
		t.Fatalf("default direct attempts = %v, want %v", got, want)
	}
	if got, want := kernelAttempts(mirrors, false, "http://127.0.0.1:7890"),
		[][]string{
			{"TULAI_FINGERPRINT_MIRRORS=" + defaultCSV, "TULAI_FINGERPRINT_DIRECT_FIRST=1"},
			{"TULAI_FINGERPRINT_MIRRORS=" + defaultCSV},
			nil,
		}; !equalAttempts(got, want) {
		t.Fatalf("default proxy attempts = %v, want %v", got, want)
	}
	t.Setenv("TULAI_FINGERPRINT_MIRROR", "https://mirror.example/")
	mirrors, explicit = kernelMirrors()
	if len(mirrors) != 1 || mirrors[0] != "https://mirror.example" || !explicit {
		t.Fatalf("explicit mirrors = %v explicit=%v", mirrors, explicit)
	}
	wantAll := strings.Join(append([]string{"https://mirror.example"}, kernelMirrorDefaults...), ",")
	if got, want := kernelAttempts(mirrors, explicit, ""),
		[][]string{{"TULAI_FINGERPRINT_MIRROR=https://mirror.example", "TULAI_FINGERPRINT_MIRRORS=" + wantAll}, nil}; !equalAttempts(got, want) {
		t.Fatalf("explicit attempts = %v, want %v", got, want)
	}
	t.Setenv("TULAI_FINGERPRINT_MIRROR", "off")
	if mirrors, _ := kernelMirrors(); len(mirrors) != 0 {
		t.Fatalf("disabled mirrors = %v", mirrors)
	}
	if got, want := kernelAttempts(nil, false, ""), [][]string{nil}; !equalAttempts(got, want) {
		t.Fatalf("disabled attempts = %v, want %v", got, want)
	}
}

func equalAttempts(got, want [][]string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if len(got[i]) != len(want[i]) {
			return false
		}
		for j := range got[i] {
			if got[i][j] != want[i][j] {
				return false
			}
		}
	}
	return true
}

func TestDownloadNodeFallsBackToMirror(t *testing.T) {
	payload := []byte("node archive")
	digest := sha256.Sum256(payload)
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primary.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer mirror.Close()
	restore := nodeDistBases
	nodeDistBases = []string{primary.URL, mirror.URL}
	defer func() { nodeDistBases = restore }()

	dest := filepath.Join(t.TempDir(), "node.zip")
	var texts []string
	err := downloadNode(context.Background(), dest, nodeArtifact{File: "node.zip", SHA256: hex.EncodeToString(digest[:])}, "",
		func(p Progress) {
			if p.Text != "" {
				texts = append(texts, p.Text)
			}
		})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("downloaded %d bytes: %v", len(data), err)
	}
	if len(texts) == 0 || texts[len(texts)-1] != "官方源下载启动环境失败，正在通过国内镜像重试…" {
		t.Fatalf("mirror retry not reported: %v", texts)
	}
}

func TestDownloadNodeTriesEveryBaseBeforeFailing(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer primary.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer mirror.Close()
	restore := nodeDistBases
	nodeDistBases = []string{primary.URL, mirror.URL}
	defer func() { nodeDistBases = restore }()

	dest := filepath.Join(t.TempDir(), "node.zip")
	err := downloadNode(context.Background(), dest, nodeArtifact{File: "node.zip", SHA256: strings.Repeat("0", 64)}, "", nil)
	if err == nil || !strings.Contains(err.Error(), primary.URL) || !strings.Contains(err.Error(), mirror.URL) {
		t.Fatalf("error = %v, want failures from both bases", err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("failed download left a partial archive behind")
	}
}
