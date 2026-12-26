package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/update"
)

type updateState struct {
	updateBusy         bool
	updateChecks       int
	autoCheck          bool
	updateMirror       string
	updateNotice       string
	updateNotes        string
	updateDetailsOpen  bool
	updateNotesOpen    bool
	updateHidden       bool
	updateErr          string
	updateDeferred     bool
	updatePending      bool
	updateDownloading  bool
	updatePhase        string
	updateFraction     float64
	updateDone         int64
	updateTotal        int64
	updateSpeed        int64
	updateEta          int
	updateSource       string
	updateAssetName    string
	updateLastAt       time.Time
	updateProgressText string
	updateCancel       context.CancelFunc
	updateCancelled    bool
	updateGen          uint64
	updateAsset        string
	updateAssetVersion string
	updateAssetMode    update.Mode
	updateAssetSHA256  string
	updateQuitting     bool
	updateInstalled    string
	updateStop         chan struct{}
	updateRel          update.Release
	updateClient       *update.Client
}

const settingKernelAutoUpdate = "browser_kernel_auto_update"

var (
	updateRunningExecutable = update.RunningExecutable
	updateDetectModeFunc    = update.DetectMode
	updateInstallFunc       = update.Install
	updateStartDetachedFunc = update.StartDetached
	updateSyncWinVerFunc    = update.SyncWindowsInstalledVersion
	updateNewClientFunc     = update.NewClient
	updateGOOS              = func() string { return runtime.GOOS }
	updateGOARCH            = func() string { return runtime.GOARCH }
)

func (a *App) persistUpdatePrefs() {
	if a == nil || a.store == nil {
		return
	}
	a.store.SetInt(update.KeyAutoCheck, boolInt(a.autoCheck))
	a.store.Set(update.KeyMirror, strings.TrimSpace(a.updateMirror))
}

func (a *App) checkForUpdates() {
	if a.updateQuitting {
		return
	}
	if a.updateHidden && a.updateDownloading {
		a.updateHidden = false
		a.emit("update")
		return
	}
	if a.updateBusy || a.updateDownloading {
		return
	}
	a.updateChecks++
	if !a.hasWindow() {
		return
	}
	a.updateBusy = true
	a.emit("update", "settings")
	go func() {
		defer a.onUI(func() {
			a.updateBusy = false
			a.emit("update", "settings")
		})
		a.runUpdateCheck(true)
	}()
}

func (a *App) startUpdateLoop() {
	if a.updateStop == nil {
		return
	}
	go func() {
		a.silentCheck()
		ticker := time.NewTicker(update.CheckEvery)
		defer ticker.Stop()
		for {
			select {
			case <-a.updateStop:
				return
			case <-ticker.C:
				a.silentCheck()
			}
		}
	}()
}

func (a *App) silentCheck() {
	start := false
	a.syncUI(func() {
		if a.store != nil && a.store.GetBool(settingKernelAutoUpdate) {
			if _, installed := kernel.Installed(browser.ConfigDir()); installed {
				a.prepareBrowserRuntime(true, nil)
			}
		}
		if a.autoCheck && !a.updateBusy && !a.updateDownloading && !a.updateQuitting {
			a.updateBusy = true
			start = true
		}
	})
	if !start {
		return
	}
	defer a.onUI(func() {
		a.updateBusy = false
		a.emit("update", "settings")
	})
	a.runUpdateCheck(false)
}

