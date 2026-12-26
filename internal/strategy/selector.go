package strategy

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
)

//go:embed js/selector_trace.js
var selectorTraceJS string

type selectorResult struct {
	OK       bool     `json:"ok"`
	Already  bool     `json:"already"`
	Error    string   `json:"error"`
	Code     string   `json:"code"`
	LostMode bool     `json:"lostMode"`
	Steps    []string `json:"steps"`
}

// 诊断和操作结果在同一次求值中返回，避免追加页面查询、跨任务共用记录或把轮询逐条写入日志。
func selectorExpression(expr string) string {
	return `(async () => {
		const trace = ` + selectorTraceJS + `;
		const raw = await (` + expr + `);
		const result = typeof raw === 'string' ? JSON.parse(raw) : raw;
		return { ...result, steps: trace.lines() };
	})()`
}

func runSelectorAction(s *cdp.Session, action, expr string) (selectorResult, error) {
	start := time.Now()
	var result selectorResult
	out, err := s.EvaluateAsync(selectorExpression(expr))
	if err == nil {
		err = cdp.ParseJSValue(out, &result)
	}
	result.log(action, time.Since(start), err)
	return result, err
}

func (r selectorResult) log(action string, elapsed time.Duration, err error) {
	// 页面异常、错误字符串和整段求值脚本可能含动态内容。这里仅输出分类和脚本记录的定位步骤。
	status := "未生效"
	switch {
	case errors.Is(err, ErrSubmissionUncertain):
		status = "发送未确认，需核对"
	case err != nil && r.Error == "":
		status = "页面执行或解析失败"
	case r.OK && r.Already:
		status = "已选中"
	case r.OK:
		status = "成功"
	case r.Code == "E_CANCELLED":
		status = "已取消"
	case r.Code == "E_NOT_LOGGED_IN" || strings.Contains(r.Error, "登录"):
		status = "需登录"
	case strings.Contains(r.Error, "已锁定"):
		status = "已锁定"
	case strings.Contains(r.Error, "无法点击"):
		status = "点击失败"
	case strings.Contains(r.Error, "点击") && strings.Contains(r.Error, "未生效"):
		status = "点击后未生效"
	case strings.Contains(r.Error, "未找到"):
		status = "未找到目标"
	}
	logging.Selector(action, status, strings.Join(r.Steps, "\n"), elapsed)
}

func requireSelectorAction(s *cdp.Session, action, expr string) error {
	res, err := runSelectorAction(s, action, expr)
	if err != nil {
		return err
	}
	if !res.OK {
		if res.Code == "E_DOUBAO_WORK_MODE" {
			return fmt.Errorf("%s: %w，未开始任务", action, cdp.ErrDoubaoWorkMode)
		}
		if res.Error == "" {
			res.Error = "模式未生效"
		}
		return fmt.Errorf("%s: %s", action, res.Error)
	}
	return nil
}

// 文件选择器可能先于页面脚本返回。只读回这一次上传的步骤，诊断失效不影响上传结果。
func chooseUpload(s *cdp.Session, files []string, qwenIntlWash bool) error {
	start := time.Now()
	id := fmt.Sprint(start.UnixNano())
	open := fmt.Sprintf(`(() => {
		const trace = %s;
		window.__tulaiUploadTrace = {id: %q, trace};
		return window.tulaiOpenUpload ? tulaiOpenUpload(%t, trace) : Promise.reject(new Error('上传脚本未注入'));
	})()`, selectorTraceJS, id, qwenIntlWash)
	err := s.UploadFiles(open, files)
	ctx, cancel := context.WithTimeout(s.Ctx(), 500*time.Millisecond)
	defer cancel()
	var steps []string
	read := fmt.Sprintf(`window.__tulaiUploadTrace?.id === %q ? window.__tulaiUploadTrace.trace.lines() : []`, id)
	if s.EvaluateContext(ctx, read, &steps) != nil || len(steps) == 0 {
		steps = []string{"未取得上传入口定位步骤"}
	}
	result := selectorResult{OK: err == nil, Steps: steps}
	if err != nil {
		result.Error = err.Error()
	}
	result.log("选择上传文件", time.Since(start), nil)
	return err
}
