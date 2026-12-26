package strategy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/fingerprint"
	"github.com/xxww0098/tulai/internal/fingerprinttest"
)

func newWashSessionFixture(t *testing.T) *cdp.Session {
	t.Helper()
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", fixtureCSP)
		_, _ = w.Write([]byte("<!doctype html><html><body></body></html>"))
	}))
	t.Cleanup(fixture.Close)
	local, err := url.Parse(fixture.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			_, _ = w.Write([]byte("<!doctype html><html><body></body></html>"))
			return
		}
		upstream, err := net.Dial("tcp", local.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		client, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = buffer.Flush()
		go func() { defer client.Close(); defer upstream.Close(); _, _ = io.Copy(upstream, buffer) }()
		go func() { defer client.Close(); defer upstream.Close(); _, _ = io.Copy(client, upstream) }()
	}))
	t.Cleanup(proxy.Close)
	ctx, cancel := context.WithTimeout(context.Background(), fingerprinttest.StartTimeout)
	t.Cleanup(cancel)
	process, err := kernel.Start(ctx, fingerprinttest.ConfigDir(t), kernel.Options{Profile: t.TempDir(), Headless: true, Proxy: proxy.URL, IgnoreHTTPSErrors: true}, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { process.Close() })
	const port = 61274
	fingerprint.Register(port, process)
	t.Cleanup(func() { fingerprint.Unregister(port, process) })
	client, err := cdp.NewClient(fingerprint.Endpoint(port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	const chatURL = "https://www.doubao.com/chat/test"
	sess := openFixture(t, client, chatURL, hookJS, composerJS)
	t.Cleanup(sess.Close)
	return sess
}

func TestWashSessionReusesPromptBoundary(t *testing.T) {
	sess := newWashSessionFixture(t)
	const chatURL = "https://www.doubao.com/chat/test"
	if !sess.EvaluateBool(`(() => {
		window.__tulaiPageHost = 'www.doubao.com';
		window.makeTurn = function (name) {
			var user = document.createElement('div');
			user.setAttribute('data-role', 'user'); user.textContent = '重复的洗图提示词';
			var reply = document.createElement('div');
			reply.setAttribute('data-role', 'assistant'); reply.setAttribute('data-finished', 'true');
			var card = document.createElement('div'); card.setAttribute('data-testid', 'mdbox_image');
			var img = document.createElement('img'); img.width = 512; img.height = 512;
			img.src = 'data:image/png;base64,' + name;
			card.appendChild(img); reply.appendChild(card);
			document.body.appendChild(user); document.body.appendChild(reply);
		};
		makeTurn('b2xk'); return true;
	})()`) {
		t.Fatal("create prior turn")
	}
	if got := ReusableDoubaoChat(sess); got != chatURL {
		t.Fatalf("finished conversation should be reusable: %q", got)
	}
	if !sess.EvaluateBool(`(() => {
		var stop = document.createElement('button'); stop.textContent = '停止生成'; stop.id = 'stop';
		document.body.appendChild(stop); return true;
	})()`) {
		t.Fatal("create stop button")
	}
	if got := ReusableDoubaoChat(sess); got != "" {
		t.Fatalf("a visible stop button must block reuse: %q", got)
	}
	if !sess.EvaluateBool(`(() => { document.getElementById('stop').remove(); return true; })()`) {
		t.Fatal("remove stop button")
	}
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if err := (base{}).MarkTask(sess); err != nil {
		t.Fatal(err)
	}
	if err := MarkDoubaoTurn(sess, "重复的洗图提示词"); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => { document.body.innerHTML = ''; makeTurn('b2xk'); return true; })()`) {
		t.Fatal("redraw prior turn")
	}
	if live := readLive(t, sess, `JSON.stringify(__tulaiLiveImages())`); len(live.Images) != 0 {
		t.Fatalf("old reply was attributed to the new task: %+v", live)
	}
	if got := ReusableDoubaoChat(sess); got != "" {
		t.Fatalf("a missing reply must not permit reuse: %q", got)
	}
	if !sess.EvaluateBool(`(() => { makeTurn('bmV3'); return true; })()`) {
		t.Fatal("create new turn")
	}
	live := readLive(t, sess, `JSON.stringify(__tulaiLiveImages())`)
	if !live.Done || len(live.Images) != 1 || live.Images[0].URL != "data:image/png;base64,bmV3" {
		t.Fatalf("only the new reply should be collected: %+v", live)
	}
	if got := ReusableDoubaoChat(sess); got != chatURL {
		t.Fatalf("new completed turn should be reusable: %q", got)
	}
}

func TestDoubaoWashShortReply(t *testing.T) {
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	d := Doubao{}
	for i := 1; i <= 10; i++ {
		d.washNames = append(d.washNames, fmt.Sprintf("batch-%d.png", i))
	}
	if err := d.MarkTask(sess); err != nil {
		t.Fatal(err)
	}
	if err := MarkDoubaoTurn(sess, "本轮十张"); err != nil {
		t.Fatal(err)
	}
	// Reproduce 4 → 8 → action bar. The final two sources have no output,
	// and the visible images are in reverse order. No provider is contacted.
	if _, err := sess.Evaluate(`(() => {
		const user = document.createElement('div'), reply = document.createElement('div');
		user.dataset.role = 'user'; user.textContent = '本轮十张';
		reply.dataset.role = 'assistant'; reply.dataset.finished = 'true';
		document.body.append(user, reply);
		const attachments = Array.from({length:10}, (_, i) => ({
			image: {name:'batch-'+(i+1)+'.png', uri:'src/'+(i+1)}
		}));
		const creations = [];
		const add = i => {
			const url = 'https://p3.byteimg.com/rc_gen_image/'+i+'.png';
			creations.push({image:{image_ori_raw:{url}, gen_params:{img_uris:['src/'+i]}}});
			const card = document.createElement('div'); card.dataset.testid = 'mdbox_image';
			const img = new Image(512, 512); img.src = url; card.append(img); reply.append(card);
		};
		[8,7,6,5].forEach(add);
		setTimeout(() => [4,3,2,1].forEach(add), 650);
		setTimeout(() => {
			const copy = document.createElement('button'); copy.dataset.testid = 'message_action_copy';
			reply.append(copy);
		}, 1250);
		window.fetch = async () => {
			if (window.unavailable) return new Response('', {status: 503});
			// In the late-arrival case the page updates before the stored
			// conversation does. All three reads still see the old eight.
			const stale = window.lateReads > 0;
			if (stale && --window.lateReads === 2) [10, 9].forEach(add);
			const data = {message_list:[
				{index:'1', content_block:[{content:{attachment_block:{attachments}}}]},
				{index:'2', ext:{is_finish:window.generating ? '0' : '1'},
					content_block:[{content:{creation_block:{creations:stale ? creations.slice(0,8) : creations}}}]}
			]};
			return new Response('<script>window._ROUTER_DATA = '+JSON.stringify(data)+';</script>');
		};
	})()`); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	results, err := d.WaitForResult(sess, 25*time.Second)
	if err != nil || len(results) != 8 {
		t.Fatalf("short reply: %d images, err=%v", len(results), err)
	}
	if elapsed := time.Since(started); elapsed >= 20*time.Second {
		t.Fatalf("stable 8/10 reply waited until timeout: %v", elapsed)
	}
	for i, result := range results {
		if result.SourceIndex != 8-i {
			t.Errorf("image %d assigned to source %d, want %d", i, result.SourceIndex, 8-i)
		}
	}
	// A ninth card seen by the first poll is unmounted by the page. Even
	// consistent later reads of eight cannot establish which sources are missing.
	if _, err := sess.Evaluate(`(() => {
		const original = window.__tulaiLiveImages;
		const card = document.querySelector('[data-testid="mdbox_image"]').cloneNode(true);
		card.querySelector('img').src = 'https://p3.byteimg.com/rc_gen_image/9.png';
		document.querySelector('[data-role="assistant"]').append(card);
		window.__tulaiLiveImages = () => {
			const snapshot = original();
			card.remove();
			window.__tulaiLiveImages = original;
			return snapshot;
		};
	})()`); err != nil {
		t.Fatal(err)
	}
	results, err = d.WaitForResult(sess, 25*time.Second)
	if !errors.Is(err, ErrWashNeedsReview) || len(results) != 8 || results[0].SourceIndex != 8 {
		t.Fatalf("disappearing card must block retries but retain verified images: %d images, err=%v", len(results), err)
	}
	if _, err := sess.Evaluate("window.generating = true"); err != nil {
		t.Fatal(err)
	}
	results, err = d.WaitForResult(sess, 250*time.Millisecond)
	if !errors.Is(err, ErrWashNeedsReview) || len(results) != 8 || results[0].SourceIndex != 8 {
		t.Fatalf("timeout while still generating must preserve proven images for review: %d images, err=%v", len(results), err)
	}
	if _, err := sess.Evaluate("window.generating = false; window.unavailable = true"); err != nil {
		t.Fatal(err)
	}
	started = time.Now()
	results, err = d.WaitForResult(sess, 25*time.Second)
	if !errors.Is(err, ErrWashNeedsReview) || len(results) != 8 || time.Since(started) >= 20*time.Second {
		t.Fatalf("missing conversation must preserve eight images without waiting for timeout: %d images, err=%v", len(results), err)
	}
	for _, result := range results {
		if result.SourceIndex != 0 {
			t.Fatal("an unverified image was assigned to a source")
		}
	}
	if _, err := sess.Evaluate("window.unavailable = false; window.lateReads = 3"); err != nil {
		t.Fatal(err)
	}
	results, err = d.WaitForResult(sess, 25*time.Second)
	if err != nil || len(results) != 10 {
		t.Fatalf("late arrivals during verification: %d images, err=%v", len(results), err)
	}
	for i, want := range []int{8, 7, 6, 5, 4, 3, 2, 1, 10, 9} {
		if results[i].SourceIndex != want {
			t.Errorf("late reply image %d assigned to source %d, want %d", i, results[i].SourceIndex, want)
		}
	}
}
