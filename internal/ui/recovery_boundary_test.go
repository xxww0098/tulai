package ui

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

type recordingOpenHost struct {
	stubDesktopHost
	opened []string
}

func (h *recordingOpenHost) OpenPath(path string) error {
	h.opened = append(h.opened, path)
	return nil
}

func recoveryEngineWithPreviousResult(t *testing.T, st *store.Store) *tasks.Engine {
	t.Helper()
	row, err := st.AddBrowser("豆包", "fixture", "")
	if err != nil {
		t.Fatal(err)
	}
	st.ConfirmLogin(row.ID)
	eng := tasks.NewEngine(st, nil, nil, "")
	if err := eng.RunObserved(context.Background(), tasks.Options{Platforms: []string{"豆包"}, Prompts: []string{"旧任务"}}, func(tasks.Task) {}, func(tasks.Progress) {}, func(_ context.Context, task *tasks.Task) error {
		task.Results = []string{"旧结果.png"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return eng
}

func finishRecoveryRun(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for a.running && time.Now().Before(deadline) {
		a.flushUIUpdates()
		time.Sleep(time.Millisecond)
	}
	if a.running {
		t.Fatal("未结束没有可用账号的任务")
	}
}

func TestOtherWorkspaceStartDoesNotRevivePreviousQueue(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng := recoveryEngineWithPreviousResult(t, st)
	a := &App{store: st, engine: eng, prompts: "旧任务", queue: eng.View().Snapshot(), runPage: pageHome, outputPath: t.TempDir()}
	a.queue = nil
	a.prompts = "新草稿"
	if !a.persistWorkspace(pageHome) {
		t.Fatal("保存新草稿失败")
	}
	current := a.genSession
	a.tab = pageWash
	a.syncPage()
	a.prompts = "洗图新草稿"
	// 这个平台没有已配置账号，执行入口会立即返回，不启动浏览器。
	a.runQueue([]string{"无账号"}, []string{"新洗图"}, nil, nil)
	finishRecoveryRun(t, a)
	if queue := a.stateOf(pageHome).queue; len(queue) != 0 {
		t.Fatalf("换页启动复活了上一批快照: %+v", queue)
	}
	a.saveSettings()
	session, items, err := st.Session(current)
	if err != nil || len(items) != 0 || session.Prompts != "新草稿" {
		t.Fatalf("新草稿混入旧任务记录: session=%+v items=%+v err=%v", session, items, err)
	}
}

func TestRunPreparationFailureKeepsCurrentRecords(t *testing.T) {
	for _, retry := range []bool{false, true} {
		t.Run(fmt.Sprint(retry), func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			eng := recoveryEngineWithPreviousResult(t, st)
			original := []tasks.Task{{Index: 7, Platform: "无账号", BrowserID: 42, Prompt: "新的待核对任务", Status: tasks.StatusNeedsReview, Error: "原始错误", Results: []string{"保留结果.png"}}}
			a := &App{store: st, engine: eng, prompts: "当前草稿", queue: original, progress: 0.5, outputPath: t.TempDir()}
			if !a.persistWorkspace(pageHome) {
				t.Fatal("保存原始记录失败")
			}
			var failed []tasks.Task
			if retry {
				failed = original
			}
			a.runQueue([]string{"无账号"}, []string{"新生成"}, nil, failed)
			// The engine still holds the previous run until it accepts the new queue.
			_, preparing, err := st.Session(a.genSession)
			if err != nil || len(preparing) != 1 || len(a.queue) != 1 || preparing[0].Prompt != original[0].Prompt || preparing[0].Status != string(a.queue[0].Status) {
				t.Fatalf("启动准备期间落库的队列与当前任务不符: items=%+v queue=%+v err=%v", preparing, a.queue, err)
			}
			for _, task := range a.workspaceQueue(a.selectedPlatform(), a.statePage) {
				if task.Prompt == "旧任务" {
					t.Fatalf("启动确认前显示了上一次引擎队列: %+v", task)
				}
			}
			finishRecoveryRun(t, a)
			if !reflect.DeepEqual(a.queue, original) || a.progress != 0.5 || a.progText == "" {
				t.Fatalf("启动准备失败覆盖了当前记录: queue=%+v progress=%v error=%q", a.queue, a.progress, a.progText)
			}
			_, items, err := st.Session(a.genSession)
			if err != nil || len(items) != 1 || items[0].Status != string(tasks.StatusNeedsReview) || items[0].Outputs != "保留结果.png" || items[0].Prompt != original[0].Prompt {
				t.Fatalf("启动准备失败丢失了落库记录: items=%+v err=%v", items, err)
			}
		})
	}
}

func TestInitialWorkspaceSaveFailureDoesNotStartRun(t *testing.T) {
	for _, retry := range []bool{false, true} {
		t.Run(fmt.Sprint(retry), func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			eng := recoveryEngineWithPreviousResult(t, st)
			original := []tasks.Task{{Index: 7, Platform: "无账号", BrowserID: 42, Prompt: "待核对任务", Status: tasks.StatusNeedsReview, Results: []string{"保留结果.png"}}}
			a := &App{store: st, engine: eng, prompts: "当前草稿", queue: original, progress: 0.5, runPage: pageWash, outputPath: t.TempDir()}
			if !a.persistWorkspace(pageHome) {
				t.Fatal("保存初始草稿失败")
			}
			db, err := sql.Open("sqlite", st.File())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec("CREATE TRIGGER fail_run_save BEFORE UPDATE ON sessions BEGIN SELECT RAISE(FAIL, 'cannot save'); END"); err != nil {
				t.Fatal(err)
			}
			before := eng.View()
			var failed []tasks.Task
			if retry {
				failed = original
			}
			a.runQueue([]string{"无账号"}, []string{"新生成"}, nil, failed)
			if a.running || a.useRunView || a.runPage != pageWash || !reflect.DeepEqual(a.queue, original) || a.progress != 0.5 || eng.View() != before || !strings.Contains(a.progText, "保存") {
				t.Fatalf("保存失败后仍启动或改变任务: running=%v view=%v runPage=%d queue=%+v progress=%v error=%q", a.running, a.useRunView, a.runPage, a.queue, a.progress, a.progText)
			}
		})
	}
}

func TestReopeningInterruptedWorkspacesRequiresReview(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	statuses := []tasks.Status{tasks.StatusPending, tasks.StatusRunning, tasks.StatusRetry, tasks.StatusAwaitUser, "", "未知", tasks.StatusNeedsReview,
		tasks.StatusSuccess, tasks.StatusFailed, tasks.StatusSkipped, tasks.StatusNeedsUser}
	var records []store.SessionTask
	for i, status := range statuses {
		records = append(records, store.SessionTask{Ord: i + 1, Status: string(status), Prompt: "提示词", Source: "原图.png", Platform: "Gemini",
			AccountID: 42, AccountName: "原账号", Outputs: "结果.png", Error: "原始记录", QualityNote: "质量记录", ElapsedMS: 1350})
	}
	for _, page := range []string{store.PageGen, store.PageWash, store.PageFission} {
		if _, err := st.SaveActive(store.Session{Page: store.SessionPageKey(provider.Gemini, page), Progress: 0.9, ProgText: "正在执行"}, records); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SaveActive(store.Session{Page: store.SessionPageKey(provider.Doubao, store.PageFission), Progress: 1, ProgText: "裂变完成"},
		[]store.SessionTask{{Status: string(tasks.StatusNeedsReview), Error: "裂变相似度 99%"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := NewApp(st, nil, nil, dir)
	for _, page := range []int{pageHome, pageWash, pageFission} {
		state := a.stateOfFor(provider.NameGemini, page)
		if a.running || len(state.queue) != len(records) || state.progress != 4.0/11 || !strings.Contains(state.progText, "需核对 7") {
			t.Fatalf("page %d: running=%v count=%d progress=%v text=%q", page, a.running, len(state.queue), state.progress, state.progText)
		}
		for i, task := range state.queue {
			want := statuses[i]
			if i < 7 {
				want = tasks.StatusNeedsReview
			}
			if task.Index != i+1 || task.Status != want || task.BrowserID != 42 || task.AccountName != "原账号" || task.Prompt != "提示词" ||
				!reflect.DeepEqual(task.Images, []string{"原图.png"}) || !reflect.DeepEqual(task.Results, []string{"结果.png"}) ||
				task.Error != "原始记录" || task.QualityNote != "质量记录" || task.Elapsed != 1350*time.Millisecond {
				t.Fatalf("page %d task %d lost recovery metadata: %+v", page, i, task)
			}
		}
	}
	if state := a.stateOfFor(provider.NameDoubao, pageFission); state.progress != 1 || state.progText != "裂变完成" {
		t.Fatalf("completed fission inspection changed on reopen: %v %q", state.progress, state.progText)
	}
}

func TestReviewAndRetryActionsPreserveOtherRecords(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{store: st, engine: tasks.NewEngine(st, nil, nil, ""), outputPath: dir}
	host := &recordingOpenHost{}
	a.BindHost(host)
	service := &WorkbenchService{app: a}
	original := []tasks.Task{
		{Index: 1, Platform: "无账号", Prompt: "相同提示词", Status: tasks.StatusNeedsReview, BrowserID: 42, Results: []string{"已保存.png"}},
		{Index: 2, Platform: "无账号", Prompt: "相同提示词", Status: tasks.StatusFailed, Error: "2 张未匹配结果保存在 " + dir + "\n保存待核对结果: 其他错误"},
	}
	a.queue = original
	if service.GetWorkbenchState(context.Background()).BatchRetryKey != "" {
		t.Fatal("仅有需人工核对项时仍可批量重试")
	}
	service.RetryAllFailed(context.Background())
	service.RetryTask(context.Background(), 2)
	if !reflect.DeepEqual(host.opened, []string{dir}) || a.running || !reflect.DeepEqual(a.queue, original) || a.genSession != 0 {
		t.Fatalf("查看待核对意外重发或修改会话: opened=%v running=%v queue=%+v", host.opened, a.running, a.queue)
	}
	a.queue[1].Error = "未匹配结果保存在 "
	service.RetryTask(context.Background(), 2)
	if len(host.opened) != 1 || a.running || !strings.Contains(a.toastText, "缺少待核对目录") {
		t.Fatalf("空目录导致意外重试: %v %v %q", host.opened, a.running, a.toastText)
	}
	a.queue[1].Error = "未匹配结果保存在 " + st.File()
	service.RetryTask(context.Background(), 2)
	if len(host.opened) != 1 || a.running || !strings.Contains(a.toastText, "无法打开待核对目录") {
		t.Fatalf("待核对路径错误时未保留任务: %v %v %q", host.opened, a.running, a.toastText)
	}

	a.queue = append(a.queue, tasks.Task{Index: 3, Platform: "无账号", Prompt: "相同提示词", Status: tasks.StatusFailed, Error: "超时"})
	before := append([]tasks.Task(nil), a.queue...)
	if service.GetWorkbenchState(context.Background()).BatchRetryKey == "" {
		t.Fatal("混合队列中普通失败项应可批量重试")
	}
	service.RetryAllFailed(context.Background())
	_, preparing, err := st.Session(a.genSession)
	if err != nil || !a.running || len(preparing) != 3 || preparing[0].AccountID != 42 || preparing[0].Outputs != "已保存.png" ||
		preparing[0].Status != string(tasks.StatusNeedsReview) || preparing[1].Status != string(tasks.StatusFailed) || preparing[2].Status != string(tasks.StatusPending) {
		t.Fatalf("重试准备时丢失原任务或误投: %+v %v", preparing, err)
	}
	finishRecoveryRun(t, a)
	if !reflect.DeepEqual(a.queue, before) {
		t.Fatalf("准备失败后未恢复混合队列: %+v", a.queue)
	}
	// The engine uses dense indexes. A completed retry maps back to its original slot.
	result := tasks.RebuildRetry(before[2:])
	result[0].Status, result[0].Results = tasks.StatusSuccess, []string{"重试结果.png"}
	merged := mergeRetryQueue(before, result)
	if result[0].Index != 1 || merged[2].Index != 3 || merged[2].Status != tasks.StatusSuccess || merged[2].RetryOf != 0 ||
		!reflect.DeepEqual(merged[:2], before[:2]) || before[2].Status != tasks.StatusFailed {
		t.Fatalf("相同提示词被合并到错误的槽: %+v", merged)
	}
}

func TestUnreadableWorkspaceSurvivesUnrelatedSaveAndShutdown(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	platform := provider.NameGemini
	page := store.SessionPageKey(provider.Gemini, store.PageGen)
	st.Set(platformSettingKey(platform, "batch_mode"), "image")
	st.Set(platformSettingKey(platform, "prompts"), "文生图草稿")
	old, err := st.SaveActive(store.Session{Page: page, Prompts: "活动图生图草稿", Sources: []store.SessionSource{{Path: "参考.png"}}},
		[]store.SessionTask{{Status: string(tasks.StatusSuccess), Platform: platform, Outputs: "保留.png", AccountID: 42, ElapsedMS: 20}})
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", st.File())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE session_tasks SET elapsed_ms='invalid' WHERE session_id=?", old); err != nil {
		t.Fatal(err)
	}
	a := NewApp(st, nil, nil, dir)
	if _, err := db.Exec("UPDATE session_tasks SET elapsed_ms=20 WHERE session_id=?", old); err != nil {
		t.Fatal(err)
	}
	a.setSinglePlatform(platform)
	a.tab = pageHome
	a.syncPage()
	service := &WorkbenchService{app: a}
	if state := service.GetWorkbenchState(context.Background()); state.WorkspaceReadError == "" || state.CanStart || state.BatchRetryKey != "" {
		t.Fatalf("损坏工作区仍可操作: %+v", state)
	}
	service.SetWorkbenchField(context.Background(), "repeatCount", "12")
	a.applyImportedPrompts(platform, "覆盖文本", 1)
	a.addLoadedFor(platform, pageHome, []sourceImage{{Path: "覆盖.png"}})
	service.SetWorkbenchField(context.Background(), "mode", "wash")
	if clean := service.GetWorkbenchState(context.Background()); clean.WorkspaceReadError != "" {
		t.Fatalf("健康页面被锁定: %s", clean.WorkspaceReadError)
	}
	service.SetWorkbenchField(context.Background(), "repeatCount", "7")
	service.SetWorkbenchField(context.Background(), "batchMode", "text")
	service.SetWorkbenchField(context.Background(), "imagePromptMode", "per_line")
	service.SetWorkbenchField(context.Background(), "prompts", "已保存的健康洗图草稿")
	a.shutdown(nil, nil)
	session, items, ok, err := st.ActiveSession(page)
	if err != nil || !ok || session.ID != old || session.Prompts != "活动图生图草稿" || len(session.Sources) != 1 || len(items) != 1 ||
		items[0].Outputs != "保留.png" || items[0].AccountID != 42 || items[0].ElapsedMS != 20 {
		t.Fatalf("原活动会话被覆盖: %+v %+v %v", session, items, err)
	}
	if st.Get(platformSettingKey(platform, "prompts")) != "文生图草稿" || st.Get(platformSettingKey(platform, "img_prompts")) != "" ||
		st.Get(platformSettingKey(platform, "batch_mode")) != "image" || st.Get(platformSettingKey(platform, "free_image_repeat")) != "" {
		t.Fatal("读取失败的工作区覆盖了独立保存的模式或提示词设置")
	}
	reopened := NewApp(st, nil, nil, dir)
	if got := reopened.stateOfFor(platform, pageHome); got.prompts != "活动图生图草稿" || len(got.queue) != 1 {
		t.Fatalf("修复后重启未恢复原任务: %+v", got)
	}
	if got := reopened.stateOfFor(platform, pageWash).prompts; got != "已保存的健康洗图草稿" {
		t.Fatalf("健康工作区未单独保存: %q", got)
	}
}

func TestInterruptedQualityTextRemainsIndividualAcrossSaves(t *testing.T) {
	for _, status := range []string{"执行中", "", "旧版状态"} {
		rows := []store.SessionTask{{Platform: "豆包", Status: status, Error: "裂变相似度 95%", Prompt: "相同"}}
		for i := 0; i < 2; i++ {
			queue := queueFromSession(rows)
			task := queue[0]
			if task.Status != tasks.StatusNeedsReview || task.Error != rows[0].Error || task.CanRetryInBatch() || task.FailureHint().Button != "核对后重新生成" {
				t.Fatalf("restored %q as confirmed quality review: %+v", status, task)
			}
			rows = (&App{}).tasksForSession(workspaceSlot{platform: provider.NameDoubao, page: pageFission}, queue)
		}
	}
}

func TestWashRetryMarksOnlyScheduledSourcesAfterSave(t *testing.T) {
	for _, failSave := range []bool{false, true} {
		t.Run(fmt.Sprint(failSave), func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			a := &App{store: st, engine: tasks.NewEngine(st, nil, nil, ""), tab: pageWash, statePage: pageWash, outputPath: t.TempDir(),
				sources: []sourceImage{{Path: "A"}, {Path: "B"}},
				queue: []tasks.Task{
					{Index: 1, Platform: "无账号", Status: tasks.StatusNeedsReview, Images: []string{"A"}},
					{Index: 2, Platform: "无账号", Status: tasks.StatusFailed, Images: []string{"B"}},
				}}
			if failSave {
				db, err := sql.Open("sqlite", st.File())
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if _, err := db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON sessions BEGIN SELECT RAISE(FAIL, 'reject'); END"); err != nil {
					t.Fatal(err)
				}
			}
			(&WorkbenchService{app: a}).RetryAllFailed(context.Background())
			if a.sources[0].Washing || a.sources[1].Washing == failSave || a.running == failSave {
				t.Fatalf("on start: sources=%+v running=%v", a.sources, a.running)
			}
			finishRecoveryRun(t, a)
			if a.sources[0].Washing || a.sources[1].Washing {
				t.Fatalf("after failure: %+v", a.sources)
			}
		})
	}
}

func TestResultActionUsesDisplayedWorkspaceAndRecords(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{tab: pageWash, statePage: pageWash, store: st, outputPath: dir, engine: tasks.NewEngine(st, nil, nil, "")}
	host := &recordingOpenHost{}
	a.BindHost(host)
	ctx := context.Background()
	wb := &WorkbenchService{app: a}
	core := &CoreService{app: a}
	a.queue = []tasks.Task{
		{Index: 1, Platform: "无账号", Prompt: "旧", Status: tasks.StatusFailed, Error: "未匹配结果保存在 " + dir},
		{Index: 2, Platform: "无账号", Prompt: "重试", Status: tasks.StatusFailed, Error: "网络中断"},
	}
	view := wb.GetWorkbenchState(ctx)
	var openKey string
	for _, row := range view.IssueRows {
		for _, tile := range row.Tiles {
			if tile.TaskIndex == 1 {
				openKey = tile.ActionKey
			}
		}
	}
	if openKey == "" || view.BatchRetryKey == "" {
		t.Fatal("missing action keys")
	}
	wb.ApplyResultAction(ctx, 1, openKey)
	if !reflect.DeepEqual(host.opened, []string{dir}) {
		t.Fatalf("valid review failed: %v", host.opened)
	}
	core.SetTab(ctx, pageHome)
	a.queue = []tasks.Task{{Index: 1, Platform: "无账号", Prompt: "新", Status: tasks.StatusFailed}}
	wb.ApplyResultAction(ctx, 1, openKey)
	wb.ApplyResultAction(ctx, 0, view.BatchRetryKey)
	if a.running || len(host.opened) != 1 {
		t.Fatal("stale action operated on another workspace")
	}
	core.SetTab(ctx, pageWash)
	a.queue[0].Error = "普通失败"
	a.queue[1].Prompt = "替换后的任务"
	wb.ApplyResultAction(ctx, 1, openKey)
	wb.ApplyResultAction(ctx, 0, view.BatchRetryKey)
	wb.ApplyResultAction(ctx, 0, "")
	if a.running || len(host.opened) != 1 {
		t.Fatal("stale or missing key operated on a changed queue")
	}
	freshKey := wb.GetWorkbenchState(ctx).BatchRetryKey
	wb.ApplyResultAction(ctx, 0, freshKey)
	if !a.running {
		t.Fatal("valid group retry did not start")
	}
	finishRecoveryRun(t, a)
	if wb.GetWorkbenchState(ctx).BatchRetryKey == freshKey {
		t.Fatal("a second run reused an old button even after the same failure")
	}
	wb.ApplyResultAction(ctx, 0, freshKey)
	if a.running {
		t.Fatal("a delayed duplicate click started another run")
	}
}

func TestWorkspaceResavePreservesStoredTimesAndOrder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids := []provider.ID{provider.Doubao, provider.Gemini}
	for i, id := range ids {
		_, err := st.SaveActive(store.Session{Page: store.SessionPageKey(id, store.PageGen)}, []store.SessionTask{
			{Ord: 1, Platform: string(id), Prompt: "一", Status: string(tasks.StatusSuccess), At: int64(10 + i)},
			{Ord: 1, Platform: string(id), Prompt: "二", Status: string(tasks.StatusSuccess), At: int64(20 + i)},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(st, nil, nil, t.TempDir())
	a.saveSettings()
	for i, id := range ids {
		_, items, ok, err := st.ActiveSession(store.SessionPageKey(id, store.PageGen))
		if err != nil || !ok || len(items) != 2 || items[0].Ord != 1 || items[1].Ord != 2 ||
			items[0].Prompt != "一" || items[1].Prompt != "二" || items[0].At != int64(10+i) || items[1].At != int64(20+i) {
			t.Fatalf("provider %s lost order or original timestamps: %+v %v", id, items, err)
		}
	}
	a.onWorkspace(provider.NameGemini, pageHome, func() { a.queue[1].Results = []string{"新输出.png"} })
	if !a.persistWorkspaceFor(provider.NameGemini, pageHome) {
		t.Fatal("write failed")
	}
	_, items, _, err := st.ActiveSession(store.SessionPageKey(provider.Gemini, store.PageGen))
	if err != nil || items[0].At != 11 || items[1].At <= 21 {
		t.Fatalf("editing one result changed the wrong timestamps: %+v %v", items, err)
	}
}

func TestRemovingUndoingAndRollingBackPreserveTaskTimes(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	page := store.SessionPageKey(provider.Doubao, store.PageWash)
	_, err = st.SaveActive(store.Session{Page: page}, []store.SessionTask{
		{Platform: "无账号", Prompt: "一", Status: string(tasks.StatusSuccess), Outputs: "A.png", At: 101},
		{Platform: "无账号", Prompt: "二", Status: string(tasks.StatusSuccess), Outputs: "B.png", At: 102},
		{Platform: "无账号", Prompt: "三", Status: string(tasks.StatusFailed), Error: "网络中断", At: 103},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp(st, nil, tasks.NewEngine(st, nil, nil, ""), dir)
	a.outputPath = dir
	a.setSinglePlatform(provider.NameDoubao)
	core, wb, ctx := &CoreService{app: a}, &WorkbenchService{app: a}, context.Background()
	core.SetTab(ctx, pageWash)
	if err := wb.DeleteWorkbenchResult(ctx, 1, "A.png", false); err != nil {
		t.Fatal(err)
	}
	checkTimes := func() {
		t.Helper()
		_, items, ok, err := st.ActiveSession(page)
		if err != nil || !ok || len(items) != 2 || items[0].At != 102 || items[1].At != 103 {
			t.Fatalf("unmodified or restored rows lost their times: %+v, err=%v", items, err)
		}
	}
	checkTimes()
	wb.RequeueDoneTasks(ctx, []int{2})
	wb.UndoRequeueTasks(ctx)
	checkTimes()
	wb.RetryAllFailed(ctx)
	finishRecoveryRun(t, a)
	checkTimes()
}
