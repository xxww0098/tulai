package tasks

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func TestDoubaoQuotaRejectionReassignsSubmittedTask(t *testing.T) {
	for _, mode := range []string{"生图", "洗图", "裂变"} {
		t.Run(mode, func(t *testing.T) {
			st := openRotateStore(t)
			a, b := addNamed(t, st, "豆包", "甲"), addNamed(t, st, "豆包", "乙")
			st.ConfirmLogin(a.ID)
			st.ConfirmLogin(b.ID)
			e := NewEngine(st, nil, nil, "")
			defer e.CloseSessions()
			e.gap = func(time.Duration) time.Duration { return 0 }
			opt := Options{Platforms: []string{"豆包"}, Prompts: []string{"画一艘船"}, WaitResult: true, Concurrency: 1, DailyCap: 100}
			if mode == "洗图" {
				opt.Wash, opt.Images = true, numberedWashSources(10)
			} else if mode == "裂变" {
				opt.Fission, opt.Images = true, []string{"reference.jpg"}
				opt.Prompts = []string{"日出时的帆船", "夜色中的帆船"}
			}
			var calls []int64
			err := e.RunObserved(t.Context(), opt, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
				calls = append(calls, task.BrowserID)
				if !slices.Equal(task.Images, opt.Images) || task.Attempts != 1 || task.submitted || task.sentURL != "" || task.sentWrap != "" || !task.sentAt.IsZero() {
					t.Errorf("切号前后的任务内容或发送状态不正确: %+v", task)
				}
				task.submitted, task.everSent = true, true
				if task.BrowserID == a.ID {
					task.sentURL, task.sentWrap, task.sentAt = "old", "old-wrap", time.Now()
					return strategy.ErrDoubaoQuotaRejected
				}
				if task.Index == 1 && task.sendSeq == 0 {
					t.Error("切号时未更新发送序号")
				}
				if len(task.batch) == 0 {
					task.Results = []string{"saved.png"}
				}
				for i := range task.batch {
					task.batch[i].Results = []string{task.Images[i] + ".out"}
				}
				return nil
			})
			want := []int64{a.ID, b.ID}
			if opt.Fission {
				want = append(want, b.ID)
			}
			if err != nil || !slices.Equal(calls, want) {
				t.Fatalf("额度拒绝时应改由下一个账号执行且不消耗重试次数: calls=%v err=%v", calls, err)
			}
			queue := e.View().Snapshot()
			if len(queue) != max(len(opt.Prompts), len(opt.Images)) || browserByID(t, st, a.ID).Health != store.HealthExhausted || !browserByID(t, st, b.ID).Usable(time.Now()) {
				t.Fatalf("账号状态或结果数量不正确: %+v", queue)
			}
			for _, task := range queue {
				if task.Status != StatusSuccess || task.BrowserID != b.ID || len(task.Results) != 1 ||
					(!opt.Fission || task.Index == 1) && (task.Reassigned != b.Name || !strings.Contains(task.ReassignWhy, "额度")) {
					t.Fatalf("切号结果未保留: %+v", task)
				}
			}
		})
	}
}

func TestDoubaoQuotaSkipsWorkModeForThisRun(t *testing.T) {
	st := openRotateStore(t)
	a, b, c := addNamed(t, st, "豆包", "甲"), addNamed(t, st, "豆包", "乙"), addNamed(t, st, "豆包", "丙")
	for _, row := range []store.Browser{a, b, c} {
		st.ConfirmLogin(row.ID)
	}
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }
	opt := Options{Platforms: []string{"豆包"}, Prompts: []string{"提取图案"}, Wash: true, Images: numberedWashSources(20), WaitResult: true, Concurrency: 1}
	var calls []int64
	err := e.RunObserved(t.Context(), opt, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		calls = append(calls, task.BrowserID)
		if len(calls) > 4 || task.submitted || task.Attempts != 1 || len(task.Images) != 10 {
			t.Errorf("切号顺序或发送状态异常: %v", calls)
			return errors.New("不应再次执行")
		}
		if len(calls) <= 3 && !slices.Equal(task.Images, opt.Images[:10]) {
			t.Errorf("切号时丢失原批次: %v", task.Images)
		}
		switch task.BrowserID {
		case a.ID:
			task.submitted, task.everSent = true, true
			return strategy.ErrDoubaoQuotaRejected
		case b.ID:
			return fmt.Errorf("清理输入区: %w", cdp.ErrDoubaoWorkMode)
		}
		task.submitted, task.everSent = true, true
		for i := range task.batch {
			task.batch[i].Results = []string{task.Images[i] + ".png"}
		}
		return nil
	})
	if err != nil || !slices.Equal(calls, []int64{a.ID, b.ID, c.ID, c.ID}) {
		t.Fatalf("额度拒绝后应跳过工作版，优先完成原批次: %v, %v", calls, err)
	}
	for _, q := range e.View().Snapshot() {
		if q.Status != StatusSuccess || q.BrowserID != c.ID || len(q.Results) != 1 {
			t.Fatalf("任务未保存到丙: %+v", q)
		}
	}
	row := browserByID(t, st, b.ID)
	if !row.IsLoggedIn || !row.Usable(time.Now()) || row.PlatformLimited || row.UsedToday(time.Now()) != 0 {
		t.Fatal("工作版未发消息，不能消耗额度或清除登录")
	}
	if !e.hasOtherHealthy("豆包", c.ID, time.Now()) {
		t.Fatal("上一轮工作版排除状态泄漏")
	}
}

