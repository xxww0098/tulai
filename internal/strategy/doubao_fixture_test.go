package strategy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/xxww0098/tulai/internal/cdp"
)

func TestDoubaoFixturesDetectGeneratedImages(t *testing.T) {
	client := newFixtureClient(t)
	hook := mustRead(t, filepath.Join("js", "hook.js"))
	composer := mustRead(t, filepath.Join("js", "composer.js"))
	pages := map[string]string{}
	for _, name := range []string{"9336-0", "9336-1", "9337-5", "9337-1", "9337-3"} {
		pages[name] = staticFixture(mustRead(t, filepath.Join("testdata", "doubao", name, "page.html")))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(r.URL.Path, "/")
		body, ok := pages[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", fixtureCSP)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	cases := []struct {
		name   string
		images int
	}{
		{"9336-0", 3},
		{"9336-1", 1},
		{"9337-5", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sess := openFixture(t, client, srv.URL+"/"+tc.name, hook, composer)
			defer sess.Close()
			live := readLive(t, sess, `window.__tulaiPageHost='www.doubao.com'; JSON.stringify(__tulaiLiveImages())`)
			if !live.Done || live.Reason != "images-ready" || len(live.Images) != tc.images {
				t.Fatalf("完成检测 images=%d done=%t reason=%s replies=%d", len(live.Images), live.Done, live.Reason, live.Replies)
			}
			for _, image := range live.Images {
				if !strings.Contains(image.URL, "rc_gen_image") || strings.Contains(image.URL, "cthumb") {
					t.Fatalf("应留下 rc_gen_image 原图: %s", image.URL)
				}
			}
			kept := readLive(t, sess, `(() => {
				window.__tulaiPageHost='www.doubao.com';
				var reply=document.querySelector('[data-testid="receive_message"]');
				var parent=reply.parentNode, next=reply.nextSibling;
				parent.removeChild(reply);
				__tulaiMarkTask();
				parent.insertBefore(reply, next);
				return JSON.stringify(__tulaiLiveImages());
			})()`)
			if !kept.Done || len(kept.Images) != tc.images {
				t.Fatalf("发送前不存在的回复不能被基准图丢掉 images=%d done=%t reason=%s", len(kept.Images), kept.Done, kept.Reason)
			}
		})
	}

	t.Run("image mode before input", func(t *testing.T) {
		sess := openFixture(t, client, srv.URL+"/9337-1", hook, composer)
		defer sess.Close()
		if err := PrepareDoubaoTurns(sess); err != nil {
			t.Fatal(err)
		}
		if !sess.EvaluateBool(`(() => {
			var entry = document.querySelector('[data-testid="skill_bar_button_3"]');
			var area = window.__tulaiWashPage.composer(document);
			if (!entry || !area) return false;
			window.__modeClicks = 0;
			entry.addEventListener('click', function () {
				window.__modeClicks++;
				setTimeout(function () {
					var replacement = area.cloneNode(true);
					replacement.id = 'redrawn-composer';
					area.replaceWith(replacement);
					var selected = document.createElement('span');
					selected.textContent = '图像生成';
					replacement.parentElement.appendChild(selected);
				}, 50);
			});
			return true;
		})()`) {
			t.Fatal("保存的豆包页面缺少图像生成入口或输入框")
		}
		strat := Doubao{}
		if err := strat.CleanComposer(sess); err != nil {
			t.Fatal(err)
		}
		if !sess.EvaluateBool(`window.__modeClicks === 1 && window.__tulaiWashPage.composer(document).id === 'redrawn-composer'`) {
			diagnostic, _ := sess.Evaluate(`JSON.stringify({clicks:window.__modeClicks,composer:window.__tulaiWashPage.composer(document)?.id})`)
			t.Fatalf("进入图像模式后必须等待输入框重绘完成: %s", diagnostic)
		}
		if err := strat.CleanComposer(sess); err != nil {
			t.Fatal(err)
		}
		if sess.EvaluateInt(`window.__modeClicks`) != 1 {
			t.Fatal("复用对话时不能把已选中的图像模式再点一次")
		}
	})

	t.Run("image mode before send", func(t *testing.T) {
		prompt := "雪山下的小木屋，油画风格"
		sess := openFixture(t, client, srv.URL+"/9337-1", hook, composer)
		defer sess.Close()
		if err := PrepareDoubaoTurns(sess); err != nil {
			t.Fatal(err)
		}
		if !sess.EvaluateBool(`(() => {
			var entry = document.querySelector('[data-testid="skill_bar_button_3"]');
			var area = window.__tulaiWashPage.composer(document);
			var btn = document.querySelector('button[data-testid="chat_input_send_button"]');
			if (!entry || !area || !btn) return false;
			window.__modeClicks = 0;
			window.__bubbles = 0;
			entry.addEventListener('click', function () {
				window.__modeClicks++;
				setTimeout(function () {
					var live = window.__tulaiWashPage.composer(document) || document.querySelector('textarea[data-testid="chat_input_input"]');
					var replacement = live.cloneNode(true);
					replacement.id = 'redrawn-composer';
					live.replaceWith(replacement);
					var selected = document.createElement('span');
					selected.setAttribute('data-fixture', 'mode-evidence');
					selected.textContent = '图像生成';
					replacement.parentElement.appendChild(selected);
				}, 50);
			});
			btn.addEventListener('click', function () {
				window.__bubbles++;
				var bubble = document.createElement('div');
				bubble.setAttribute('data-testid', 'send_message');
				bubble.setAttribute('data-message-role', 'user');
				var live = document.querySelector('textarea[data-testid="chat_input_input"]');
				bubble.textContent = live ? live.value : '';
				document.body.appendChild(bubble);
			});
			return true;
		})()`) {
			t.Fatal("保存的豆包页面缺少图像生成入口、输入框或发送按钮")
		}
		strat := Doubao{}
		if err := strat.CleanComposer(sess); err != nil {
			t.Fatal(err)
		}
		// 文生图：清理时已切好模式，发送前保持选中，不能再点一次技能按钮。
		if err := strat.SendPrompt(sess, prompt); err != nil {
			t.Fatalf("已选中模式下发送: %v", err)
		}
		if clicks := sess.EvaluateInt(`window.__modeClicks`); clicks != 1 {
			t.Fatalf("模式已选中时发送不能重复点击技能按钮，点击=%d", clicks)
		}
		if !sess.EvaluateBool(`window.__bubbles === 1 && Array.from(document.querySelectorAll('[data-testid="send_message"][data-message-role="user"]')).some(function (el) { return el.textContent.indexOf('雪山下的小木屋') !== -1 })`) {
			t.Fatal("第一次发送没有出现用户气泡")
		}
		// 图生图：上传源图后页面可能重绘输入区、丢掉已选技能，发送前必须重新进入图像模式。
		if !sess.EvaluateBool(`(() => { document.querySelectorAll('[data-fixture="mode-evidence"]').forEach(function (el) { el.remove() }); return true })()`) {
			t.Fatal("清除已选证据失败")
		}
		if err := strat.SendPrompt(sess, prompt); err != nil {
			t.Fatalf("模式丢失后发送: %v", err)
		}
		if clicks := sess.EvaluateInt(`window.__modeClicks`); clicks != 2 {
			t.Fatalf("发送前必须重新进入图像模式，点击=%d", clicks)
		}
		if bubbles := sess.EvaluateInt(`window.__bubbles`); bubbles != 2 {
			t.Fatalf("第二次发送应产生新用户气泡，气泡=%d", bubbles)
		}
	})

	t.Run("send", func(t *testing.T) {
		prompt := "雪山下的小木屋，油画风格"
		sess := openFixture(t, client, srv.URL+"/9336-0", hook, composer)
		defer sess.Close()
		if !sess.EvaluateBool(`window.tulaiSendAccepted(location.href, ` + quote(prompt) + `, 0) === true`) {
			t.Fatal("已有 send_message[data-message-role=user] 且正文相符，应确认发送")
		}
		if !sess.EvaluateBool(`window.tulaiSendAccepted(location.href, ` + quote(prompt) + `, 1) === false`) {
			t.Fatal("这条用户消息在点击前就已经在，不能再算一次新发送")
		}
		fresh := openFixture(t, client, srv.URL+"/9337-1", hook, composer)
		defer fresh.Close()
		if !fresh.EvaluateBool(`window.tulaiMarkComposer() && window.__tulaiComposer.tagName==='TEXTAREA' && window.__tulaiComposer.getAttribute('data-testid')==='chat_input_input' && !window.__tulaiComposer.closest('.invisible')`) {
			t.Fatal("应写到可见的 chat_input_input textarea，而不是旁边那份 invisible 克隆")
		}
		if !fresh.EvaluateBool(`window.tulaiSendAccepted(location.href, ` + quote(prompt) + `, 0) === false`) {
			t.Fatal("还停在 /chat/ 且没有新的用户气泡，不能确认发送")
		}
		if !fresh.EvaluateBool(`(() => { var before=location.href; history.pushState({}, '', '/chat/38450053409309698'); return window.tulaiSendAccepted(before, ` + quote(prompt) + `, 0) === true; })()`) {
			t.Fatal("地址变成 /chat/<id> 就是发送已接受")
		}
	})

	t.Run("9337-3 send", func(t *testing.T) {
		prompt := "雪山下的小木屋，油画风格"
		sess := openFixture(t, client, srv.URL+"/9337-3", hook, composer)
		defer sess.Close()
		// 实页上按钮的 click() 不可信，豆包直接丢掉。盖住按钮后只能靠回车。
		if !sess.EvaluateBool(`(() => {
			var area = document.querySelector('textarea[data-testid="chat_input_input"]');
			var btn = document.querySelector('button[data-testid="chat_input_send_button"]');
			if (!area || !btn) return false;
			window.__hits = [];
			function accept(how) {
				if (window.__how) return;
				window.__how = how;
				var bubble = document.createElement('div');
				bubble.setAttribute('data-testid', 'send_message');
				bubble.setAttribute('data-message-role', 'user');
				bubble.textContent = area.value;
				document.body.appendChild(bubble);
			}
			btn.addEventListener('click', function (e) {
				window.__hits.push('click:' + e.isTrusted);
				if (e.isTrusted) accept('click');
			});
			area.addEventListener('keydown', function (e) {
				window.__hits.push('key:' + e.key + ':' + e.isTrusted);
				if (e.isTrusted && e.key === 'Enter') accept('enter');
			});
			var cover = document.createElement('div');
			cover.style.cssText = 'position:fixed;inset:0;z-index:2147483647';
			document.body.appendChild(cover);
			return true;
		})()`) {
			t.Fatal("9337-3 夹具没有挂上发送监听")
		}
		if !sess.EvaluateBool(`!!document.querySelector('textarea[data-testid="chat_input_input"]') && !!document.querySelector('button[data-testid="chat_input_send_button"]')`) {
			t.Fatal("9337-3 夹具里没有可见输入框或 chat_input_send_button")
		}
		if err := (base{}).SendPrompt(sess, prompt); err != nil {
			out, _ := sess.Evaluate(`JSON.stringify(window.__hits||[])`)
			t.Fatalf("发送: %v hits=%s", err, out)
		}
		if !sess.EvaluateBool(`(document.querySelector('[data-testid="send_message"][data-message-role="user"]')||{}).textContent.includes('雪山下的小木屋')`) {
			t.Fatal("发送后没有出现用户气泡")
		}
	})
}

