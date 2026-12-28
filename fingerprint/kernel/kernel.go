package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
	"github.com/xxww0098/tulai/fingerprint/profile"
)

type activation struct {
	Version string `json:"version"`
	Path    string `json:"path"`
}

// Require a real executable in the managed tree. A marker must never point
// at an arbitrary program, even via a directory symlink inside versions/.
func managedFile(root, relative string) bool {
	if !filepath.IsLocal(relative) || filepath.Clean(relative) != relative {
		return false
	}
	for dir := filepath.Dir(relative); dir != "."; dir = filepath.Dir(dir) {
		info, err := os.Lstat(filepath.Join(root, dir))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(root, relative))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// One atomic marker publishes a release and the verified predecessors still
// available to pinned accounts. Never discover executables by scanning disk.
type activationIndex struct {
	activation
	Previous []activation `json:"previous,omitempty"`
}

const maxActivationSize = 256 << 10

func installedBuilds(dir string) activationIndex {
	kernels := filepath.Join(dir, "kernels")
	if info, err := os.Lstat(kernels); err != nil || !info.IsDir() {
		return activationIndex{}
	}
	raw, err := state.Read(filepath.Join(kernels, "active.json"), maxActivationSize)
	var index activationIndex
	if err != nil || json.Unmarshal(raw, &index) != nil {
		return activationIndex{}
	}
	return index
}

func activeKernel(dir string) (Runtime, bool) {
	return installedBuilds(dir).activation.runtime(dir)
}

func (active activation) runtime(dir string) (Runtime, bool) {
	if !compatible(active.Version) {
		return Runtime{}, false
	}
	kernels := filepath.Join(dir, "kernels")
	parts := strings.SplitN(active.Path, "/", 3)
	if len(parts) != 3 || parts[0] != "versions" || parts[1] == "" || strings.Contains(active.Path, `\`) {
		return Runtime{}, false
	}
	if build, ok := pinnedBuilds[currentPlatform]; !ok || parts[2] != build.RelExe {
		return Runtime{}, false
	}
	relative := filepath.FromSlash(active.Path)
	if !managedFile(kernels, relative) {
		return Runtime{}, false
	}
	return Runtime{Dir: dir, Node: nodePath(dir), Version: active.Version, Executable: filepath.Join(kernels, relative)}, true
}

func checkProfileVersion(dir, current string) error {
	raw, err := state.Read(filepath.Join(dir, "Last Version"), 64)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取账号资料版本: %w", err)
	}
	last := strings.TrimSpace(string(raw))
	base, _, _ := strings.Cut(last, "-")
	previous, ok := versionParts(base)
	if !ok || strings.Count(base, ".") < 2 {
		return errors.New("账号资料中的 Chromium 版本记录无效，请检查 Last Version 文件")
	}
	version, ok := versionParts(current)
	if !ok || previous[0] > version[0] {
		return fmt.Errorf("此账号资料已由 Chromium %s 打开，请先将图来的浏览器内核升级到同一主版本或更高版本", base)
	}
	return nil
}

// Update installs the exact release returned by AvailableUpdate. Recheck the
// activation under the install lock so a stale preview cannot downgrade a runtime.
func (rt Runtime) Update(ctx context.Context, proxy string, selected Release, progress func(Progress)) (Runtime, error) {
	if selected.Version == "" || assetVersion(selected.build.File, currentPlatform) != selected.Version {
		return Runtime{}, errors.New("浏览器更新预览无效，请重新检查更新")
	}
	if err := writeDriver(rt.Dir); err != nil {
		return Runtime{}, err
	}
	return installKernel(ctx, rt.Dir, selected, proxy, "", progress, probeKernel)
}

func reportStage(progress func(Progress), stage, message string) {
	if progress != nil {
		progress(Progress{Stage: stage, Text: message})
	}
}

func installKernel(ctx context.Context, dir string, release Release, proxy, offline string, progress func(Progress), probe func(context.Context, Runtime) error) (Runtime, error) {
	build := release.build
	if !compatible(release.Version) || build.RelExe == "" || build.RelExe != pinnedBuilds[currentPlatform].RelExe || sha256Value(build.SHA256) == "" {
		return Runtime{}, errors.New("浏览器内核版本或校验信息无效")
	}
	kernels := filepath.Join(dir, "kernels")
	versions := filepath.Join(kernels, "versions")
	for _, path := range []string{kernels, versions} {
		if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return Runtime{}, err
		}
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return Runtime{}, errors.New("浏览器内核目录无效")
		}
	}
	unlock, err := state.Lock(ctx, filepath.Join(kernels, ".install.lock"), func() { reportStage(progress, StageWaiting, stageText(StageWaiting)) })
	if err != nil {
		return Runtime{}, err
	}
	defer unlock()
	if active, ok := activeKernel(dir); ok {
		current, _ := versionParts(active.Version)
		next, _ := versionParts(release.Version)
		if slices.Compare(next[:], current[:]) <= 0 {
			return active, nil
		}
	}

	stage, err := os.MkdirTemp(versions, "release-")
	if err != nil {
		return Runtime{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(stage)
		}
	}()
	archive := filepath.Join(stage, "install"+filepath.Ext(build.File))
	if err := obtainArchive(ctx, archive, offline, proxy, release, progress); err != nil {
		return Runtime{}, err
	}
	reportStage(progress, StageUnpack, stageText(StageUnpack))
	if err := build.unpack(ctx, archive, stage); err != nil {
		return Runtime{}, fmt.Errorf("解压浏览器内核: %w", err)
	}
	if err := os.Remove(archive); err != nil {
		return Runtime{}, err
	}
	exe := filepath.FromSlash(build.RelExe)
	if !managedFile(stage, exe) {
		return Runtime{}, errors.New("内核安装包缺少受管浏览器程序")
	}
	rt := Runtime{Dir: dir, Node: nodePath(dir), Version: release.Version, Executable: filepath.Join(stage, exe)}
	reportStage(progress, StageUnpack, "正在用临时资料验证浏览器内核…")
	if err := probe(ctx, rt); err != nil {
		return Runtime{}, fmt.Errorf("浏览器内核自检失败: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Runtime{}, err
	}
	next := activationIndex{activation: activation{Version: release.Version, Path: "versions/" + filepath.Base(stage) + "/" + build.RelExe}}
	old := installedBuilds(dir)
	for _, entry := range old.verified(dir) {
		if entry.Version != next.Version {
			next.Previous = append(next.Previous, entry)
		}
	}
	marker, err := json.Marshal(next)
	if err != nil || len(marker) > maxActivationSize {
		return Runtime{}, errors.New("受管内核安装记录过大")
	}
	if err := state.Write(filepath.Join(kernels, "active.json"), marker); err != nil {
		return Runtime{}, err
	}
	committed = true
	return rt, nil
}

func obtainArchive(ctx context.Context, dest, offline, proxy string, release Release, progress func(Progress)) error {
	if offline != "" {
		reportStage(progress, StageUnpack, "正在校验本地 Chromium 安装包…")
		// Check before opening so a directory, device or pipe cannot stall
		// installation. Freeze the caller's file before verification.
		info, err := os.Stat(offline)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxArchiveSize {
			return errors.New("本地 Chromium 安装包须为非空普通文件，大小不超过 1 GiB")
		}
		src, err := os.Open(offline)
		if err != nil {
			return err
		}
		defer src.Close()
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(&contextReader{ctx, src}, maxArchiveSize+1))
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		return verifyArchive(ctx, dest, release.build.SHA256)
	}
	reportStage(progress, StageBrowser, stageText(StageBrowser))
	mirrors, explicit := kernelMirrors()
	mirrorList := mirrors
	if explicit {
		mirrorList = appendUniqueMirrors(mirrors, kernelMirrorDefaults)
	}
	directFirst := !explicit && strings.TrimSpace(proxy) != ""
	reportProgress := func(done, total int64) {
		if progress == nil {
			return
		}
		text := stageText(StageBrowser)
		if total > 0 && done >= total {
			text = stageText(StageUnpack)
		}
		progress(Progress{Stage: StageBrowser, Text: text, Done: done, Total: total})
	}
	err := kernelDownloadFn(ctx, release.url(), dest, proxy, mirrorList, directFirst, reportProgress)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("下载浏览器内核: %w", err)
	}
	err = verifyArchive(ctx, dest, release.build.SHA256)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(mirrorList) == 0 {
		return fmt.Errorf("下载浏览器内核: %w", err)
	}
	reportStage(progress, StageBrowser, "镜像校验未通过，正在尝试直连重新下载 Chromium 内核…")
	_ = os.Remove(dest)
	if err := kernelDownloadFn(ctx, release.url(), dest, proxy, nil, true, reportProgress); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("下载浏览器内核: %w", err)
	}
	if err := verifyArchive(ctx, dest, release.build.SHA256); err != nil {
		return fmt.Errorf("下载浏览器内核: %w", err)
	}
	return nil
}

// Check the installed product on a local page in a disposable profile before
// publishing it. A file URL gives Chromium a trustworthy origin for deviceMemory
// without a server, external requests or access to an account.
func probeKernel(ctx context.Context, rt Runtime) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	root, err := os.MkdirTemp("", "tulai-fp-check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "profile")
	prefs := profile.Preferences{Lang: "en-GB", Timezone: "Asia/Shanghai", ColorScheme: "dark"}
	if err := prefs.Save(ctx, dir); err != nil {
		return err
	}
	page := filepath.Join(root, "probe.html")
	if err := os.WriteFile(page, []byte("<!doctype html><title>Chromium</title>"), 0o600); err != nil {
		return err
	}
	p, err := startOnce(ctx, rt, Options{Profile: dir, Headless: true, DirectNetwork: true}, nil, nil)
	if err != nil {
		return err
	}
	defer p.Close()
	saved, err := profile.Read(dir)
	if err != nil {
		return err
	}
	path := filepath.ToSlash(page)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // Windows drive letter
	}
	local := url.URL{Scheme: "file", Path: path}
	if err := p.Call(ctx, p.Page, "Page.navigate", map[string]string{"url": local.String()}, nil); err != nil {
		return err
	}
	var sample struct {
		Major, Cores, Memory, Width, Height int
		DPR                                 float64
		Language, Timezone                  string
		Canvas, Dark                        bool
	}
	err = p.Evaluate(ctx, `(() => {
		const canvas = document.createElement('canvas');
		const g = canvas.getContext('2d');
		g.fillRect(1, 1, 4, 4);
		g.font = '16px sans-serif';
		const width = g.measureText('Chromium').width;
		return {
			major: Number(/Chrome\/(\d+)/.exec(navigator.userAgent)?.[1]),
			cores: navigator.hardwareConcurrency, memory: navigator.deviceMemory,
			width: screen.width, height: screen.height, dpr: devicePixelRatio,
			language: navigator.language, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
			dark: matchMedia('(prefers-color-scheme: dark)').matches,
			canvas: Number.isFinite(width) && width > 1 && canvas.toDataURL().startsWith('data:image/png')
		};
	})()`, &sample)
	if err != nil {
		return err
	}
	expected, _ := versionParts(rt.Version)
	if sample.Major != expected[0] {
		return fmt.Errorf("预期 Chromium %d，实际启动的内核主版本为 %d", expected[0], sample.Major)
	}
	if sample.Cores != saved.HardwareConcurrency || sample.Memory != saved.DeviceMemory ||
		sample.Width != saved.Screen.Width || sample.Height != saved.Screen.Height || math.Abs(sample.DPR-saved.Screen.DPR) > 0.01 {
		return fmt.Errorf("Chromium 设备配置不一致 (%s)，预期 %d 核 %d GB %d×%d @%g，实际 %d 核 %d GB %d×%d @%g", currentPlatform,
			saved.HardwareConcurrency, saved.DeviceMemory, saved.Screen.Width, saved.Screen.Height, saved.Screen.DPR,
			sample.Cores, sample.Memory, sample.Width, sample.Height, sample.DPR)
	}
	if sample.Language != prefs.Lang || sample.Timezone != prefs.Timezone || !sample.Dark {
		return fmt.Errorf("Chromium 未应用语言、时区或外观配置，实际为 %s、%s、深色模式 %t", sample.Language, sample.Timezone, sample.Dark)
	}
	if !sample.Canvas {
		return errors.New("浏览器内核的画布读回或文字测量异常")
	}
	return nil
}
