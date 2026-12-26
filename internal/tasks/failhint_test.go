package tasks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/strategy"
)

func TestClassifyFailure(t *testing.T) {
	cases := []struct {
		status Status
		raw    string
		class  FailClass
		button string
	}{
		{StatusFailed, "审核不通过: 内容不符合规范", FailModeration, "改提示词重试"},
		{StatusFailed, "审核不通过: 抱歉，由于版权相关限制，暂时无法创作对应的内容", FailModeration, "改提示词重试"},
		{StatusFailed, strategy.ErrModeration.Error(), FailModeration, "改提示词重试"},
		{StatusFailed, "E_MODERATION: 疑似敏感", FailModeration, "改提示词重试"},
		{StatusFailed, "登录已失效", FailAuth, "去重登"},
		{StatusFailed, "千问页面未登录，请在扩展打开的网页登录后再开始任务", FailAuth, "去重登"},
		{StatusFailed, "账号额度已用尽", FailQuota, "换账号重试"},
		{StatusFailed, strategy.ErrAccountImageDegraded.Error() + "（flow.agent.shell）", FailQuota, "换账号重试"},
		{StatusFailed, "平台回复异常：本次生成使用了会员专属功能，开通后立即可用", FailQuota, "换账号重试"},
		{StatusFailed, "今日已达上限", FailQuota, "换账号重试"},
		{StatusFailed, "请求过于频繁", FailQuota, "换账号重试"},
		{StatusFailed, strategy.ErrSubmissionUncertain.Error(), FailReview, "核对后重试"},
		{StatusFailed, strategy.ErrSubmissionUncertain.Error() + ": 网络中断，额度不足，审核不通过", FailReview, "核对后重试"},
		{StatusNeedsUser, "", FailCaptcha, "重试"},
		{StatusFailed, captcha.ErrVerificationRequired.Error(), FailCaptcha, "重试"},
		{StatusFailed, "需要安全验证", FailCaptcha, "重试"},
		{StatusFailed, "websocket: connection refused", FailNetwork, "重试"},
		{StatusFailed, "扩展账号未连接", FailNetwork, "重试"},
		{StatusFailed, "上传: 连接被拒绝", FailUpload, "换图"},
		{StatusFailed, "E_UPLOAD_FAIL: 源图是空文件", FailUpload, "换图"},
		{StatusFailed, "出图超时；2 张未匹配结果保存在 /tmp/待核对", FailUnmatched, "查看待核对"},
		{StatusFailed, "来源不明；2 张未匹配结果保存在 /tmp/已停止/待核对", FailUnmatched, "查看待核对"},
		{StatusFailed, "1 张未匹配结果保存在 /目录/E_SEND_UNCERTAIN/待核对", FailUnmatched, "查看待核对"},
		{StatusFailed, "未匹配结果保存在 ", FailUnmatched, "查看待核对"},
		{StatusFailed, "豆包未提供完整的源图关联，未按源图保存", FailUnknown, "重试"},
		{StatusFailed, "出图超时：已发送，请先在 Gemini 网页核对是否已出图", FailReview, "核对后重试"},
		{StatusFailed, "出图超时：已发送，请先在豆包网页核对是否已出图", FailReview, "核对后重试"},
		{StatusFailed, "something broke", FailUnknown, "重试"},
		{StatusFailed, "", FailUnknown, "重试"},
	}
	for _, tc := range cases {
		got := ClassifyFailure(tc.status, tc.raw)
		if got.Class != tc.class || got.Button != tc.button || got.Sentence == "" {
			t.Errorf("Classify(%q) = %+v, want class %d button %s", tc.raw, got, tc.class, tc.button)
		}
	}
}