func TestDoubaoFreshChatThenHomeImageMode(t *testing.T) {
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	// 侧栏外层只有标识，事件在内部按钮。导航先清空旧回复，再异步挂载快捷卡片。
	if !sess.EvaluateBool(`(() => {
		document.body.innerHTML = '<div data-testid="create_conversation_button">' +
			'<div role="button" id="fresh">新对话<br>⇧ ⌘ K</div></div>' +
			'<div data-testid="receive_message">上一轮</div><textarea></textarea>';
		document.getElementById('fresh').onclick = () => {
			history.replaceState(null, '', '/chat/');
			document.body.innerHTML = '<div data-testid="flow_chat_guidance_page">' +
				'<div><div><div><div><div><div data-testid="chat_input"><textarea></textarea>' +
				'</div></div></div></div></div></div></div>';
			const home = document.body.firstElementChild;
			setTimeout(() => {
				home.insertAdjacentHTML('beforeend', '<div data-testid="work-home-scene-suggestions">' +
					'<button>视频生成</button><button id="picture">图片生成</button></div>');
				document.getElementById('picture').onclick = () => {
					document.body.dataset.clicks = String(Number(document.body.dataset.clicks || 0) + 1);
					setTimeout(() => document.querySelector('[data-testid="chat_input"]').insertAdjacentHTML(
						'beforeend', '<div data-testid="skill_input_exit_button" data-value="3">图片生成</div>'), 40);
				};
			}, 250);
		};
		return true;
	})()`) {
		t.Fatal("创建历史对话失败")
	}
	if err := FreshChat(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`location.pathname === '/chat/' && !document.querySelector('[data-testid="receive_message"]') && !!document.querySelector('[data-testid="flow_chat_guidance_page"]')`) {
		t.Fatal("新对话没有在当前标签内就绪")
	}
	for range 2 {
		if err := ensureDoubaoImageModeWithTimeout(sess, 3000); err != nil {
			t.Fatal(err)
		}
	}
	if !sess.EvaluateBool(`document.body.dataset.clicks === '1' && window.__tulaiWashPage.imageModeActive(document)`) {
		t.Fatal("未确认新输入区的图片生成技能或重复点击了入口")
	}
}

