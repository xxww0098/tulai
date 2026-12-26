package tasks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func numberedWashSources(count int) []string {
	sources := make([]string, count)
	for i := range sources {
		sources[i] = fmt.Sprintf("%02d.png", i+1)
	}
	return sources
}

func TestWashChecksUnlabelledResultsBeforeNaming(t *testing.T) {
	a, b := resultPNG(t, 3), resultPNG(t, 71)
	items := make([]Task, 2)
	for i, data := range [][]byte{a, b} {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("reference-%d.png", i+1))
		// Identical visual content, distinct file hashes as in an independently encoded reply.
		if err := os.WriteFile(path, append(slices.Clone(data), 0), 0600); err != nil {
			t.Fatal(err)
		}
		items[i] = Task{Images: []string{path}}
	}
	for _, platform := range []string{"即梦", "千问"} {
		t.Run(platform, func(t *testing.T) {
			for i := range items {
				items[i].Platform = platform
			}
			for _, mixed := range []bool{false, true} {
				e := &Engine{opts: Options{Wash: true, OutputPath: t.TempDir()}}
				task := washBatchOf(items[0], slices.Clone(items))
				results := []strategy.Result{{Data: a}, {Data: b}}
				if mixed {
					results[1].Data = a
				}
				err := e.saveWashResults(t.Context(), nil, &task, results, []int{0, 0}, nil)
				if !mixed && (err != nil || len(task.Results) != 2) {
					t.Fatalf("ordered reply: %v, saved %v", err, task.Results)
				}
				if mixed && (err == nil || !strings.Contains(err.Error(), "混用参考图") || !strings.Contains(err.Error(), "待核对") || len(task.Results) != 0) {
					t.Fatalf("mixed reply: %v, saved under source names %v", err, task.Results)
				}
			}
		})
	}
}

func TestQianwenBundlesAtMostTwoWashReferences(t *testing.T) {
	var items []Task
	for _, path := range numberedWashSources(3) {
		items = append(items, Task{Platform: "千问", Images: []string{path}, Prompt: "洗图"})
	}
	for wash, want := range map[bool]int{false: 1, true: 2} {
		e := &Engine{opts: Options{Wash: wash}}
		_, indices := e.bundleWashTasksWithRow(items, 0, items[0], store.Browser{}, false, 10, time.Now())
		if len(indices) != want {
			t.Fatalf("wash=%v bundled indices=%v, want %d", wash, indices, want)
		}
	}
}

func TestFingerprintBundlesWash(t *testing.T) {
	st := openRotateStore(t)
	fp, err := st.AddBrowser("豆包", "测试账号", "")
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.opts = Options{Wash: true, WaitResult: true}
	items := []Task{{Platform: "豆包", BrowserID: fp.ID, Prompt: "图", Images: []string{"a.png"}}, {Platform: "豆包", Prompt: "图", Images: []string{"b.png"}}}
	if _, indices := e.bundleWashTasks(items, 0, items[0], 10, time.Now()); len(indices) != 2 {
		t.Fatal("lost Chromium direct-CDP batch", indices)
	}
}

func TestUnsentWashBatchKeepsEachSourceOnRotatedAccount(t *testing.T) {
	st := openRotateStore(t)
	first, err := st.AddBrowser("豆包", "账号1", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.AddBrowser("豆包", "账号2", "")
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	images := []string{"a.png", "b.png", "c.png"}
	var calls []string
	err = e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: images,
		Wash: true, WaitResult: true, Concurrency: 1,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		if task.BrowserID == first.ID && slices.Equal(task.Images, images) {
			calls = append(calls, "batch")
			return errors.New("未登录")
		}
		if task.BrowserID != second.ID || !slices.Equal(task.Images, images) || len(task.batch) != len(images) {
			return fmt.Errorf("unexpected account or source images: %d, %v", task.BrowserID, task.Images)
		}
		calls = append(calls, "rotated batch")
		for i := range task.batch {
			task.batch[i].Results = []string{task.Images[i] + ".out"}
		}
		return nil
	})
	if err != nil || !slices.Equal(calls, []string{"batch", "rotated batch"}) {
		t.Fatalf("attempts = %v, err = %v", calls, err)
	}
	for i, item := range e.View().Snapshot() {
		if item.Status != StatusSuccess || item.BrowserID != second.ID || !slices.Equal(item.Results, []string{images[i] + ".out"}) {
			t.Fatalf("lost source after switching browsers: %+v", item)
		}
	}
}

func TestBoundWashDispatchesTenThenOneAndKeepsSources(t *testing.T) {
	st := openRotateStore(t)
	account := addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	sources := numberedWashSources(11)
	var sizes []int
	var progress Progress
	err := e.RunObserved(context.Background(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
	}, func(Task) {}, func(p Progress) { progress = p }, func(_ context.Context, task *Task) error {
		sizes = append(sizes, len(task.Images))
		if len(task.batch) > 0 {
			for i := range task.batch {
				task.batch[i].Results = []string{task.batch[i].Images[0] + ".out"}
			}
		} else {
			task.Results = []string{task.Images[0] + ".out"}
		}
		return nil
	})
	if err != nil || !reflect.DeepEqual(sizes, []int{10, 1}) || progress.Done != 11 || progress.Total != 11 {
		t.Fatalf("batch sizes=%v progress=%+v err=%v", sizes, progress, err)
	}
	for i, task := range e.View().Snapshot() {
		if task.Status != StatusSuccess || task.BrowserID != account.ID || len(task.Images) != 1 || task.Images[0] != sources[i] || !reflect.DeepEqual(task.Results, []string{sources[i] + ".out"}) {
			t.Fatalf("task %d lost its source or result: %+v", i+1, task)
		}
	}
	if got := browserByID(t, st, account.ID); got.UsedToday(time.Now()) != 11 {
		t.Fatalf("daily count = %d, want 11", got.UsedToday(time.Now()))
	}
}

func TestWashSendOnlyKeepsTheTenImageMessage(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	addNamed(t, st, "豆包", "乙")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	sources := numberedWashSources(10)
	var calls [][]string
	var mu sync.Mutex
	err := e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Images: sources, Wash: true, WaitResult: false, Concurrency: 2,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		mu.Lock()
		calls = append(calls, task.Images)
		mu.Unlock()
		task.submitted = true
		return nil
	})
	if err != nil || len(calls) != 1 || !slices.Equal(calls[0], sources) {
		t.Fatalf("sent %v, err = %v", calls, err)
	}
	for _, item := range e.View().Snapshot() {
		if item.Status != StatusSuccess || len(item.Results) > 0 {
			t.Fatalf("unexpected send-only outcome: %+v", item)
		}
	}
}

