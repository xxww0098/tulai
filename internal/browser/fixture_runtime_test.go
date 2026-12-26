package browser

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/kernel"
)

// fakeLauncherRuntime 写出一套私有启动器运行环境：node 和内核由本测试二进制模拟，
// TestMain 按 TULAI_BROWSER_PIPE_FIXTURE 扮演 bridge.mjs，不会启动真实浏览器。
func fakeLauncherRuntime(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	final := filepath.Join(root, "runtime", "chromium", "moltskin-"+kernel.Version()+"-1.62.0-v24.22.2-"+runtime.GOOS+"-"+runtime.GOARCH)
	dir := filepath.Join(filepath.Dir(final), "runtime-test")
	node := filepath.Join(dir, "node", "bin", "node")
	if runtime.GOOS == "windows" {
		node = filepath.Join(dir, "node", "node.exe")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if !kernel.Supported(runtime.GOOS, runtime.GOARCH) {
		t.Skip("no managed build for host")
	}
	exe := "chrome"
	switch runtime.GOOS {
	case "darwin":
		exe = "Moltskin Browser.app/Contents/MacOS/Chromium"
	case "windows":
		exe = "chrome.exe"
	}
	relExe := "versions/" + kernel.Version() + "/" + exe
	files := map[string][]byte{
		node:              data,
		final + ".active": []byte(filepath.Base(dir)),
		filepath.Join(dir, "kernels", "active.json"):                          []byte(`{"version":"` + kernel.Version() + `","path":"` + relExe + `"}`),
		filepath.Join(dir, "kernels", filepath.FromSlash(relExe)):             data,
		filepath.Join(dir, "node_modules", "playwright-core", "package.json"): []byte(`{"version":"1.62.0"}`),
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