func (a *App) runUpdateCheck(manual bool) {
	current := PackagedVersion()
	if current == "" {
		if manual {
			a.onUI(func() {
				a.updateErr = "开发版本不支持应用内自动更新"
				a.emit("update", "settings")
			})
		}
		return
	}
	exe, err := updateRunningExecutable()
	if err != nil {
		if manual {
			a.onUI(func() {
				a.updateErr = err.Error()
				a.emit("update", "settings")
			})
		}
		return
	}
	mode := updateDetectModeFunc(updateGOOS(), exe)
	if mode == "" {
		if manual {
			a.onUI(func() {
				a.updateErr = "当前安装方式不支持应用内自动更新"
				a.emit("update", "settings")
			})
		}
		return
	}
	var mirror string
	a.syncUI(func() {
		mirror = a.updateMirror
		a.updateErr = ""
	})
	client := updateNewClientFunc(current)
	client.ProxyURL = browser.CurrentProxyServer()
	client.ApplyMirrorSetting(mirror)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rel, err := client.Latest(ctx)
	if err != nil {
		if manual {
			a.onUI(func() {
				a.updateErr = "检查更新失败：" + err.Error()
				a.emit("update", "settings")
			})
		}
		return
	}
	ver, err := rel.Version()
	newer, nErr := update.Newer(current, ver)
	if err != nil || nErr != nil || !newer {
		a.onUI(func() {
			if a.updateQuitting || a.updateDownloading {
				return
			}
			a.updateNotice = ""
			a.updatePending = false
			a.updateDeferred = false
			a.resetUpdateTransferState()
			a.clearCachedUpdateAsset()
			if manual {
				a.pushToast("info", "当前已是最新版本")
			}
			a.emit("update", "settings")
		})
		return
	}
	skipped := ""
	if a.store != nil {
		skipped = a.store.Get(update.KeySkipped)
	}
	if !manual && skipped == ver {
		return
	}
	a.onUI(func() {
		if a.updateQuitting || a.updateDownloading {
			return
		}
		if a.updateAssetVersion != ver ||
			(a.updateRel.Tag != "" && a.updateRel.Tag != rel.Tag) ||
			!cachedAssetMatchesRelease(rel, ver, a.updateAssetMode, updateGOARCH(), a.updateAssetSHA256) {
			a.clearCachedUpdateAsset()
		}
		a.updateRel = rel
		a.updateNotice = ver
		a.updateNotes = strings.TrimSpace(rel.Body)
		a.updateHidden = false
		a.updateErr = ""
		a.emit("update", "settings")
	})
}

func (a *App) clearCachedUpdateAsset() {
	a.updateAsset = ""
	a.updateAssetVersion = ""
	a.updateAssetMode = ""
	a.updateAssetSHA256 = ""
}

func cachedAssetMatchesRelease(rel update.Release, ver string, mode update.Mode, arch, cachedSHA string) bool {
	cachedSHA = strings.TrimSpace(cachedSHA)
	if cachedSHA == "" || mode == "" || strings.TrimSpace(ver) == "" || len(rel.Assets) == 0 {
		return true
	}
	asset, err := update.Select(rel.Assets, update.KindFor(mode), ver, arch)
	if err != nil {
		return false
	}
	hexPart, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:")
	if !ok || len(hexPart) != 64 {
		return true
	}
	return strings.EqualFold(cachedSHA, hexPart)
}

func canReuseUpdateAsset(assetPath, assetVer, wantVer string, assetMode, wantMode update.Mode, assetSHA string) bool {
	if strings.TrimSpace(assetPath) == "" || strings.TrimSpace(wantVer) == "" || strings.TrimSpace(assetSHA) == "" {
		return false
	}
	if assetVer != wantVer || assetMode != wantMode {
		return false
	}
	info, err := os.Stat(assetPath)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return false
	}
	return update.VerifyFile(assetPath, assetSHA) == nil
}

func (a *App) tasksRunning() bool {
	return a.running || a.dedup.busy || a.fileRename.busy || a.edit.running
}

func (a *App) applyUpdate() {
	if a.updateDownloading || a.updateQuitting {
		return
	}
	a.updateGen++
	gen := a.updateGen
	a.updateDownloading = true
	a.updateCancelled = false
	go a.downloadAndInstallGen(gen)
}

func (a *App) maybeInstallPending() {
	if !a.updatePending || !a.updateDeferred || a.updateDownloading || a.updateQuitting || a.tasksRunning() {
		return
	}
	a.updateGen++
	gen := a.updateGen
	a.updateDeferred = false
	a.updateDownloading = true
	a.updateCancelled = false
	go a.downloadAndInstallGen(gen)
}