func TestDoubaoWorkModeNoReplay(t *testing.T) {
	st := openRotateStore(t)
	b := addNamed(t, st, "豆包", "乙")
	st.ConfirmLogin(b.ID)
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	opt := Options{Platforms: []string{"豆包"}, Prompts: []string{"图案一", "图案二"}, WaitResult: true, Concurrency: 1, RetryCount: 2}
	attempts := 0
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := e.RunObserved(ctx, opt, func(Task) {}, func(Progress) {}, func(context.Context, *Task) error {
		attempts++
		return cdp.ErrDoubaoWorkMode
	})
	if err != nil || attempts != 1 || ctx.Err() != nil {
		t.Fatalf("无备用账号时不应重复尝试工作版: attempts=%d err=%v ctx=%v", attempts, err, ctx.Err())
	}
	if row := browserByID(t, st, b.ID); row.UsedToday(time.Now()) != 0 || row.PlatformLimited || !row.Usable(time.Now()) {
		t.Fatal("未发送时不能消耗额度或停用账号")
	}
	for _, q := range e.View().Snapshot() {
		if q.Status == StatusSuccess || !strings.Contains(q.Error, "豆包工作") {
			t.Fatalf("没有指出工作身份: %+v", q)
		}
	}
	c := addNamed(t, st, "豆包", "丙")
	st.ConfirmLogin(c.ID)
	for _, q := range []Task{
		{Platform: "豆包", BrowserID: b.ID, submitted: true},
		{Platform: "豆包", BrowserID: b.ID, everSent: true},
		{Platform: "千问", BrowserID: b.ID},
	} {
		if e.maybeRotate(&q, cdp.ErrDoubaoWorkMode, time.Now()) || q.BrowserID != b.ID {
			t.Fatal("仅限豆包发送前明确识别的工作版")
		}
	}
	uncertain := e.execute(t.Context(), Task{Platform: "豆包", BrowserID: b.ID}, func(context.Context, *Task) error {
		return errors.Join(strategy.ErrSubmissionUncertain, cdp.ErrDoubaoWorkMode)
	})
	if uncertain.rotated || uncertain.BrowserID != b.ID || uncertain.Attempts != 1 {
		t.Fatal("发送状态不明不可自动切号")
	}
}

func TestDoubaoQuotaRejectionDoesNotReplayAmbiguousBatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		edit func(*Task)
	}{
		{"仅账号提示", strategy.ErrAccountQuota, nil},
		{"额度文本", errors.New("额度不足"), nil},
		{"发送未确认", errors.Join(strategy.ErrDoubaoQuotaRejected, strategy.ErrSubmissionUncertain), nil},
		{"需核对", errors.Join(strategy.ErrDoubaoQuotaRejected, strategy.ErrWashNeedsReview), nil},
		{"部分出图", strategy.ErrDoubaoQuotaRejected, func(task *Task) { task.batch[1].Results = []string{"saved.png"} }},
		{"有未匹配结果", strategy.ErrDoubaoQuotaRejected, func(task *Task) { task.washUnmapped = true }},
		{"已有原图", strategy.ErrDoubaoQuotaRejected, func(task *Task) { task.matchedSavedResult = true }},
		{"等待超时", strategy.ErrDoubaoQuotaRejected, func(task *Task) { task.washWaitTimedOut = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := openRotateStore(t)
			a := addNamed(t, st, "豆包", "甲")
			addNamed(t, st, "豆包", "乙")
			e := NewEngine(st, nil, nil, "")
			task := Task{Platform: "豆包", BrowserID: a.ID, batch: []Task{{}, {}}, submitted: true, sentURL: "original"}
			if tc.edit != nil {
				tc.edit(&task)
			}
			got := e.execute(t.Context(), task, func(context.Context, *Task) error { return tc.err })
			if got.Status != StatusFailed || got.rotated || !got.submitted || got.BrowserID != a.ID || got.sentURL != "original" {
				t.Fatalf("不能整批换号重发: %+v", got)
			}
		})
	}
}

