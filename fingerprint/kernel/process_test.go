package kernel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/fingerprint/profile"
)

func TestRuntimeEnvIsolatesFingerprintConfiguration(t *testing.T) {
	for _, key := range []string{"TULAI_FINGERPRINT_MIRROR", "tulai_fingerprint_url", "FONTCONFIG_FILE", "NAPI_RS_NATIVE_LIBRARY_PATH", "NAPI_RS_ENFORCE_VERSION_CHECK", "NAPI_RS_FORCE_WASI"} {
		t.Setenv(key, "foreign")
	}
	t.Setenv("TULAI_RUNTIME_ENV_TEST", "preserved")
	got := map[string]string{}
	for _, item := range runtimeEnv("", t.TempDir()) {
		key, value, _ := strings.Cut(item, "=")
		got[strings.ToUpper(key)] = value
	}
	for _, key := range []string{"TULAI_FINGERPRINT_MIRROR", "TULAI_FINGERPRINT_URL", "FONTCONFIG_FILE", "NAPI_RS_NATIVE_LIBRARY_PATH", "NAPI_RS_ENFORCE_VERSION_CHECK", "NAPI_RS_FORCE_WASI"} {
		if _, ok := got[key]; ok {
			t.Fatalf("inherited fingerprint setting %s", key)
		}
	}
	if got["TULAI_RUNTIME_ENV_TEST"] != "preserved" {
		t.Fatal("unrelated environment was removed")
	}
}

func TestRuntimeEnvExplicitProxyOverridesInheritedEnv(t *testing.T) {
	t.Setenv("https_proxy", "http://10.0.0.1:8888")
	t.Setenv("http_proxy", "http://10.0.0.2:8888")
	t.Setenv("ALL_PROXY", "socks5://10.0.0.3:1080")
	t.Setenv("npm_config_https_proxy", "http://10.0.0.4:8888")

	const explicit = "http://127.0.0.1:7890"
	got := map[string]string{}
	for _, item := range runtimeEnv(explicit, t.TempDir()) {
		key, value, _ := strings.Cut(item, "=")
		if key == "https_proxy" || key == "http_proxy" || key == "all_proxy" {
			t.Fatalf("inherited lowercase proxy key was not stripped: %s=%s", key, value)
		}
		if prev, exists := got[key]; exists {
			t.Fatalf("duplicate env key %s: %q and %q", key, prev, value)
		}
		got[key] = value
	}
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY", "npm_config_proxy", "npm_config_https_proxy"} {
		if got[key] != explicit {
			t.Fatalf("%s = %q, want %q", key, got[key], explicit)
		}
	}
}

func TestBrowserRuntimeEnvDirectNetwork(t *testing.T) {
	proxyVars := []string{"HTTP_PROXY", "https_proxy", "ALL_PROXY", "npm_config_https_proxy"}
	for _, key := range proxyVars {
		t.Setenv(key, "http://127.0.0.1:65535")
	}
	t.Setenv("TULAI_RUNTIME_ENV_TEST", "preserved")

	dir := t.TempDir()
	for _, direct := range []bool{true, false} {
		values := make(map[string]string)
		for _, item := range browserRuntimeEnv(dir, direct) {
			key, value, _ := strings.Cut(item, "=")
			values[strings.ToUpper(key)] = value
		}
		for _, key := range proxyVars {
			if _, present := values[strings.ToUpper(key)]; present == direct {
				t.Errorf("direct=%v: %s present=%v", direct, key, present)
			}
		}
		if values["TULAI_RUNTIME_ENV_TEST"] != "preserved" {
			t.Errorf("direct=%v: unrelated environment was removed", direct)
		}
	}
}

