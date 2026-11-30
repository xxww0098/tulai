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

	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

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