func TestDoubaoQuotaRejectionStopsAtLastAccount(t *testing.T) {
	st := openRotateStore(t)
	a, b := addNamed(t, st, "豆包", "甲"), addNamed(t, st, "豆包", "乙")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var calls []int64
	err := e.RunObserved(ctx, Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: numberedWashSources(10),
		Wash: true, WaitResult: true, Concurrency: 1, RetryCount: 3, DailyCap: 100,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		calls = append(calls, task.BrowserID)
		task.submitted = true
		return strategy.ErrDoubaoQuotaRejected
	})
	if err != nil || ctx.Err() != nil || !slices.Equal(calls, []int64{a.ID, b.ID}) || !e.allDoubaoAccountsFull(time.Now()) {
		t.Fatalf("两账号均耗尽时应立即结束: calls=%v err=%v ctx=%v", calls, err, ctx.Err())
	}
	for _, task := range e.View().Snapshot() {
		if task.Status != StatusFailed || task.BrowserID != b.ID || !strings.Contains(task.Error, "额度") {
			t.Fatalf("最后一次明确拒绝应记在最后一个账号上: %+v", task)
		}
	}
}

func TestDoubaoQuotaAfterEarlierCandidateKeepsOriginalTask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := NewEngine(nil, nil, nil, "")
		e.opts = Options{OutputPath: t.TempDir(), WaitResultSeconds: 5}
		task := &Task{Platform: "豆包", submitted: true}
		strat := &resultSequenceStrategy{rounds: [][]strategy.Result{{{URL: "unavailable.png"}}, nil}}
		strat.onWait = func() {
			if strat.calls > 0 {
				strat.waitErr = strategy.ErrDoubaoQuotaRejected
			}
		}
		err := e.waitAndSave(t.Context(), task, strat, nil)
		if strat.calls != 2 || !errors.Is(err, strategy.ErrAccountQuota) || task.quotaRejectedWithoutResults(err) {
			t.Fatalf("前次已有候选图，下载失败后不能当作未出图: calls=%d err=%v", strat.calls, err)
		}
	})
}

func TestDoubaoQuotaRejectionResumesBatchBeforeNewWork(t *testing.T) {
	st := openRotateStore(t)
	a, b := addNamed(t, st, "豆包", "甲"), addNamed(t, st, "豆包", "乙")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }
	sources := numberedWashSources(12)
	var accepted []string
	err := e.RunObserved(t.Context(), Options{
		Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, WaitResult: true, Concurrency: 1, DailyCap: 10,
	}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
		task.submitted = true
		if task.BrowserID == a.ID {
			// 新账号只余三张，先完成当前批次中排在前面的三张。
			if err := st.RecordUse(b.ID, time.Now(), 7, 0, 0); err != nil {
				return err
			}
			return strategy.ErrDoubaoQuotaRejected
		}
		accepted = append(accepted, task.Images...)
		for i := range task.batch {
			task.batch[i].Results = []string{task.Images[i] + ".out"}
		}
		return nil
	})
	if err != nil || !slices.Equal(accepted, sources[:3]) {
		t.Fatalf("换号后应按原顺序和剩余额度继续: 已执行 %v err=%v", accepted, err)
	}
	for i, item := range e.View().Snapshot() {
		if i < 3 && (item.Status != StatusSuccess || !slices.Equal(item.Results, []string{sources[i] + ".out"})) ||
			i >= 3 && item.Status != StatusSkipped {
			t.Fatalf("第 %d 项状态或映射错误: %+v", i+1, item)
		}
	}
}

