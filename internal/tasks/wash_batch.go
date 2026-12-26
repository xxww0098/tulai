package tasks

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/dedup"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func washBatchUploadNames(prefix string, paths []string) []string {
	names := make([]string, len(paths))
	sum := sha256.Sum256([]byte(prefix))
	for i, path := range paths {
		if len(paths) > 1 {
			names[i] = fmt.Sprintf("tulai-%x-%02d%s", sum[:8], i+1, filepath.Ext(path))
		} else {
			names[i] = filepath.Base(path)
		}
	}
	return names
}

func washBatchCap(platform string) int {
	switch platform {
	case "豆包":
		return washChatTasks
	case "千问":
		return 2
	case "即梦":
		return jimengWashBatchMax
	default:
		return 1
	}
}

func freshWashItem(item Task) bool {
	return item.Attempts == 0 && !item.submitted && item.Error == "" && len(item.Images) == 1 && len(item.batch) == 0
}

func (e *Engine) washBatchLimit(t Task, limit int, now time.Time) int {
	if !e.opts.Wash || washBatchCap(t.Platform) <= 1 || t.maxBatch == 1 {
		return 1
	}
	row, ok := e.browserByID(t.BrowserID)
	return e.washBatchLimitRow(t, row, ok, limit, now)
}

func (e *Engine) washBatchLimitRow(t Task, row store.Browser, ok bool, limit int, now time.Time) int {
	platCap := washBatchCap(t.Platform)
	if !e.opts.Wash || platCap <= 1 || t.maxBatch == 1 {
		return 1
	}
	if t.maxBatch > 1 {
		limit = min(limit, t.maxBatch)
	}
	if cap := e.capFor(t.Platform); ok && cap > 0 {
		limit = min(limit, max(1, cap-row.UsedToday(now)))
	}
	// 即梦已同步剩余积分时，按剩余可生成张数收敛单批导入张数（例如余额仅剩 5 分且 1 分/张时最多导入 5 张），避免整批积分不足失败。
	if t.Platform == "即梦" && ok {
		if maxByCredits := e.jimengBatchMaxFor(row, ok, now); maxByCredits > 0 {
			limit = min(limit, maxByCredits)
		} else {
			return 1
		}
	}
	return min(limit, platCap)
}

// bundleWashTasks 按服务商上限合并尚未发送且提示词相同的洗图。
func (e *Engine) bundleWashTasks(pending []Task, index int, first Task, maxImages int, now time.Time) (Task, []int) {
	row, ok := e.browserByID(first.BrowserID)
	return e.bundleWashTasksWithRow(pending, index, first, row, ok, maxImages, now)
}

func (e *Engine) bundleWashTasksWithRow(pending []Task, index int, first Task, row store.Browser, ok bool, maxImages int, now time.Time) (Task, []int) {
	indices := []int{index}
	if !freshWashItem(first) {
		return first, indices
	}
	maxImages = e.washBatchLimitRow(first, row, ok, maxImages, now)
	if maxImages < 2 {
		return first, indices
	}
	batch := []Task{first}
	for i := index + 1; i < len(pending) && len(batch) < maxImages; i++ {
		item := pending[i]
		if item.Platform != first.Platform || item.Prompt != first.Prompt || item.maxBatch != first.maxBatch || !freshWashItem(item) {
			continue
		}
		batch = append(batch, item)
		indices = append(indices, i)
	}
	if len(batch) < 2 {
		return first, indices
	}
	first.batchSendOnly = !e.opts.WaitResult
	return washBatchOf(first, batch), indices
}

// Keep the submission state of an unsent batch when it moves to an account
// that has room for only some of its sources.
func washBatchOf(first Task, batch []Task) Task {
	first.Index, first.RetryOf = batch[0].Index, batch[0].RetryOf
	if len(batch) == 1 {
		first.Images, first.batch = batch[0].Images, nil
		return first
	}
	first.Images = make([]string, len(batch))
	for i := range batch {
		first.Images[i] = batch[i].Images[0]
		if batch[i].splitModeration {
			first.splitModeration = true
		}
		first.sendSeq = max(first.sendSeq, batch[i].sendSeq)
	}
	first.batch = batch
	return first
}

func washPlatformLabel(platform string) string {
	if platform == "" {
		return "豆包"
	}
	return platform
}

