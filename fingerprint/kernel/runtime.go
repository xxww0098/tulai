package kernel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

const runtimeDirPrefix = "runtime-"

func Supported(goos, goarch string) bool {
	if _, ok := nodeArtifacts[goos+"/"+goarch]; !ok {
		return false
	}
	_, ok := pinnedBuilds[goos+"/"+goarch]
	return ok
}

func runtimeMarkerBase(dataDir string) string {
	return filepath.Join(dataDir, "runtime", "chromium", "moltskin-"+Version()+"-"+driverVersion+"-"+nodeVersion+"-"+runtime.GOOS+"-"+runtime.GOARCH)
}

// Resolve only the application's own runtime tree. Check each component
// before creating a child, so an alias cannot reactivate an old installation
// or redirect installer writes. The caller owns the choice of dataDir.
func runtimeMarker(dataDir string, create bool) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		return "", errors.New("没有应用数据目录")
	}
	marker, err := filepath.Abs(runtimeMarkerBase(dataDir))
	if err != nil {
		return "", err
	}
	root := filepath.Dir(marker)
	for _, dir := range []string{filepath.Dir(root), root} {
		if create {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return "", err
			}
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", errors.New("Chromium 运行环境必须使用独立目录")
		}
	}
	return marker, nil
}

func Installed(dataDir string) (Runtime, bool) {
	dir, err := runtimeMarker(dataDir, false)
	if err != nil {
		return Runtime{}, false
	}
	return installedRuntime(dir)
}

func installedRuntime(versionDir string) (Runtime, bool) {
	marker, err := state.Read(versionDir+".active", 256)
	name := string(marker)
	if err == nil && strings.HasPrefix(name, runtimeDirPrefix) && filepath.IsLocal(name) && filepath.Base(name) == name {
		dir := filepath.Join(filepath.Dir(versionDir), name)
		if info, err := os.Lstat(dir); err == nil && info.IsDir() {
			if rt, ok := runtimeAt(dir); ok {
				return rt, true
			}
		}
	}
	return Runtime{}, false
}

func runtimeAt(dir string) (Runtime, bool) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || !managedFile(dir, nodePath("")) || nodePackageVersion(dir, "playwright-core") != driverVersion {
		return Runtime{}, false
	}
	return activeKernel(dir)
}

func kernelMirrors() ([]string, bool) {
	value := strings.TrimSpace(os.Getenv("TULAI_FINGERPRINT_MIRROR"))
	if value == "" {
		return append([]string(nil), kernelMirrorDefaults...), false
	}
	if strings.EqualFold(value, "off") || strings.EqualFold(value, "none") {
		return nil, false
	}
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(value, ",") {
		base := strings.TrimRight(strings.TrimSpace(part), "/")
		if base == "" || seen[base] {
			continue
		}
		seen[base] = true
		out = append(out, base)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// Ensure builds an independent Chromium runtime using
// the pinned Node + playwright-core driver and a SHA-256 verified upstream binary.
func Ensure(ctx context.Context, dataDir, proxy string, progress func(Progress)) (Runtime, error) {
	build, ok := pinnedBuilds[currentPlatform]
	nodeArt, hasNode := nodeArtifacts[currentPlatform]
	if !ok || !hasNode {
		return Runtime{}, fmt.Errorf("Chromium 暂不支持 %s（目前支持 Windows x64、macOS Apple Silicon 和 Linux x64）", currentPlatform)
	}
	final, err := runtimeMarker(dataDir, true)
	if err != nil {
		return Runtime{}, err
	}
	root := filepath.Dir(final)
	unlock, err := state.Lock(ctx, filepath.Join(root, ".install.lock"), func() { reportStage(progress, StageWaiting, stageText(StageWaiting)) })
	if err != nil {
		return Runtime{}, err
	}
	defer unlock()
	if rt, ok := installedRuntime(final); ok {
		return rt, writeDriver(rt.Dir)
	}
	stage, err := os.MkdirTemp(root, runtimeDirPrefix)
	if err != nil {
		return Runtime{}, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := prepareRuntime(ctx, stage, proxy, nodeArt, progress); err != nil {
		return Runtime{}, err
	}

	offline := strings.TrimSpace(os.Getenv("TULAI_FINGERPRINT_ARCHIVE"))
	if _, err := installKernel(ctx, stage, Release{Version: Version(), build: build}, proxy, offline, progress, probeKernel); err != nil {
		return Runtime{}, fmt.Errorf("安装 Chromium 内核: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Runtime{}, err
	}
	rt, err := publishRuntime(stage, final)
	if err != nil {
		return Runtime{}, err
	}
	published = true
	if progress != nil {
		progress(Progress{Stage: StageDone, Text: "Chromium 已就绪", Done: 1, Total: 1})
	}
	return rt, nil
}

// Windows can hold the prepared directory open. Publish its name and keep the files in place.
func publishRuntime(dir, versionDir string) (Runtime, error) {
	rt, ok := runtimeAt(dir)
	if !ok {
		return Runtime{}, errors.New("Chromium 安装不完整")
	}
	if err := state.Write(versionDir+".active", []byte(filepath.Base(dir))); err != nil {
		return Runtime{}, fmt.Errorf("启用已校验的 Chromium 运行环境: %w", err)
	}
	return rt, nil
}
