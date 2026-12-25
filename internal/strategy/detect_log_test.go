package strategy

import (
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
)

func TestResultSettleUsesDecodedPixels(t *testing.T) {
	thumb := []Result{{URL: "https://cdn.example/a.png", Width: 32, Height: 32}}
	if resultSettleFor(thumb) != imageStableFor {
		t.Fatalf("small bitmap should keep the long settle, got %s", resultSettleFor(thumb))
	}
	if resultSettleFor([]Result{{URL: "https://cdn.example/a.png"}}) != imageStableFor {
		t.Fatal("missing dimensions should keep the long settle")
	}
	full := []Result{{URL: "https://cdn.example/a.png", Width: 1024, Height: 1024}}
	if resultSettleFor(full) != imagePixelStableFor {
		t.Fatalf("decoded image should settle on the next poll, got %s", resultSettleFor(full))
	}
	thumbURL := []Result{{
		URL:    "https://p6-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/x.jpeg~tplv-a9rns2rl98-cthumb_lwm3.png",
		Width:  384,
		Height: 384,
	}}
	if resultSettleFor(thumbURL) != imageStableFor {
		t.Fatal("a decoded cthumb preview must keep the long settle")
	}
	original := []Result{{
		URL:    "https://p26-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/x.jpeg~tplv-a9rns2rl98-cgen_lwm3.png",
		Width:  1024,
		Height: 1024,
	}}
	if resultSettleFor(original) != imagePixelStableFor {
		t.Fatal("a decoded cgen original should use the short settle")
	}
	grown := liveKey([]Result{{URL: "https://cdn.example/a.png", Width: 256, Height: 256}})
	settled := liveKey([]Result{{URL: "https://cdn.example/a.png", Width: 1024, Height: 1024}})
	if grown == settled {
		t.Fatal("a larger decode of the same URL must reset the settle clock")
	}
}

func TestDetectLogOnlyOnChange(t *testing.T) {
	start := len(logging.Log.Entries())
	var last string
	idle := liveShot{Reason: "no-reply"}
	for range 5 {
		if sig := detectKey(idle); sig != last {
			last = sig
			logging.Log.Debugf("%s", detectLine(idle, 0))
		}
	}
	busy := liveShot{Busy: true, Reason: "generating"}
	if sig := detectKey(busy); sig != last {
		last = sig
		logging.Log.Debugf("%s", detectLine(busy, 0))
	}
	// 同一组图在稳住的几秒里 stable_ms 会变，不能因此再刷一行。
	if sig := detectKey(busy); sig != last {
		t.Fatal("stable clock must not look like a new detection")
	}
	var lines []string
	for _, entry := range logging.Log.Entries()[start:] {
		if strings.HasPrefix(entry.Text, "检测 ") {
			lines = append(lines, entry.Text)
		}
	}
	if len(lines) != 2 || !strings.Contains(lines[0], "images=0") || !strings.Contains(lines[0], "no-reply") || !strings.Contains(lines[1], "generating") {
		t.Fatalf("logs = %q", lines)
	}
	if detectLine(idle, 300*time.Millisecond) == detectLine(idle, 0) {
		t.Fatal("the line itself still carries stable_ms when the state does change")
	}
}

func TestDoubaoShortReplyRequiresContinuousCompletion(t *testing.T) {
	now := time.Unix(1000, 0)
	live := liveShot{Done: true, Bar: true, Replies: 1, Reason: "images-ready", Here: "/chat/1", Images: make([]Result, 8)}
	for i := range live.Images {
		live.Images[i].URL = string(rune('a' + i))
	}
	for name, change := range map[string]func(*liveShot){
		"no action bar":      func(s *liveShot) { s.Bar = false },
		"still generating":   func(s *liveShot) { s.Busy = true },
		"pending stream":     func(s *liveShot) { s.Pending = true },
		"not done":           func(s *liveShot) { s.Done = false },
		"no reply":           func(s *liveShot) { s.Replies = 0 },
		"unfinished":         func(s *liveShot) { s.Reason = "unfinished" },
		"more expected":      func(s *liveShot) { s.Expect = 10 },
		"empty":              func(s *liveShot) { s.Images = nil },
		"full":               func(s *liveShot) { s.Images = make([]Result, 10) },
		"four more appeared": func(s *liveShot) { s.Images = s.Images[:4] },
		"another reply":      func(s *liveShot) { s.Replies++ },
		"chat changed":       func(s *liveShot) { s.Here = "/chat/2" },
		"new original":       func(s *liveShot) { s.Images[0].RawURL = "new" },
		"pixels changed":     func(s *liveShot) { s.Images[0].Width++ },
	} {
		t.Run(name, func(t *testing.T) {
			var short doubaoShortReply
			check := func(s liveShot, at time.Duration) bool {
				return short.settled(s, 10, liveKey(s.Images), now.Add(at))
			}
			const grace = doubaoShortReplySettle
			if check(live, 0) || check(live, grace-time.Millisecond) || !check(live, grace) {
				t.Fatal("short reply must stay finished throughout the grace period")
			}
			short.checked = live.Images
			changed := live
			changed.Images = append([]Result(nil), live.Images...)
			change(&changed)
			if check(changed, grace+time.Second) || short.checked != nil || check(live, grace+2*time.Second) {
				t.Fatal("stale verification survived a change in the reply")
			}
		})
	}
}
