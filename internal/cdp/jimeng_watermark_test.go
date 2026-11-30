package cdp

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestJimengSignHeader(t *testing.T) {
	wantSum := md5.Sum([]byte("9e2c|ettings|7|8.4.0|1700000000||11ac"))
	wantHex := hex.EncodeToString(wantSum[:])

	for _, path := range []string{jimengWatermarkGetPath, jimengWatermarkUpdatePath} {
		got := jimengSignHeader(path, jimengPF, jimengAppVR, "", 1700000000)
		if got != wantHex {
			t.Fatalf("jimengSignHeader(%q) = %q, want %q", path, got, wantHex)
		}
	}

	shortWant := md5.Sum([]byte("9e2c|/ab|7|8.4.0|1700000000|did1|11ac"))
	if got := jimengSignHeader("/ab", "7", "8.4.0", "did1", 1700000000); got != hex.EncodeToString(shortWant[:]) {
		t.Fatalf("short path sign mismatch: got %q", got)
	}
}

func TestJimengEnsureWatermarkScript(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	fixedTime := time.Unix(1700000000, 0)
	argsFalse := buildJimengWatermarkArgs(false, fixedTime)
	argsTrue := buildJimengWatermarkArgs(true, fixedTime)
	srcJSON, err := json.Marshal(jimengEnsureWatermarkJS)
	if err != nil {
		t.Fatal(err)
	}
	argsFalseJSON, err := json.Marshal(argsFalse)
	if err != nil {
		t.Fatal(err)
	}
	argsTrueJSON, err := json.Marshal(argsTrue)
	if err != nil {
		t.Fatal(err)
	}

	harness := `
const assert = require('assert');
const vm = require('vm');

const fnSrc = ` + string(srcJSON) + `;
const baseFalse = ` + string(argsFalseJSON) + `;
const baseTrue = ` + string(argsTrueJSON) + `;

function createEnv(opts) {
  const o = opts || {};
  const storageMap = Object.assign({}, o.storage || {});
  const calls = [];
  const win = Object.assign({}, o.windowInit || {});
  win.window = win;
  const ctx = {
    window: win,
    globalThis: win,
    Date,
    setTimeout,
    clearTimeout,
    AbortController: global.AbortController,
    location: { hostname: o.hostname || 'jimeng.jianying.com' },
    localStorage: {
      getItem: (k) => (k in storageMap ? storageMap[k] : null),
      setItem: (k, v) => { storageMap[k] = String(v); },
    },
    fetch: async (url, init) => {
      const rec = {
        url,
        method: init && init.method,
        credentials: init && init.credentials,
        headers: Object.assign({}, (init && init.headers) || {}),
        body: init && init.body ? JSON.parse(init.body) : null,
      };
      calls.push(rec);
      const handler = o.handlers && o.handlers[url];
      if (!handler) return { ok: false, status: 404, json: async () => null };
      const resp = typeof handler === 'function' ? handler(rec, calls) : handler;
      return {
        ok: resp.ok !== false,
        status: resp.status || (resp.ok === false ? 500 : 200),
        json: async () => resp.body,
      };
    },
  };
  return {
    ctx,
    win,
    storageMap,
    calls,
    run: async (cfg) => {
      const expr = fnSrc + '(' + JSON.stringify(cfg) + ')';
      return JSON.parse(JSON.stringify(await vm.runInNewContext(expr, ctx)));
    },
  };
}

(async () => {
  // 1. Wrong hosts must skip with 0 fetches
  for (const host of ['www.doubao.com', '127.0.0.1']) {
    const env = createEnv({ hostname: host });
    const res = await env.run(baseFalse);
    assert.strictEqual(res.skipped, true, host + ' should be skipped');
    assert.strictEqual(res.ok, false);
    assert.strictEqual(env.calls.length, 0, host + ' should make 0 fetches');
  }

  // 2. Enables close_watermark when false and sends exact signed headers/body
  {
    const env = createEnv({
      handlers: {
        [baseFalse.getPath]: { body: { ret: '0', data: { user_custom_settings: { close_watermark: false } } } },
        [baseFalse.updatePath]: { body: { ret: '0', data: {} } },
      },
    });
    const res = await env.run(baseFalse);
    assert.deepStrictEqual(res, { ok: true, alreadyEnabled: false, updated: true, skipped: false, error: '' });
    assert.strictEqual(env.calls.length, 2);
    assert.strictEqual(env.calls[0].url, '/mweb/v1/get_settings');
    assert.strictEqual(env.calls[0].credentials, 'include');
    assert.strictEqual(env.calls[0].headers.appid, baseFalse.appId);
    assert.strictEqual(env.calls[0].headers.pf, baseFalse.pf);
    assert.strictEqual(env.calls[0].headers.appvr, baseFalse.appvr);
    assert.strictEqual(env.calls[0].headers['sign-ver'], '1');
    assert.strictEqual(env.calls[0].headers['device-time'], String(baseFalse.deviceTime));
    assert.strictEqual(env.calls[0].headers.sign, baseFalse.getSign);
    assert.deepStrictEqual(env.calls[0].body, {});

    assert.strictEqual(env.calls[1].url, '/mweb/v1/update_settings');
    assert.strictEqual(env.calls[1].headers.sign, baseFalse.updateSign);
    assert.deepStrictEqual(env.calls[1].body, {
      custom_settings: { close_watermark: true, close_watermark_popup_tip: true },
    });
    assert.strictEqual(env.win.__tulaiJimengWatermarkClosed, true);
    assert.deepStrictEqual(JSON.parse(env.storageMap.WATERMARK_SETTING), {
      closeWatermark: true,
      closeWatermarkPopupTip: true,
    });

    // 4. Second force:false call on same window short-circuits with 0 fetches
    const second = await env.run(baseFalse);
    assert.deepStrictEqual(second, { ok: true, alreadyEnabled: true, updated: false, skipped: true, error: '' });
    assert.strictEqual(env.calls.length, 2);
  }

  // 3. Enables when user_custom_settings is empty {}
  {
    const env = createEnv({
      handlers: {
        [baseFalse.getPath]: { body: { ret: '0', data: { user_custom_settings: {} } } },
        [baseFalse.updatePath]: { body: { ret: '0', data: {} } },
      },
    });
    const res = await env.run(baseFalse);
    assert.strictEqual(res.ok, true);
    assert.strictEqual(res.updated, true);
    assert.strictEqual(env.calls.length, 2);
  }

  // 5. force:true rechecks get_settings when already enabled (no update_settings call)
  {
    const env = createEnv({
      windowInit: { __tulaiJimengWatermarkClosed: false },
      handlers: {
        [baseTrue.getPath]: { body: { ret: '0', data: { user_custom_settings: { close_watermark: true } } } },
        [baseTrue.updatePath]: { body: { ret: '0', data: {} } },
      },
    });
    const res = await env.run(baseTrue);
    assert.deepStrictEqual(res, { ok: true, alreadyEnabled: true, updated: false, skipped: false, error: '' });
    assert.strictEqual(env.calls.length, 1);
    assert.strictEqual(env.calls[0].url, '/mweb/v1/get_settings');
    assert.deepStrictEqual(JSON.parse(env.storageMap.WATERMARK_SETTING), {
      closeWatermark: true,
      closeWatermarkPopupTip: true,
    });
  }

  // 6. get_settings non-0 ret must not call update_settings and sets retry cooldown
  {
    const env = createEnv({
      handlers: {
        [baseFalse.getPath]: { body: { ret: '1001', errmsg: 'not login' } },
        [baseFalse.updatePath]: { body: { ret: '0', data: {} } },
      },
    });
    const res = await env.run(baseFalse);
    assert.strictEqual(res.ok, false);
    assert.strictEqual(res.error, 'get_settings_failed');
    assert.strictEqual(env.calls.length, 1);

    const retry = await env.run(baseFalse);
    assert.strictEqual(retry.ok, false);
    assert.strictEqual(retry.skipped, true);
    assert.strictEqual(retry.error, 'cooldown');
    assert.strictEqual(env.calls.length, 1);
  }

  // 7. update_settings non-0 ret does not set localStorage or closed cache
  {
    const env = createEnv({
      handlers: {
        [baseFalse.getPath]: { body: { ret: '0', data: { user_custom_settings: { close_watermark: false } } } },
        [baseFalse.updatePath]: { body: { ret: '10001', errmsg: 'vip required' } },
      },
    });
    const res = await env.run(baseFalse);
    assert.deepStrictEqual(res, { ok: false, alreadyEnabled: false, updated: false, skipped: false, error: 'update_settings_failed' });
    assert.strictEqual(env.calls.length, 2);
    assert.strictEqual(env.win.__tulaiJimengWatermarkClosed, undefined);
    assert.strictEqual(env.storageMap.WATERMARK_SETTING, undefined);
  }
})().catch((e) => { console.error(e); process.exit(1); });
`

	harnessPath := filepath.Join(t.TempDir(), "jimeng_watermark_harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(nodeBin, harnessPath).CombinedOutput(); err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}
}