func TestDoubaoQuotaStopsRemainingWashAfterActiveBatches(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first := addNamed(t, st, "豆包", "豆包1")
	second := addNamed(t, st, "豆包", "豆包2")
	st.ConfirmLogin(first.ID)
	st.ConfirmLogin(second.ID)
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }

	var sources []string
	for i := 1; i <= 25; i++ {
		sources = append(sources, fmt.Sprintf("%02d.png", i))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan int64, 2)
	firstFailed := make(chan struct{})
	firstRelease, secondRelease := make(chan struct{}), make(chan struct{})
	var firstOnce, secondOnce, failedOnce sync.Once
	releaseFirst := func() { firstOnce.Do(func() { close(firstRelease) }) }
	releaseSecond := func() { secondOnce.Do(func() { close(secondRelease) }) }
	finished := make(chan error, 1)
	runDone := make(chan struct{})
	defer func() {
		cancel()
		releaseFirst()
		releaseSecond()
		<-runDone
	}()
	var progress Progress
	go func() {
		defer close(runDone)
		finished <- e.RunObserved(ctx, Options{
			Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, WaitResult: true, Concurrency: 2, DailyCap: 100,
		}, func(task Task) {
			if task.BrowserID == first.ID && task.Status == StatusFailed {
				failedOnce.Do(func() { close(firstFailed) })
			}
		}, func(p Progress) { progress = p }, func(ctx context.Context, task *Task) error {
			started <- task.BrowserID
			release := secondRelease
			if task.BrowserID == first.ID {
				release = firstRelease
				// Even a failed batch can contain a result already saved for one source.
				if len(task.batch) > 0 {
					task.batch[0].Results = []string{"saved.png"}
				}
			}
			select {
			case <-release:
				task.submitted = true
				return strategy.ErrAccountQuota
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	for range 2 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("两个账号没有同时开始洗图")
		}
	}
	releaseFirst()
	select {
	case <-firstFailed:
	case <-time.After(5 * time.Second):
		t.Fatal("第一个账号的额度错误未被记录")
	}
	select {
	case err := <-finished:
		t.Fatalf("另一个批次还在执行时任务提前结束: %v", err)
	default:
	}
	releaseSecond()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("所有账号额度用完后，剩余任务没有自动停止")
	}
	var success, failed, stopped int
	for _, task := range e.View().Snapshot() {
		switch task.Status {
		case StatusSuccess:
			success++
			if len(task.Results) != 1 || task.Results[0] != "saved.png" {
				t.Fatalf("已保存结果丢失: %+v", task)
			}
		case StatusFailed:
			failed++
		case StatusSkipped:
			stopped++
			if !task.Undispatched || task.Worked() || !strings.Contains(task.Error, "额度已用完") {
				t.Fatalf("未派发的任务不应算失败或已处理: %+v", task)
			}
		default:
			t.Fatalf("任务结束后仍在排队或运行: %+v", task)
		}
	}
	if success != 1 || failed != 19 || stopped != 5 || progress.Done != 25 || progress.Total != 25 {
		t.Fatalf("结果统计不正确: success=%d failed=%d stopped=%d progress=%+v", success, failed, stopped, progress)
	}
	if retry := RebuildRetry(e.View().Snapshot()); len(retry) != 24 {
		t.Fatalf("未完成的源图必须能继续处理: retry=%d", len(retry))
	}
}

func TestDoubaoQuotaStopRequiresEveryAccountToBeFull(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first := addNamed(t, st, "豆包", "豆包1")
	second := addNamed(t, st, "豆包", "豆包2")
	e := NewEngine(st, nil, nil, "")
	e.opts.DailyCaps = map[string]int{"豆包": 0}
	now := time.Now()
	st.UpdateBrowserHealth(first.ID, store.HealthExhausted, now.Add(time.Hour).Unix(), "账号额度已用尽")
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("还有可用账号时不应停止")
	}
	st.UpdateBrowserHealth(second.ID, store.HealthCooling, now.Add(time.Minute).Unix(), "请求过于频繁")
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("另一个账号只是暂时冷却，不应停止")
	}
	st.UpdateBrowserHealth(second.ID, store.HealthExhausted, 0, "未登录")
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("另一个账号等待登录，不应视为额度用尽")
	}
	st.UpdateBrowserHealth(second.ID, store.HealthExhausted, now.Add(time.Hour).Unix(), "账号额度已用尽")
	if !e.allDoubaoAccountsFull(now) {
		t.Fatal("两个账号的额度都用完时应停止")
	}
	if err := st.SetBrowserDisabled(second.ID, true); err != nil {
		t.Fatal(err)
	}
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("另一个账号被禁用时应保留等待恢复的机会")
	}
	if err := st.SetBrowserDisabled(second.ID, false); err != nil {
		t.Fatal(err)
	}
	e.SetAccountManual(second.ID, true)
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("人工接管中的账号不应触发自动停止")
	}
	e.SetAccountManual(second.ID, false)
	st.UpdateBrowserHealth(second.ID, store.HealthExhausted, now.Add(-time.Minute).Unix(), "账号额度已用尽")
	if e.allDoubaoAccountsFull(now) {
		t.Fatal("额度已恢复的账号不应被视为用完")
	}
	if err := st.RecordUse(second.ID, now, 1, 0, 0); err != nil {
		t.Fatal(err)
	}
	e.opts.DailyCaps["豆包"] = 1
	if !e.allDoubaoAccountsFull(now) {
		t.Fatal("平台额度用完和本地日上限都应计入")
	}
}