func TestRotatedWashBatchFitsRemainingAccountQuota(t *testing.T) {
	st := openRotateStore(t)
	first := addNamed(t, st, "豆包", "甲")
	second, err := st.AddBrowser("豆包", "测试账号", "")
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	sources := numberedWashSources(10)
	var calls [][]string
	err = e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, WaitResult: true, Concurrency: 1, DailyCap: 10,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		calls = append(calls, task.Images)
		if task.BrowserID == first.ID {
			if err := st.RecordUse(second.ID, time.Now(), 7, 0, 0); err != nil {
				return err
			}
			return strategy.ErrAccountQuota
		}
		for i := range task.batch {
			task.batch[i].Results = []string{task.Images[i] + ".out"}
		}
		return nil
	})
	if err != nil || len(calls) != 2 || !slices.Equal(calls[0], sources) || !slices.Equal(calls[1], sources[:3]) {
		t.Fatalf("sent %v, err = %v", calls, err)
	}
	for i, item := range e.View().Snapshot() {
		if i < 3 && (item.Status != StatusSuccess || !slices.Equal(item.Results, []string{sources[i] + ".out"})) ||
			i >= 3 && item.Status != StatusSkipped {
			t.Fatalf("unexpected outcome for %s: %+v", sources[i], item)
		}
	}
}

func TestBoundWashKeepsTenPerFreshBatchAfterWaitTimeout(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()

	sources := numberedWashSources(24)
	var sizes []int
	err := e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, Concurrency: 1, WaitResult: true, RetryCount: 3,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		sizes = append(sizes, len(task.Images))
		task.submitted = true
		if len(sizes) <= 2 {
			task.washWaitTimedOut = true
			return errors.New("等待生成结果超时")
		}
		for i := range task.batch {
			saved := task.batch[i].Images[0] + ".out"
			task.batch[i].Results = []string{saved}
			task.Results = append(task.Results, saved)
		}
		return nil
	})
	if err != nil || !slices.Equal(sizes, []int{10, 10, 4}) {
		t.Fatalf("batch sizes = %v, err = %v", sizes, err)
	}
	for i, task := range e.View().Snapshot() {
		if i < 20 {
			if task.Status != StatusFailed || task.Attempts != 1 || !strings.Contains(task.Error, "原对话核对") || task.CanRetryInBatch() {
				t.Fatalf("timed-out image %d should wait for review: %+v", i+1, task)
			}
		} else if task.Status != StatusSuccess || !slices.Equal(task.Results, []string{sources[i] + ".out"}) {
			t.Fatalf("fresh image %d lost its result: %+v", i+1, task)
		}
	}
}

func TestBoundWashUsesBothIdleAccountsConcurrently(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	addNamed(t, st, "豆包", "乙")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan Task, 2)
	release := make(chan struct{})
	done := make(chan error, 1)
	sources := numberedWashSources(13)
	go func() {
		done <- e.RunObserved(ctx, Options{
			Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, Concurrency: 2, WaitResult: true,
		}, func(Task) {}, func(Progress) {}, func(ctx context.Context, task *Task) error {
			started <- *task
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			for i := range task.batch {
				task.batch[i].Results = []string{task.batch[i].Images[0] + ".out"}
			}
			return nil
		})
	}()
	var batches []Task
	for len(batches) < 2 {
		select {
		case task := <-started:
			batches = append(batches, task)
		case <-ctx.Done():
			t.Fatal("both accounts did not start before either batch finished")
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if batches[0].Index > batches[1].Index {
		batches[0], batches[1] = batches[1], batches[0]
	}
	if batches[0].BrowserID == batches[1].BrowserID || !slices.Equal(batches[0].Images, sources[:10]) || !slices.Equal(batches[1].Images, sources[10:]) {
		t.Fatalf("expected the first ten and remaining three on separate accounts, got %v and %v", batches[0].Images, batches[1].Images)
	}
	for _, task := range e.View().Snapshot() {
		if task.Status != StatusSuccess || len(task.Results) != 1 || task.Results[0] != task.Images[0]+".out" {
			t.Fatalf("source or result lost: %+v", task)
		}
	}
}

func TestWashBatchGroupsOnlyMatchingPrompts(t *testing.T) {
	st := openRotateStore(t)
	e := NewEngine(st, nil, nil, "")
	e.opts = Options{Wash: true, WaitResult: true}
	pending := []Task{
		{Platform: "豆包", Prompt: "甲", Images: []string{"1"}},
		{Platform: "豆包", Prompt: "乙", Images: []string{"2"}},
		{Platform: "豆包", Prompt: "甲", Images: []string{"3"}},
	}
	batch, indices := e.bundleWashTasks(pending, 0, pending[0], 10, time.Now())
	if !slices.Equal(batch.Images, []string{"1", "3"}) || !slices.Equal(indices, []int{0, 2}) {
		t.Fatalf("images = %v, indices = %v", batch.Images, indices)
	}
}

func TestBoundWashKeepsFullBatchWhenConcurrencyUnavailable(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		t.Run(fmt.Sprint("disabled=", disabled), func(t *testing.T) {
			st := openRotateStore(t)
			addNamed(t, st, "豆包", "甲")
			second := addNamed(t, st, "豆包", "乙")
			concurrency := 1
			if disabled {
				concurrency = 2
				if err := st.SetBrowserDisabled(second.ID, true); err != nil {
					t.Fatal(err)
				}
			}
			e := NewEngine(st, nil, nil, "")
			defer e.CloseSessions()
			var sizes []int
			err := e.RunObserved(context.Background(), Options{Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: []string{"1", "2", "3", "4"}, Wash: true, WaitResult: true, Concurrency: concurrency}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
				sizes = append(sizes, len(task.Images))
				for i := range task.batch {
					task.batch[i].Results = []string{"ok"}
				}
				return nil
			})
			if err != nil || !reflect.DeepEqual(sizes, []int{4}) {
				t.Fatalf("sizes=%v err=%v", sizes, err)
			}
		})
	}
}

func TestWashBatchRespectsRemainingDailyAndSwitchLimits(t *testing.T) {
	st := openRotateStore(t)
	account := addNamed(t, st, "豆包", "甲")
	if err := st.RecordUse(account.ID, time.Now(), 5, 0, 0); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(st, nil, nil, "")
	e.opts = Options{Wash: true, WaitResult: true, DailyCap: 8}
	pending := make([]Task, 6)
	for i := range pending {
		pending[i] = Task{Index: i + 1, Platform: "豆包", BrowserID: account.ID, Images: []string{fmt.Sprint(i)}, Prompt: "洗图"}
	}
	batch, indices := e.bundleWashTasks(pending, 0, pending[0], 10, time.Now())
	if len(batch.Images) != 3 || !reflect.DeepEqual(indices, []int{0, 1, 2}) {
		t.Fatalf("daily cap batch=%v indices=%v", batch.Images, indices)
	}
	batch, _ = e.bundleWashTasks(pending, 0, pending[0], 2, time.Now())
	if len(batch.Images) != 2 {
		t.Fatalf("switch limit batch=%v", batch.Images)
	}
}