// 缺少网页源图序号时，即使张数相同，也可能有同一幅画混进多个结果。
func (e *Engine) checkPositionalWashOrder(ctx context.Context, sess *cdp.Session, t *Task, results []strategy.Result) error {
	refs := make([]*dedup.Signature, len(t.batch))
	for i, item := range t.batch {
		if len(item.Images) != 1 {
			return fmt.Errorf("%s第 %d 张缺少可核对的原图", t.Platform, i+1)
		}
		refs[i] = e.sourceSignature(item.Images[0])
		if refs[i] == nil {
			return fmt.Errorf("%s第 %d 张原图已无法读取，无法确认结果顺序", t.Platform, i+1)
		}
	}
	strat := strategy.Factory(t.Platform)
	for i, result := range results {
		if result.Data == nil && sess == nil {
			return fmt.Errorf("%s第 %d 张回图不可用，无法确认结果顺序", t.Platform, i+1)
		}
		cand, err := e.prepareResultCandidate(ctx, i, result, nil, t, strat, sess)
		if err != nil {
			return err
		}
		if cand == nil {
			return fmt.Errorf("%s第 %d 张回图不可用，无法确认结果顺序", t.Platform, i+1)
		}
		results[i].Data, results[i].Decoded, results[i].Format = cand.data, cand.decoded, cand.format
		out := dedup.PerceptualHashImage(cand.decoded)
		if out.Flat || refs[i].Flat {
			continue
		}
		own := dedup.Hamming(out.Hash, refs[i].Hash)
		for j, ref := range refs {
			distance := dedup.Hamming(out.Hash, ref.Hash)
			// 只用明显的跨图相似度否决顺序，不把候选图改配给另一张原图。
			if !ref.Flat && distance <= 20 && own-distance >= 10 {
				return fmt.Errorf("%s第 %d 张回图更接近第 %d 张原图，疑似混用参考图", t.Platform, i+1, j+1)
			}
		}
	}
	return nil
}

// prefetchWashOriginals 仅并行取已核对的豆包原图。缺少原图签名时仍由豆包策略
// 挑选下载地址，避免把展示图当作原图。
func prefetchWashOriginals(strat strategy.Strategy, sess *cdp.Session, results []strategy.Result) [][]byte {
	raw := make([]strategy.Result, len(results))
	for i, r := range results {
		if r.RawURL != "" && r.Data == nil {
			raw[i] = r
		}
	}
	return prefetchResults(strat, sess, raw)
}

