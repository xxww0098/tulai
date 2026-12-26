package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/imageedit"
	"github.com/xxww0098/tulai/internal/logging"
	"golang.org/x/sync/semaphore"
)

// editBatchResult 是一张图跑完后的归属。
type editBatchResult struct {
	index  int
	output string
	err    error
}

// editRequestCancel 让正在跑的批次在下一张开工前停下。
func (a *App) editRequestCancel() {
	st := &a.edit
	if !st.running || st.runCancel == nil {
		return
	}
	st.runCancel()
	st.runCancel = nil
}

// editStartBatch snapshots one immutable export plan on the controller actor.
func (a *App) editStartBatch(indices []int, retry bool) {
	st := &a.edit
	if st.running || a.renameUpdateActive() || len(indices) == 0 {
		return
	}
	dest, err := a.editDestination()
	if err != nil {
		st.notice = err.Error()
		return
	}
	if dest.directory == "" && dest.mode != "copy" && dest.mode != "overwrite" {
		st.notice = "请选择输出目录"
		return
	}
	a.editEnsureMaps()
	total := len(indices)
	paths := make([]string, total)
	opts := make([]imageedit.Options, total)
	// Status, counts, and the retry action all refer to one export. A previously
	// failed unselected image must never enter the next batch on retry.
	for _, file := range st.files {
		file.Status, file.Err, file.Output = "pending", "", ""
	}
	if retry && dest.subfolder != "" && st.lastSubfolder != "" {
		dest.subfolder = st.lastSubfolder
	}
	if dest.mode == "overwrite" {
		before := st.snapshot()
		dest.overwriteOptions = &before
	}
	st.lastSubfolder = dest.subfolder
	dest.sequence = make([]int, total)
	for i, idx := range indices {
		f := st.files[idx]
		paths[i] = f.Path
		opts[i] = a.editOptionsFor(f.Path)
		if !retry {
			f.sequence = i
		}
		dest.sequence[i] = f.sequence
	}
	st.lastDir = dest.dirFor(paths[0])
	st.resultOpen = false
	dest.ctx, st.runCancel = context.WithCancel(context.Background())
	dest.pixels = semaphore.NewWeighted(imageedit.MaxPixels)
	st.runDone = make(chan struct{})
	st.running = true
	st.progressDone = 0
	st.progressTotal = total
	st.progressCurrent = ""
	st.notice = ""
	go a.editBatchRun(indices, paths, opts, dest, st.runDone)
}