func TestUnsentWashBatchDoesNotUseDailyLimit(t *testing.T) {
	st := openRotateStore(t)
	account := addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	err := e.RunObserved(context.Background(), Options{Platforms: []string{"豆包"}, Images: []string{"a.png", "b.png"}, Prompts: []string{"洗图"}, Wash: true, WaitResult: true, Concurrency: 1}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		task.noUse = true
		return errors.New("附件未确认")
	})
	b := browserByID(t, st, account.ID)
	_, failed := b.ResultsToday(time.Now())
	if err != nil || b.UsedToday(time.Now()) != 0 || failed != 2 {
		t.Fatalf("unsent batch consumed account limit: used=%d failed=%d err=%v", b.UsedToday(time.Now()), failed, err)
	}
}

type washPrefetchStrategy struct {
	resultSequenceStrategy
	requested []string
	raw       [][]byte
}

func (s *washPrefetchStrategy) FetchResultList(_ *cdp.Session, urls []string) [][]byte {
	s.requested = slices.Clone(urls)
	return s.raw
}

func TestWashPrefetchKeepsRawPositionsAndRetriesBrokenItems(t *testing.T) {
	a, b, c, d := resultPNG(t, 51), resultPNG(t, 52), resultPNG(t, 53), resultPNG(t, 54)
	var fetched []string
	strat := &washPrefetchStrategy{
		resultSequenceStrategy: resultSequenceStrategy{
			data:    map[string][]byte{"raw-a": a, "preview-c": c},
			onFetch: func(url string) { fetched = append(fetched, url) },
		},
		raw: [][]byte{b, a[:len(a)/2]},
	}
	results := []strategy.Result{
		{URL: "preview-b", RawURL: "raw-b", SourceIndex: 2},
		{URL: "preview-c", SourceIndex: 3},
		{URL: "preview-d", RawURL: "raw-d", Data: d, WatermarkRemoved: true, SourceIndex: 4},
		{URL: "preview-a", RawURL: "raw-a", SourceIndex: 1},
	}
	got := prefetchWashOriginals(strat, &cdp.Session{}, results)
	if !slices.Equal(strat.requested, []string{"raw-b", "raw-a"}) || len(got) != 4 || got[1] != nil || got[2] != nil {
		t.Fatalf("requested %v for %d slots", strat.requested, len(got))
	}
	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, OutputPath: t.TempDir()}
	for i, r := range results {
		task := &Task{Index: r.SourceIndex, Platform: "豆包", Images: []string{fmt.Sprintf("src-%d.png", r.SourceIndex)}}
		saved, err := e.savePrefetchedResults(t.Context(), task, strat, nil, results[i:i+1], got[i:i+1])
		if err != nil || len(saved) != 1 {
			t.Fatalf("slot %d: saved=%v err=%v", i, saved, err)
		}
		data, err := os.ReadFile(saved[0])
		if err != nil || !bytes.Equal(data, [][]byte{a, b, c, d}[r.SourceIndex-1]) {
			t.Fatalf("wrong bytes for slot %d: %v", i, err)
		}
	}
	if !slices.Equal(fetched, []string{"preview-c", "raw-a"}) {
		t.Fatalf("unexpected single downloads: %v", fetched)
	}
}

func TestSaveWashBatchKeepsMappingAndRejectsMissingResults(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, OutputPath: dir}
	data := [][]byte{resultPNG(t, 81), resultPNG(t, 82)}
	results := []strategy.Result{{Data: data[0], WatermarkRemoved: true}, {Data: data[1], WatermarkRemoved: true}}

	// 无关联或非法关联时，缺失结果不得分配给任何源图。
	unverified := Task{Index: 5, Platform: "豆包", batch: []Task{{Images: []string{"/a/first.png"}}, {Images: []string{"/b/second.png"}}}}
	if err := e.saveWashBatch(context.Background(), &unverified, results[:1], nil); err == nil || len(unverified.Results) != 0 {
		t.Fatalf("unverified missing result must not be assigned: %v %v", unverified.Results, err)
	}

	// 已验证部分结果（1/2 对应第 2 张）：直接保存到第 2 张源图，不写待核对，仅第 1 张失败。
	partialDir := t.TempDir()
	ePartial := NewEngine(nil, nil, nil, "")
	ePartial.opts = Options{Wash: true, OutputPath: partialDir}
	partial := Task{Index: 6, Platform: "豆包", submitted: true, batch: []Task{{Index: 1, Images: []string{"/a/first.png"}}, {Index: 2, Images: []string{"/b/second.png"}}}}
	err := ePartial.saveWashResults(context.Background(), nil, &partial, results[1:2], []int{2}, nil)
	if err == nil || !strings.Contains(err.Error(), "已按源图关联保存") || strings.Contains(err.Error(), "待核对") {
		t.Fatalf("unexpected partial wash error: %v", err)
	}
	partial.Status, partial.Error = StatusFailed, err.Error()
	members := batchMembers(partial)
	if members[0].Status != StatusFailed || len(members[0].Results) != 0 {
		t.Fatalf("missing member should remain failed: %+v", members[0])
	}
	if members[1].Status != StatusSuccess || len(members[1].Results) != 1 || filepath.Base(members[1].Results[0]) != "second_01.png" {
		t.Fatalf("matched partial member should succeed: %+v", members[1])
	}
	if got, readErr := os.ReadFile(members[1].Results[0]); readErr != nil || !bytes.Equal(got, data[1]) {
		t.Fatalf("wrong partial data: %v", readErr)
	}
	if files, globErr := filepath.Glob(filepath.Join(partialDir, "待核对", "*", "*", "*.png")); globErr != nil || len(files) != 0 {
		t.Fatalf("verified partial outputs must not be quarantined: %v err=%v", files, globErr)
	}

	// 完整批次：两张都按源图关联保存且返回 nil。
	batch := Task{Platform: "豆包", batch: []Task{{Images: []string{"/a/first.png"}}, {Images: []string{"/b/second.png"}}}}
	if err := e.saveWashBatch(context.Background(), &batch, results, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	for i, item := range batch.batch {
		if len(item.Results) != 1 || filepath.Base(item.Results[0]) != []string{"first_01.png", "second_01.png"}[i] {
			t.Fatalf("wrong path for image %d: %v", i, item.Results)
		}
		if got, err := os.ReadFile(item.Results[0]); err != nil || !bytes.Equal(got, data[i]) {
			t.Fatalf("wrong data for image %d: %v", i, err)
		}
	}
}

func TestUnverifiedWashAssociationsAreQuarantined(t *testing.T) {
	for _, indices := range [][]int{nil, {1, 1}, {0, 2}, {1, 3}} {
		t.Run(fmt.Sprint(indices), func(t *testing.T) {
			e := NewEngine(nil, nil, nil, "")
			e.opts = Options{Wash: true, OutputPath: t.TempDir()}
			task := Task{Index: 7, Platform: "豆包", batch: []Task{{Images: []string{"/a/first.png"}}, {Images: []string{"/b/second.png"}}}}
			results := []strategy.Result{{Data: resultPNG(t, 87), WatermarkRemoved: true}, {Data: resultPNG(t, 88), WatermarkRemoved: true}}
			if err := e.saveWashResults(context.Background(), nil, &task, results, indices, nil); err == nil || len(task.Results) != 0 {
				t.Fatalf("unverified association saved against a source: results=%v err=%v", task.Results, err)
			}
			files, err := filepath.Glob(filepath.Join(e.opts.OutputPath, "待核对", "洗图", "*", "*.png"))
			if err != nil || len(files) != 2 {
				t.Fatalf("unverified outputs were not preserved: %v err=%v", files, err)
			}
		})
	}
}