func TestDoubaoSendWaitsForComposerReflow(t *testing.T) {
	sess := newWashSessionFixture(t)
	sess.EnsureBase()
	// 多行文字输入后，按钮先亮起，约 100ms 后编辑器才展开。旧节点也可能被换掉。
	for _, replace := range []bool{false, true} {
		expr := `(async (replace) => {
			history.replaceState({}, '', '/chat/');
			document.body.innerHTML = '<div data-testid="chat_input">' +
				'<div id="editor" contenteditable="true"><p>冬日山谷</p><p>方向一</p></div>' +
				'<button data-testid="chat_input_send_button" style="position:absolute;left:40px;top:100px">发送</button></div>';
			window.__tulaiComposer = document.getElementById('editor');
			const initial = document.querySelector('button');
			const seen = [];
			setTimeout(() => {
				const button = replace ? initial.cloneNode(true) : initial;
				if (replace) initial.replaceWith(button);
				button.style.top = '255px';
			}, 100);
			window.tulaiClick = async button => {
				seen.push([button.isConnected, button.offsetTop]);
				history.pushState({}, '', '/chat/123');
				return true;
			};
			const result = JSON.parse(await window.tulaiSendPrompt());
			return {sent:result.sent,seen};
		})(` + fmt.Sprint(replace) + `)`
		out, err := sess.EvaluateAsync(expr)
		if err != nil {
			t.Fatal(err)
		}
		if out != `{"sent":true,"seen":[[true,255]]}` {
			t.Fatalf("replace=%v: 应在排版稳定后只点击一次当前按钮，实际 %s", replace, out)
		}
	}
	out, err := sess.EvaluateAsync(`(async () => {
		let clicks = 0;
		window.tulaiClick = async () => { clicks++; history.pushState({}, '', '/chat/456'); };
		setTimeout(() => { window.__tulaiComposer.innerText = '用户另写的主题'; }, 50);
		const result = JSON.parse(await window.tulaiSendPrompt());
		return {attempted:result.attempted,clicks};
	})()`)
	if err != nil || out != `{"attempted":false,"clicks":0}` {
		t.Fatalf("等待期间草稿改变应立即停止，实际 %s, %v", out, err)
	}
}

