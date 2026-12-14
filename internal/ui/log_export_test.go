package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/xxww0098/tulai/internal/logging"
)

type logExportHost struct {
	stubDesktopHost
	text string
}

func (h *logExportHost) SaveFile(_ context.Context, _, _ string, data []byte) (bool, string, error) {
	h.text = string(data)
	return true, "test.log", nil
}

func TestSelectorDetailsInLogDrawerAndExport(t *testing.T) {
	ctx := t.Context()
	host := &logExportHost{}
	app := &App{}
	app.BindHost(host)
	app.StartActor()
	defer app.StopActor()
	core := &CoreService{app: app}
	core.SetLogOpen(ctx, true)
	core.ClearLogs(ctx)
	defer core.ClearLogs(ctx)
	const source = "豆包/导出夹具"
	stop := logging.Bind("豆包", "导出夹具", 0, 111)
	logging.Emit(logging.Debug, logging.Line{
		Stage: "selector", Msg: "[选择器] 图像生成 · 未找到目标",
		Detail: "工具栏 · CSS [data-testid=\"skill_bar_button_3\"]\n0 个候选，未命中",
	})
	logging.Log.Warning("skill_bar_button_3 警告")
	stop()
	logging.Log.Debugf("其他来源 skill_bar_button_3")

	for _, tc := range []struct {
		pick        int
		debug, warn bool
	}{{0, true, true}, {1, true, false}, {2, false, false}, {3, false, true}} {
		core.SetLogFilter(ctx, tc.pick, "skill_bar_button_3", source, false)
		state := core.GetLogsState(ctx)
		if err := core.ExportLogs(ctx); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(host.text, "其他来源") || strings.Contains(host.text, "[选择器]") != tc.debug ||
			strings.Contains(host.text, "警告") != tc.warn || strings.Count(host.text, "\n") != len(state.Entries) {
			t.Fatalf("pick=%d, drawer=%+v, export=%q", tc.pick, state.Entries, host.text)
		}
		if tc.pick == 1 {
			if len(state.Entries) != 1 {
				t.Fatalf("wanted one debug entry, got %+v", state.Entries)
			}
			core.ToggleLogItem(ctx, state.Entries[0].Seq)
			row := core.GetLogsState(ctx).Entries[0]
			if !row.Expanded || row.Level != "DBG" || !strings.Contains(row.Detail, "\n0 个候选") ||
				!strings.Contains(row.Detail, "task_id=111") || !strings.Contains(host.text, "未命中") {
				t.Fatalf("selector detail missing: %+v / %q", row, host.text)
			}
		}
	}
}