// saveVerifiedWashBatch 按已校验的源图关联逐张保存批量结果，允许少于发送张数但禁止无关联猜测。
// 返回尚未落盘的结果切片，供上层仅在真正未匹配或保存失败时写入「待核对」。
func (e *Engine) saveVerifiedWashBatch(ctx context.Context, sess *cdp.Session, t *Task, results []strategy.Result, indices []int) ([]strategy.Result, error) {
	plat := washPlatformLabel(t.Platform)
	if len(results) < 1 || len(results) > len(t.batch) {
		return results, fmt.Errorf("本批发送 %d 张，但取得 %d 张结果，未按源图保存，请检查%s页面", len(t.batch), len(results), plat)
	}
	if len(indices) != len(results) {
		return results, fmt.Errorf("%s未提供完整的源图关联，未按源图保存", plat)
	}
	if (plat == "即梦" || plat == "千问") && len(results) == len(t.batch) && !slices.ContainsFunc(indices, func(index int) bool { return index != 0 }) {
		if err := e.checkPositionalWashOrder(ctx, sess, t, results); err != nil {
			return results, err
		}
		for i := range indices {
			indices[i] = i + 1
		}
	}
	seen := make([]bool, len(t.batch))
	for _, index := range indices {
		if index < 1 || index > len(t.batch) || seen[index-1] {
			return results, fmt.Errorf("%s源图关联缺失或重复，未按源图保存", plat)
		}
		seen[index-1] = true
	}
	// 结果字节都已在内存时并行解码/缩放/落盘，保持原顺序与部分失败时的待核对语义。
	allInMemory := len(indices) > 1
	for i := range indices {
		if results[i].Data == nil {
			allInMemory = false
			break
		}
	}
	if allInMemory {
		type slotOut struct {
			saved []string
			err   error
		}
		outs := make([]slotOut, len(indices))
		jobs := make(chan int, len(indices))
		for i := range indices {
			jobs <- i
		}
		close(jobs)
		workers := min(4, max(1, runtime.NumCPU()), len(indices))
		var wg sync.WaitGroup
		strat := strategy.Factory(t.Platform)
		for range workers {
			wg.Go(func() {
				for i := range jobs {
					if ctx.Err() != nil {
						outs[i].err = ctx.Err()
						continue
					}
					item := &t.batch[indices[i]-1]
					item.BrowserID = t.BrowserID
					outs[i].saved, outs[i].err = e.saveResults(ctx, item, strat, sess, results[i:i+1])
				}
			})
		}
		wg.Wait()
		var unsaved []strategy.Result
		var firstErr, reviewErr error
		for i, index := range indices {
			item := &t.batch[index-1]
			saved, err := outs[i].saved, outs[i].err
			item.Results = append(item.Results, saved...)
			t.Results = append(t.Results, saved...)
			if err != nil {
				if errors.Is(err, errWashFrame) {
					reviewErr = err
					continue
				}
				if firstErr == nil {
					firstErr = err
				}
				if len(saved) == 0 {
					unsaved = append(unsaved, results[i])
				}
				continue
			}
			if len(saved) != 1 {
				if firstErr == nil {
					firstErr = fmt.Errorf("第 %d 张结果未通过保存校验", index)
				}
				unsaved = append(unsaved, results[i])
			}
		}
		if firstErr != nil || reviewErr != nil {
			return unsaved, errors.Join(firstErr, reviewErr)
		}
	} else {
		var reviewErr error
		strat := strategy.Factory(t.Platform)
		var originals [][]byte
		for i, index := range indices {
			item := &t.batch[index-1]
			item.BrowserID = t.BrowserID
			// 限制单次页面桥传输和内存占用，下载并行，解码与落盘逐张进行。
			if plat == "豆包" && sess != nil && len(originals) == 0 && len(results)-i > 1 && ctx.Err() == nil {
				originals = prefetchWashOriginals(strat, sess, results[i:min(i+4, len(results))])
			}
			var slot [][]byte
			if len(originals) > 0 {
				slot, originals = originals[:1], originals[1:]
			}
			saved, err := e.savePrefetchedResults(ctx, item, strat, sess, results[i:i+1], slot)
			item.Results = append(item.Results, saved...)
			t.Results = append(t.Results, saved...)
			if errors.Is(err, errWashFrame) {
				reviewErr = err
				continue
			}
			if err != nil {
				if len(saved) == 0 {
					return results[i:], errors.Join(err, reviewErr)
				}
				return results[i+1:], errors.Join(err, reviewErr)
			}
			if len(saved) != 1 {
				return results[i:], fmt.Errorf("第 %d 张结果未通过保存校验", index)
			}
		}
		if reviewErr != nil {
			return nil, reviewErr
		}
	}
	return nil, nil
}

func (e *Engine) saveWashBatch(ctx context.Context, t *Task, results []strategy.Result, indices []int) error {
	return e.saveWashResults(ctx, nil, t, results, indices, nil)
}

// 只有策略已明确逐张核对的混合结果才能拆开保存。零序号只进待核对，
// 其他序号仍由 saveVerifiedWashBatch 整组检查范围和唯一性。
func (e *Engine) saveReviewedWashBatch(ctx context.Context, sess *cdp.Session, t *Task, results []strategy.Result, indices []int) ([]strategy.Result, error) {
	if len(indices) != len(results) || len(results) > len(t.batch) {
		return results, strategy.ErrWashNeedsReview
	}
	var verified, review []strategy.Result
	var sources []int
	for i, result := range results {
		if indices[i] != result.SourceIndex {
			return results, strategy.ErrWashNeedsReview
		}
		if result.SourceIndex == 0 {
			review = append(review, result)
			continue
		}
		verified = append(verified, result)
		sources = append(sources, result.SourceIndex)
	}
	if len(verified) == 0 {
		return review, strategy.ErrWashNeedsReview
	}
	unsaved, err := e.saveVerifiedWashBatch(ctx, sess, t, verified, sources)
	return append(review, unsaved...), errors.Join(strategy.ErrWashNeedsReview, err)
}