func TestDoubaoTenWithEightVerifiedResultsOnlyRetriesMissingSources(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	sources := numberedWashSources(10)
	var dispatches [][]string
	err := e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Images: sources, Prompts: []string{"洗图"}, OutputPath: t.TempDir(),
		Wash: true, WaitResult: true, RetryCount: 3, Concurrency: 1,
	}, func(Task) {}, func(Progress) {}, func(ctx context.Context, task *Task) error {
		dispatches = append(dispatches, slices.Clone(task.Images))
		task.submitted = true
		indices := []int{10, 2, 7, 8, 5, 1, 4, 3}
		if len(dispatches) > 1 {
			indices = []int{task.Index}
		}
		var results []strategy.Result
		for _, idx := range indices {
			results = append(results, strategy.Result{Data: resultPNG(t, byte(80+idx)), SourceIndex: idx, WatermarkRemoved: true})
		}
		return e.waitAndSave(ctx, task, &resultSequenceStrategy{rounds: [][]strategy.Result{results}}, nil)
	})
	if err != nil || !reflect.DeepEqual(dispatches, [][]string{sources, {sources[5]}, {sources[8]}}) {
		t.Fatalf("expected exactly one solo attempt for sources 6 and 9, got %v, err=%v", dispatches, err)
	}
	for _, item := range e.View().Snapshot() {
		if item.Status != StatusSuccess || len(item.Results) != 1 {
			t.Fatalf("expected one result per source: %+v", item)
		}
		got, err := os.ReadFile(item.Results[0])
		if err != nil || !bytes.Equal(got, resultPNG(t, byte(80+item.Index))) {
			t.Fatalf("wrong result for source %d: %v", item.Index, err)
		}
	}
}

func TestDoubaoUnmappedBatchOnlySwitchesUnsentImagesToSolo(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	sources := numberedWashSources(13)
	out := t.TempDir()
	var sent [][]string
	opts := Options{Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, WaitResult: true, RetryCount: 3, Concurrency: 1, OutputPath: out}
	err := e.RunObserved(t.Context(), opts, func(Task) {}, func(Progress) {}, func(ctx context.Context, task *Task) error {
		sent = append(sent, slices.Clone(task.Images))
		task.submitted = true
		results := make([]strategy.Result, len(task.Images))
		for i := range results {
			results[i] = strategy.Result{Data: resultPNG(t, byte(70+task.Index+i)), WatermarkRemoved: true}
		}
		strat := &resultSequenceStrategy{rounds: [][]strategy.Result{results}}
		if len(task.Images) > 1 {
			strat.waitErr = strategy.ErrWashNeedsReview
		}
		return e.waitAndSave(ctx, task, strat, nil)
	})
	if err != nil || !reflect.DeepEqual(sent, [][]string{sources[:10], {sources[10]}, {sources[11]}, {sources[12]}}) {
		t.Fatalf("expected no resend and only fresh images sent solo: %v, err=%v", sent, err)
	}
	for i, task := range e.View().Snapshot() {
		if i < 10 {
			if !task.RequiresIndividualReview() || task.CanRetryInBatch() || len(task.Results) != 0 {
				t.Fatalf("unverified source %d: %+v", i+1, task)
			}
		} else if task.Status != StatusSuccess || len(task.Results) != 1 || !strings.HasPrefix(filepath.Base(task.Results[0]), fmt.Sprintf("%02d_", i+1)) {
			t.Fatalf("fresh source %d: %+v", i+1, task)
		}
	}
	files, err := filepath.Glob(filepath.Join(out, "待核对", "洗图", "*", "*.png"))
	if err != nil || len(files) != 10 {
		t.Fatalf("preserved %d unverified files: %v", len(files), err)
	}
}

func TestDoubaoMixedWashResultsOnlySaveProvenSources(t *testing.T) {
	for _, tc := range []struct {
		name    string
		indices []int
		review  int
	}{
		{"two conflicting images", []int{10, 2, 7, 8, 5, 1, 0, 0}, 2},
		{"no references", make([]int, 8), 8},
		{"interrupted after eight verified images", []int{10, 2, 7, 8, 5, 1, 3, 6}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := openRotateStore(t)
			addNamed(t, st, "豆包", "甲")
			e := NewEngine(st, nil, nil, "")
			defer e.CloseSessions()
			results := make([]strategy.Result, len(tc.indices))
			bySource := map[int][]byte{}
			for i, index := range tc.indices {
				results[i] = strategy.Result{Data: resultPNG(t, byte(75+i)), SourceIndex: index, WatermarkRemoved: true}
				bySource[index] = results[i].Data
			}
			out := t.TempDir()
			calls := 0
			err := e.RunObserved(t.Context(), Options{
				Platforms: []string{"豆包"}, Images: numberedWashSources(10), Prompts: []string{"洗图"},
				Wash: true, WaitResult: true, RetryCount: 3, Concurrency: 1, OutputPath: out,
			}, func(Task) {}, func(Progress) {}, func(ctx context.Context, task *Task) error {
				calls++
				task.submitted = true
				strat := &resultSequenceStrategy{rounds: [][]strategy.Result{results}, waitErr: strategy.ErrWashNeedsReview}
				return e.waitAndSave(ctx, task, strat, nil)
			})
			if err != nil || calls != 1 {
				t.Fatalf("unexpected requeue: calls=%d err=%v", calls, err)
			}
			for _, item := range e.View().Snapshot() {
				if want := bySource[item.Index]; want != nil {
					if item.Status != StatusSuccess || len(item.Results) != 1 {
						t.Fatalf("missing verified result: %+v", item)
					}
					if got, err := os.ReadFile(item.Results[0]); err != nil || !bytes.Equal(got, want) {
						t.Fatalf("wrong data for source %d: %v", item.Index, err)
					}
				} else if len(item.Results) > 0 || !item.RequiresIndividualReview() || item.CanRetryInBatch() {
					t.Fatalf("unresolved source must stay for review: %+v", item)
				}
			}
			files, err := filepath.Glob(filepath.Join(out, "待核对", "洗图", "*", "*.png"))
			if err != nil || len(files) != tc.review {
				t.Fatalf("review files: %v, want %d, err=%v", files, tc.review, err)
			}
			for _, file := range files {
				if !strings.Contains(filepath.Base(file), "未匹配") {
					t.Errorf("unverified image was named after a source: %s", file)
				}
			}
		})
	}
}

func TestSentWashBatchDoesNotResendAfterFailure(t *testing.T) {
	e := &Engine{opts: Options{RetryCount: 3}}
	task := Task{batch: []Task{{}, {}}, Images: []string{"a", "b"}}
	calls := 0
	got := e.execute(context.Background(), task, func(_ context.Context, t *Task) error {
		calls++
		t.submitted = true
		return errors.New("结果数量不足")
	})
	if calls != 1 || got.Status != StatusFailed {
		t.Fatalf("submitted batch retried: calls=%d task=%+v", calls, got)
	}
}