func TestClassifyFailureNamesTheCategory(t *testing.T) {
	cases := []struct {
		status        Status
		raw, sentence string
		class         FailClass
	}{
		{StatusFailed, "出图超时", "出图超时，请重试", FailUnknown},
		{StatusFailed, "失败: 出图超时", "出图超时，请重试", FailUnknown},
		{StatusFailed, "出图超时：已发送，请先在 Gemini 网页核对是否已出图", "已发送，请先在 Gemini 网页核对是否已出图", FailReview},
		{StatusFailed, "出图超时：已发送，请先在豆包网页核对是否已出图", "已发送，请先在豆包网页核对是否已出图", FailReview},
		{StatusFailed, "额度不足", "额度不足，请重试", FailQuota},
		{StatusFailed, "需登录", "需登录，请重试", FailAuth},
		{StatusFailed, "清理输入区: 进入豆包图像生成模式: 「豆包工作」未找到生图入口，请切换到支持生图的个人账号，未开始任务", "「豆包工作」未找到生图入口，请切换到支持生图的个人账号", FailUnknown},
		{StatusFailed, strategy.ErrSubmissionUncertain.Error(), "发送状态未确认，请先检查原账号网页", FailReview},
		{StatusSkipped, "已停止", "已停止", FailUnknown},
		{StatusSkipped, "", "已停止", FailUnknown},
		{StatusFailed, "账号额度已用尽", "账号额度已用完", FailQuota},
		{StatusFailed, "审核不通过: 抱歉，由于版权相关限制，暂时无法创作对应的内容", "触发版权限制，无法生成", FailModeration},
		{StatusFailed, "登录已失效", "登录失效了，请重新登录", FailAuth},
		{StatusFailed, "结果缺少来源；2 张未匹配结果保存在 /tmp/待核对", "结果已放入待核对，请检查", FailUnmatched},
		{StatusFailed, "未按源图保存", "无法确认图片对应关系，请检查豆包页面", FailUnknown},
	}
	for _, tc := range cases {
		got := ClassifyFailure(tc.status, tc.raw)
		if got.Class != tc.class || got.Sentence != tc.sentence {
			t.Errorf("Classify(%q) = %+v, want class %d sentence %q", tc.raw, got, tc.class, tc.sentence)
		}
	}
}

func TestSoftenPromptStripsWordsAndStaysMild(t *testing.T) {
	got := SoftenPrompt("血腥的战场，武器特写", []string{"血腥", "武器"})
	if strings.Contains(got, "血腥") || strings.Contains(got, "武器") || !strings.Contains(got, mildPhrase) {
		t.Fatalf("soften = %q", got)
	}
	again := SoftenPrompt(got, nil)
	if strings.Count(again, mildPhrase) != 1 {
		t.Fatalf("mild phrase repeated: %q", again)
	}
	if SoftenPrompt("   ", nil) == "" || !strings.Contains(SoftenPrompt("", DefaultRiskyWords()), "温和的插画") {
		t.Fatal("empty prompt should still become a mild sentence")
	}
}

func TestModerationRewritesTwiceThenStops(t *testing.T) {
	e := NewEngine(nil, nil, nil, "")
	e.opts.RetryCount = 5
	e.opts.RiskyWords = []string{"血腥"}
	var prompts []string
	got := e.execute(context.Background(), Task{Index: 1, Prompt: "血腥的战场"}, func(_ context.Context, task *Task) error {
		prompts = append(prompts, task.Prompt)
		return strategy.ErrModeration
	})
	if len(prompts) != 3 {
		t.Fatalf("want original plus 2 rewrites, got %v", prompts)
	}
	if prompts[0] != "血腥的战场" || strings.Contains(prompts[1], "血腥") || strings.Contains(prompts[2], "血腥") {
		t.Fatalf("prompts = %v", prompts)
	}
	if !strings.Contains(prompts[1], mildPhrase) || prompts[1] != prompts[2] {
		t.Fatalf("second rewrite should keep the mild sentence: %v", prompts)
	}
	if !got.Rewritten || got.Status != StatusFailed || got.Attempts != 1 || !strings.Contains(got.Error, "审核不通过") {
		t.Fatalf("task = %+v", got)
	}
}

