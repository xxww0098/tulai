package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"0.10.0", "0.9.0", 1},
		{"0.1.1", "0.1.0", 1},
		{"0.2.0-rc.1", "0.2.0", -1},
		{"0.2.0", "0.2.0-rc.1", 1},
		{"0.2.0-rc.1", "0.2.0-rc.2", -1},
	}
	for _, tc := range cases {
		got, err := Compare(tc.a, tc.b)
		if err != nil {
			t.Fatalf("Compare(%s, %s): %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Fatalf("Compare(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if _, err := Compare("1.2", "1.2.3"); err == nil {
		t.Fatal("accepted a version that is not x.y.z")
	}
	newer, err := Newer("0.1.0", "v0.1.0")
	if err != nil || newer {
		t.Fatalf("same release looked newer: %v %v", newer, err)
	}
	newer, err = Newer("0.1.0", "0.1.1")
	if err != nil || !newer {
		t.Fatalf("patch release was not newer: %v %v", newer, err)
	}
}

func TestSelectIgnoresExtensionAndAcceptsGitHubDots(t *testing.T) {
	const version = "0.1.0"
	assets := []Asset{
		{Name: "tulai-extension-0.3.4.zip", State: "uploaded"},
		{Name: "SHA256SUMS", State: "uploaded"},
		{Name: "install.sh", State: "uploaded"},
		{Name: "tulai.0.1.0.dmg", State: "uploaded"},
		{Name: "tulai.Setup.0.1.0.amd64.exe", State: "uploaded"},
		{Name: "tulai.Setup.0.1.0.arm64.exe", State: "uploaded"},
		{Name: "tulai-0.1.0-windows-amd64.exe", State: "uploaded"},
		{Name: "tulai-0.1.0-windows-arm64.exe", State: "uploaded"},
		{Name: "tulai-0.1.0-linux-amd64.tar.gz", State: "uploaded"},
		{Name: "tulai-0.1.0-linux-arm64.tar.gz", State: "uploaded"},
		{Name: "tulai_0.1.0_amd64.deb", State: "uploaded"},
		{Name: "tulai_0.1.0_arm64.deb", State: "uploaded"},
	}
	// Spaced build names normalize to the same GitHub asset names.
	spaced := []Asset{
		{Name: "tulai 0.1.0.dmg", State: "uploaded"},
		{Name: "tulai Setup 0.1.0 amd64.exe", State: "uploaded"},
	}
	checks := []struct {
		kind Kind
		arch string
		name string
	}{
		{KindMacDMG, "arm64", "tulai.0.1.0.dmg"},
		{KindMacDMG, "amd64", "tulai.0.1.0.dmg"},
		{KindWindowsSetup, "amd64", "tulai.Setup.0.1.0.amd64.exe"},
		{KindWindowsExe, "arm64", "tulai-0.1.0-windows-arm64.exe"},
		{KindLinuxTar, "amd64", "tulai-0.1.0-linux-amd64.tar.gz"},
		{KindLinuxDeb, "arm64", "tulai_0.1.0_arm64.deb"},
	}
	for _, tc := range checks {
		asset, err := Select(assets, tc.kind, version, tc.arch)
		if err != nil {
			t.Fatalf("Select %s %s: %v", tc.kind, tc.arch, err)
		}
		if asset.Name != tc.name {
			t.Fatalf("Select %s %s = %s, want %s", tc.kind, tc.arch, asset.Name, tc.name)
		}
		if strings.Contains(asset.Name, "extension") {
			t.Fatal("selected the page-bridge extension")
		}
	}
	dmg, err := Select(spaced, KindMacDMG, version, "amd64")
	if err != nil || NormalizeAssetName(dmg.Name) != "tulai.0.1.0.dmg" {
		t.Fatalf("spaced dmg: %+v %v", dmg, err)
	}
	setup, err := Select(spaced, KindWindowsSetup, version, "amd64")
	if err != nil || NormalizeAssetName(setup.Name) != "tulai.Setup.0.1.0.amd64.exe" {
		t.Fatalf("spaced setup: %+v %v", setup, err)
	}
	if _, err := Select(assets, KindLinuxTar, version, "386"); err == nil {
		t.Fatal("selected an asset for an unpublished architecture")
	}
}

func TestDetectMode(t *testing.T) {
	uninstallDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(uninstallDir, "Uninstall.exe"), []byte("uninst"), 0o644); err != nil {
		t.Fatal(err)
	}
	portableDir := t.TempDir()

	cases := []struct {
		goos, exe string
		want      Mode
	}{
		{"darwin", "/Applications/tulai.app/Contents/MacOS/tulai", ModeMacBundle},
		{"darwin", "/tmp/go-build/tulai", ModeMacCopy},
		{"windows", `C:\Users\a\AppData\Local\Programs\tulai\tulai.exe`, ModeWindowsSetup},
		{"windows", `C:\Program Files\tulai\tulai.exe`, ModeWindowsSetup},
		{"windows", `C:\Users\a\AppData\Local\Temp\go-build\tulai.exe`, ModeWindowsSetup},
		{"windows", filepath.Join(uninstallDir, "tulai.exe"), ModeWindowsSetup},
		{"windows", `C:\Users\a\AppData\Local\Programs\tulai\tulai-0.1.41-windows-amd64.exe`, ModeWindowsExe},
		{"windows", `C:\Program Files\tulai\tulai-0.1.41-windows-amd64.exe`, ModeWindowsExe},
		{"windows", filepath.Join(uninstallDir, "tulai-0.1.41-windows-amd64.exe"), ModeWindowsExe},
		{"windows", filepath.Join(portableDir, "tulai.exe"), ModeWindowsExe},
		{"windows", `D:\Portable\tulai.exe`, ModeWindowsExe},
		{"linux", "/usr/bin/tulai", ModeLinuxDeb},
		{"linux", "/opt/tulai/tulai", ModeLinuxDeb},
		{"linux", "/home/a/tulai-0.1.2-linux-amd64.AppImage", ModeLinuxBinary},
		{"linux", "/home/a/.local/tulai.app/tulai", ModeLinuxUser},
		{"linux", "/tmp/go-build/tulai", ModeLinuxUser},
	}
	for _, tc := range cases {
		if got := DetectMode(tc.goos, tc.exe); got != tc.want {
			t.Fatalf("DetectMode(%s, %s) = %s, want %s", tc.goos, tc.exe, got, tc.want)
		}
	}
}

func TestParseChecksumsWithSpaces(t *testing.T) {
	text := "" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  tulai 0.1.0.dmg\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb *tulai-0.1.0-linux-amd64.tar.gz\n" +
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc  tulai-extension-0.3.4.zip\n"
	sums, err := ParseChecksums(text)
	if err != nil {
		t.Fatal(err)
	}
	if sums["tulai.0.1.0.dmg"] != strings.Repeat("a", 64) {
		t.Fatalf("dmg sum: %v", sums)
	}
	if sums["tulai-0.1.0-linux-amd64.tar.gz"] != strings.Repeat("b", 64) {
		t.Fatalf("tar sum: %v", sums)
	}
	if sums["tulai-extension-0.3.4.zip"] == "" {
		t.Fatal("extension checksum was dropped")
	}
}

func TestPrepareDownloadsVerifiedAsset(t *testing.T) {
	payload := []byte("tulai-update-test")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	sumsText := sumHex + "  tulai-0.2.0-linux-amd64.tar.gz\n"
	sumsSum := sha256.Sum256([]byte(sumsText))
	var sawAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sawAuth = true
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "https://github.com/xxww0098/tulai") {
			t.Errorf("user agent %q on %s", r.Header.Get("User-Agent"), r.URL.Path)
		}
		switch r.URL.Path {
		case "/repos/xxww0098/tulai/releases/latest":
			rel := Release{
				Tag:  "v0.2.0",
				Name: "tulai 0.2.0",
				Body: "notes",
				Assets: []Asset{
					{Name: "tulai-extension-0.9.9.zip", State: "uploaded", BrowserDownloadURL: serverURL(r, "/nope"), Size: 1},
					{Name: "SHA256SUMS", State: "uploaded", BrowserDownloadURL: serverURL(r, "/sums"), Size: int64(len(sumsText)), Digest: "sha256:" + hex.EncodeToString(sumsSum[:])},
					{Name: "tulai-0.2.0-linux-amd64.tar.gz", State: "uploaded", BrowserDownloadURL: serverURL(r, "/asset"), Size: int64(len(payload)), Digest: "sha256:" + sumHex},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(rel)
		case "/sums":
			w.Write([]byte(sumsText))
		case "/asset":
			w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	client := NewClient("0.1.0")
	client.API = srv.URL
	client.DownloadDir = dir
	got, err := client.Prepare(context.Background(), "0.1.0", ModeLinuxUser, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if got.UpToDate || got.Asset.Name != "tulai-0.2.0-linux-amd64.tar.gz" || got.SHA256 != sumHex {
		t.Fatalf("prepared %+v", got)
	}
	if err := VerifyFile(got.Path, got.SHA256); err != nil {
		t.Fatalf("VerifyFile(%s): %v", got.Path, err)
	}
	if err := VerifyFile(got.Path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("VerifyFile accepted a mismatched digest")
	}
	body, err := os.ReadFile(got.Path)
	if err != nil || !bytes.Equal(body, payload) {
		t.Fatalf("file %q err %v", body, err)
	}
	if sawAuth {
		t.Fatal("sent an Authorization header")
	}

	same, err := client.Prepare(context.Background(), "0.2.0", ModeLinuxUser, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !same.UpToDate {
		t.Fatal("equal version was offered as an update")
	}
}

func TestPrepareRejectsBadChecksumAndForeignURL(t *testing.T) {
	payload := []byte("nope")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	sumsText := strings.Repeat("ab", 32) + "  tulai-0.2.0-linux-amd64.tar.gz\n"
	sumsSum := sha256.Sum256([]byte(sumsText))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/xxww0098/tulai/releases/latest":
			rel := Release{
				Tag: "v0.2.0",
				Assets: []Asset{
					{Name: "SHA256SUMS", State: "uploaded", BrowserDownloadURL: serverURL(r, "/sums"), Size: int64(len(sumsText)), Digest: "sha256:" + hex.EncodeToString(sumsSum[:])},
					{Name: "tulai-0.2.0-linux-amd64.tar.gz", State: "uploaded", BrowserDownloadURL: serverURL(r, "/asset"), Size: int64(len(payload)), Digest: "sha256:" + sumHex},
				},
			}
			json.NewEncoder(w).Encode(rel)
		case "/sums":
			w.Write([]byte(sumsText))
		case "/asset":
			w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := NewClient("0.1.0")
	client.API = srv.URL
	client.DownloadDir = t.TempDir()
	if _, err := client.Prepare(context.Background(), "0.1.0", ModeLinuxUser, "amd64"); err == nil {
		t.Fatal("accepted a file whose digest disagreed with SHA256SUMS")
	}

	if err := client.allowAssetURL("https://evil.example/tulai.tar.gz", "v0.2.0", "tulai.tar.gz"); err == nil {
		t.Fatal("accepted a download host outside GitHub")
	}
	if err := client.allowAssetURL("https://github.com/other/tulai/releases/download/v0.2.0/tulai.tar.gz", "v0.2.0", "tulai.tar.gz"); err == nil {
		t.Fatal("accepted another repository")
	}
	if err := client.allowAssetURL("http://github.com/xxww0098/tulai/releases/download/v0.2.0/tulai.tar.gz", "v0.2.0", "tulai.tar.gz"); err == nil {
		t.Fatal("accepted plain HTTP")
	}
}

func TestRedirectStaysOnAllowedHosts(t *testing.T) {
	client := NewClient("0.1.0")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/file", http.StatusFound)
	}))
	defer srv.Close()
	asset := Asset{Name: "SHA256SUMS", BrowserDownloadURL: srv.URL + "/sums", Size: 1}
	if err := client.downloadFile(context.Background(), "v0.1.0", asset, filepath.Join(t.TempDir(), "SHA256SUMS")); err == nil {
		t.Fatal("followed a redirect off GitHub")
	}
}

func TestInstallLinuxUserArchive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell binary and symlink test")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "app.tar.gz")
	writeTar(t, archive, map[string]string{
		"tulai":         "#!/bin/sh\necho updated\n",
		"tulai.desktop": "[Desktop Entry]\nType=Application\nName=tulai\nExec=tulai\nIcon=\n",
	})
	home := filepath.Join(dir, "home")
	exe := filepath.Join(home, ".local", "tulai.app", "tulai")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := Install(Options{
		Mode:       ModeLinuxUser,
		Executable: exe,
		AssetPath:  archive,
		Version:    "0.2.0",
		Home:       home,
		DataHome:   filepath.Join(home, ".local", "share"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Quit || out.Helper != "/bin/sh" || out.Relaunch {
		t.Fatalf("in-place user install did not arrange a restart: %+v", out)
	}
	body, err := os.ReadFile(filepath.Join(home, ".local", "tulai.app", "tulai"))
	if err != nil || !strings.Contains(string(body), "updated") {
		t.Fatalf("installed binary %q err %v", body, err)
	}
	link, err := os.Readlink(filepath.Join(home, ".local", "bin", "tulai"))
	if err != nil || link != filepath.Join(home, ".local", "tulai.app", "tulai") {
		t.Fatalf("symlink %q err %v", link, err)
	}
	desktop, err := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "tulai.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	wantExec := `Exec="` + filepath.Join(home, ".local", "tulai.app", "tulai") + `"`
	if !strings.Contains(string(desktop), wantExec) || !strings.Contains(string(desktop), "Name=tulai") {
		t.Fatalf("desktop entry:\n%s", desktop)
	}
	info, err := os.Stat(filepath.Join(home, ".local", "tulai.app", "tulai"))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("binary is not executable: %v %v", info, err)
	}
}

func TestInstallRejectsTarPathEscape(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "bad.tar.gz")
	writeTar(t, archive, map[string]string{"../tulai": "nope"})
	if _, err := Install(Options{
		Mode:      ModeLinuxUser,
		AssetPath: archive,
		Version:   "0.2.0",
		Home:      filepath.Join(dir, "home"),
	}); err == nil {
		t.Fatal("installed a tar that escapes the app directory")
	}
	if _, err := os.Stat(filepath.Join(dir, "home", ".local", "tulai")); err == nil {
		t.Fatal("escaped file was written")
	}
}

func TestInstallDebIsManual(t *testing.T) {
	dir := t.TempDir()
	deb := filepath.Join(dir, "tulai_0.2.0_amd64.deb")
	if err := os.WriteFile(deb, []byte("deb"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	out, err := Install(Options{Mode: ModeLinuxDeb, AssetPath: deb, Version: "0.2.0", Executable: "/usr/bin/tulai"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Relaunch || out.Quit || !strings.Contains(out.ManualCommand, "sudo dpkg -i ") || out.OpenPath == "" {
		t.Fatalf("deb outcome: %+v", out)
	}
	if _, err := os.Stat(out.InstalledPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "home", ".local", "tulai.app")); err == nil {
		t.Fatal("deb install wrote a user app")
	}
}

func TestWindowsReplaceScript(t *testing.T) {
	script := WindowsScript()
	for _, needle := range []string{
		"Get-Process", "$staged", "Move-FileWithRetry $staged $Destination 80",
		"Start-Target $Destination", "Start-Process -FilePath $Installer", ".previous",
		// Wait on parent process handle first, with bounded polling fallback for PID recycling.
		"$parentProc = Get-Process -Id $ProcessId -ErrorAction SilentlyContinue",
		"$parentExited = $parentProc.WaitForExit(120000)",
		"$tries -lt 300",
		// The silent install goes over the copy the user runs, and the app
		// is opened again: a silent install skips the finish page.
		"$installArgs = '/S /D=' + $dir",
		"if ($Source -eq '') {",
		"$ok = (-not (Test-ProcessExited $proc)) -or [System.IO.File]::Exists($stamp)",
		// Hardened verification, retry, rename-aside, literal .NET file ops, and PS 5.1 ExitCode handling.
		"[string]$ExpectedVersion = ''",
		"function Get-FileSha256",
		"function Get-ExeVersion",
		"[System.IO.File]::Open($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::Read)",
		"Start-Sleep -Milliseconds 50",
		"$info2 = [System.Diagnostics.FileVersionInfo]::GetVersionInfo($Path)",
		"function Test-UpdatedTarget",
		"function Prepare-BackupPath",
		"function Move-FileWithRetry",
		"function Copy-FileWithRetry",
		"function Restore-Backup",
		"function Test-ProcessExited",
		"function Get-Win32ErrorCode",
		"ErrorRecord",
		"function Invoke-SilentInstaller",
		"function Confirm-Started",
		"New-Object System.Diagnostics.ProcessStartInfo",
		"$psi.UseShellExecute = $false",
		"[System.Diagnostics.Process]::Start($psi)",
		"$exited = $p.WaitForExit(300000)",
		"$p.WaitForExit()",
		"$p.Kill()",
		"if ($code -eq -3 -or $code -eq -4) { break }",
		"for ($j = 0; $j -lt 50; $j++)",
		"[System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete",
		"[System.IO.File]::Move($From, $To)",
		"[System.IO.File]::Copy($From, $To, $true)",
		"Start-Target([string]$Path, [int]$Retries = 40)",
		"$null = $p.Handle",
		"Start-Process -FilePath $Installer -ArgumentList ('/D=' + $dir)",
		// Start and final-result diagnostic logs.
		"Write-UpdateLog ('start mode='",
		"result=ok mode=setup",
		"result=ok mode=portable",
		"result=ok mode=relaunch",
		"result=rollback mode=setup",
		"result=rollback mode=portable",
		"result=cancelled mode=setup",
		"result=fallback_interactive mode=setup",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("script missing %s:\n%s", needle, script)
		}
	}
	// Regression guard: PowerShell 5.1 treats '[' and ']' in Copy-Item / Move-Item
	// -Destination as wildcards, which breaks installs in folders like "Portable [1]".
	for _, forbidden := range []string{"Move-Item", "Copy-Item"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("WindowsScript must not use %s (breaks PS 5.1 bracket paths):\n%s", forbidden, script)
		}
	}
	for i := 0; i < len(script); i++ {
		if script[i] >= 0x80 {
			t.Fatalf("WindowsScript must stay ASCII; found byte 0x%02x at offset %d", script[i], i)
		}
	}
	assertBalancedPowerShell(t, script)
	args := WindowsHelperArgs("replace.ps1", 42, `D:\Portable\new.exe`, `D:\Portable\tulai.exe`, "")
	for _, want := range []string{"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "42", `D:\Portable\tulai.exe`} {
		if !slices.Contains(args, want) {
			t.Fatalf("args missing %q: %#v", want, args)
		}
	}
	out, err := Install(Options{
		Mode:       ModeWindowsExe,
		Executable: `D:\Portable\tulai.exe`,
		AssetPath:  filepath.Join(t.TempDir(), "missing-not-read"),
		Version:    "0.2.0",
		PID:        42,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupHelperScript := func(helperArgs []string) {
		for i := 0; i+1 < len(helperArgs); i++ {
			if helperArgs[i] == "-File" {
				_ = os.RemoveAll(filepath.Dir(helperArgs[i+1]))
			}
		}
	}
	t.Cleanup(func() { cleanupHelperScript(out.HelperArgs) })
	if !out.Quit || out.Helper != "powershell.exe" || !slices.Contains(out.HelperArgs, "42") || !slices.Contains(out.HelperArgs, "-NonInteractive") {
		t.Fatalf("windows outcome: %+v", out)
	}
	if !slices.Contains(out.HelperArgs, "-ExpectedVersion") || !slices.Contains(out.HelperArgs, "0.2.0") {
		t.Fatalf("portable helper args missing -ExpectedVersion 0.2.0: %#v", out.HelperArgs)
	}

	setupOut, err := Install(Options{
		Mode:       ModeWindowsSetup,
		Executable: `C:\Users\a\AppData\Local\Programs\tulai\tulai.exe`,
		AssetPath:  filepath.Join(t.TempDir(), "tulai.Setup.0.2.0.amd64.exe"),
		Version:    "0.2.0",
		PID:        42,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupHelperScript(setupOut.HelperArgs) })
	if !setupOut.Quit || setupOut.Helper != "powershell.exe" || !slices.Contains(setupOut.HelperArgs, "-Installer") || !slices.Contains(setupOut.HelperArgs, "-ExpectedVersion") || !slices.Contains(setupOut.HelperArgs, "0.2.0") {
		t.Fatalf("setup outcome unexpected: %+v", setupOut)
	}

	relaunchOut, err := PrepareWindowsRelaunch(`D:\Custom\tulai\tulai.exe`, 42)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupHelperScript(relaunchOut.HelperArgs) })
	if !relaunchOut.Quit || relaunchOut.Helper != "powershell.exe" || slices.Contains(relaunchOut.HelperArgs, "-Source") || !slices.Contains(relaunchOut.HelperArgs, `D:\Custom\tulai\tulai.exe`) {
		t.Fatalf("relaunch outcome: %+v", relaunchOut)
	}
	// The portable file is not opened until PowerShell runs.
	if runtime.GOOS == "windows" {
		t.Log("script prepared for the Windows replacer")
	}
}

func TestMacDestination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX path separator test")
	}
	bundle, inPlace := MacDestination("/Applications/tulai.app/Contents/MacOS/tulai", "/Users/a")
	if bundle != "/Applications/tulai.app" || !inPlace {
		t.Fatalf("bundle dest %s inPlace %v", bundle, inPlace)
	}
	copy, inPlace := MacDestination("/tmp/tulai", "/Users/a")
	if copy != "/Users/a/Applications/tulai.app" || inPlace {
		t.Fatalf("copy dest %s inPlace %v", copy, inPlace)
	}
	root := t.TempDir()
	app := filepath.Join(root, "mounted", "tulai.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := FindBundle(root, "tulai.app")
	if err != nil || found != app {
		t.Fatalf("found %s err %v", found, err)
	}
}

func TestLiveLatestRelease(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	client := NewClient("0.1.0")
	client.DownloadDir = t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rel, err := client.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	version, err := rel.Version()
	if err != nil {
		t.Fatal(err)
	}
	cmp, err := Compare(version, "0.1.3")
	if err != nil || cmp < 0 {
		t.Fatalf("latest = %q, want >= 0.1.3 (%v)", version, err)
	}
	// 0.1.4 is the first release whose assets use the tulai names.
	if cmp, err = Compare(version, "0.1.4"); err != nil || cmp < 0 {
		return
	}
	// 页面脚本已内置。当前发布包含两种架构的安装器、便携版和一份 SHA256SUMS。
	sums, err := client.checksums(ctx, rel)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []Kind{KindWindowsExe, KindWindowsSetup}
	arches := []string{"amd64", "arm64"}
	if n := len(kinds) * len(arches); len(sums) != n || len(rel.Assets) != n+1 {
		t.Fatalf("%s: got %d assets and %d checksums, want %d Windows files and SHA256SUMS", rel.Tag, len(rel.Assets), len(sums), n)
	}
	for _, kind := range kinds {
		for _, arch := range arches {
			asset, err := Select(rel.Assets, kind, version, arch)
			if err != nil {
				t.Fatalf("live asset %s %s: %v", kind, arch, err)
			}
			sum := sums[NormalizeAssetName(asset.Name)]
			if len(sum) != 64 {
				t.Fatalf("SHA256SUMS missing %s", asset.Name)
			}
			if digest, ok := digestHex(asset.Digest); asset.Digest != "" && (!ok || !sameHex(sum, digest)) {
				t.Fatalf("%s: SHA256SUMS %s disagrees with GitHub digest %s", asset.Name, sum, asset.Digest)
			}
		}
	}
}

func assertBalancedPowerShell(t *testing.T, script string) {
	t.Helper()
	var braces, parens int
	inSingle, inDouble := false, false
	for _, rawLine := range strings.Split(strings.ReplaceAll(script, "\r\n", "\n"), "\n") {
		for i := 0; i < len(rawLine); i++ {
			ch := rawLine[i]
			if inSingle {
				if ch == '\'' {
					if i+1 < len(rawLine) && rawLine[i+1] == '\'' {
						i++
						continue
					}
					inSingle = false
				}
				continue
			}
			if inDouble {
				if ch == '`' && i+1 < len(rawLine) {
					i++
					continue
				}
				if ch == '"' {
					inDouble = false
				}
				continue
			}
			if ch == '#' {
				break
			}
			switch ch {
			case '\'':
				inSingle = true
			case '"':
				inDouble = true
			case '{':
				braces++
			case '}':
				braces--
				if braces < 0 {
					t.Fatalf("unmatched '}' on line: %s", rawLine)
				}
			case '(':
				parens++
			case ')':
				parens--
				if parens < 0 {
					t.Fatalf("unmatched ')' on line: %s", rawLine)
				}
			}
		}
		if inSingle || inDouble {
			t.Fatalf("unterminated string on line: %s", rawLine)
		}
	}
	if braces != 0 || parens != 0 {
		t.Fatalf("unbalanced delimiters in WindowsScript: braces=%d parens=%d", braces, parens)
	}
}

func serverURL(r *http.Request, p string) string {
	return "http://" + r.Host + p
}

func writeTar(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
