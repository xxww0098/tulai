package strategy

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGeminiDOMScripts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, filepath.Join("js", "gemini_dom_test.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("gemini_dom_test.js: %v\n%s", err, out)
	}
}