func TestCallReplyCancellationAndExit(t *testing.T) {
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	inputReader, inputWriter := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	p := &Process{in: inputWriter, ctx: life, cancel: cancel, pending: map[int64]chan reply{}, listeners: map[int64]func(Event){}}
	t.Cleanup(func() { inputReader.Close(); inputWriter.Close(); outputReader.Close(); outputWriter.Close() })
	requests := make(chan map[string]any, 4)
	go func() {
		scanner := bufio.NewScanner(inputReader)
		for scanner.Scan() {
			var r map[string]any
			if json.Unmarshal(scanner.Bytes(), &r) == nil {
				requests <- r
			}
		}
	}()
	go p.read(outputReader)
	result := make(chan error, 1)
	var got struct{ Value int }
	go func() { result <- p.Call(context.Background(), "page", "ping", nil, &got) }()
	request := <-requests
	data, _ := json.Marshal(map[string]any{"id": request["id"], "result": map[string]int{"value": 42}})
	_, _ = outputWriter.Write(append(data, '\n'))
	if err := <-result; err != nil || got.Value != 42 {
		t.Fatalf("reply: %+v %v", got, err)
	}
	ctx, stop := context.WithCancel(context.Background())
	go func() { result <- p.Call(ctx, "page", "wait", nil, nil) }()
	<-requests
	stop()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	if request := <-requests; request["method"] != "cancel" {
		t.Fatal(request)
	}
	go func() { result <- p.Call(context.Background(), "page", "ping", nil, nil) }()
	<-requests
	outputWriter.Close()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("EOF succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("exit left a pending command")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pending) != 0 {
		t.Fatal("pending calls leaked")
	}
}

func TestLaunchErrorKeepsSandboxAndOmitsCommandLine(t *testing.T) {
	for _, message := range []string{"Chromium sandboxing failed!", "No usable sandbox!", "Running as root without --no-sandbox is not supported."} {
		err := launchError(errors.New(message + "\n--user-data-dir=/private/profile"))
		if text := err.Error(); !strings.Contains(text, "沙箱") || strings.Contains(text, "--") || strings.Contains(text, "/private") {
			t.Fatalf("sandbox failure = %q", text)
		}
	}
	for _, err := range []error{context.Canceled, ErrProfileInUse, errors.New("a different launch failure")} {
		if launchError(err) != err {
			t.Fatalf("unrelated error was changed: %v", err)
		}
	}
}

func TestStripANSIErrorFormatting(t *testing.T) {
	got := stripANSI("\x1b[2mBrowserContext.new_page: \x1b[22mTarget page, context or browser has been closed\n")
	want := "BrowserContext.new_page: Target page, context or browser has been closed\n"
	if got != want {
		t.Fatalf("stripANSI=%q want %q", got, want)
	}
}

func TestApplyProfileIdentityPreservesAccountSettings(t *testing.T) {
	root := t.TempDir()
	profileA := filepath.Join(root, "account-a")
	profileB := filepath.Join(root, "account-b")

	// Pre-saved user preferences must survive random fingerprint generation.
	if err := (profile.Preferences{
		Lang:         "zh-CN",
		Timezone:     "Asia/Shanghai",
		WindowWidth:  1200,
		WindowHeight: 800,
		ColorScheme:  "dark",
	}).Save(t.Context(), profileA); err != nil {
		t.Fatal(err)
	}

	rt := Runtime{Version: "159.0.8154.113-v118", Executable: "managed"}
	opts := Options{Profile: profileA, CollisionRoots: []string{root}}
	first, err := rt.launchParams(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if first.Executable != rt.Executable ||
		first.Identity.Seed == 0 || first.Identity.DeviceMemory == 0 || first.Lang != "zh-CN" || first.Timezone != "Asia/Shanghai" ||
		first.WindowWidth != 1200 || first.WindowHeight != 800 || first.ColorScheme != "dark" {
		t.Fatalf("launch snapshot: %+v", first)
	}
	second, err := rt.launchParams(t.Context(), opts)
	if err != nil || second.Identity != first.Identity {
		t.Fatalf("reopened profile: %+v %v", second, err)
	}
	opts.Profile = profileB
	other, err := rt.launchParams(t.Context(), opts)
	if err != nil || other.Identity.Seed == first.Identity.Seed || other.Preferences != (profile.Preferences{}) {
		t.Fatalf("unexpected sibling profile: %+v %v", other, err)
	}
}
