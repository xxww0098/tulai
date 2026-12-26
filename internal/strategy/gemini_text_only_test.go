package strategy

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/provider"
)

func TestGeminiTextOnlyCheckEndsWaitAfterQuietReply(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	done := liveShot{Reason: "no-new-image", Bar: true, Replies: 1, Fault: "这是一幅关于橘猫的画面描述"}

	since, err := geminiTextOnlyCheck(provider.NameGemini, done, time.Time{}, start)
	if err != nil || !since.Equal(start) {
		t.Fatalf("first quiet reply should start the timer: since=%v err=%v", since, err)
	}
	if _, err := geminiTextOnlyCheck(provider.NameGemini, done, since, start.Add(geminiTextOnlyAfter-time.Second)); err != nil {
		t.Fatalf("must keep waiting before the threshold: %v", err)
	}
	_, err = geminiTextOnlyCheck(provider.NameGemini, done, since, start.Add(geminiTextOnlyAfter))
	if !errors.Is(err, ErrPlatformReply) || !strings.Contains(err.Error(), "橘猫") {
		t.Fatalf("quiet reply past threshold should be a platform reply error with preview: %v", err)
	}

	for name, live := range map[string]liveShot{
		"still generating": {Reason: "generating", Busy: true, Bar: true},
		"no action bar":    {Reason: "no-new-image"},
		"empty footer":     {Reason: "no-new-image", Bar: true, Replies: 1, Fault: "  "},
		"pending card":     {Reason: "no-new-image", Bar: true, Replies: 1, Pending: true, Fault: "准备好了"},
		"no new reply":     {Reason: "no-new-image", Bar: true, Fault: "旧图片"},
		"image arrived":    {Reason: "images-ready", Bar: true, Images: []Result{{URL: "blob:x"}}},
	} {
		if got, err := geminiTextOnlyCheck(provider.NameGemini, live, since, start.Add(time.Hour)); err != nil || !got.IsZero() {
			t.Fatalf("%s must reset the timer without error: since=%v err=%v", name, got, err)
		}
	}
	if got, err := geminiTextOnlyCheck(provider.NameDoubao, done, since, start.Add(time.Hour)); err != nil || !got.IsZero() {
		t.Fatalf("other providers are not affected: since=%v err=%v", got, err)
	}
}

func TestGeminiQuotaDoesNotDiscardGeneratedImages(t *testing.T) {
	for _, live := range []liveShot{
		{Images: []Result{{URL: "blob:new"}}},
		{Pending: true, Replies: 1},
	} {
		if err := resultQuotaFault(provider.NameGemini, true, live, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := resultQuotaFault(provider.NameGemini, true, liveShot{}, 0); !errors.Is(err, ErrAccountQuota) {
		t.Fatalf("missing real quota error: %v", err)
	}
}
