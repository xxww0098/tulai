package strategy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestGeminiRatioUsesFocusedToolbarAndSkipsAutoModel(t *testing.T) {
	s, err := newFixtureIsolatedSession(newFixtureClient(t), "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g := Gemini{}
	if err := g.InstallHook(s); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Evaluate(`(() => {
		window.__tulaiPageHost = 'gemini.google.com';
		document.body.innerHTML = '<input-area-v2><textarea></textarea>' +
			'<button id="model" aria-haspopup="menu">自动</button>' +
			'<input-companion hidden><button id="size" aria-haspopup="menu" aria-label="宽高比">宽高比</button></input-companion>' +
			'</input-area-v2>';
		const size = document.querySelector('#size');
		window.modelClicks = window.selections = 0;
		document.querySelector('#model').onclick = () => window.modelClicks++;
		document.querySelector('textarea').onfocus = () => setTimeout(() => size.parentElement.hidden = false, 80);
		size.onclick = () => {
			const menu = document.body.appendChild(document.createElement('div'));
			menu.setAttribute('role', 'menu');
			menu.onkeydown = e => { if (e.key === 'Escape') menu.remove() };
			for (const ratio of ['3:4','1:1','16:9']) {
				const button = menu.appendChild(document.createElement('button'));
				button.setAttribute('role', 'menuitemradio');
				button.setAttribute('aria-label', '宽高比 ' + ratio);
				button.textContent = ratio === '1:1' ? '方形' : ratio;
				button.onclick = () => {
					size.setAttribute('aria-label', '宽高比 ' + ratio);
					window.selections++;
					setTimeout(() => { menu.style.pointerEvents = 'none'; menu.remove() }, 70);
				};
			}
		};
	})()`); err != nil {
		t.Fatal(err)
	}
	for _, ratio := range []string{"3:4", "1:1", "1:1", "16:9"} {
		if ok, why := g.SetOutputRatio(s, ratio); !ok {
			t.Fatalf("ratio %s: %s", ratio, why)
		}
	}
	if !s.EvaluateBool(`window.modelClicks === 0 && window.selections === 3 && !document.querySelector('[role="menu"]')`) {
		t.Fatal("unexpected model click, repeated selection or leftover menu")
	}
}

func TestGeminiRecheckOnlyForSameEmptyReply(t *testing.T) {
	start := time.Unix(1800000000, 0)
	deadline := start.Add(time.Minute)
	empty := liveShot{Here: "mine", GeminiRecheck: true}
	since, due := geminiRecheckDue(empty, "mine", time.Time{}, start, deadline)
	if due || !since.Equal(start) {
		t.Fatal("first empty snapshot must only start the timer")
	}
	if _, due = geminiRecheckDue(empty, "mine", since, start.Add(24*time.Second), deadline); due {
		t.Fatal("reloading while images may still be decoding")
	}
	now := start.Add(25 * time.Second)
	if _, due = geminiRecheckDue(empty, "mine", since, now, deadline); !due {
		t.Fatal("a stuck reply should be reread")
	}
	for _, tc := range []struct {
		shot liveShot
		id   string
		end  time.Time
	}{
		{empty, "", deadline},
		{empty, "another", deadline},
		{empty, "mine", now.Add(5 * time.Second)},
		{liveShot{Here: "mine", Busy: true}, "mine", deadline},
		{liveShot{Here: "mine", GeminiRecheck: true, Images: []Result{{URL: "blob:ready"}}}, "mine", deadline},
	} {
		if since, due := geminiRecheckDue(tc.shot, tc.id, start, now, tc.end); due || !since.IsZero() {
			t.Fatalf("must reset an interrupted or unsafe wait: %+v", tc)
		}
	}
}

// 首次访问只有回复操作栏及零尺寸内层。再次 GET 同一对话后，第二张晚于第一张解码。
func TestGeminiStalledReplyReloadsOnceAndCollectsBothImages(t *testing.T) {
	if testing.Short() {
		t.Skip("requires the full Gemini empty reply interval")
	}
	var reads, writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes.Add(1)
			http.Error(w, "unexpected submission", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path != "/app/fixture" {
			http.NotFound(w, r)
			return
		}
		n := reads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, `<style>generated-image { display:block; width:320px; height:240px }</style>
			<user-query>fixture</user-query>
			<model-response>
				<generated-image><single-image></single-image></generated-image>
				<message-actions><button>Copy</button></message-actions>
				<div role="progressbar" hidden></div>
			</model-response>`)
		if n > 1 {
			fmt.Fprint(w, `<script>
				const card = document.querySelector('single-image');
				const second = card.parentNode.appendChild(document.createElement('single-image'));
				function load(node, width) {
					const canvas = document.createElement('canvas');
					canvas.width = width; canvas.height = 240;
					canvas.toBlob(blob => node.appendChild(new Image()).src = URL.createObjectURL(blob));
				}
				load(document.querySelector('user-query'), 640);
				load(card, 320);
				setTimeout(() => load(second, 480), 1200);
			</script>`)
		}
	}))
	defer server.Close()
	s, err := newFixtureIsolatedSession(newFixtureClient(t), server.URL+"/app/fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.AppendNavigateScript(`window.__tulaiPageHost = "gemini.google.com"`)
	g := Gemini{}
	if err := g.InstallHook(s); err != nil {
		t.Fatal(err)
	}
	if !s.EvaluateBool(`(() => {
		window.__tulaiGeminiOwnQuery = () => document.querySelector('user-query')?.innerText === 'fixture';
		const live = window.__tulaiLiveImages();
		return live.pending && live.geminiRecheck && !live.done;
	})()`) {
		t.Fatal("empty generated-image did not enter the loading state")
	}
	results, err := g.WaitForResult(s, 50*time.Second)
	if err != nil || len(results) != 2 || results[0].Width != 320 || results[1].Width != 480 {
		t.Fatalf("readback = %+v, err = %v, GETs = %d", results, err, reads.Load())
	}
	if id, _ := s.BoundChat(); id != "fixture" || reads.Load() != 2 || writes.Load() != 0 {
		t.Fatalf("chat = %q, GETs = %d, writes = %d", id, reads.Load(), writes.Load())
	}
}
