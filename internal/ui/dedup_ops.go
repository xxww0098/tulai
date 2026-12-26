package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/dedup"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/store"
)

const (
	dedupLoose = iota
	dedupStandard
	dedupStrict
	dedupScene
)

// 宽松（仅同图）、均衡（高置信 AI 变体）、严格（深度 AI 变体/光影与稀疏构图）、同场景（严格 + 局部角点重拍）。
var dedupLevelDistance = [...]int{6, 12, 12, 12}

const dedupDefaultLevel = dedupStandard

const (
	dedupKeyLevel     = "dedup_level"
	dedupKeyOutDir    = "dedup_out_dir"
	dedupKeyFlatColor = "dedup_flat_color"
)

type dedupState struct {
	items       []string
	level       int
	outDir      string
	more        bool
	flatColorOK bool
	busy        bool
	scanned     int
	total       int
	report      dedup.Report
	note        string
	err         string
	folderErr   string
}

func (a *App) dedupThreshold() int {
	level := clampInt(a.dedup.level, 0, len(dedupLevelDistance)-1)
	return dedupLevelDistance[level]
}

func (a *App) dedupOptions() dedup.Options {
	level := clampInt(a.dedup.level, 0, len(dedupLevelDistance)-1)
	visual := dedup.VisualOff
	switch level {
	case dedupStandard:
		visual = dedup.VisualBalanced
	case dedupStrict, dedupScene:
		visual = dedup.VisualStrict
	}
	return dedup.Options{
		MaxDistance:     a.dedupThreshold(),
		IgnoreFlatColor: a.dedup.flatColorOK,
		Visual:          visual,
		Scene:           level == dedupScene,
	}
}

func dedupLevelHint(level int) string {
	switch clampInt(level, 0, len(dedupLevelDistance)-1) {
	case dedupLoose:
		return "放行最宽：只清理几乎一样的同一张图（重存、缩放、换编码、轻微压暗），相似变体尽量保留。"
	case dedupStrict:
		return "严格控重：强力清理 AI 多轮重绘、光影变化与稀疏剪影同构图，适合批量生图去重，速度较快。"
	case dedupScene:
		return "严格档之外，再通过局部角点对齐认出同一场景换角度、远近、取景拍的重拍图。比其他档慢，适合连拍与实拍。"
	default:
		return "推荐。清理同一张图以及构图、配色高度一致的 AI 微调/水平镜像变体，区分同款不同色与不同主体。"
	}
}

func (a *App) loadDedupSettings(s *store.Store) {
	if s == nil {
		return
	}
	if s.Get(dedupKeyLevel) != "" {
		a.dedup.level = clampInt(s.GetInt(dedupKeyLevel), 0, len(dedupLevelDistance)-1)
	}
	a.dedup.outDir = strings.TrimSpace(s.Get(dedupKeyOutDir))
	a.dedup.flatColorOK = s.GetBool(dedupKeyFlatColor)
}

func (a *App) saveDedupSettings(s *store.Store) {
	if s == nil {
		return
	}
	_ = s.SetMany(map[string]string{
		dedupKeyLevel:     fmt.Sprintf("%d", clampInt(a.dedup.level, 0, len(dedupLevelDistance)-1)),
		dedupKeyOutDir:    strings.TrimSpace(a.dedup.outDir),
		dedupKeyFlatColor: fmt.Sprintf("%d", boolInt(a.dedup.flatColorOK)),
	})
}

func (a *App) dedupOutDir() string {
	if dir := strings.TrimSpace(a.dedup.outDir); dir != "" {
		return dir
	}
	return filepath.Join(a.resolvedOutputDir(), "去重", time.Now().Format("2006-01-02"))
}

func (a *App) dedupClear() {
	if a.dedup.busy {
		return
	}
	a.dedup.items = nil
	a.dedup.report = dedup.Report{}
	a.dedup.scanned, a.dedup.total = 0, 0
	a.dedup.note, a.dedup.err = "", ""
}

func openableImage(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	_, _, err = image.DecodeConfig(f)
	return err == nil
}

func (a *App) dedupIngest(paths []string) {
	if a.dedup.busy || len(paths) == 0 {
		return
	}
	have := make(map[string]bool, len(a.dedup.items))
	for _, path := range a.dedup.items {
		have[path] = true
	}
	var candidates []string
	for _, path := range expandImagePaths(paths) {
		if have[path] {
			continue
		}
		have[path] = true
		candidates = append(candidates, path)
	}
	valid := make([]bool, len(candidates))
	if len(candidates) >= 16 {
		workers := min(8, max(2, runtime.NumCPU()), len(candidates))
		ch := make(chan int, len(candidates))
		for i := range candidates {
			ch <- i
		}
		close(ch)
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for i := range ch {
					valid[i] = openableImage(candidates[i])
				}
			})
		}
		wg.Wait()
	} else {
		for i, p := range candidates {
			valid[i] = openableImage(p)
		}
	}
	added := 0
	for i, p := range candidates {
		if !valid[i] {
			continue
		}
		a.dedup.items = append(a.dedup.items, p)
		added++
	}
	if added > 0 {
		a.dedup.note = fmt.Sprintf("新加 %d 张", added)
		a.dedup.err = ""
		a.dedup.report = dedup.Report{}
		a.dedup.scanned, a.dedup.total = 0, 0
		return
	}
	a.dedup.note = "没有新的图片"
}

func (a *App) dedupStart() {
	if a.dedup.busy || a.renameUpdateActive() || len(a.dedup.items) == 0 {
		return
	}
	paths := append([]string(nil), a.dedup.items...)
	out := a.dedupOutDir()
	opts := a.dedupOptions()
	a.dedup.busy = true
	a.dedup.err = ""
	a.dedup.note = ""
	a.dedup.report = dedup.Report{}
	a.dedup.scanned = 0
	a.dedup.total = len(paths)
	logging.Log.Info("开始去重：%d 张，阈值 %d，纯色底也算重复=%v，视觉近似=%v，同场景=%v，输出 %s",
		len(paths), opts.MaxDistance, opts.IgnoreFlatColor, opts.Visual, opts.Scene, out)
	a.emit("dedup")
	if !a.hasWindow() {
		rep, err := dedup.Run(paths, out, opts, nil)
		a.finishDedup(rep, err)
		return
	}
	go func() {
		var lastEmit time.Time
		rep, err := dedup.Run(paths, out, opts, func(done, total int) {
			now := time.Now()
			if done != 1 && done != total && now.Sub(lastEmit) < 100*time.Millisecond {
				return
			}
			lastEmit = now
			a.postUI(func() {
				a.dedup.scanned = done
				a.dedup.total = total
				a.emit("dedup")
			})
		})
		a.postUI(func() {
			a.finishDedup(rep, err)
			a.emit("dedup")
		})
	}()
}

func (a *App) finishDedup(rep dedup.Report, err error) {
	a.dedup.busy = false
	defer a.maybeInstallPending()
	a.dedup.report = rep
	a.dedup.scanned = rep.Scanned
	a.dedup.total = rep.Scanned
	if err != nil {
		a.dedup.err = "去重失败：" + err.Error()
		logging.Log.Errorf("去重失败: %v", err)
		return
	}
	logging.Log.Info("去重完成：%d 组，重复 %d 张，留下 %d 张", len(rep.Groups), rep.Duplicates, rep.Unique)
}