func TestWashBatchReviewNeverSplitsOrRequeues(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"connection lost", errHealCrashed},
		{"page canceled", context.Canceled},
		{"uncertain with cancellation", errors.Join(strategy.ErrSubmissionUncertain, context.Canceled)},
		{"uncertain code with moderation", errors.New("E_SEND_UNCERTAIN: 审核不通过")},
		{"uncertain with moderation", errors.Join(strategy.ErrSubmissionUncertain, strategy.ErrModeration)},
		{"uncertain with partial save", errors.Join(strategy.ErrSubmissionUncertain, errors.New("已按源图关联保存 1 张"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := openRotateStore(t)
			addNamed(t, st, "豆包", "甲")
			e := NewEngine(st, nil, nil, "")
			defer e.CloseSessions()
			calls := 0
			err := e.RunObserved(t.Context(), Options{
				Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: numberedWashSources(10),
				Wash: true, WaitResult: true, RetryCount: 3, Concurrency: 1,
			}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
				calls++
				task.submitted = !errors.Is(tc.err, strategy.ErrSubmissionUncertain)
				if calls == 1 && strings.Contains(tc.err.Error(), "已按源图关联保存") {
					task.batch[0].Results = []string{"saved.png"}
					task.Results = []string{"saved.png"}
				}
				return tc.err
			})
			if err != nil || calls != 1 {
				t.Fatalf("review-only batch dispatched %d times, err=%v", calls, err)
			}
			for _, task := range e.View().Snapshot() {
				if len(task.Results) > 0 {
					continue
				}
				if task.CanRetryInBatch() || !task.RequiresIndividualReview() {
					t.Fatalf("must review before retrying: %+v", task)
				}
				if errors.Is(tc.err, errHealCrashed) && (!strings.Contains(task.Error, "连接中断") || strings.Contains(task.Error, "崩溃")) {
					t.Fatalf("session cancellation is not proof of a crash: %s", task.Error)
				}
			}
		})
	}
}

func TestSentWashBatchMarksQuotaWithoutResending(t *testing.T) {
	st := openRotateStore(t)
	account := addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	task := Task{BrowserID: account.ID, Platform: "豆包", batch: []Task{{}, {}}, Images: []string{"a", "b"}}
	calls := 0
	got := e.execute(context.Background(), task, func(_ context.Context, task *Task) error {
		calls++
		task.submitted = true
		return strategy.ErrAccountQuota
	})
	if calls != 1 || got.Status != StatusFailed || browserByID(t, st, account.ID).Health != store.HealthExhausted {
		t.Fatalf("quota should stop the submitted batch and exhaust the account: calls=%d task=%+v", calls, got)
	}
}

