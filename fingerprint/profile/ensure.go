package profile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

// Ensure reuses a completed identity without taking any generation locks. Only
// the first launch needs to inspect other profiles.
func Ensure(ctx context.Context, dir string, roots []string) (Profile, error) {
	if err := ctx.Err(); err != nil {
		return Profile{}, err
	}
	if err := prepareDir(dir); err != nil {
		return Profile{}, err
	}
	p, err := Read(dir)
	if err != nil || p.Seed != 0 {
		return p, err
	}
	if platforms[hostPlatform()] == nil {
		return Profile{}, errors.New("不支持当前浏览器平台")
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return Profile{}, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return Profile{}, err
	}
	roots, err = existingRoots(dir, roots)
	if err != nil {
		return Profile{}, err
	}
	// The download profile and account profiles can have different parents.
	// Take every shared generation lock in the same order before the edit lock.
	for _, root := range roots {
		unlock, err := state.Lock(ctx, filepath.Join(root, generationLock), nil)
		if err != nil {
			return Profile{}, err
		}
		defer unlock()
	}
	unlock, err := state.Lock(ctx, filepath.Join(dir, editLock), nil)
	if err != nil {
		return Profile{}, err
	}
	defer unlock()
	p, err = Read(dir)
	if err != nil || p.Seed != 0 {
		return p, err
	}
	existing, err := siblings(ctx, dir, roots)
	if err != nil {
		return Profile{}, err
	}
	p.Identity, err = generate(hostPlatform(), p.Preferences, existing)
	if err != nil {
		return Profile{}, err
	}
	if err := p.Identity.validate(hostPlatform()); err != nil {
		return Profile{}, err
	}
	if err := p.save(ctx, dir); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func hostPlatform() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

func existingRoots(dir string, extra []string) ([]string, error) {
	self, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	var roots []string
	var seen []os.FileInfo
	add := func(name string) error {
		if strings.TrimSpace(name) == "" {
			return nil
		}
		abs, err := filepath.Abs(name)
		if err != nil {
			return err
		}
		info, err := os.Lstat(abs)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("无效的指纹资料根目录 %s", filepath.Base(abs))
		}
		// Never wait on the same lock twice, including through parent aliases.
		if slices.ContainsFunc(seen, func(other os.FileInfo) bool { return os.SameFile(info, other) }) {
			return nil
		}
		seen = append(seen, info)
		if os.SameFile(info, self) {
			roots = append(roots, dir)
			return nil
		}
		root, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return err
		}
		roots = append(roots, root)
		return nil
	}
	for _, name := range extra {
		if err := add(name); err != nil {
			return nil, err
		}
	}
	// A standalone profile must never read or lock its parent, even when
	// supplied as a relative path or through a different spelling of the parent.
	if !slices.Contains(roots, dir) {
		if err := add(filepath.Dir(dir)); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(roots, func(a, b string) int {
		if order := strings.Compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	return roots, nil
}

func siblings(ctx context.Context, dir string, roots []string) ([]Identity, error) {
	seen := map[string]bool{dir: true}
	var result []Identity
	visit := func(name string) error {
		if seen[name] {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		seen[name] = true
		p, err := Read(name)
		if err != nil {
			return fmt.Errorf("读取已有账号 %s 的指纹失败: %w", filepath.Base(name), err)
		}
		if p.Seed > 0 {
			result = append(result, p.Identity)
		}
		return nil
	}
	for _, root := range roots {
		if err := visit(root); err != nil {
			return nil, err
		}
		if _, err := os.Lstat(filepath.Join(root, profileFile)); root == dir || err == nil {
			continue // a single account, not a collection of Chromium subprofiles
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				if err := visit(filepath.Join(root, entry.Name())); err != nil {
					return nil, err
				}
			}
		}
	}
	return result, nil
}
