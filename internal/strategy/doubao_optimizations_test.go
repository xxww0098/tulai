package strategy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	extbundle "github.com/xxww0098/tulai/extension"
)

func TestResultQuotaFaultRequiresCurrentEmptyDoubaoReply(t *testing.T) {
	reply := liveShot{Reason: "quota-reply", Replies: 1}
	for _, tc := range []struct {
		name     string
		platform string
		live     liveShot
		seen     int
		want     error
	}{
		{"本轮明确拒绝", "豆包", reply, 0, ErrDoubaoQuotaRejected},
		{"仅账号提示", "豆包", liveShot{}, 0, ErrAccountQuota},
		{"已出现结果", "豆包", reply, 1, nil},
		{"正在生成", "豆包", liveShot{Busy: true}, 0, nil},
		{"还有图格", "豆包", liveShot{Pending: true}, 0, nil},
		{"当前有图", "豆包", liveShot{Images: []Result{{URL: "a.png"}}}, 0, nil},
		{"其他平台", "千问", reply, 0, ErrAccountQuota},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resultQuotaFault(tc.platform, true, tc.live, tc.seen); got != tc.want {
				t.Fatalf("quota = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHookSyncsWindowDoubaoTurnAndComposerDetectsTurnFaults(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	// 在 Node vm 中真实执行 hook.js + refuse.js + composer.js，验证 __tulaiDoubaoTurn 同步与复用回合额度/审核识别。
	script := `
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');
const hookJS = fs.readFileSync(process.argv[2], 'utf8');
const refuseJS = fs.readFileSync(process.argv[3], 'utf8');
const composerJS = fs.readFileSync(process.argv[4], 'utf8');

let replyText = '';
const ctx = vm.createContext({
  location: { hostname: 'www.doubao.com', href: 'https://www.doubao.com/chat/reuse-1' },
  URL,
  setTimeout,
  clearTimeout,
  XMLHttpRequest: class { open() {} send() {} },
  MutationObserver: class { observe() {} },
  document: {
    readyState: 'complete',
    body: { innerText: '' },
    images: [],
    addEventListener() {},
    querySelectorAll() { return []; },
  },
  __tulaiWashPage: {
    mark(doc, prompt) { return { prompt, turnId: 42 }; },
    newAssistants() { return []; },
    revealResults() {},
    assistantText(doc, turn) { return turn && turn.turnId === 42 ? replyText : ''; },
  },
});
ctx.window = ctx;
ctx.globalThis = ctx;
vm.runInContext(hookJS, ctx);
vm.runInContext(refuseJS, ctx);
vm.runInContext(composerJS, ctx);

ctx.__tulaiMarkTask();
assert.strictEqual(ctx.__tulaiDoubaoTurn, null, 'MarkTask 必须重置 window.__tulaiDoubaoTurn');
assert.strictEqual(ctx.__tulaiMarkDoubaoTurn('把主体高清重绘'), true);
assert.ok(ctx.__tulaiDoubaoTurn && ctx.__tulaiDoubaoTurn.turnId === 42, 'MarkDoubaoTurn 必须同步赋值 window.__tulaiDoubaoTurn');

replyText = '今日图片生成免费次数已用完，请明天再试。';
let state = ctx.tulaiPageState();
assert.strictEqual(state.quota, true, '复用回合的额度耗尽回复必须被 tulaiPageState 识别');

replyText = '内容不符合相关规范，暂时无法为你生成图片。';
state = ctx.tulaiPageState();
assert.ok(state.moderation && state.moderation.length > 0, '复用回合的审核拒绝回复必须被 tulaiPageState 识别');

ctx.__tulaiMarkTask();
assert.strictEqual(ctx.__tulaiDoubaoTurn, null, '下一轮 MarkTask 必须清掉上一轮的 window.__tulaiDoubaoTurn');
console.log('doubao turn state ok');
`
	dir := t.TempDir()
	hookPath := filepath.Join(dir, "hook.js")
	refusePath := filepath.Join(dir, "refuse.js")
	composerPath := filepath.Join(dir, "composer.js")
	harnessPath := filepath.Join(dir, "doubao_turn_harness.cjs")
	for _, f := range []struct {
		path string
		body string
	}{
		{hookPath, hookJS},
		{refusePath, extbundle.RefuseJS()},
		{composerPath, composerJS},
		{harnessPath, script},
	} {
		if err := os.WriteFile(f.path, []byte(f.body), 0o600); err != nil {
			t.Fatalf("write %s: %v", filepath.Base(f.path), err)
		}
	}
	out, err := exec.Command("node", harnessPath, hookPath, refusePath, composerPath).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "doubao turn state ok") {
		t.Fatalf("node verification failed: err=%v out=%s", err, string(out))
	}
}

func TestFreshLandedAcceptsSPAChatTransition(t *testing.T) {
	if !freshLanded("spa", "old-id", chatReady{Ready: true, ID: "", Node: "n1"}) {
		t.Fatal("SPA fresh transition to empty chat id should be accepted")
	}
	if freshLanded("spa", "old-id", chatReady{Ready: false, ID: "old-id", Node: "n1"}) {
		t.Fatal("unready SPA state must not be accepted")
	}
}

func TestComposerCleanRemovesFullTenImageWashBatch(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');
const composerJS = fs.readFileSync(process.argv[2], 'utf8');

let clicks = 0;
const dels = Array.from({ length: 10 }, (_, i) => ({ id: 'del-' + i }));
const comp = {
  tagName: 'TEXTAREA',
  offsetParent: {},
  clientWidth: 200,
  clientHeight: 40,
  disabled: false,
  parentElement: null,
  getAttribute() { return ''; },
};
const scope = {
  tagName: 'DIV',
  hasAttribute(name) { return name === 'data-chat-input-body'; },
  querySelectorAll() { return dels; },
  parentElement: null,
};
comp.parentElement = scope;

const ctx = vm.createContext({
  setTimeout,
  clearTimeout,
  getComputedStyle() { return { visibility: 'visible', display: 'block' }; },
  tulaiClick(el) { clicks++; return Promise.resolve(true); },
  document: {
    body: {},
    documentElement: {},
    querySelectorAll(sel) { return sel.includes('chat_input_input') ? [comp] : []; },
  },
});
ctx.window = ctx;
ctx.globalThis = ctx;
vm.runInContext(composerJS, ctx);

ctx.tulaiCleanComposer().then((ok) => {
  assert.strictEqual(ok, true);
  assert.strictEqual(clicks, 10, 'tulaiCleanComposer 必须清理满批 10 张附件，实际清理 ' + clicks);
  console.log('clean 10 ok');
}).catch((err) => { console.error(err); process.exit(1); });
`
	dir := t.TempDir()
	composerPath := filepath.Join(dir, "composer.js")
	harnessPath := filepath.Join(dir, "composer_clean_harness.cjs")
	if err := os.WriteFile(composerPath, []byte(composerJS), 0o600); err != nil {
		t.Fatalf("write composer.js: %v", err)
	}
	if err := os.WriteFile(harnessPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write harness: %v", err)
	}
	out, err := exec.Command("node", harnessPath, composerPath).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "clean 10 ok") {
		t.Fatalf("node verification failed: err=%v out=%s", err, string(out))
	}
}

func TestHookAndRawPreserveNativeToStringAcrossLoadOrders(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	rawJS, err := os.ReadFile(filepath.Join("..", "..", "extension", "doubao", "raw.js"))
	if err != nil {
		t.Fatalf("read raw.js: %v", err)
	}
	script := `
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');
const hookJS = fs.readFileSync(process.argv[2], 'utf8');
const rawJS = fs.readFileSync(process.argv[3], 'utf8');

for (const [first, second, label] of [[rawJS, hookJS, 'raw->hook'], [hookJS, rawJS, 'hook->raw']]) {
  const ctx = vm.createContext({
    URL,
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init && init.detail; } },
    location: { hostname: 'www.doubao.com', href: 'https://www.doubao.com/chat/' },
    setTimeout,
    clearTimeout,
    fetch: function fetch() { return Promise.resolve({ headers: { get: () => '' } }); },
    XMLHttpRequest: class { open() {} send() {} },
    Response: class { json() { return Promise.resolve({}); } },
    MutationObserver: class { observe() {} },
    document: {
      readyState: 'complete',
      body: { innerText: '' },
      images: [],
      addEventListener() {},
      dispatchEvent() { return true; },
      querySelectorAll() { return []; },
    },
  });
  ctx.window = ctx;
  ctx.globalThis = ctx;

  const before = vm.runInContext('({ fetch: Function.prototype.toString.call(window.fetch), open: Function.prototype.toString.call(XMLHttpRequest.prototype.open), send: Function.prototype.toString.call(XMLHttpRequest.prototype.send), parse: Function.prototype.toString.call(JSON.parse), respJson: Function.prototype.toString.call(Response.prototype.json), toStrSelf: Function.prototype.toString.call(Function.prototype.toString) })', ctx);

  vm.runInContext(first, ctx);
  vm.runInContext(second, ctx);

  const after = vm.runInContext('({ fetch: Function.prototype.toString.call(window.fetch), open: Function.prototype.toString.call(XMLHttpRequest.prototype.open), send: Function.prototype.toString.call(XMLHttpRequest.prototype.send), parse: Function.prototype.toString.call(JSON.parse), respJson: Function.prototype.toString.call(Response.prototype.json), toStrSelf: Function.prototype.toString.call(Function.prototype.toString) })', ctx);
  assert.deepStrictEqual(after, before, label + ': Function.prototype.toString mismatch');
  assert.strictEqual(
    vm.runInContext('(() => { try { Function.prototype.toString.call(null); return ""; } catch (e) { return e.name; } })()', ctx),
    'TypeError',
    label + ': non-function thisArg should still throw TypeError'
  );
}
console.log('hook stealth toString ok');
`
	dir := t.TempDir()
	hookPath := filepath.Join(dir, "hook.js")
	rawPath := filepath.Join(dir, "raw.js")
	harnessPath := filepath.Join(dir, "hook_stealth_harness.cjs")
	for _, f := range []struct {
		path string
		body []byte
	}{
		{hookPath, []byte(hookJS)},
		{rawPath, rawJS},
		{harnessPath, []byte(script)},
	} {
		if err := os.WriteFile(f.path, f.body, 0o600); err != nil {
			t.Fatalf("write %s: %v", filepath.Base(f.path), err)
		}
	}
	out, err := exec.Command("node", harnessPath, hookPath, rawPath).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "hook stealth toString ok") {
		t.Fatalf("node verification failed: err=%v out=%s", err, string(out))
	}
}
