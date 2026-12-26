package tasks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/fingerprint"
	"github.com/xxww0098/tulai/internal/fingerprinttest"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func TestManagedFingerprintSubmitsTenPerMessageAndMapsReversedResults(t *testing.T) {
	testDirectWashBatches(t, fingerprinttest.ConfigDir(t), 23, false)
}

func TestManagedFingerprintDoubaoQuotaSwitch(t *testing.T) {
	testDirectWashBatches(t, fingerprinttest.ConfigDir(t), 10, true)
}

func testDirectWashBatches(t *testing.T, config string, count int, rejectFirst bool) {
	t.Helper()
	const page = `<!doctype html><meta charset="utf-8"><div class="guidance-input-surface">
		<button data-testid="skill_input_exit_button">图像生成</button>
		<button aria-haspopup="dialog" data-state="closed">自动比例</button>
		<textarea data-testid="chat_input_input"></textarea>
		<button data-testid="upload_file_button" onclick="picker.click()">上传图片</button>
		<input hidden type="file" id="picker"><div id="cards"></div>
		<button data-testid="chat_input_send_button" id="submit">发送</button></div>
		<script>
		const batch = [];
		picker.onchange = async () => {
			const file = picker.files[0], id = new Uint8Array(await file.arrayBuffer()).at(-1);
			batch.push({id, name: file.name});
			const card = document.createElement('div');
			card.dataset.testid = 'attachment-image-card';
			card.setAttribute('aria-label', file.name);
			card.textContent = file.name; cards.append(card);
		};
		submit.onclick = async () => {
			const box = document.querySelector('textarea'), prompt = box.value;
			const attachments = batch.map(({id, name}) => ({image:{name, uri:'src/'+id}}));
			const creations = batch.slice().reverse().map(({id}) => ({image:{
				image_ori_raw:{url:'https://p3.byteimg.com/result/'+id+'.png'}, gen_params:{img_uris:['src/'+id]}
			}}));
			const url = '/chat/' + batch[0].id;
			// 第二批的会话页只剩 URI，必须从实际发送的请求恢复映射，不能按回图或附件顺序猜。
			const stored = batch[0].id === 11 ? attachments.map(({image}) => ({image:{uri:image.uri}})) : attachments;
			const state = {message_list:[
				{index:'1',user_type:1,content_block:[{content:{attachment_block:{attachments:stored}}}]},
				{index:'2',user_type:2,content_block:[{content:{creation_block:{creations}}}]}
			]};
			const messages = [{content_block:[{content:{attachment_block:{attachments:attachments.slice().reverse()}}}]}];
			const response = await fetch('/samantha/chat/completion', {method:'POST', body:JSON.stringify({messages,url,state,ids:batch.map(f=>f.id),
				named:batch.length===1 || batch.every(f=>prompt.includes(f.name))})});
			history.pushState({}, '', url); box.value = ''; cards.replaceChildren();
			const user = document.createElement('div'); user.dataset.role = 'user';
			user.textContent = prompt; document.body.append(user);
			const reply = document.createElement('div'); reply.dataset.role = 'assistant';
			if (response.headers.get('X-Quota-Rejected')) {
				const text = document.createElement('div');
				text.dataset.testid = 'message_text_content'; text.dataset.streaming = 'true';
				text.textContent = '今日图片生成免费额度已用完。开通订阅畅享更多额度。';
				reply.append(text); document.body.append(reply);
				setTimeout(() => { text.dataset.streaming = 'false'; }, 550);
				return;
			}
			reply.dataset.finished = 'true';
			for (const {image} of creations) {
				const card = document.createElement('div'); card.dataset.testid = 'mdbox_image';
				const img = new Image(256,256); img.src = image.image_ori_raw.url; card.append(img); reply.append(card);
			}
			document.body.append(reply);
		};
		</script>`
	sources := make([]string, count)
	ids := make([]int, count)
	outputs := make(map[string][]byte)
	for i := range sources {
		ids[i] = i + 1
		// All sources have the same basename. The final byte identifies the
		// actual uploaded file independently of the displayed attachment name.
		sources[i] = filepath.Join(t.TempDir(), "source.png")
		if err := os.WriteFile(sources[i], append(resultPNG(t, byte(i+1)), byte(i+1)), 0o600); err != nil {
			t.Fatal(err)
		}
		outputs[fmt.Sprintf("/result/%d.png", i+1)] = resultPNG(t, byte(60+i))
	}
	var mu sync.Mutex
	var batches [][]int
	states := map[string]json.RawMessage{}
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/samantha/chat/completion":
			var sent struct {
				URL   string
				State json.RawMessage
				IDs   []int
				Named bool
			}
			if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || !sent.Named {
				t.Errorf("invalid batch submission: named=%t, err=%v", sent.Named, err)
			}
			batches = append(batches, sent.IDs)
			if rejectFirst && len(batches) == 1 {
				w.Header().Set("X-Quota-Rejected", "1")
				return
			}
			states[sent.URL] = sent.State
			// 第三批的会话记录为空，只能通过同一请求的完整生成流验证页面结果。
			if sent.URL == "/chat/21" {
				states[sent.URL] = json.RawMessage(`{}`)
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "data: %s\n\n", sent.State)
			}
		case outputs[r.URL.Path] != nil:
			w.Header().Set("Access-Control-Allow-Origin", "https://www.doubao.com")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(outputs[r.URL.Path])
		case states[r.URL.Path] != nil:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<script>window._ROUTER_DATA = %s;</script>", states[r.URL.Path])
		case r.URL.Path == "/chat/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, page)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fixture.Close()
	proxy := washFixtureProxy(fixture)
	defer proxy.Close()
	st := openRotateStore(t)
	e := NewEngine(st, nil, nil, "")
	defer e.CloseSessions()
	addAccount := func(handle int) int64 {
		t.Helper()
		proc, err := kernel.Start(t.Context(), config, kernel.Options{
			Profile:           t.TempDir(),
			Headless:          true,
			Proxy:             proxy.URL,
			IgnoreHTTPSErrors: true,
		}, os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		fingerprint.Register(handle, proc)
		t.Cleanup(func() { fingerprint.Unregister(handle, proc); proc.Close() })
		client, err := cdp.NewClient(fingerprint.Endpoint(handle))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		doubao := &strategy.Doubao{}
		sess, err := client.NewBackgroundSession(doubao.HomeURL(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := doubao.InstallHook(sess); err != nil {
			t.Fatal(err)
		}
		account, err := st.AddBrowser("豆包", "测试账号", "")
		if err != nil {
			t.Fatal(err)
		}
		e.sessions[sessionKey{"豆包", account.ID}] = sess
		return account.ID
	}
	first := addAccount(62373)
	wantAccount := first
	if rejectFirst {
		wantAccount = addAccount(62374)
	}
	opts := Options{Platforms: []string{"豆包"}, Prompts: []string{"洗图"}, Images: sources,
		Wash: true, WaitResult: true, WaitResultSeconds: 10, Concurrency: 1, OutputPath: t.TempDir()}
	if err := e.RunObserved(t.Context(), opts, func(Task) {}, func(Progress) {}, nil); err != nil {
		t.Fatal(err)
	}
	items := e.View().Snapshot()
	if len(items) != count {
		t.Fatalf("tracked %d of %d images", len(items), count)
	}
	for i, item := range items {
		if item.Status != StatusSuccess || len(item.Results) != 1 || item.BrowserID != wantAccount {
			t.Fatalf("image %d: account %d, %s, %s", i+1, item.BrowserID, item.Status, item.Error)
		}
		got, err := os.ReadFile(item.Results[0])
		if err != nil || !bytes.Equal(got, outputs[fmt.Sprintf("/result/%d.png", i+1)]) {
			t.Fatalf("image %d saved another source's result: %s, err=%v", i+1, item.Results[0], err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	want := slices.Collect(slices.Chunk(ids, 10))
	if rejectFirst {
		if browserByID(t, st, first).Health != store.HealthExhausted {
			t.Fatal("首个账号应标记额度耗尽")
		}
		want = append([][]int{ids}, want...)
	}
	if !slices.EqualFunc(batches, want, slices.Equal[[]int]) {
		t.Fatalf("sent %v", batches)
	}
}

func washFixtureProxy(fixture *httptest.Server) *httptest.Server {
	target, _ := url.Parse(fixture.URL)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "connect only", http.StatusMethodNotAllowed)
			return
		}
		upstream, err := net.Dial("tcp", target.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		client, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = buf.Flush()
		go func() { defer client.Close(); defer upstream.Close(); _, _ = io.Copy(upstream, buf) }()
		go func() { defer client.Close(); defer upstream.Close(); _, _ = io.Copy(client, upstream) }()
	}))
}