func TestDoubaoSetOutputRatioPopoverFixture(t *testing.T) {
	client := newFixtureClient(t)
	html := `<!doctype html><html><head><meta charset="utf-8"><style>
[data-testid="chat_input"] { padding: 12px; width: 640px; }
textarea { width: 580px; height: 48px; }
.trigger { display: inline-flex; align-items: center; padding: 4px 10px; height: 32px; cursor: pointer; }
[data-radix-popper-content-wrapper] { position: fixed; left: 40px; top: 100px; width: 380px; }
[role="dialog"] { width: 380px; background: #fff; padding: 12px; border: 1px solid #eee; }
.grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.card { width: 80px; height: 64px; display: flex; flex-direction: column; align-items: center; justify-content: center; cursor: pointer; }
[role="dialog"][data-state="closed"] { opacity: 0.3; pointer-events: none; }
</style></head><body>
<div data-testid="chat_input">
  <textarea data-testid="chat_input_input" placeholder="描述你想要的图片"></textarea>
  <div data-testid="skill_input_exit_button">图像生成</div>
  <div id="ratio-trigger" class="trigger" aria-haspopup="dialog" data-state="closed">自动比例</div>
</div>
<script>
const ratios = ['自动', '9:16', '2:3', '3:4', '1:1', '4:3', '3:2', '16:9'];
const trig = document.getElementById('ratio-trigger');
let pop = null;
let closeTimer = null;

function removePop() {
  if (closeTimer) { clearTimeout(closeTimer); closeTimer = null; }
  if (pop && pop.parentNode) pop.parentNode.removeChild(pop);
  pop = null;
  trig.setAttribute('data-state', 'closed');
}

function closePopAnimated() {
  if (!pop) return;
  const dlg = pop.querySelector('[role="dialog"]');
  if (dlg) dlg.setAttribute('data-state', 'closed');
  trig.setAttribute('data-state', 'closed');
  if (closeTimer) clearTimeout(closeTimer);
  closeTimer = setTimeout(removePop, 220);
}

function openPop() {
  removePop();
  trig.setAttribute('data-state', 'open');
  pop = document.createElement('div');
  pop.setAttribute('data-radix-popper-content-wrapper', '');
  const dlg = document.createElement('div');
  dlg.setAttribute('role', 'dialog');
  dlg.setAttribute('data-slot', 'popover-content');
  dlg.setAttribute('data-state', 'open');
  const title = document.createElement('div');
  title.textContent = '比例';
  dlg.appendChild(title);
  const grid = document.createElement('div');
  grid.className = 'grid';
  ratios.forEach(r => {
    const card = document.createElement('div');
    card.className = 'card';
    const label = document.createElement('span');
    label.textContent = r;
    card.appendChild(label);
    card.addEventListener('click', () => {
      if (dlg.getAttribute('data-state') === 'closed') return;
      trig.textContent = r === '自动' ? '自动比例' : r;
      closePopAnimated();
    });
    grid.appendChild(card);
  });
  dlg.appendChild(grid);
  pop.appendChild(dlg);
  document.body.appendChild(pop);
}

trig.addEventListener('click', () => {
  const dlg = pop && pop.querySelector('[role="dialog"]');
  if (dlg && dlg.getAttribute('data-state') === 'open') {
    closePopAnimated();
  } else {
    openPop();
  }
});

document.addEventListener('keydown', (e) => {
  const dlg = pop && pop.querySelector('[role="dialog"]');
  if (e.key === 'Escape' && dlg && dlg.getAttribute('data-state') === 'open') {
    closePopAnimated();
  }
});
</script></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	sess := openFixture(t, client, srv.URL+"/", "", "")
	defer sess.Close()
	db := Doubao{}

	if ok, why := db.SetOutputRatio(sess, "自动"); !ok || why != "" {
		t.Fatalf("already 自动 failed: ok=%v why=%q", ok, why)
	}
	for _, want := range []string{"9:16", "2:3", "3:4", "1:1", "4:3", "3:2", "16:9", "自动"} {
		if ok, why := db.SetOutputRatio(sess, want); !ok {
			t.Fatalf("SetOutputRatio(%q) on 2x4 popover failed: %q", want, why)
		}
		got, _ := sess.Evaluate(`document.getElementById('ratio-trigger').textContent`)
		expected := want
		if want == "自动" {
			expected = "自动比例"
		}
		if strings.Trim(got, `"`) != expected {
			t.Fatalf("after SetOutputRatio(%q), trigger=%s want %q", want, got, expected)
		}
	}
	if ok, why := db.SetOutputRatio(sess, "5:4"); ok || !strings.Contains(why, "5:4") {
		t.Fatalf("missing ratio 5:4: ok=%v why=%q", ok, why)
	}
	if sess.EvaluateBool(`!!document.querySelector('[role="dialog"][data-state="open"]')`) {
		t.Fatal("popover remained open after missing ratio error")
	}
}

