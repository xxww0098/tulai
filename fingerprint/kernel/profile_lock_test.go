package kernel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("TULAI_FP_LOCK_FIXTURE") == "" {
		os.Exit(m.Run())
	}
	if slices.Contains(os.Args, "--moltskin-capabilities") {
		os.Stdout.WriteString("Chromium " + strings.SplitN(Version(), "-v", 2)[0] + "\nmoltskin-hardware-profile\nmoltskin-locale\nmoltskin-screen-metrics\nmoltskin-canvas-noise\n")
		os.Exit(0)
	}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	counterFile := os.Getenv("TULAI_FP_LOCK_COUNTER")
	for scanner.Scan() {
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil || req.Method == "cancel" {
			continue
		}
		if req.Method == "start" {
			n := 1
			if counterFile != "" {
				if raw, err := os.ReadFile(counterFile); err == nil {
					if prev, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
						n = prev + 1
					}
				}
				_ = os.WriteFile(counterFile, []byte(strconv.Itoa(n)), 0o600)
			}
			failAlways := os.Getenv("TULAI_FP_LOCK_FAIL_ALWAYS") == "1"
			failFirst := os.Getenv("TULAI_FP_LOCK_FAIL_FIRST") == "1" && n == 1
			if failAlways || failFirst {
				_ = encoder.Encode(map[string]any{
					"id": req.ID,
					"error": "browserType.launchPersistentContext: Target page, context or browser has been closed\n" +
						"Browser logs:\n<launching> C:\\Users\\hq\\AppData\\Roaming\\tulai\\runtime\\chrome.exe --user-data-dir=C:\\Users\\hq\\profile --remote-debugging-pipe about:blank\n" +
						"- [pid=20032] <process did exit: exitCode=21, signal=null>",
				})
				continue
			}
			version, _, _ := strings.Cut(Version(), "-v")
			target := "fixture-page"
			switch os.Getenv("TULAI_FP_LOCK_FIXTURE") {
			case "old":
				version = "148.0.7778.215"
			case "no-page":
				target = ""
			}
			_ = encoder.Encode(map[string]any{"id": req.ID, "result": map[string]string{"targetId": target, "version": version}})
			continue
		}
		_ = encoder.Encode(map[string]any{"id": req.ID, "result": map[string]any{}})
		if req.Method == "Browser.close" {
			os.Exit(0)
		}
	}
	os.Exit(0)
}