func TestJitterStayInBounds(t *testing.T) {
	base := 10 * time.Second
	if got := JitterWait(0, 0.4); got != 0 {
		t.Fatalf("zero base = %s", got)
	}
	if got := JitterWait(base, 0); got != 5*time.Second {
		t.Fatalf("low = %s", got)
	}
	if got := JitterWait(base, 1); got != 15*time.Second {
		t.Fatalf("high = %s", got)
	}
	for i := 0; i <= 20; i++ {
		got := JitterWait(base, float64(i)/20)
		if got < 5*time.Second || got > 15*time.Second {
			t.Fatalf("unit %d → %s", i, got)
		}
	}
}

func TestClassifyUnmatchedFailureHint(t *testing.T) {
	unmatched := ClassifyFailure(StatusFailed, "返回 1 张结果（期望 2 张）；1 张未匹配结果保存在 /tmp/待核对")
	if unmatched.Class != FailUnmatched || unmatched.Button != "查看待核对" {
		t.Fatalf("unexpected unmatched hint: %+v", unmatched)
	}
}

func TestBatchRetryEligibility(t *testing.T) {
	for _, tc := range []struct {
		task Task
		want bool
	}{
		{Task{Status: StatusFailed, Error: "网络中断"}, true},
		{Task{Status: StatusNeedsUser}, true},
		{Task{Status: StatusSkipped}, true},
		{Task{Status: StatusSkipped, Undispatched: true}, false},
		{Task{Status: StatusNeedsReview, Error: "裂变相似度 99%"}, true},
		{Task{Status: StatusNeedsReview}, false},
		{Task{Status: StatusFailed, Error: "E_SEND_UNCERTAIN: 网络中断"}, false},
		{Task{Status: StatusFailed, Error: "发送状态未确认：需登录"}, false},
		{Task{Status: StatusFailed, Error: "图片未匹配结果保存在 /tmp/待核对"}, false},
		{Task{Status: StatusFailed, Error: "出图超时"}, true},
		{Task{Status: StatusFailed, Error: "出图超时：已发送，请先在 Gemini 网页核对是否已出图"}, false},
		{Task{Status: StatusPending}, false},
		{Task{Status: StatusSuccess}, false},
	} {
		if got := tc.task.CanRetryInBatch(); got != tc.want {
			t.Errorf("%+v: CanRetryInBatch() = %v, want %v", tc.task, got, tc.want)
		}
	}
}

func TestExecuteSubmittedTimeoutHintsWebCheck(t *testing.T) {
	e := NewEngine(nil, nil, nil, "")

	gotSubmittedErr := e.execute(context.Background(), Task{Index: 1, Platform: "Gemini", submitted: true}, func(context.Context, *Task) error {
		return errors.New("出图超时，没有可保存的图片")
	})
	if gotSubmittedErr.Status != StatusFailed || gotSubmittedErr.Error != "出图超时：已发送，请先在 Gemini 网页核对是否已出图" {
		t.Fatalf("submitted wait timeout = %+v", gotSubmittedErr)
	}
	if gotSubmittedErr.CanRetryInBatch() || gotSubmittedErr.FailureHint().Button != "核对后重试" {
		t.Fatalf("submitted timeout hint = %+v", gotSubmittedErr.FailureHint())
	}

	expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	gotSubmittedDeadline := e.execute(expiredCtx, Task{Index: 2, Platform: "豆包", submitted: true}, func(context.Context, *Task) error {
		t.Fatal("expired deadline must not invoke attempt")
		return nil
	})
	if gotSubmittedDeadline.Status != StatusFailed || gotSubmittedDeadline.Error != "出图超时：已发送，请先在豆包网页核对是否已出图" {
		t.Fatalf("submitted deadline timeout = %+v", gotSubmittedDeadline)
	}

	gotUnsubmittedErr := e.execute(context.Background(), Task{Index: 3, Platform: "Gemini", submitted: false}, func(context.Context, *Task) error {
		return errors.New("出图超时，没有可保存的图片")
	})
	if gotUnsubmittedErr.Status != StatusFailed || gotUnsubmittedErr.Error != "出图超时，没有可保存的图片" || !gotUnsubmittedErr.CanRetryInBatch() {
		t.Fatalf("unsubmitted timeout = %+v", gotUnsubmittedErr)
	}
}