func (a *App) resetUpdateTransferState() {
	a.updatePhase = ""
	a.updateFraction = 0
	a.updateDone = 0
	a.updateTotal = 0
	a.updateSpeed = 0
	a.updateEta = 0
	a.updateSource = ""
	a.updateAssetName = ""
	a.updateLastAt = time.Time{}
	a.updateProgressText = ""
}

func (a *App) applyUpdateProgressAt(now time.Time, p update.Progress) {
	a.updateDownloading = true
	a.updateLastAt = now
	if p.Name != "" {
		a.updateAssetName = p.Name
	}
	if p.Source != "" {
		a.updateSource = p.Source
	}
	switch p.Phase {
	case update.PhaseChecksums:
		a.updatePhase = "checksums"
		a.updateFraction = -1
		a.updateDone = 0
		a.updateTotal = p.Total
		a.updateSpeed = 0
		a.updateEta = 0
		a.updateProgressText = "正在获取校验清单..."
	case update.PhaseProbing:
		a.updatePhase = "probing"
		a.updateFraction = -1
		a.updateDone = 0
		a.updateTotal = p.Total
		a.updateSpeed = 0
		a.updateEta = 0
		a.updateProgressText = "正在测速选择最快的下载源..."
	case update.PhaseVerifying:
		a.updatePhase = "verifying"
		a.updateFraction = 1
		if p.Total > 0 {
			a.updateDone = p.Total
			a.updateTotal = p.Total
		} else if p.Done > 0 {
			a.updateDone = p.Done
		}
		a.updateSpeed = 0
		a.updateEta = 0
		a.updateProgressText = "下载完成，正在校验 SHA-256 完整性..."
	default:
		a.updatePhase = "downloading"
		a.updateDone = p.Done
		a.updateTotal = p.Total
		if p.Total > 0 {
			frac := float64(p.Done) / float64(p.Total)
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
			a.updateFraction = frac
		} else {
			a.updateFraction = -1
		}
		if p.BytesPerSec > 0 {
			instant := int64(math.Round(p.BytesPerSec))
			if a.updateSpeed <= 0 {
				a.updateSpeed = instant
			} else {
				a.updateSpeed = (a.updateSpeed*2 + instant) / 3
			}
		}
		if p.Total > 0 && p.Done >= p.Total {
			a.updateSpeed = 0
			a.updateEta = 0
		} else if p.Total > 0 && p.Done < p.Total && a.updateSpeed >= 1024 {
			eta := int(math.Ceil(float64(p.Total-p.Done) / float64(a.updateSpeed)))
			if eta < 1 {
				eta = 1
			}
			a.updateEta = eta
		} else {
			a.updateEta = 0
		}
		a.updateProgressText = formatUpdateProgress(p)
	}
}

func (a *App) tickUpdateProgress(now time.Time) bool {
	if !a.updateDownloading || a.updatePhase != "downloading" || a.updateLastAt.IsZero() {
		return false
	}
	if now.Sub(a.updateLastAt) >= 2500*time.Millisecond && (a.updateSpeed > 0 || a.updateEta > 0) {
		a.updateSpeed = 0
		a.updateEta = 0
		return true
	}
	return false
}

func (a *App) updateProgressTick(gen uint64, done <-chan struct{}) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			a.onUI(func() {
				if a.updateGen != gen {
					return
				}
				if a.tickUpdateProgress(now) {
					a.emit("update")
				}
			})
		}
	}
}

func (a *App) cancelUpdate() {
	if a.updateQuitting {
		return
	}
	a.updateGen++
	a.updateCancelled = true
	if a.updateCancel != nil {
		cancel := a.updateCancel
		a.updateCancel = nil
		cancel()
	}
	a.updateDownloading = false
	a.updatePending = false
	a.updateDeferred = false
	a.updateHidden = false
	a.updateErr = ""
	a.resetUpdateTransferState()
	a.emit("update", "settings")
}