func (e *Engine) saveWashResults(ctx context.Context, sess *cdp.Session, t *Task, results []strategy.Result, indices []int, resultErr error) error {
	want := max(1, len(t.batch))
	unsaved := results
	if resultErr == strategy.ErrWashNeedsReview && want > 1 && t.Platform == "豆包" {
		t.washUnmapped = len(results) > 0 && !slices.ContainsFunc(results, func(r strategy.Result) bool { return r.SourceIndex != 0 })
		unsaved, resultErr = e.saveReviewedWashBatch(ctx, sess, t, results, indices)
	} else if resultErr == nil {
		if want > 1 {
			unsaved, resultErr = e.saveVerifiedWashBatch(ctx, sess, t, results, indices)
			if resultErr == nil && len(results) < want {
				resultErr = fmt.Errorf("本批发送 %d 张，已按源图关联保存 %d 张，缺少 %d 张结果，请重试未完成源图", want, len(t.Results), want-len(t.Results))
			}
		} else if len(results) != 1 {
			resultErr = fmt.Errorf("本批发送 1 张，但取得 %d 张结果，未按源图保存，请检查%s页面", len(results), washPlatformLabel(t.Platform))
		} else {
			var saved []string
			saved, resultErr = e.saveResults(ctx, t, strategy.Factory(t.Platform), sess, results)
			t.Results = append(t.Results, saved...)
			if resultErr == nil && len(saved) != 1 {
				resultErr = errors.New("未保存到有效结果图片")
			} else if (resultErr == nil && len(saved) == 1) || errors.Is(resultErr, errWashFrame) {
				unsaved = nil
			}
		}
	}
	if resultErr != nil && ctx.Err() == nil && len(unsaved) > 0 {
		count, dir, keepErr := e.saveUnmatchedWash(ctx, sess, t, unsaved)
		if count > 0 {
			resultErr = fmt.Errorf("%w；%d 张未匹配结果保存在 %s", resultErr, count, dir)
		}
		if keepErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("保存待核对结果: %w", keepErr))
		}
	}
	return resultErr
}

// 不能确认对应关系时保留结果，但不使用任何源图文件名。
func (e *Engine) saveUnmatchedWash(ctx context.Context, sess *cdp.Session, t *Task, results []strategy.Result) (int, string, error) {
	hashes := make(map[string]string, len(t.Images))
	for _, img := range t.Images {
		if h := e.sourceHash(img); h != "" {
			hashes[img] = h
		}
	}
	backup := &Engine{opts: e.opts, srcHashes: hashes}
	backup.opts.OutputPath = filepath.Join(e.opts.OutputPath, "待核对")
	backup.opts.OutputSize = OutputSize{}
	// 待核对结果保留「批次N_未匹配」词根，不参与自动编号，方便人工核对。
	backup.opts.Numbering = Numbering{}
	dir := backup.opts.ResultDir(time.Now())
	count := 0
	var resultErr error
	for _, result := range results {
		if result.Data == nil && sess == nil {
			continue
		}
		item := &Task{Index: t.Index, Platform: t.Platform, Prompt: fmt.Sprintf("批次%d_未匹配", t.Index)}
		saved, err := backup.saveResults(ctx, item, strategy.Factory(t.Platform), sess, []strategy.Result{result})
		count += len(saved)
		resultErr = errors.Join(resultErr, err)
	}
	return count, dir, resultErr
}

// batchMembers 把一批的共同状态和各自的保存结果还原为单图任务。
func batchMembers(t Task) []Task {
	if len(t.batch) == 0 {
		return []Task{t}
	}
	out := append([]Task(nil), t.batch...)
	for i := range out {
		item := &out[i]
		item.BrowserID, item.Status, item.Phase, item.Attempts, item.Error = t.BrowserID, t.Status, t.Phase, t.Attempts, t.Error
		item.AccountName, item.StartedAt, item.Elapsed, item.Undispatched = t.AccountName, t.StartedAt, t.Elapsed, t.Undispatched
		item.slot, item.ranOn, item.soften = t.slot, t.ranOn, t.soften
		item.noUse = t.noUse
		item.Reassigned, item.ReassignWhy, item.Rewritten = t.Reassigned, t.ReassignWhy, t.Rewritten
		if len(item.Results) > 0 {
			item.Status, item.Phase, item.Error = StatusSuccess, "", ""
		} else if t.Status == StatusSuccess && !t.batchSendOnly {
			item.Status, item.Phase, item.Error = StatusFailed, "", "批量结果未保存"
		}
	}
	return out
}