func TestDoubaoQuotaStopDoesNotCancelOtherPlatform(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	addNamed(t, st, "豆包", "豆包1")
	addNamed(t, st, "千问", "千问1")
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }
	ctx, cancel := context.WithCancel(context.Background())
	qianwenRelease := make(chan struct{})
	qianwenStarted := make(chan struct{})
	doubaoStopped := make(chan struct{})
	finished := make(chan error, 1)
	runDone := make(chan struct{})
	var releaseOnce, startedOnce, stoppedOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(qianwenRelease) }) }
	defer func() {
		cancel()
		release()
		<-runDone
	}()
	go func() {
		defer close(runDone)
		finished <- e.RunObserved(ctx, Options{Platforms: []string{"豆包", "千问"}, Prompts: []string{"一", "二", "三"}, Concurrency: 2},
			func(task Task) {
				if task.Platform == "豆包" && task.Status == StatusSkipped {
					stoppedOnce.Do(func() { close(doubaoStopped) })
				}
			}, func(Progress) {}, func(ctx context.Context, task *Task) error {
				if task.Platform == "豆包" {
					task.submitted = true
					return strategy.ErrAccountQuota
				}
				startedOnce.Do(func() { close(qianwenStarted) })
				select {
				case <-qianwenRelease:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
	}()
	for _, signal := range []<-chan struct{}{qianwenStarted, doubaoStopped} {
		select {
		case <-signal:
		case <-time.After(5 * time.Second):
			t.Fatal("豆包队列没有停止，或千问任务没有开始")
		}
	}
	select {
	case err := <-finished:
		t.Fatalf("豆包停止时不应取消仍在运行的千问任务: %v", err)
	default:
	}
	release()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("千问的剩余任务没有完成")
	}
	var failed, stopped, succeeded int
	for _, task := range e.View().Snapshot() {
		switch {
		case task.Platform == "豆包" && task.Status == StatusFailed:
			failed++
		case task.Platform == "豆包" && task.Status == StatusSkipped && task.Undispatched:
			stopped++
		case task.Platform == "千问" && task.Status == StatusSuccess:
			succeeded++
		default:
			t.Fatalf("其他平台被中断或任务状态错误: %+v", task)
		}
	}
	if failed != 1 || stopped != 2 || succeeded != 3 {
		t.Fatalf("豆包失败=%d、未完成=%d，千问成功=%d", failed, stopped, succeeded)
	}
}

func TestDoubaoDegradedStopsRemainingWashInsteadOfWaitingMidnight(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first := addNamed(t, st, "豆包", "用户153373")
	second := addNamed(t, st, "豆包", "用户923101")
	st.ConfirmLogin(first.ID)
	st.ConfirmLogin(second.ID)
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	e.gap = func(time.Duration) time.Duration { return 0 }

	var sources []string
	for i := 1; i <= 25; i++ {
		sources = append(sources, fmt.Sprintf("%02d.png", i))
	}
	done := make(chan error, 1)
	go func() {
		done <- e.RunObserved(context.Background(), Options{
			Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
			Wash: true, WaitResult: true, Concurrency: 2, DailyCap: 100,
		}, func(Task) {}, func(Progress) {}, func(_ context.Context, task *Task) error {
			task.submitted = true
			return fmt.Errorf("%w（flow.agent.shell）", strategy.ErrAccountImageDegraded)
		})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("所有豆包账号均降级纯文本后，剩余任务应自动停止而不是挂起等待次日")
	}
	var failed, stopped int
	for _, task := range e.View().Snapshot() {
		switch task.Status {
		case StatusFailed:
			failed++
		case StatusSkipped:
			stopped++
			if !task.Undispatched || !strings.Contains(task.Error, "生图能力受限") {
				t.Fatalf("未派发任务应标明生图能力受限停止原因: %+v", task)
			}
		default:
			t.Fatalf("意外任务状态: %+v", task)
		}
	}
	if failed != 20 || stopped != 5 {
		t.Fatalf("统计不正确: failed=%d stopped=%d", failed, stopped)
	}
}
