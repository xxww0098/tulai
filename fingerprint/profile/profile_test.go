package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPreferencesKeepIdentity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	if p, err := Read(dir); err != nil || p != (Profile{}) {
		t.Fatalf("uninitialized profile = %+v, %v", p, err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a read created an account directory")
	}
	before, err := Ensure(t.Context(), dir, nil)
	if err != nil || before.Seed == 0 {
		t.Fatal(before, err)
	}
	prefs := Preferences{Lang: " en-US ", Timezone: " Europe/Paris ", WindowWidth: 1296, WindowHeight: 730, ColorScheme: "dark"}
	if err := prefs.Save(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	p, err := Ensure(t.Context(), dir, nil)
	if err != nil || p.Identity != before.Identity || p.Lang != "en-US" || p.Timezone != "Europe/Paris" || p.WindowHeight != 730 {
		t.Fatalf("profile = %+v, %v", p, err)
	}
	if err := (Preferences{}).Save(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	q, err := Ensure(t.Context(), dir, nil)
	if err != nil || q.Preferences != (Preferences{}) || q.Identity != p.Identity {
		t.Fatalf("clearing preferences lost identity: %+v, %v", q, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, profileFile))
	if err != nil || !strings.Contains(string(data), `"identity": {`) || !strings.Contains(string(data), `"hardwareConcurrency":`) || !strings.Contains(string(data), `"preferences": {}`) {
		t.Fatalf("unexpected profile format %s: %v", data, err)
	}
}

func TestRejectInvalidPreferencesAndCorruptProfiles(t *testing.T) {
	for _, prefs := range []Preferences{{Lang: "bad tag"}, {Timezone: "Local"}, {Timezone: "not/a/zone"}, {WindowWidth: 800}, {WindowWidth: 3, WindowHeight: 32769}, {ColorScheme: "invalid"}} {
		if err := prefs.Save(t.Context(), t.TempDir()); err == nil {
			t.Fatalf("accepted %+v", prefs)
		}
	}
	for _, raw := range []string{"", "null", "[]", "{", "{}", `{"preferences":null}`, `{"preferences":{}}{}`,
		`{"preferences":{},"identity":null}`, `{"preferences":{},"identity":{"seed":123}}`,
		`{"preferences":{"windowWidth":1024}}`, `{"preferences":{"timezone":"bad/timezone"}}`,
		`{"preferences":{},"identity":{"hardwareConcurrency":8,"deviceMemory":8}}`,
		`{"preferences":{},"identity":{"seed":2147483648}}`, `{"preferences":{"colorScheme":"bogus"}}`,
		`{"preferences":{},"identity":{"seed":123,"deviceMemory":8,"hardwareConcurrency":8,"screen":{}}}`,
		`{"preferences":{"window_width":123}}`, `{"seed":42}`} {
		dir := t.TempDir()
		put(t, dir, profileFile, raw)
		if _, err := Ensure(t.Context(), dir, nil); err == nil {
			t.Errorf("accepted %q", raw)
		}
		if err := (Preferences{}).Save(t.Context(), dir); err == nil {
			t.Errorf("saved over %q", raw)
		}
		data, _ := os.ReadFile(filepath.Join(dir, profileFile))
		if string(data) != raw {
			t.Fatalf("corrupt file rewritten: %q", data)
		}
	}
}

func TestFirstLaunchOnlyUsesProfilePreferences(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	// Unrelated and obsolete metadata is neither consumed nor modified.
	for _, name := range []string{".browserkernel.json", ".tulai-fingerprint.json"} {
		put(t, dir, name, "{invalid")
	}
	prefs := Preferences{Lang: "zh-CN", Timezone: "Asia/Shanghai", WindowWidth: 1280, WindowHeight: 800, ColorScheme: "system"}
	if err := prefs.Save(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	saved, err := Read(dir)
	if err != nil || saved.Identity != (Identity{}) || saved.Preferences != prefs {
		t.Fatal(saved, err)
	}
	p, err := Ensure(t.Context(), dir, nil)
	if err != nil || p.Seed == 0 || p.Preferences != prefs {
		t.Fatalf("first launch: %+v, %v", p, err)
	}
	for _, name := range []string{".browserkernel.json", ".tulai-fingerprint.json"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != "{invalid" {
			t.Fatalf("touched %s: %v", name, err)
		}
	}
	again, err := Ensure(t.Context(), dir, nil)
	if err != nil || again != p {
		t.Fatalf("profile drifted: %+v %v", again, err)
	}
}

func TestPresetConsistencyAndDiversity(t *testing.T) {
	for platform := range platforms {
		t.Run(platform, func(t *testing.T) {
			var prior []Identity
			for range 100 {
				id, err := generate(platform, Preferences{}, prior)
				if err != nil || id.validate(platform) != nil || id.Seed < minSeed {
					t.Fatalf("invalid desktop %+v: %v", id, err)
				}
				for _, old := range prior {
					if id.Seed == old.Seed || (id.Screen.WindowHeight == old.Screen.WindowHeight && id.Screen.WindowWidth == old.Screen.WindowWidth) {
						t.Fatalf("duplicate seed or window %+v, %+v", old, id)
					}
					if len(prior) == 1 && (id.DeviceMemory == old.DeviceMemory || id.HardwareConcurrency == old.HardwareConcurrency || id.Screen.Width == old.Screen.Width && id.Screen.Height == old.Screen.Height && id.Screen.DPR == old.Screen.DPR) {
						t.Fatalf("sibling collision: %+v, %+v", old, id)
					}
				}
				prior = append(prior, id)
			}
			id, err := generate(platform, Preferences{WindowWidth: 2048, WindowHeight: 1280}, prior)
			if err != nil || id.Screen.Width < 2048 || id.Screen.Height-id.Screen.AvailBottom-id.Screen.AvailTop < 1280 {
				t.Fatalf("failed to select a fitting display: %+v, %v", id.Screen, err)
			}
		})
	}
}

func TestProfileLockCancellationAndConcurrentEdit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	put(t, dir, profileFile, `{"preferences":{"lang":"zh-CN"}}`)
	unlock, err := state.TryLock(filepath.Join(dir, editLock))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (Preferences{}).Save(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled edit: %v", err)
	}
	unlock()
	var wg sync.WaitGroup
	ids := make([]Identity, 8)
	for i := range ids {
		wg.Go(func() {
			p, err := Ensure(t.Context(), dir, nil)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = p.Identity
		})
	}
	prefs := Preferences{Lang: "fr-FR", Timezone: "Europe/Paris"}
	if err := prefs.Save(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	p, err := Read(dir)
	if err != nil || p.Preferences != prefs || p.Seed == 0 {
		t.Fatalf("lost edit or seed: %+v, %v", p, err)
	}
	for _, id := range ids {
		if p.Identity != id {
			t.Fatalf("concurrent first launch created %+v and %+v", p.Identity, id)
		}
	}
}

func TestCrossProcessMultiRootIsolation(t *testing.T) {
	const worker = "TULAI_TEST_PROFILE_WORKER"
	if encoded := os.Getenv(worker); encoded != "" {
		var args []string
		if err := json.Unmarshal([]byte(encoded), &args); err != nil {
			t.Fatal(err)
		}
		if _, err := Ensure(t.Context(), args[0], args[1:]); err != nil {
			t.Fatal(err)
		}
		return
	}
	root := t.TempDir()
	accounts, standalone := filepath.Join(root, "BrowserData", "Fingerprint"), filepath.Join(root, "StandaloneProfile")
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dirs := []string{standalone}
	for i := range 4 {
		dirs = append(dirs, filepath.Join(accounts, fmt.Sprintf("account-%d", i)))
	}
	var wg sync.WaitGroup
	for i, dir := range dirs {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		args := []string{dir, accounts, standalone}
		if i%2 == 0 {
			args[1], args[2] = args[2], args[1]
		}
		data, _ := json.Marshal(args)
		wg.Go(func() {
			cmd := exec.CommandContext(t.Context(), bin, "-test.run=^TestCrossProcessMultiRootIsolation$")
			cmd.Env = append(os.Environ(), worker+"="+string(data))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("profile worker: %v\n%s", err, out)
			}
		})
	}
	wg.Wait()
	seeds := map[uint32]bool{}
	desktops := map[geometry]bool{}
	for _, dir := range dirs {
		p, err := Read(dir)
		if err != nil || p.Identity.validate(hostPlatform()) != nil || seeds[p.Seed] {
			t.Fatalf("invalid or repeated desktop: %+v, %v", p, err)
		}
		seeds[p.Seed] = true
		k := geometry{p.Screen.Width, p.Screen.Height, p.Screen.DPR}
		if desktops[k] {
			t.Fatalf("profile roots generated the same display concurrently: %+v", k)
		}
		desktops[k] = true
	}
}

func TestCompletedAccountDoesNotScanOrRewriteSiblingProfiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "account-1")
	original, err := Ensure(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, profileFile)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "account-2"), profileFile, "broken")
	locked, err := state.TryLock(filepath.Join(root, generationLock))
	if err != nil {
		t.Fatal(err)
	}
	defer locked()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	reloaded, err := Ensure(ctx, dir, []string{root})
	if err != nil || original != reloaded {
		t.Fatalf("warm launch changed identity %+v: %v", reloaded, err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(info, after) {
		t.Fatal("rewrote identity on warm launch")
	}
}

func TestStandaloneRootDoesNotInspectParent(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	put(t, filepath.Join(root, "unrelated"), profileFile, "unrelated data")
	account := "StandaloneProfile"
	saved, err := Ensure(t.Context(), account, []string{account})
	if err != nil || saved.Seed == 0 {
		t.Fatalf("standalone profile = %+v, %v", saved, err)
	}
	if _, err := os.Lstat(filepath.Join(root, generationLock)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("standalone profile touched its parent: %v", err)
	}
}

func TestCollisionRootAliasesAndUnsafeDirectories(t *testing.T) {
	root := t.TempDir()
	accounts := filepath.Join(root, "Fingerprint")
	account := filepath.Join(accounts, "account-1")
	if err := os.MkdirAll(account, 0o700); err != nil {
		t.Fatal(err)
	}
	roots, err := existingRoots(account, []string{accounts, filepath.Join(accounts, "."), filepath.Join(root, "missing")})
	if err != nil || len(roots) != 1 {
		t.Fatalf("roots = %q, %v", roots, err)
	}
	outside := t.TempDir()
	link := filepath.Join(root, "StandaloneProfile")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}
	if _, err := Ensure(t.Context(), account, []string{link}); err == nil {
		t.Fatal("accepted linked collision root")
	}
	if err := (Preferences{}).Save(t.Context(), link); err == nil {
		t.Fatal("accepted linked profile")
	}
	if files, err := os.ReadDir(outside); err != nil || len(files) != 0 {
		t.Fatalf("changed files outside root: %v, %v", files, err)
	}
}