func TestDoubaoSetOutputRatioImageParamsPanelFixture(t *testing.T) {
	sess, err := newFixtureIsolatedSession(newFixtureClient(t), "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	// 新版「图片生成」输入区有四个候选按钮。比例与模型、清晰度共用入口，
	// 选择后会重绘入口，面板仍保持打开，直到按 Escape。
	if _, err := sess.Evaluate(`(() => {
		document.body.innerHTML = '<div data-testid="chat_input">' +
		  '<div data-testid="chat_input_input"><textarea></textarea></div>' +
		  '<div data-testid="skill_input_exit_button" hidden>图片生成</div>' +
		  '<div data-testid="skill_input_exit_button">图片生成</div>' +
		  '<button data-testid="upload_file_button">上传</button><button>工具</button>' +
		  '<button id="params" aria-haspopup="menu" data-input-engine-action-source="actionbar" ' +
		  'data-input-engine-actionbar-render-entry-key="image-generation-params-panel" ' +
		  'data-creation-params-panel-id=":r3:"><span>图片模型 · 自动比例 · 2K</span></button>' +
		  '<button data-testid="chat_input_send_button">发送</button></div>' +
		  '<div role="menu" data-creation-params-panel-id=":r3:" hidden>' +
		  '<section><div>模型</div><button>自动</button><button>图片模型</button></section>' +
		  '<section id="ratios"><div>比例</div><button>自动</button><button><span>9:16</span></button>' +
		  '<button>1:1</button><button>16:9</button></section>' +
		  '<section><div>清晰度</div><button>1K</button><button>2K</button></section></div>';
		const menu = document.querySelector('[role="menu"]');
		const root = document.body;
		root.dataset.opens = 0;
		root.dataset.changes = 0;
		document.addEventListener('click', event => {
			const btn = event.target.closest('button');
			if (!btn) return;
			if (btn.id === 'params') {
				menu.hidden = !menu.hidden;
				if (!menu.hidden) root.dataset.opens++;
			} else if (btn.closest('#ratios')) {
				root.dataset.changes++;
				setTimeout(() => {
					const old = document.getElementById('params');
					const next = old.cloneNode(true);
					next.querySelector('span').textContent = '图片模型 · ' + btn.innerText + ' · 2K';
					old.replaceWith(next);
				}, 60);
			} else {
				root.dataset.unexpected = btn.innerText;
			}
		});
		document.addEventListener('keydown', e => { if (e.key === 'Escape') menu.hidden = true });
	})()`); err != nil {
		t.Fatal(err)
	}
	db := Doubao{}
	if err := db.EnsureImageMode(sess); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"9:16", "9:16", "自动"} {
		if ok, why := db.SetOutputRatio(sess, want); !ok {
			t.Fatalf("设置图片参数面板比例 %s 失败: %s", want, why)
		}
		if got, err := sess.Evaluate(`document.getElementById('params').innerText`); err != nil || strings.Trim(got, `"`) != "图片模型 · "+want+" · 2K" {
			t.Fatalf("设置 %s 后的面板标签为 %s, err=%v", want, got, err)
		}
		if !sess.EvaluateBool(`document.querySelector('[role="menu"]').hidden`) {
			t.Fatal("设置完成后图片参数面板未关闭")
		}
	}
	if !sess.EvaluateBool(`document.body.dataset.opens === '2' && document.body.dataset.changes === '2' && !document.body.dataset.unexpected`) {
		got, _ := sess.Evaluate(`document.body.dataset`)
		t.Fatalf("重复设置或误点了比例以外的按钮: %s", got)
	}
}

func openFixture(t *testing.T, client *cdp.Client, url, hook, composer string) *cdp.Session {
	t.Helper()
	sess, err := newFixtureIsolatedSession(client, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Evaluate(hook); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Evaluate(composer); err != nil {
		t.Fatal(err)
	}
	return sess
}

func readLive(t *testing.T, sess *cdp.Session, expr string) liveShot {
	t.Helper()
	out, err := sess.Evaluate(expr)
	if err != nil {
		t.Fatal(err)
	}
	var live liveShot
	if err := cdp.ParseJSValue(out, &live); err != nil {
		t.Fatalf("解析检测结果: %v\n%s", err, out)
	}
	return live
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

var (
	scriptTag = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	linkTag   = regexp.MustCompile(`(?is)<link\b[^>]*>`)
)

// Recorded pages must not load live provider assets during local tests.
const fixtureCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data: blob:"

func staticFixture(html string) string {
	html = scriptTag.ReplaceAllString(html, "")
	return linkTag.ReplaceAllString(html, "")
}