func (a *App) downloadAndInstall() {
	var gen uint64
	a.syncUI(func() {
		a.updateGen++
		gen = a.updateGen
	})
	a.downloadAndInstallGen(gen)
}

func (a *App) downloadAndInstallGen(gen uint64) {
	var abort, deferred bool
	var rel update.Release
	var asset, assetVer, assetSHA, mirror, ver string
	var assetMode update.Mode
	a.syncUI(func() {
		if a.updateGen != gen || a.updateQuitting {
			abort = true
			return
		}
		if a.updateCancelled {
			abort = true
			a.updateCancelled = false
			a.updateDownloading = false
			a.emit("update", "settings")
			return
		}
		if a.tasksRunning() {
			deferred = true
			a.updatePending = true
			a.updateDeferred = true
			a.updateDownloading = false
			a.resetUpdateTransferState()
			a.updatePhase = "deferred"
			a.updateFraction = -1
			a.updateProgressText = update.DeferMessage
			a.emit("update", "settings")
			return
		}
		rel = a.updateRel
		asset = a.updateAsset
		assetVer = a.updateAssetVersion
		assetMode = a.updateAssetMode
		assetSHA = a.updateAssetSHA256
		mirror = a.updateMirror
		ver = a.updateNotice
	})
	if abort || deferred {
		return
	}
	current := PackagedVersion()
	exe, err := updateRunningExecutable()
	if err != nil {
		a.failUpdateFor(gen, err)
		return
	}
	arch := updateGOARCH()
	mode := updateDetectModeFunc(updateGOOS(), exe)
	wantVer := strings.TrimSpace(ver)
	if v, vErr := rel.Version(); vErr == nil && v != "" {
		wantVer = v
	}
	if asset != "" && (!canReuseUpdateAsset(asset, assetVer, wantVer, assetMode, mode, assetSHA) ||
		!cachedAssetMatchesRelease(rel, wantVer, mode, arch, assetSHA)) {
		asset = ""
		a.syncUI(func() {
			if a.updateGen == gen {
				a.clearCachedUpdateAsset()
			}
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if asset == "" {
		if rel.Tag == "" {
			a.failUpdateFor(gen, errors.New("还没有可安装的版本"))
			return
		}
		client := updateNewClientFunc(current)
		client.ProxyURL = browser.CurrentProxyServer()
		client.ApplyMirrorSetting(mirror)
		client.OnProgress = func(p update.Progress) {
			now := time.Now()
			a.onUI(func() {
				if a.updateGen != gen || a.updateCancelled || a.updateQuitting {
					return
				}
				a.applyUpdateProgressAt(now, p)
				a.emit("update")
			})
		}
		stale := false
		a.syncUI(func() {
			if a.updateGen != gen || a.updateQuitting {
				stale = true
				return
			}
			if a.updateCancelled {
				stale = true
				a.updateCancelled = false
				a.updateDownloading = false
				return
			}
			a.updateDownloading = true
			a.updateDeferred = false
			a.updateHidden = false
			a.updateCancelled = false
			a.updateCancel = cancel
			a.updateErr = ""
			a.resetUpdateTransferState()
			a.updatePhase = "probing"
			a.updateFraction = -1
			a.updateProgressText = "正在测速选择最快的下载源..."
			a.emit("update", "settings")
		})
		if stale {
			return
		}
		tickDone := make(chan struct{})
		go a.updateProgressTick(gen, tickDone)
		prepared, err := client.Download(ctx, rel, current, mode, arch)
		close(tickDone)
		wasCancelled := false
		a.syncUI(func() {
			if a.updateGen != gen {
				stale = true
				return
			}
			a.updateCancel = nil
			wasCancelled = a.updateCancelled
			a.updateCancelled = false
		})
		if stale {
			if err != nil && errors.Is(err, context.Canceled) {
				logging.Log.Info("已取消更新下载")
			} else {
				logging.Log.Info("已忽略过期的更新任务")
			}
			return
		}
		if err != nil {
			if wasCancelled && errors.Is(err, context.Canceled) {
				logging.Log.Info("已取消更新下载")
				return
			}
			logging.Log.Errorf("下载更新失败: %v", err)
			a.failUpdateFor(gen, err)
			return
		}
		if wasCancelled {
			logging.Log.Info("已取消更新安装")
			return
		}
		if prepared.UpToDate {
			a.onUI(func() {
				if a.updateGen != gen {
					return
				}
				a.updateNotice = ""
				a.clearCachedUpdateAsset()
				a.updatePending = false
				a.updateDeferred = false
				a.updateDownloading = false
				a.resetUpdateTransferState()
				a.emit("update", "settings")
			})
			return
		}
		asset = prepared.Path
		if v, err := prepared.Release.Version(); err == nil {
			ver = v
			wantVer = v
		}
		a.syncUI(func() {
			if a.updateGen != gen {
				stale = true
				return
			}
			a.updateAsset = asset
			a.updateAssetVersion = wantVer
			a.updateAssetMode = mode
			a.updateAssetSHA256 = prepared.SHA256
			a.emit("update")
		})
		if stale {
			return
		}
	} else if wantVer != "" {
		ver = wantVer
	}
	var abortInstall, deferInstall bool
	a.syncUI(func() {
		if a.updateGen != gen || a.updateQuitting {
			abortInstall = true
			return
		}
		if a.updateCancelled {
			abortInstall = true
			a.updateCancelled = false
			a.updateDownloading = false
			a.updatePending = false
			a.resetUpdateTransferState()
			a.emit("update", "settings")
			return
		}
		if a.tasksRunning() {
			deferInstall = true
			a.updatePending = true
			a.updateDeferred = true
			a.updateDownloading = false
			a.resetUpdateTransferState()
			a.updatePhase = "deferred"
			a.updateFraction = -1
			a.updateProgressText = update.DeferMessage
			a.emit("update", "settings")
			return
		}
		a.updatePending = true
		a.updateDownloading = true
		a.updatePhase = "installing"
		a.updateFraction = 1
		a.updateSpeed = 0
		a.updateEta = 0
		a.updateProgressText = "正在准备安装 v" + ver + "..."
		a.emit("update")
	})
	if abortInstall || deferInstall {
		return
	}
	if mode == update.ModeWindowsSetup && !a.confirmUpdateQuit("将启动新版本安装程序并关闭当前窗口。") {
		a.syncUI(func() {
			if a.updateGen != gen {
				return
			}
			a.updateDownloading = false
			a.updatePending = false
			a.resetUpdateTransferState()
			a.emit("update", "settings")
		})
		return
	}
	commitAbort := false
	a.syncUI(func() {
		if a.updateGen != gen || a.updateQuitting {
			commitAbort = true
			return
		}
		if a.updateCancelled {
			commitAbort = true
			a.updateCancelled = false
			a.updateDownloading = false
			a.updatePending = false
			a.resetUpdateTransferState()
			a.emit("update", "settings")
			return
		}
		// Lock out concurrent installs, cancels, and checks while committing the update.
		a.updateQuitting = true
		a.updateDownloading = true
		a.updatePhase = "installing"
		a.emit("update")
	})
	if commitAbort {
		return
	}
	outcome, err := updateInstallFunc(update.Options{
		Mode:       mode,
		Executable: exe,
		AssetPath:  asset,
		Version:    ver,
		PID:        os.Getpid(),
	})
	if err != nil {
		logging.Log.Errorf("安装更新失败: %v", err)
		a.failUpdateFor(gen, err)
		return
	}
	if outcome.Helper != "" {
		if err := updateStartDetachedFunc(outcome.Helper, outcome.HelperArgs...); err != nil {
			logging.Log.Errorf("启动更新程序失败: %v", err)
			a.failUpdateFor(gen, err)
			return
		}
	}
	if outcome.OpenPath != "" {
		_ = a.openPath(outcome.OpenPath)
	}
	if outcome.Helper == "" {
		if err := updateSyncWinVerFunc(exe, ver); err != nil {
			logging.Log.Warning("更新已安装，但同步 Windows 应用列表版本失败: %v", err)
		}
	}
	a.syncUI(func() {
		a.updatePending = false
		a.updateDownloading = outcome.Quit
		a.updateQuitting = outcome.Quit
		a.updateInstalled = ver
		if outcome.Quit {
			a.updatePhase = "installing"
			a.updateFraction = 1
			a.updateSpeed = 0
			a.updateEta = 0
			a.updateProgressText = "正在退出并安装 v" + ver + "..."
		} else {
			a.resetUpdateTransferState()
		}
		a.emit("update", "settings")
	})
	if outcome.Quit {
		if h := a.desktopHost(); h != nil {
			h.Quit()
		}
		return
	}
	if outcome.Relaunch {
		if a.confirmUpdateRestart(ver) {
			if h := a.desktopHost(); h != nil {
				h.Restart()
			}
		}
	}
}

func (a *App) confirmUpdateQuit(detail string) bool {
	return a.confirmAlert("关闭 tulai 以完成更新", detail, "关闭并更新")
}

func (a *App) confirmUpdateRestart(ver string) bool {
	return a.confirmAlert("更新已安装", fmt.Sprintf("tulai %s 已就绪，重启应用即可使用新版本。", ver), "立即重启")
}

func (a *App) failUpdateFor(gen uint64, err error) {
	a.onUI(func() {
		if a.updateGen != gen {
			return
		}
		a.updateCancel = nil
		a.updateCancelled = false
		a.updateDownloading = false
		a.updateQuitting = false
		a.updatePending = false
		a.updateDeferred = false
		a.resetUpdateTransferState()
		a.updateErr = err.Error()
		a.emit("update", "settings")
	})
}

func (a *App) dismissUpdate() {
	if a.updateQuitting {
		return
	}
	if a.updateDownloading {
		a.updateHidden = true
		a.emit("update")
		return
	}
	a.updateGen++
	a.updateNotice = ""
	a.updateNotes = ""
	a.updateDetailsOpen = false
	a.updateNotesOpen = false
	a.updatePending = false
	a.updateDeferred = false
	a.updateErr = ""
	a.resetUpdateTransferState()
	a.clearCachedUpdateAsset()
	a.emit("update", "settings")
}

func (a *App) skipUpdate() {
	if a.updateQuitting {
		return
	}
	ver := strings.TrimSpace(a.updateNotice)
	if a.store != nil && ver != "" {
		a.store.Set(update.KeySkipped, ver)
	}
	if a.updateDownloading {
		a.cancelUpdate()
	}
	a.dismissUpdate()
}

func formatUpdateProgress(p update.Progress) string {
	var b strings.Builder
	b.WriteString("正在下载")
	if p.Name != "" {
		b.WriteByte(' ')
		b.WriteString(p.Name)
	}
	var meta []string
	if p.Done > 0 && p.Total > 0 {
		pct := math.Min(100, math.Max(0, float64(p.Done)*100/float64(p.Total)))
		meta = append(meta, fmt.Sprintf("%.0f%%", pct))
		meta = append(meta, formatBytes(p.Done)+" / "+formatBytes(p.Total))
	} else if p.Done > 0 {
		meta = append(meta, formatBytes(p.Done))
	}
	if p.BytesPerSec > 0 {
		meta = append(meta, formatSpeed(int64(p.BytesPerSec)))
	}
	if p.Source != "" {
		meta = append(meta, p.Source)
	}
	if len(meta) > 0 {
		b.WriteString("（")
		b.WriteString(strings.Join(meta, " · "))
		b.WriteString("）")
	}
	return b.String()
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatSpeed(bps int64) string {
	if bps <= 0 {
		return "0 B/s"
	}
	return formatBytes(bps) + "/s"
}