func TestOversizedWindowDoesNotRemoveDesktopInsets(t *testing.T) {
	id, err := generate("macos", Preferences{WindowWidth: 32768, WindowHeight: 32768}, nil)
	if err != nil || id.Screen.AvailBottom == 0 || id.validate("macos") != nil {
		t.Fatalf("unusable desktop: %+v %v", id.Screen, err)
	}
}

func TestIdentityRejectsMixedDesktopWithoutChangingSavedData(t *testing.T) {
	for platform := range platforms {
		t.Run(platform, func(t *testing.T) {
			id, err := generate(platform, Preferences{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if id.validate(platform) != nil {
				t.Fatal("valid preset was refused")
			}
			badHardware := id
			badHardware.HardwareConcurrency, badHardware.DeviceMemory = 10, 8
			if platform == "macos" {
				badHardware.HardwareConcurrency, badHardware.DeviceMemory = 4, 4
			}
			if badHardware.validate(platform) == nil {
				t.Fatal("accepted hardware from a different desktop platform")
			}
			badDisplay := id
			badDisplay.Screen.Width++
			if badDisplay.validate(platform) == nil {
				t.Fatal("accepted non-preset display combined with another desktop")
			}
		})
	}
	dir := t.TempDir()
	saved, err := Ensure(t.Context(), dir, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	saved.Screen.Width++
	bad, _ := json.Marshal(saved)
	put(t, dir, profileFile, string(bad))
	if _, err := Ensure(t.Context(), dir, nil); err == nil {
		t.Fatal("unexpected silent repair")
	}
	if err := (Preferences{Lang: "zh-CN"}).Save(t.Context(), dir); err == nil {
		t.Fatal("saved preferences over invalid identity")
	}
	if after, err := os.ReadFile(filepath.Join(dir, profileFile)); err != nil || string(after) != string(bad) {
		t.Fatalf("profile was changed: %s, %v", after, err)
	}
}
