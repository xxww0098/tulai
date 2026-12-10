package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
)

// JobState is the lifecycle state of one MCP generation request.
type JobState string

// Job states. queued → waiting → running → succeeded | partial | failed | canceled.
const (
	JobQueued    JobState = "queued"    // 排在其他 MCP 请求后面
	JobWaiting   JobState = "waiting"   // 轮到它了，等待工作台当前批次结束
	JobRunning   JobState = "running"   // 已占用调度引擎
	JobSucceeded JobState = "succeeded" // 全部任务成功
	JobPartial   JobState = "partial"   // 部分任务成功
	JobFailed    JobState = "failed"
	JobCanceled  JobState = "canceled"
)

func (s JobState) terminal() bool {
	switch s {
	case JobSucceeded, JobPartial, JobFailed, JobCanceled:
		return true
	}
	return false
}

// keepFinished bounds how many finished jobs stay queryable in memory.
const keepFinished = 100

// JobView is the snapshot returned to MCP clients.
type JobView struct {
	ID            string       `json:"id"`
	State         JobState     `json:"state"`
	Message       string       `json:"message"`
	Provider      string       `json:"provider"`
	Prompt        string       `json:"prompt"`
	ImageCount    int          `json:"imageCount"`
	Count         int          `json:"count"`
	QueuePosition int          `json:"queuePosition,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	StartedAt     string       `json:"startedAt,omitempty"`
	FinishedAt    string       `json:"finishedAt,omitempty"`
	Results       []string     `json:"results"`
	Tasks         []TaskResult `json:"tasks"`
	Error         string       `json:"error,omitempty"`
}

type job struct {
	id       string
	req      Request
	inboxDir string
	state    JobState
	created  time.Time
	started  time.Time
	finished time.Time
	tasks    []TaskResult
	err      string
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
}

// jobQueue runs MCP requests one at a time in submission order.
type jobQueue struct {
	runner Runner

	mu      sync.Mutex
	byID    map[string]*job
	order   []*job // creation order, for listing and retention
	pending []*job
	working bool
	idle    chan struct{} // closed when the worker exits; replaced when it restarts
}

func newJobQueue(runner Runner) *jobQueue {
	idle := make(chan struct{})
	close(idle)
	return &jobQueue{runner: runner, byID: map[string]*job{}, idle: idle}
}

func newJobID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "gen_" + hex.EncodeToString(b[:])
}

// submit enqueues a prepared request. inboxDir is removed once the job finishes.
func (q *jobQueue) submit(id string, req Request, inboxDir string) *job {
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{
		id:       id,
		req:      req,
		inboxDir: inboxDir,
		state:    JobQueued,
		created:  time.Now(),
		tasks:    []TaskResult{},
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	q.mu.Lock()
	q.byID[id] = j
	q.order = append(q.order, j)
	q.pending = append(q.pending, j)
	if !q.working {
		q.working = true
		q.idle = make(chan struct{})
		go q.work(q.idle)
	}
	q.mu.Unlock()
	logging.Log.Info("MCP 请求 %s 已排队：%s，%d 张参考图，生成 %d 次", id, req.Provider, len(req.Images), req.Count)
	return j
}

func (q *jobQueue) work(idle chan struct{}) {
	defer close(idle)
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.working = false
			q.mu.Unlock()
			return
		}
		j := q.pending[0]
		q.pending = q.pending[1:]
		j.state = JobWaiting
		q.mu.Unlock()
		q.run(j)
	}
}

func (q *jobQueue) run(j *job) {
	hooks := RunHooks{
		OnStart: func() {
			q.mu.Lock()
			if j.state == JobWaiting {
				j.state = JobRunning
				j.started = time.Now()
			}
			q.mu.Unlock()
		},
		OnProgress: func(items []TaskResult) {
			q.mu.Lock()
			if !j.state.terminal() {
				j.tasks = cloneTasks(items)
			}
			q.mu.Unlock()
		},
	}
	var items []TaskResult
	var err error
	if j.ctx.Err() == nil {
		items, err = q.runner.Run(j.ctx, j.req, hooks)
	} else {
		err = j.ctx.Err()
	}
	q.mu.Lock()
	if items != nil {
		j.tasks = cloneTasks(items)
	}
	j.state, j.err = outcome(j.ctx.Err() != nil, j.tasks, err)
	q.finishLocked(j)
	q.mu.Unlock()
}

// finishLocked records the terminal state, wakes waiters, and trims old jobs. Caller holds q.mu.
func (q *jobQueue) finishLocked(j *job) {
	j.finished = time.Now()
	j.cancel()
	close(j.done)
	removeDir(j.inboxDir)
	logging.Log.Info("MCP 请求 %s 结束：%s %s", j.id, j.state, j.err)
	finished := 0
	for _, item := range q.order {
		if item.state.terminal() {
			finished++
		}
	}
	for i := 0; finished > keepFinished && i < len(q.order); {
		if !q.order[i].state.terminal() {
			i++
			continue
		}
		delete(q.byID, q.order[i].id)
		q.order = slices.Delete(q.order, i, i+1)
		finished--
	}
}

func outcome(canceled bool, items []TaskResult, runErr error) (JobState, string) {
	succeeded, skipped := 0, 0
	firstErr := ""
	for _, item := range items {
		switch {
		case item.Status == TaskSucceeded:
			succeeded++
		case item.Status == TaskSkipped:
			skipped++
		}
		if item.Status != TaskSucceeded && firstErr == "" && item.Error != "" {
			firstErr = item.Error
		}
	}
	switch {
	case len(items) > 0 && succeeded == len(items):
		return JobSucceeded, ""
	case succeeded > 0:
		return JobPartial, firstErr
	case canceled:
		return JobCanceled, "已取消"
	case runErr == nil && len(items) > 0 && skipped == len(items):
		// 用户在图来工作台点了停止，任务都没跑完。
		return JobCanceled, "已在图来里停止"
	case runErr != nil:
		return JobFailed, runErr.Error()
	case firstErr != "":
		return JobFailed, firstErr
	default:
		return JobFailed, "没有生成任何图片"
	}
}

// cancel stops one job. Queued jobs finish immediately; waiting or running jobs
// finish once the Runner observes the canceled context.
func (q *jobQueue) cancelJob(id string) (*job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.byID[id]
	if j == nil {
		return nil, fmt.Errorf("找不到请求 %s", id)
	}
	if j.state.terminal() {
		return j, nil
	}
	if j.state == JobQueued {
		q.pending = slices.DeleteFunc(q.pending, func(p *job) bool { return p == j })
		j.state, j.err = JobCanceled, "已取消"
		q.finishLocked(j)
		return j, nil
	}
	j.cancel()
	return j, nil
}

// cancelAll finishes queued jobs and cancels waiting or running ones without blocking.
func (q *jobQueue) cancelAll() {
	q.mu.Lock()
	defer q.mu.Unlock()
	pending := q.pending
	q.pending = nil
	for _, j := range pending {
		j.state, j.err = JobCanceled, "MCP 服务已关闭"
		q.finishLocked(j)
	}
	for _, j := range q.order {
		if !j.state.terminal() {
			j.cancel()
		}
	}
}

// waitIdle blocks until the worker has no job in hand or ctx ends.
func (q *jobQueue) waitIdle(ctx context.Context) error {
	q.mu.Lock()
	idle := q.idle
	q.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *jobQueue) get(id string) (*job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.byID[id]
	return j, ok
}

// wait blocks until the job finishes, d elapses, or ctx is canceled.
func (q *jobQueue) wait(ctx context.Context, j *job, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-j.done:
	case <-timer.C:
	case <-ctx.Done():
	}
}

// counts reports unfinished jobs for the settings page.
func (q *jobQueue) counts() (queued, active int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.order {
		switch j.state {
		case JobQueued:
			queued++
		case JobWaiting, JobRunning:
			active++
		}
	}
	return queued, active
}

func (q *jobQueue) view(j *job) JobView {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.viewLocked(j)
}

func (q *jobQueue) recent(limit int) []JobView {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []JobView{}
	for i := len(q.order) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, q.viewLocked(q.order[i]))
	}
	return out
}

func (q *jobQueue) viewLocked(j *job) JobView {
	v := JobView{
		ID:         j.id,
		State:      j.state,
		Provider:   j.req.Provider,
		Prompt:     j.req.Prompt,
		ImageCount: len(j.req.Images),
		Count:      j.req.Count,
		CreatedAt:  j.created.Format(time.RFC3339),
		Results:    []string{},
		Tasks:      cloneTasks(j.tasks),
		Error:      j.err,
	}
	if !j.started.IsZero() {
		v.StartedAt = j.started.Format(time.RFC3339)
	}
	if !j.finished.IsZero() {
		v.FinishedAt = j.finished.Format(time.RFC3339)
	}
	done := 0
	for _, item := range j.tasks {
		v.Results = append(v.Results, item.Results...)
		if item.Status != TaskPending && item.Status != TaskRunning {
			done++
		}
	}
	if j.state == JobQueued {
		v.QueuePosition = slices.Index(q.pending, j) + 1
	}
	v.Message = jobMessage(v, done)
	return v
}

func jobMessage(v JobView, done int) string {
	const poll = "调用 get_generation 继续等待结果。"
	switch v.State {
	case JobQueued:
		return fmt.Sprintf("已排队，前面还有 %d 个 MCP 请求。%s", max(v.QueuePosition-1, 0), poll)
	case JobWaiting:
		return "等待图来工作台当前任务结束后开始。" + poll
	case JobRunning:
		if total := len(v.Tasks); total > 0 {
			return fmt.Sprintf("生成中 %d / %d。%s", done, total, poll)
		}
		return "生成中。" + poll
	case JobSucceeded:
		return fmt.Sprintf("已完成，共保存 %d 张图片。", len(v.Results))
	case JobPartial:
		return fmt.Sprintf("部分完成，共保存 %d 张图片，其余失败：%s", len(v.Results), v.Error)
	case JobCanceled:
		return "已取消。"
	default:
		for _, item := range v.Tasks {
			if item.Status == TaskNeedsReview {
				return "发送状态未确认，图来不会自动重发，请在服务商网页核对后再决定是否重新提交：" + v.Error
			}
			if item.Status == TaskNeedsUser {
				return "需要在图来里人工完成验证或登录后重新提交：" + v.Error
			}
		}
		return "生成失败：" + v.Error
	}
}

func cloneTasks(items []TaskResult) []TaskResult {
	out := make([]TaskResult, len(items))
	for i, item := range items {
		item.Results = append([]string{}, item.Results...)
		out[i] = item
	}
	return out
}

func removeDir(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