func fakeProfileLockRuntime(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	final := runtimeMarkerBase(root)
	dir := filepath.Join(filepath.Dir(final), "runtime-test")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exeBytes, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	relExe := "versions/" + Version() + "/" + testExecutable(t)
	files := map[string][]byte{
		nodePath(dir):     exeBytes,
		final + ".active": []byte(filepath.Base(dir)),
		filepath.Join(dir, "kernels", "active.json"):                                                []byte(`{"version":"` + Version() + `","path":"` + relExe + `"}`),
		filepath.Join(dir, "kernels", "versions", Version(), filepath.FromSlash(testExecutable(t))): exeBytes,
		filepath.Join(dir, "node_modules", "playwright-core", "package.json"):                       []byte(`{"version":"` + driverVersion + `"}`),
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

func TestIsProfileInUseError(t *testing.T) {
	screenshotErr := errors.New("启动 Fingerprint: browserType.launchPersistentContext: Target page, context or browser has been closed Browser logs: <launching> C:\\Users\\hq\\chrome.exe --user-data-dir=C:\\Users\\hq\\account-1 --remote-debugging-pipe about:blank - [pid=20032] <process did exit: exitCode=21, signal=null>")
	if !IsProfileInUseError(screenshotErr) {
		t.Fatal("expected screenshot exitCode=21 error to be detected")
	}
	if !IsProfileInUseError(errors.New("RESULT_CODE_PROFILE_IN_USE")) {
		t.Fatal("expected RESULT_CODE_PROFILE_IN_USE to be detected")
	}
	if !IsProfileInUseError(&ProfileInUseError{Summary: "custom"}) {
		t.Fatal("expected wrapped ProfileInUseError to match")
	}
	if IsProfileInUseError(errors.New("process did exit: exitCode=210, signal=null")) {
		t.Fatal("exitCode=210 must not match exitCode=21")
	}
	if IsProfileInUseError(errors.New("browserType.launchPersistentContext: Timeout 25000ms exceeded")) {
		t.Fatal("ordinary launch timeout must not match profile-in-use")
	}
}

func TestExtractUserDataDirArg(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want string
	}{
		{
			name: "windows unquoted",
			cmd:  `C:\runtime\chrome.exe --no-first-run --user-data-dir=C:\Users\hq\AppData\Roaming\tulai\BrowserData\Fingerprint\account-ABC --remote-debugging-pipe about:blank`,
			want: `C:\Users\hq\AppData\Roaming\tulai\BrowserData\Fingerprint\account-ABC`,
		},
		{
			name: "windows quoted arg with spaces",
			cmd:  `"C:\runtime\chrome.exe" "--user-data-dir=C:\Users\John Doe\AppData\Roaming\tulai\account-1" --remote-debugging-pipe`,
			want: `C:\Users\John Doe\AppData\Roaming\tulai\account-1`,
		},
		{
			name: "value quoted with spaces",
			cmd:  `chrome.exe --user-data-dir="C:\Users\John Doe\profile 1" --headless`,
			want: `C:\Users\John Doe\profile 1`,
		},
		{
			name: "two token quoted",
			cmd:  `chrome.exe --user-data-dir "C:\Users\John Doe\profile 2" --headless`,
			want: `C:\Users\John Doe\profile 2`,
		},
		{
			name: "macos unquoted ps output with space",
			cmd:  `/Users/xxww/Library/Application Support/tulai/runtime/chrome --headless --user-data-dir=/Users/xxww/Library/Application Support/tulai/BrowserData/Fingerprint/account-XYZ --remote-debugging-pipe about:blank`,
			want: `/Users/xxww/Library/Application Support/tulai/BrowserData/Fingerprint/account-XYZ`,
		},
		{
			name: "missing flag",
			cmd:  `chrome.exe --headless about:blank`,
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractUserDataDirArg(tc.cmd); got != tc.want {
				t.Fatalf("extractUserDataDirArg = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSelectOrphanProfileHolders(t *testing.T) {
	targetExe := `C:\Users\hq\AppData\Roaming\tulai\runtime\chromium\159\chrome.exe`
	targetProfile := `C:\Users\hq\AppData\Roaming\tulai\BrowserData\Fingerprint\account-1`
	otherProfile := `C:\Users\hq\AppData\Roaming\tulai\BrowserData\Fingerprint\account-2`
	selfExe := `C:\Program Files\tulai\tulai.exe`

	candidates := []procCandidate{
		// User's personal system Chrome: must never be touched.
		{PID: 100, Executable: `C:\Program Files\Google\Chrome\Application\chrome.exe`, CommandLine: `chrome.exe --user-data-dir=` + targetProfile},
		// Managed Chrome for a different account: must never be touched.
		{PID: 200, Executable: targetExe, CommandLine: `"` + targetExe + `" --user-data-dir=` + otherProfile},
		// Managed Chrome helper subprocess for targetProfile: comes after main PID.
		{PID: 301, Executable: targetExe, CommandLine: `"` + targetExe + `" --type=renderer --user-data-dir=` + targetProfile},
		// Managed Chrome main browser process for targetProfile (different slash/case).
		{PID: 302, Executable: `c:/users/hq/appdata/roaming/tulai/runtime/chromium/159/chrome.exe`, CommandLine: `chrome.exe --user-data-dir="c:\users\hq\appdata\roaming\tulai\browserdata\fingerprint\account-1\" --remote-debugging-pipe`},
		// Current tulai process itself: ignored.
		{PID: 999, Executable: selfExe, CommandLine: `"` + selfExe + `"`},
	}

	pids, otherApp := selectOrphanProfileHolders(candidates, 999, selfExe, targetExe, targetProfile, true)
	if otherApp {
		t.Fatal("did not expect otherAppRunning for selfPID")
	}
	if !slices.Equal(pids, []int{302, 301}) {
		t.Fatalf("pids = %v, want [302 301]", pids)
	}

	// Another tulai.exe process running -> refuse to kill anything and report OtherAppRunning.
	withOtherTulai := append(slices.Clone(candidates), procCandidate{PID: 1000, Executable: selfExe, CommandLine: `"` + selfExe + `"`})
	pids, otherApp = selectOrphanProfileHolders(withOtherTulai, 999, selfExe, targetExe, targetProfile, true)
	if !otherApp || len(pids) != 0 {
		t.Fatalf("with other tulai.exe: pids=%v otherApp=%v, want ([], true)", pids, otherApp)
	}

	// Sibling *.test.exe processes should not trigger otherAppRunning.
	pids, otherApp = selectOrphanProfileHolders(candidates, 999, `C:\tmp\fingerprint.test.exe`, targetExe, targetProfile, true)
	if otherApp || !slices.Equal(pids, []int{302, 301}) {
		t.Fatalf("with test binary name: pids=%v otherApp=%v", pids, otherApp)
	}
}

func TestStartRetriesOnceOnProfileInUseAndHandlesOtherApp(t *testing.T) {
	dataDir := fakeProfileLockRuntime(t)
	profileDir := filepath.Join(t.TempDir(), "account-1")

	origReclaim := profileReclaimFn
	t.Cleanup(func() { profileReclaimFn = origReclaim })

	// Case 1: first launch hits exitCode=21, reclaim cleans up, second launch succeeds.
	counterFile := filepath.Join(t.TempDir(), "count")
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "1")
	t.Setenv("TULAI_FP_LOCK_COUNTER", counterFile)
	t.Setenv("TULAI_FP_LOCK_FAIL_FIRST", "1")
	t.Setenv("TULAI_FP_LOCK_FAIL_ALWAYS", "")

	reclaimCalls := 0
	profileReclaimFn = func(_ context.Context, _, gotProfile string) profileReclaimResult {
		reclaimCalls++
		if canonicalProfileKey(gotProfile) != canonicalProfileKey(profileDir) {
			t.Errorf("reclaim got profile %q, want %q", gotProfile, profileDir)
		}
		return profileReclaimResult{Reclaimed: 1}
	}

	proc, err := Start(t.Context(), dataDir, Options{Profile: profileDir, Headless: true, DirectNetwork: true}, nil)
	if err != nil {
		t.Fatalf("expected single retry after reclaim to succeed, got %v", err)
	}
	if reclaimCalls != 1 {
		t.Fatalf("reclaimCalls = %d, want 1", reclaimCalls)
	}
	if !hasActiveProfile(profileDir) {
		t.Fatal("active profile was not registered while process is alive")
	}
	proc.Close()
	if hasActiveProfile(profileDir) {
		t.Fatal("active profile remained registered after Close")
	}

	// Case 2: another tulai instance is running -> no retry, returns OtherAppRunning error.
	_ = os.WriteFile(counterFile, []byte("0"), 0o600)
	t.Setenv("TULAI_FP_LOCK_FAIL_ALWAYS", "1")
	profileReclaimFn = func(_ context.Context, _, _ string) profileReclaimResult {
		return profileReclaimResult{OtherAppRunning: true}
	}
	_, err = Start(t.Context(), dataDir, Options{Profile: profileDir, Headless: true, DirectNetwork: true}, nil)
	if !errors.Is(err, ErrProfileInUse) {
		t.Fatalf("expected ErrProfileInUse, got %v", err)
	}
	var pe *ProfileInUseError
	if !errors.As(err, &pe) || !pe.OtherAppRunning || !strings.Contains(pe.Error(), "另一个运行中的图来进程") {
		t.Fatalf("unexpected error payload: %+v", err)
	}
	if raw, _ := os.ReadFile(counterFile); strings.TrimSpace(string(raw)) != "1" {
		t.Fatalf("expected no retry when OtherAppRunning=true, launch count=%s", string(raw))
	}

	// Case 3: retry still fails with exitCode=21 -> concise Summary + full DiagnosticError.
	_ = os.WriteFile(counterFile, []byte("0"), 0o600)
	profileReclaimFn = func(_ context.Context, _, _ string) profileReclaimResult {
		return profileReclaimResult{Reclaimed: 0}
	}
	_, err = Start(t.Context(), dataDir, Options{Profile: profileDir, Headless: true, DirectNetwork: true}, nil)
	if !errors.Is(err, ErrProfileInUse) {
		t.Fatalf("expected ErrProfileInUse on retry exhaustion, got %v", err)
	}
	if strings.Contains(err.Error(), "--remote-debugging-pipe") {
		t.Fatalf("UI summary leaked raw launch args: %q", err.Error())
	}
	if !strings.Contains(DiagnosticError(err), "exitCode=21") {
		t.Fatalf("DiagnosticError dropped raw exitCode=21 detail: %q", DiagnosticError(err))
	}
	if raw, _ := os.ReadFile(counterFile); strings.TrimSpace(string(raw)) != "2" {
		t.Fatalf("expected exactly 2 launch attempts (initial + 1 retry), got %s", string(raw))
	}
}

func TestRemoveStaleProfileLocksUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink SingletonLock test")
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skip("hostname unavailable")
	}

	staleDir := t.TempDir()
	if err := os.Symlink(host+"-99999999", filepath.Join(staleDir, "SingletonLock")); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"SingletonSocket", "SingletonCookie"} {
		if err := os.WriteFile(filepath.Join(staleDir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removeStaleProfileLocks(staleDir)
	for _, f := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		if _, err := os.Stat(filepath.Join(staleDir, f)); !os.IsNotExist(err) {
			t.Fatalf("expected stale %s to be removed, stat err=%v", f, err)
		}
	}

	liveDir := t.TempDir()
	if err := os.Symlink(host+"-"+strconv.Itoa(os.Getpid()), filepath.Join(liveDir, "SingletonLock")); err != nil {
		t.Fatal(err)
	}
	removeStaleProfileLocks(liveDir)
	if _, err := os.Lstat(filepath.Join(liveDir, "SingletonLock")); err != nil {
		t.Fatalf("live SingletonLock must not be removed: %v", err)
	}
}

func TestProfileOwnershipLastsUntilExit(t *testing.T) {
	data := fakeProfileLockRuntime(t)
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "1")
	parent := t.TempDir()
	first, second := filepath.Join(parent, "a"), filepath.Join(parent, "b")
	reclaim := profileReclaimFn
	t.Cleanup(func() { profileReclaimFn = reclaim })
	profileReclaimFn = func(context.Context, string, string) profileReclaimResult {
		t.Fatal("tried to recover a live profile")
		return profileReclaimResult{}
	}
	start := func(dir string) *Process {
		t.Helper()
		p, err := Start(t.Context(), data, Options{Profile: dir, Headless: true, DirectNetwork: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	p := start(first)
	dup, err := Start(t.Context(), data, Options{Profile: first, Headless: true, DirectNetwork: true}, nil)
	if dup != nil {
		dup.Close()
	}
	var busy *ProfileInUseError
	if !errors.As(err, &busy) || busy.OtherAppRunning || !p.Alive() {
		t.Fatalf("second owner got %v, original alive=%t", err, p.Alive())
	}
	other := start(second)
	p.Close()
	if !start(first).Alive() || !other.Alive() {
		t.Fatal("accounts blocked each other")
	}
}

func TestProfileVersionGuardRunsBeforeIdentityAndDriver(t *testing.T) {
	root := fakeProfileLockRuntime(t)
	dir := t.TempDir()
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "1")
	counter := filepath.Join(t.TempDir(), "count")
	t.Setenv("TULAI_FP_LOCK_COUNTER", counter)
	versionFile := filepath.Join(dir, "Last Version")
	for _, last := range []string{"9999.1.2.3", "broken", "", "123.4", "wrong\nversion", strings.Repeat("1", 65)} {
		if err := os.WriteFile(versionFile, []byte(last), 0o600); err != nil {
			t.Fatal(err)
		}
		if p, err := Start(t.Context(), root, Options{Profile: dir, Headless: true}, nil); err == nil {
			p.Close()
			t.Fatalf("opened profile created by %q", last)
		}
		for _, file := range []string{counter, filepath.Join(dir, ".tulai-profile.json")} {
			if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("altered %s: %v", file, err)
			}
		}
	}
	for _, last := range []string{"147.0.1.2\n", Version() + "-1.1", "148.1.2.99"} {
		if err := os.WriteFile(versionFile, []byte(last), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := checkProfileVersion(dir, Version()); err != nil {
			t.Fatalf("rejected compatible profile %q: %v", last, err)
		}
	}
}

func TestStartRequiresActivatedChromiumAndValidPage(t *testing.T) {
	data := fakeProfileLockRuntime(t)
	dir := filepath.Join(t.TempDir(), "account")
	opts := Options{Profile: dir, Headless: true, DirectNetwork: true}
	for _, fixture := range []string{"old", "no-page"} {
		t.Setenv("TULAI_FP_LOCK_FIXTURE", fixture)
		if p, err := Start(t.Context(), data, opts, nil); err == nil {
			p.Close()
			t.Fatalf("accepted launcher %s", fixture)
		}
	}
	t.Setenv("TULAI_FP_LOCK_FIXTURE", "1")
	p, err := Start(t.Context(), data, opts, nil)
	if err != nil {
		t.Fatalf("failed start left profile locked: %v", err)
	}
	defer p.Close()
	if !strings.HasPrefix(p.ChromiumVersion, "159.") {
		t.Fatalf("got %q", p.ChromiumVersion)
	}
}
