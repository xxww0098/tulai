package strategy

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
)

func TestSelectorLogKeepsTaskAndRedactsBeforeWriting(t *testing.T) {
	if err := logging.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer logging.Close()
	before := len(logging.Log.Entries())
	var wg sync.WaitGroup
	for id := 1; id <= 2; id++ {
		wg.Go(func() {
			defer logging.Bind("豆包", fmt.Sprintf("账号%d", id), 0, id)()
			result := selectorResult{
				Error: "未找到入口，页面内容不能输出",
				Steps: []string{fmt.Sprintf("尝试%d · CSS [data-testid=\"skill_bar_button_3\"]", id), "token=fixturesecret"},
			}
			result.log("进入豆包图像生成模式", time.Second, nil)
		})
	}
	wg.Wait()
	rows := logging.Log.Entries()[before:]
	if len(rows) != 2 || rows[0].Level != logging.Debug || rows[0].Elapsed != time.Second {
		t.Fatalf("rows = %+v", rows)
	}
	data, err := os.ReadFile(logging.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{logging.ExportText(rows), string(data)} {
		if strings.Count(output, "\n") != 2 || strings.Contains(output, "fixturesecret") || strings.Contains(output, "页面内容不能输出") {
			t.Errorf("unsafe log output: %q", output)
		}
		for _, id := range []string{"1", "2"} {
			var line string
			for candidate := range strings.Lines(output) {
				if strings.Contains(candidate, "尝试"+id) {
					line = candidate
					break
				}
			}
			for _, part := range []string{"[选择器]", "未找到目标", "skill_bar_button_3", "豆包/账号" + id, "task_id=" + id, "run_id=", "[omitted]"} {
				if !strings.Contains(line, part) {
					t.Errorf("missing %q from task %s: %q", part, id, output)
				}
			}
		}
	}
}

func TestDoubaoSelectorFailureLog(t *testing.T) {
	sess, err := newFixtureIsolatedSession(newFixtureClient(t), "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	t.Run("work-home", func(t *testing.T) {
		_, err := sess.Evaluate(`document.body.innerHTML =
			'<nav><button data-testid="workspace-switch-chip">豆包工作</button></nav>' +
			'<main data-testid="flow_chat_guidance_page"><div data-testid="work-home-scene-tabs"><button>视觉创作</button></div>' +
			'<div data-testid="chat_input"><textarea></textarea></div></main>'`)
		if err != nil {
			t.Fatal(err)
		}
		if err := ensureDoubaoImageModeWithTimeout(sess, 250); !errors.Is(err, cdp.ErrDoubaoWorkMode) {
			t.Fatalf("工作版错误没有传递给调度器: %v", err)
		}
	})
	for _, tc := range []struct{ name, control, message, status, step string }{
		{"missing", "", "未找到「图像生成」入口", "未找到目标", "0 个候选，未命中"},
		{"disabled", `<button data-testid="skill_bar_button_3" disabled>图像生成</button>`, "未找到「图像生成」入口", "未找到目标", "1 个候选，已禁用"},
		{"inactive", `<button data-testid="skill_bar_button_3">图像生成</button>`, "点击「图像生成」后模式未生效", "点击后未生效", "点击「图像生成」"},
		{"covered", `<button data-testid="skill_bar_button_3">图像生成</button><div style="position:fixed;inset:0">弹窗</div>`, "点击「图像生成」后模式未生效", "点击后未生效", "点击位置被遮挡或无法命中"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer logging.Bind("豆包", "测试账号", 0, 111)()
			if _, err := sess.Evaluate(`document.body.innerHTML = '<div data-testid="chat_input"><textarea>私密提示词</textarea>` + tc.control + `</div>'`); err != nil {
				t.Fatal(err)
			}
			start := len(logging.Log.Entries())
			err := ensureDoubaoImageModeWithTimeout(sess, 300)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("mode error = %v", err)
			}
			rows := logging.Filter(logging.Log.Entries()[start:], logging.View{Level: logging.Debug, Query: "skill_bar_button_3"})
			if len(rows) != 1 || !strings.Contains(rows[0].Text, tc.status) {
				t.Fatalf("wanted a single %s row, got %+v", tc.status, rows)
			}
			detail := rows[0].Detail
			for _, match := range []string{tc.step, "task_id=111", "skill_input_exit_button", "个候选"} {
				if !strings.Contains(detail, match) {
					t.Errorf("missing %s: %s", match, detail)
				}
			}
			if strings.Contains(detail, "私密提示词") || strings.Count(detail, "工具栏图像生成入口") != 1 {
				t.Fatalf("unbounded or private detail: %s", detail)
			}
		})
	}
}

func TestSelectorLogMissingControls(t *testing.T) {
	sess, err := newFixtureIsolatedSession(newFixtureClient(t), "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	for _, tc := range []struct {
		name, selector string
		run            func(*cdp.Session, int) error
	}{
		{"千问", "AI生图", ensureQianwenImageModeWithTimeout},
		{"千问国际", ".mode-select-open", ensureQwenIntlImageModeWithTimeout},
		{"Gemini", "上传和工具入口", ensureGeminiImageModeWithTimeout},
		{"即梦", "dreamina.generator", (&Jimeng{}).ensureConfig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := len(logging.Log.Entries())
			err := tc.run(sess, 180)
			rows := logging.Filter(logging.Log.Entries()[start:], logging.View{Level: logging.Debug, Query: "[选择器]"})
			if err == nil || len(rows) != 1 || !strings.Contains(rows[0].Text, "未找到目标") || !strings.Contains(rows[0].Detail, tc.selector) {
				t.Fatalf("missing selector %s: error = %v, rows = %+v", tc.selector, err, rows)
			}
		})
	}

	if err := (mockChat{}).InstallHook(sess); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Evaluate(`document.body.innerHTML = '<div><textarea>私密提示词</textarea></div>'`); err != nil {
		t.Fatal(err)
	}
	start := len(logging.Log.Entries())
	if err := chooseUpload(sess, []string{makeSourcePNG(t)}, false); err == nil {
		t.Fatal("missing upload entry succeeded")
	}
	rows := logging.Filter(logging.Log.Entries()[start:], logging.View{Level: logging.Debug, Query: "[选择器]"})
	trace := logging.ExportText(rows)
	if len(rows) != 1 || !strings.Contains(trace, "upload-file-input") || !strings.Contains(trace, "可用上传入口 → 未找到") ||
		strings.Contains(trace, "源图A.png") || strings.Contains(trace, "私密提示词") {
		t.Fatalf("unexpected upload trace: %s", trace)
	}
}