func (a *App) editBatchRun(indices []int, paths []string, opts []imageedit.Options, dest editDestination, doneCh chan struct{}) {
	defer close(doneCh)
	cancel := dest.ctx.Done()
	total := len(paths)
	workers := min(max(runtime.NumCPU(), 4), 16, total)
	if workers < 1 {
		workers = 1
	}
	outDir := dest.dirFor(paths[0])
	if len(opts) > 0 && opts[0].Tools.Active() {
		workers = min(workers, 4)
	}
	var claimedMu sync.Mutex
	claimed := map[string]bool{}
	jobs := make(chan int)
	results := make(chan editBatchResult, total)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				select {
				case <-cancel:
					return
				default:
				}
				result := editProcessOne(paths[i], opts[i], dest, claimed, &claimedMu, i)
				if errors.Is(result.err, context.Canceled) {
					return
				}
				results <- result
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range paths {
			select {
			case <-cancel:
				// 停止派发，已进入写入阶段的文件会完整写完。
				return
			case jobs <- i:
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	okN, failN := 0, 0
	var lastEmit time.Time
	for r := range results {
		if r.err == nil {
			okN++
		} else {
			failN++
		}
		done := okN + failN
		output, errText := r.output, ""
		if r.err != nil {
			errText = r.err.Error()
		}
		index := indices[r.index]
		name := filepath.Base(paths[r.index])
		now := time.Now()
		shouldEmit := done == 1 || done == total || now.Sub(lastEmit) >= 80*time.Millisecond
		if shouldEmit {
			lastEmit = now
		}
		a.postUI(func() {
			st := &a.edit
			if output != "" {
				a.ensureMedia().InvalidatePath(output)
			}
			if index >= 0 && index < len(st.files) && st.files[index].Path == paths[r.index] {
				f := st.files[index]
				if errText == "" {
					f.Status = "ok"
					f.Output = output
					f.Err = ""
				} else {
					f.Status = "failed"
					f.Err = errText
					f.Output = ""
				}
			}
			st.progressDone = done
			st.progressCurrent = name
			if shouldEmit {
				a.emit("imageedit")
			}
		})
	}
	stopped := false
	select {
	case <-cancel:
		stopped = true
	default:
	}
	left := total - okN - failN
	a.postUI(func() {
		st := &a.edit
		st.running = false
		defer a.maybeInstallPending()
		if st.runCancel != nil {
			st.runCancel()
			st.runCancel = nil
		}
		st.runDone = nil
		st.resultOpen = true
		if dest.mode == "overwrite" && okN > 0 {
			// All requested originals now contain the changes, including the
			// case of a picked subset. Preserve edits made during the export.
			if okN == total {
				if dest.overwriteOptions != nil && reflect.DeepEqual(*dest.overwriteOptions, st.snapshot()) {
					a.editClearAll()
					st.undo, st.redo = nil, nil
				}
				st.save.Mode = "copy"
				a.saveImageEditSettings()
			}
			st.clearDecodedPreviewCache()
			st.srcW, st.srcH = 0, 0
			st.origPath, st.previewSig = "", ""
			a.editEnsurePreview()
		}
		st.progressDone = okN + failN
		st.progressCurrent = ""
		switch {
		case stopped && left > 0 && failN > 0:
			st.notice = fmt.Sprintf("已停止：完成 %d 个，失败 %d 个，还有 %d 张没处理", okN, failN, left)
		case stopped && left > 0:
			st.notice = fmt.Sprintf("已停止：完成 %d 个，还有 %d 张没处理", okN, left)
		case failN > 0:
			st.notice = fmt.Sprintf("完成 %d 个，失败 %d 个 → %s", okN, failN, outDir)
		default:
			st.notice = fmt.Sprintf("完成 %d 个 → %s", okN, outDir)
		}
		a.emit("imageedit")
	})
}

func editProcessOne(path string, opts imageedit.Options, dest editDestination, claimed map[string]bool, claimedMu *sync.Mutex, index int) editBatchResult {
	res := editBatchResult{index: index}
	var original os.FileInfo
	if dest.mode == "overwrite" {
		info, err := os.Lstat(path)
		if err != nil {
			res.err = err
			return res
		}
		if !info.Mode().IsRegular() {
			res.err = errors.New("只能覆盖普通图片文件")
			return res
		}
		original = info
	}
	data, err := os.ReadFile(path)
	if err != nil {
		res.err = err
		return res
	}
	// Copying and renaming must not recompress JPEGs or drop their metadata.
	// Validate the options before deciding whether pixels can be passed through.
	if _, err := imageedit.Normalize(opts); err != nil {
		res.err = err
		return res
	}
	pixels := opts
	if pixels.Tools != nil && pixels.Tools.Rename {
		pixels.Tools = pixels.Tools.Without("rename")
	}
	var out *imageedit.Result
	if !imageedit.Enabled(pixels) && opts.JPEGQuality == 0 {
		var format string
		format, _, _, err = imageedit.Info(data)
		out = &imageedit.Result{Data: data, Format: format, SourceFormat: format}
		if dest.mode == "overwrite" && err == nil {
			res.output = path
			return res
		}
	} else {
		ctx := dest.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		if dest.pixels != nil {
			_, w, h, infoErr := imageedit.Info(data)
			if infoErr != nil {
				res.err = infoErr
				return res
			}
			// Bound concurrent decoded pixels. Output buffers matter when a small
			// source is enlarged. Small thumbnails can still run at full parallelism.
			amount := min(int64(imageedit.MaxPixels), max(int64(1), int64(w)*int64(h), int64(opts.ResizeWidth)*int64(opts.ResizeHeight)))
			if err := dest.pixels.Acquire(ctx, amount); err != nil {
				res.err = err
				return res
			}
			defer dest.pixels.Release(amount)
		}
		out, err = imageedit.Process(ctx, data, opts)
	}
	if err != nil {
		res.err = err
		return res
	}
	if dest.ctx != nil && dest.ctx.Err() != nil {
		res.err = dest.ctx.Err()
		return res
	}
	ext := "." + out.Format
	if out.Format == "jpeg" {
		ext = ".jpg"
	}
	if dest.mode == "overwrite" {
		res.err = replaceEditedOriginal(path, out, original)
		if res.err == nil {
			res.output = path
		}
		return res
	}
	stem := dest.stemFor(path, opts.Tools, index)
	dir := dest.dirFor(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		res.err = err
		return res
	}
	for {
		target := editClaimOutput(dir, stem, ext, claimed, claimedMu)
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			res.err = err
			return res
		}
		_, res.err = f.Write(out.Data)
		if err = f.Close(); res.err == nil {
			res.err = err
		}
		if res.err != nil {
			_ = os.Remove(target)
		} else {
			res.output = target
		}
		return res
	}
}

// editClaimOutput 先在内存里占位再查盘，并行时同名的两张图不会抢一个路径。
func editClaimOutput(dir, stem, ext string, claimed map[string]bool, mu *sync.Mutex) string {
	mu.Lock()
	defer mu.Unlock()
	target := filepath.Join(dir, stem+ext)
	for i := 1; i <= 1000; i++ {
		if !claimed[target] {
			claimed[target] = true
			_, statErr := os.Stat(target)
			if os.IsNotExist(statErr) {
				return target
			}
			if statErr != nil {
				// 查不了盘就当它存在，换下一个序号，绝不覆盖。
				continue
			}
		}
		target = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
	}
	// 序号全被占或目录一直查不动：退到纳秒时间戳，至少不会覆盖。
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// editOpenOutDir 在系统文件管理器里打开输出目录。
func (a *App) editOpenOutDir() {
	dir := a.edit.outputDirectory()
	if dir == "" {
		return
	}
	if err := a.openPath(dir); err != nil {
		logging.Log.Errorf("打开输出目录失败: %v", err)
	}
}

func (a *App) editPickFolder() {
	go func() {
		paths, err := a.pickDirsAsync(context.Background(), "选择图片文件夹", false)
		if err != nil {
			logging.Log.Errorf("选择图片文件夹失败: %v", err)
			return
		}
		if len(paths) == 0 {
			return
		}
		a.postUI(func() {
			a.editAddPaths(paths)
			a.emit("imageedit")
		})
	}()
}

func (a *App) editPickFiles() {
	go func() {
		paths, err := a.pickFilesAsync(context.Background(), "打开图片", true, []string{"jpg", "jpeg", "png", "gif", "webp", "bmp", "avif"}, "图片")
		if err != nil {
			logging.Log.Errorf("打开图片失败: %v", err)
			return
		}
		if len(paths) == 0 {
			return
		}
		a.postUI(func() {
			a.editAddPaths(paths)
			a.emit("imageedit")
		})
	}()
}