func TestSentWashBatchMarksDegradedAndReplyFaultWithoutResending(t *testing.T) {
	t.Run("degraded exhausts account and switches subsequent batches", func(t *testing.T) {
		st := openRotateStore(t)
		degraded := addNamed(t, st, "豆包", "降级号")
		healthy := addNamed(t, st, "豆包", "正常号")
		st.ConfirmLogin(degraded.ID)
		st.ConfirmLogin(healthy.ID)
		e := NewEngine(st, nil, nil, "")
		defer e.CloseSessions()
		e.gap = func(time.Duration) time.Duration { return 0 }

		var sources []string
		for i := 1; i <= 20; i++ {
			sources = append(sources, fmt.Sprintf("img-%02d.png", i))
		}
		hits := map[int64]int{}
		var mu sync.Mutex
		err := e.RunObserved(context.Background(), Options{
			Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, WaitResult: true, Concurrency: 1, DailyCap: 100,
		}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
			mu.Lock()
			hits[task.BrowserID]++
			mu.Unlock()
			task.submitted = true
			if task.BrowserID == degraded.ID {
				return fmt.Errorf("%w（flow.agent.shell）：很抱歉，我目前没办法直接生成图片", strategy.ErrAccountImageDegraded)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if hits[degraded.ID] != 1 {
			t.Fatalf("降级账号在首次触发后不应继续接后续洗图批次: hits=%v", hits)
		}
		if hits[healthy.ID] < 1 {
			t.Fatalf("健康账号应接管剩余批次: hits=%v", hits)
		}
		row := browserByID(t, st, degraded.ID)
		if row.Health != store.HealthExhausted || row.Usable(time.Now()) || row.PlatformLimited {
			t.Fatalf("降级账号应标为当日停用且不误标 PlatformLimited: %+v", row)
		}
	})

	t.Run("reply fault cools account on submitted wash batch", func(t *testing.T) {
		st := openRotateStore(t)
		account := addNamed(t, st, "豆包", "甲")
		e := NewEngine(st, nil, nil, "")
		task := Task{BrowserID: account.ID, Platform: "豆包", batch: []Task{{}, {}}, Images: []string{"a", "b"}}
		calls := 0
		got := e.execute(context.Background(), task, func(_ context.Context, task *Task) error {
			calls++
			task.submitted = true
			return fmt.Errorf("%w：豆包仅返回纯文本/代码", strategy.ErrPlatformReply)
		})
		row := browserByID(t, st, account.ID)
		if calls != 1 || got.Status != StatusFailed || row.Health != store.HealthCooling || row.Usable(time.Now()) {
			t.Fatalf("多图洗图遇到回复异常应停止本批并冷却账号: calls=%d task=%+v row=%+v", calls, got, row)
		}
	})

	t.Run("single task degraded fails once and exhausts account", func(t *testing.T) {
		st := openRotateStore(t)
		account := addNamed(t, st, "豆包", "单图降级号")
		e := NewEngine(st, nil, nil, "")
		e.opts.RetryCount = 3
		calls := 0
		got := e.execute(context.Background(), Task{BrowserID: account.ID, Platform: "豆包", Images: []string{"a.png"}}, func(_ context.Context, task *Task) error {
			calls++
			task.submitted = true
			return strategy.ErrAccountImageDegraded
		})
		row := browserByID(t, st, account.ID)
		if calls != 1 || got.Status != StatusFailed || row.Health != store.HealthExhausted || row.Usable(time.Now()) {
			t.Fatalf("单图遇到降级应立即失败一次并停用账号: calls=%d task=%+v row=%+v", calls, got, row)
		}
	})
}

func TestUnmatchedWashResultsArePreservedWithoutSourceNames(t *testing.T) {
	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, OutputPath: t.TempDir()}
	task := Task{Index: 7, Platform: "豆包", Images: []string{"/a/product.png", "/b/other.png"}}
	data := resultPNG(t, 88)
	results := []strategy.Result{{Data: data, WatermarkRemoved: true}, {Data: data, WatermarkRemoved: true}}
	count, dir, err := e.saveUnmatchedWash(context.Background(), nil, &task, results)
	if err != nil || count != 2 {
		t.Fatalf("preserved=%d dir=%s err=%v", count, dir, err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 || files[0].Name() == "product_01.png" || files[1].Name() == "other_01.png" {
		t.Fatalf("unmatched files=%v err=%v", files, err)
	}
}

func TestSingleWashWithExtraResultDoesNotMislabelIt(t *testing.T) {
	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, OutputPath: t.TempDir()}
	task := Task{Index: 11, Platform: "豆包", Images: []string{"/input/phone.png"}}
	results := []strategy.Result{{Data: resultPNG(t, 83), WatermarkRemoved: true}, {Data: resultPNG(t, 84), WatermarkRemoved: true}}
	if err := e.saveWashResults(context.Background(), nil, &task, results, nil, nil); err == nil || len(task.Results) != 0 {
		t.Fatalf("extra result must not be assigned to source: results=%v err=%v", task.Results, err)
	}
	files, err := filepath.Glob(filepath.Join(e.opts.OutputPath, "待核对", "洗图", "*", "*.png"))
	if err != nil || len(files) != 2 {
		t.Fatalf("unmatched outputs not preserved: %v err=%v", files, err)
	}
}

func TestWashUploadNamesDistinguishBatchesAndSameNamedFiles(t *testing.T) {
	names1 := washBatchUploadNames("run-1:1", []string{"/a/same.png", "/b/same.png"})
	names2 := washBatchUploadNames("run-2:1", []string{"/a/same.png", "/b/same.png"})
	if names1[0] == names1[1] || names1[0] == names2[0] || filepath.Ext(names1[0]) != ".png" {
		t.Fatalf("uploads are not uniquely named: %v %v", names1, names2)
	}
}

func TestDoubaoBatchPromptDistinguishesReusedBatches(t *testing.T) {
	paths := []string{"/a/same.png", "/b/same.png"}
	names1 := washBatchUploadNames("run:1", paths)
	first := strategy.DoubaoWashPrompt("分别洗图", names1)
	names2 := washBatchUploadNames("run:2", paths)
	second := strategy.DoubaoWashPrompt("分别洗图", names2)
	if first == second || strings.Contains(second, names1[0]) || !strings.HasPrefix(second, "分别洗图") {
		t.Fatalf("reused batch prompt retained old source: %q", second)
	}
	for i, name := range names2 {
		if !strings.Contains(second, name) {
			t.Fatalf("batch prompt omitted source %d: %q", i, second)
		}
	}
}

func TestSentWashBatchPreservesUnmatchedAndUncertainOutcome(t *testing.T) {
	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, OutputPath: t.TempDir(), RetryCount: 2}
	img := resultPNG(t, 91)

	unmatchedTask := Task{
		Index:    1,
		Platform: "豆包",
		Images:   []string{"/in/a.png", "/in/b.png"},
		batch:    []Task{{Images: []string{"/in/a.png"}}, {Images: []string{"/in/b.png"}}},
	}
	gotUnmatched := e.execute(context.Background(), unmatchedTask, func(ctx context.Context, task *Task) error {
		task.submitted = true
		return e.saveWashResults(ctx, nil, task, []strategy.Result{{Data: img, WatermarkRemoved: true}}, nil, nil)
	})
	if gotUnmatched.Status != StatusFailed || strings.Contains(gotUnmatched.Error, "发送状态未确认") || !strings.Contains(gotUnmatched.Error, "未匹配结果保存在 ") {
		t.Fatalf("unmatched outcome overwritten: %+v", gotUnmatched)
	}
	if hint := ClassifyFailure(gotUnmatched.Status, gotUnmatched.Error); hint.Class != FailUnmatched || hint.Button != "查看待核对" {
		t.Fatalf("unexpected unmatched classification: %+v (err=%q)", hint, gotUnmatched.Error)
	}

	uncertainTask := Task{
		Index:    2,
		Platform: "豆包",
		Images:   []string{"/in/c.png", "/in/d.png"},
		batch:    []Task{{Images: []string{"/in/c.png"}}, {Images: []string{"/in/d.png"}}},
	}
	gotUncertain := e.execute(context.Background(), uncertainTask, func(_ context.Context, task *Task) error {
		task.submitted = true
		return errors.New("E_NO_TAB: Could not establish connection. Receiving end does not exist.")
	})
	if gotUncertain.Status != StatusFailed || !strings.Contains(gotUncertain.Error, "发送状态未确认") {
		t.Fatalf("uncertain post-send failure missing confirmation hint: %+v", gotUncertain)
	}
	if hint := ClassifyFailure(gotUncertain.Status, gotUncertain.Error); hint.Button != "核对后重试" {
		t.Fatalf("unexpected uncertain classification: %+v (err=%q)", hint, gotUncertain.Error)
	}

	modTask := Task{
		Index:    3,
		Platform: "豆包",
		Images:   []string{"/in/e.png", "/in/f.png"},
		batch:    []Task{{Images: []string{"/in/e.png"}}, {Images: []string{"/in/f.png"}}},
	}
	gotMod := e.execute(context.Background(), modTask, func(_ context.Context, task *Task) error {
		task.submitted = true
		return fmt.Errorf("%w: 违规内容", strategy.ErrModeration)
	})
	if gotMod.Status != StatusFailed || strings.Contains(gotMod.Error, "发送状态未确认") {
		t.Fatalf("moderation failure mislabeled: %+v", gotMod)
	}
	if hint := ClassifyFailure(gotMod.Status, gotMod.Error); hint.Class != FailModeration || hint.Button != "改提示词重试" {
		t.Fatalf("unexpected moderation classification: %+v (err=%q)", hint, gotMod.Error)
	}
}

func TestPartialVerifiedWashBatchSavesMatchedWithoutQuarantine(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i := 0; i < 3; i++ {
		p := filepath.Join(inDir, fmt.Sprintf("src-%d.png", i+1))
		if err := os.WriteFile(p, resultPNG(t, byte(i+10)), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	results := []strategy.Result{
		{URL: "https://cdn.example/raw-3.png", Data: resultPNG(t, 93), WatermarkRemoved: true},
		{URL: "https://cdn.example/raw-1.png", Data: resultPNG(t, 91), WatermarkRemoved: true},
	}

	e := NewEngine(nil, nil, nil, "")
	e.opts = Options{Wash: true, WaitResult: true, OutputPath: outDir, RetryCount: 1}
	batch := Task{
		Index:    1,
		Platform: "豆包",
		Prompt:   "分别洗图",
		Images:   append([]string(nil), paths...),
		batch: []Task{
			{Index: 1, Platform: "豆包", Prompt: "分别洗图", Images: []string{paths[0]}},
			{Index: 2, Platform: "豆包", Prompt: "分别洗图", Images: []string{paths[1]}},
			{Index: 3, Platform: "豆包", Prompt: "分别洗图", Images: []string{paths[2]}},
		},
	}
	done := e.execute(context.Background(), batch, func(ctx context.Context, task *Task) error {
		task.submitted = true
		return e.saveWashResults(ctx, nil, task, results, []int{3, 1}, nil)
	})
	if done.Status != StatusFailed || !strings.Contains(done.Error, "已按源图关联保存") || strings.Contains(done.Error, "发送状态未确认") {
		t.Fatalf("unexpected batch result: %+v", done)
	}
	members := batchMembers(done)
	if len(members) != 3 {
		t.Fatalf("members len = %d", len(members))
	}
	if members[0].Status != StatusSuccess || len(members[0].Results) != 1 || filepath.Base(members[0].Results[0]) != "src-1_01.png" {
		t.Fatalf("first member should succeed: %+v", members[0])
	}
	if members[1].Status != StatusFailed || len(members[1].Results) != 0 {
		t.Fatalf("missing second member should fail: %+v", members[1])
	}
	if hint := ClassifyFailure(members[1].Status, members[1].Error); hint.Class != FailUnknown || !strings.Contains(hint.Sentence, "少返回") {
		t.Fatalf("unexpected partial failure hint: %+v (err=%q)", hint, members[1].Error)
	}
	if members[2].Status != StatusSuccess || len(members[2].Results) != 1 || filepath.Base(members[2].Results[0]) != "src-3_01.png" {
		t.Fatalf("third member should succeed: %+v", members[2])
	}
	if _, err := os.Stat(filepath.Join(outDir, "待核对")); !os.IsNotExist(err) {
		t.Fatalf("待核对 directory should not be created for verified partial saves, stat err=%v", err)
	}
}

func TestModerationBatchSplitsAndIsolatesGuiltyImage(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()

	sources := []string{"01.png", "02.png", "bad.png", "04.png", "05.png", "06.png"}
	var dispatches []int
	var progress Progress
	err := e.RunObserved(context.Background(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
	}, func(Task) {}, func(p Progress) { progress = p }, func(_ context.Context, task *Task) error {
		if !task.Rewritten {
			dispatches = append(dispatches, len(task.Images))
		}
		for _, img := range task.Images {
			if img == "bad.png" {
				task.submitted = true
				return strategy.ErrModeration
			}
		}
		if len(task.batch) > 0 {
			for i := range task.batch {
				out := task.batch[i].Images[0] + ".out"
				task.batch[i].Results = []string{out}
				task.Results = append(task.Results, out)
			}
		} else {
			task.Results = []string{task.Images[0] + ".out"}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dispatches, []int{6, 3, 1, 1, 1, 3}) {
		t.Fatalf("expected binary split batches [6 3 1 1 1 3], got %v", dispatches)
	}
	if progress.Done != 6 || progress.Total != 6 {
		t.Fatalf("unexpected progress: %+v", progress)
	}
	snap := e.View().Snapshot()
	for i, item := range snap {
		if sources[i] == "bad.png" {
			if item.Status != StatusFailed || ClassifyFailure(item.Status, item.Error).Class != FailModeration {
				t.Fatalf("guilty image #%d should fail with moderation: %+v", i+1, item)
			}
			continue
		}
		if item.Status != StatusSuccess || !reflect.DeepEqual(item.Results, []string{sources[i] + ".out"}) {
			t.Fatalf("healthy image #%d poisoned by batch moderation: %+v", i+1, item)
		}
	}
}

func TestPromptWideModerationStopsSplittingAfterThreeSoloFails(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()

	sources := []string{"01.png", "02.png", "03.png", "04.png", "05.png", "06.png"}
	var dispatches []int
	var progress Progress
	err := e.RunObserved(context.Background(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"整批都过不了审"}, Images: sources,
		Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
	}, func(Task) {}, func(p Progress) { progress = p }, func(_ context.Context, task *Task) error {
		if !task.Rewritten {
			dispatches = append(dispatches, len(task.Images))
		}
		task.submitted = true
		return strategy.ErrModeration
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dispatches, []int{6, 3, 1, 1, 1, 3}) {
		t.Fatalf("should stop splitting after 3 solo moderation fails without saves, got %v", dispatches)
	}
	if progress.Done != 6 || progress.Total != 6 {
		t.Fatalf("unexpected progress: %+v", progress)
	}
	for i, item := range e.View().Snapshot() {
		if item.Status != StatusFailed || ClassifyFailure(item.Status, item.Error).Class != FailModeration {
			t.Fatalf("item #%d should end with moderation failure: %+v", i+1, item)
		}
	}
}

func TestSoloImagesAndRebuildRetryPreventRebundling(t *testing.T) {
	st := openRotateStore(t)
	addNamed(t, st, "豆包", "甲")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()

	var batches [][]string
	err := e.RunObserved(context.Background(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"},
		Images:     []string{"/dir/a.png", "/dir/bad.png", "/dir/b.png", "/dir/c.png"},
		SoloImages: []string{"/dir/../dir/bad.png"},
		Wash:       true, Concurrency: 1, WaitResult: true, DailyCap: 100,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		batches = append(batches, append([]string(nil), task.Images...))
		if len(task.batch) > 0 {
			for i := range task.batch {
				out := task.batch[i].Images[0] + ".out"
				task.batch[i].Results = []string{out}
				task.Results = append(task.Results, out)
			}
		} else {
			task.Results = []string{task.Images[0] + ".out"}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantBatches := [][]string{
		{"/dir/a.png", "/dir/b.png", "/dir/c.png"},
		{"/dir/bad.png"},
	}
	if !reflect.DeepEqual(batches, wantBatches) {
		t.Fatalf("SoloImages bundles mismatch: got %v want %v", batches, wantBatches)
	}

	retryItems := []Task{
		{Index: 1, Platform: "豆包", Prompt: "洗图", Images: []string{"/dir/ok.png"}, Status: StatusSuccess},
		{Index: 2, Platform: "豆包", Prompt: "洗图", Images: []string{"/dir/bad.png"}, Status: StatusFailed, Error: "E_MODERATION: 审核不通过"},
		{Index: 3, Platform: "豆包", Prompt: "洗图", Images: []string{"/dir/t1.png"}, Status: StatusFailed, Error: "出图超时"},
		{Index: 4, Platform: "豆包", Prompt: "洗图", Images: []string{"/dir/t2.png"}, Status: StatusSkipped, Error: "已停止"},
	}
	rebuilt := RebuildRetry(retryItems)
	if len(rebuilt) != 3 {
		t.Fatalf("rebuilt len = %d", len(rebuilt))
	}
	if rebuilt[0].maxBatch != 1 || rebuilt[1].maxBatch != 0 || rebuilt[2].maxBatch != 0 {
		t.Fatalf("unexpected maxBatch on rebuilt items: [%d %d %d]", rebuilt[0].maxBatch, rebuilt[1].maxBatch, rebuilt[2].maxBatch)
	}

	var retryBatches [][]string
	err = e.retry(context.Background(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"},
		Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
	}, retryItems, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		retryBatches = append(retryBatches, append([]string(nil), task.Images...))
		if len(task.batch) > 0 {
			for i := range task.batch {
				out := task.batch[i].Images[0] + ".out"
				task.batch[i].Results = []string{out}
				task.Results = append(task.Results, out)
			}
		} else {
			task.Results = []string{task.Images[0] + ".out"}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantRetryBatches := [][]string{
		{"/dir/bad.png"},
		{"/dir/t1.png", "/dir/t2.png"},
	}
	if !reflect.DeepEqual(retryBatches, wantRetryBatches) {
		t.Fatalf("RebuildRetry bundles mismatch: got %v want %v", retryBatches, wantRetryBatches)
	}
}

func TestJimengWashDispatchesSixThenTwoAndRespectsCredits(t *testing.T) {
	t.Run("bundles up to 6 images per batch", func(t *testing.T) {
		st := openRotateStore(t)
		account := addNamed(t, st, "即梦", "即梦1")
		e := NewEngine(st, nil, nil, "")
		defer e.CloseSessions()
		sources := numberedWashSources(8)
		var sizes []int
		var progress Progress
		err := e.RunObserved(context.Background(), Options{
			Platforms: []string{"即梦"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
		}, func(Task) {}, func(p Progress) { progress = p }, func(_ context.Context, task *Task) error {
			sizes = append(sizes, len(task.Images))
			if len(task.batch) > 0 {
				for i := range task.batch {
					task.batch[i].Results = []string{task.batch[i].Images[0] + ".out"}
				}
			} else {
				task.Results = []string{task.Images[0] + ".out"}
			}
			return nil
		})
		if err != nil || !reflect.DeepEqual(sizes, []int{6, 2}) || progress.Done != 8 || progress.Total != 8 {
			t.Fatalf("jimeng batch sizes=%v progress=%+v err=%v", sizes, progress, err)
		}
		if got := browserByID(t, st, account.ID); got.UsedToday(time.Now()) != 8 {
			t.Fatalf("daily count = %d, want 8", got.UsedToday(time.Now()))
		}
	})

	t.Run("caps batch size by remaining synced credits", func(t *testing.T) {
		st := openRotateStore(t)
		account := addNamed(t, st, "即梦", "即梦低积分")
		if err := st.UpdateBrowserQuota(account.ID, store.AccountQuota{
			CreditsRemain: 5,
			CreditsTotal:  60,
			CreditCost:    1,
			SyncedAt:      time.Now().Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		e := NewEngine(st, nil, nil, "")
		defer e.CloseSessions()
		e.opts = Options{Wash: true, WaitResult: true}
		items := make([]Task, 8)
		for i := range items {
			items[i] = Task{Platform: "即梦", BrowserID: account.ID, Prompt: "洗图", Images: []string{fmt.Sprintf("%02d.png", i+1)}}
		}
		_, indices := e.bundleWashTasks(items, 0, items[0], 100, time.Now())
		if len(indices) != 5 {
			t.Fatalf("expected credit-capped batch size 5 when 5 credits remain, got %d (%v)", len(indices), indices)
		}
		if got := e.jimengBatchMaxFor(browserByID(t, st, account.ID), true, time.Now()); got != 5 {
			t.Fatalf("jimengBatchMaxFor(5 credits, 2K) = %d, want 5", got)
		}

		// 切到 4K（2分/张）时，剩余 5 积分最多只能导入 2 张。
		e.opts.OutputSize = OutputSize{Resolution: "4K"}
		_, indices4k := e.bundleWashTasks(items, 0, items[0], 100, time.Now())
		if len(indices4k) != 2 {
			t.Fatalf("expected 4K credit-capped batch size 2 when 5 credits remain, got %d (%v)", len(indices4k), indices4k)
		}
	})

	t.Run("shrinks 6-image batch to 5 when live pre-upload sync reveals 5 credits remain", func(t *testing.T) {
		st := openRotateStore(t)
		low := addNamed(t, st, "即梦", "即梦余5分")
		full := addNamed(t, st, "即梦", "即梦满额")
		if err := st.UpdateBrowserQuota(full.ID, store.AccountQuota{
			CreditsRemain: 60,
			CreditsTotal:  60,
			CreditCost:    1,
			SyncedAt:      time.Now().Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		e := NewEngine(st, nil, nil, "")
		defer e.CloseSessions()

		sources := numberedWashSources(8)
		var dispatched []struct {
			browserID int64
			count     int
		}
		shrunkOnce := false
		var progress Progress
		err := e.RunObserved(context.Background(), Options{
			Platforms: []string{"即梦"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, Concurrency: 1, WaitResult: true, DailyCap: 100,
		}, func(Task) {}, func(p Progress) { progress = p }, func(_ context.Context, task *Task) error {
			// 首次落到未同步的 low 号时模拟上传前实时读取到剩余 5 积分，触发缩减重派。
			if task.BrowserID == low.ID && !shrunkOnce && len(task.Images) > 5 {
				shrunkOnce = true
				if err := st.UpdateBrowserQuota(low.ID, store.AccountQuota{
					CreditsRemain: 5,
					CreditsTotal:  60,
					CreditCost:    1,
					SyncedAt:      time.Now().Unix(),
				}); err != nil {
					return err
				}
				return errJimengBatchShrink
			}
			dispatched = append(dispatched, struct {
				browserID int64
				count     int
			}{browserID: task.BrowserID, count: len(task.Images)})
			if task.BrowserID == low.ID {
				// 消耗完 5 积分后同步为 0，剩余 3 张自动转给 full 号。
				_ = st.UpdateBrowserQuota(low.ID, store.AccountQuota{
					CreditsRemain: 0,
					CreditsTotal:  60,
					CreditCost:    1,
					SyncedAt:      time.Now().Unix(),
				})
			}
			if len(task.batch) > 0 {
				for i := range task.batch {
					task.batch[i].Results = []string{task.batch[i].Images[0] + ".out"}
				}
			} else {
				task.Results = []string{task.Images[0] + ".out"}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("RunObserved err=%v", err)
		}
		if !shrunkOnce {
			t.Fatal("expected initial 6-image batch to shrink on low-credit account")
		}
		if progress.Done != 8 || progress.Total != 8 {
			t.Fatalf("progress=%+v, want 8/8", progress)
		}
		if len(dispatched) != 2 || dispatched[0].browserID != low.ID || dispatched[0].count != 5 || dispatched[1].browserID != full.ID || dispatched[1].count != 3 {
			t.Fatalf("unexpected dispatched batches: %+v (want [low:5, full:3])", dispatched)
		}
		if got := browserByID(t, st, low.ID); got.UsedToday(time.Now()) != 5 {
			t.Fatalf("low account UsedToday = %d, want 5 (shrink must not count as use)", got.UsedToday(time.Now()))
		}
	})
}

func TestSplitWashRetryKeepsOriginalSlot(t *testing.T) {
	pending := RebuildRetry([]Task{
		{Index: 4, Status: StatusFailed, Platform: "豆包", Images: []string{"A"}},
		{Index: 7, Status: StatusFailed, Platform: "豆包", Images: []string{"B"}},
		{Index: 9, Status: StatusFailed, Platform: "豆包", Images: []string{"C"}},
	})
	batch := washBatchOf(pending[0], pending)
	tail := washBatchOf(batch, pending[2:])
	if tail.Index != 3 || tail.RetryOf != 9 || len(tail.Images) != 1 || tail.Images[0] != "C" {
		t.Fatalf("single-item retry split lost the original result slot: %+v", tail)
	}
}
