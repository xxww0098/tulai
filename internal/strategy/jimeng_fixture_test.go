package strategy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJimengDOMScripts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, filepath.Join("js", "jimeng_dom_test.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("jimeng_dom_test.js: %v\n%s", err, out)
	}
}

const jimengFixtureHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>即梦 Mock 生成页</title>
<style>
  body { font-family: sans-serif; margin: 20px; background: #fff; color: #111; }
  [data-testid="dreamina.generator"] {
    position: relative;
    width: 820px;
    padding: 12px;
    border: 1px solid #ddd;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .prompt-editor-sizer-abc { position: absolute; left: -9999px; width: 600px; height: 40px; }
  [role="textbox"][aria-label="提示词"]:not(.sizer-box) {
    min-width: 560px;
    min-height: 52px;
    padding: 8px;
    border: 1px solid #bbb;
    outline: none;
  }
  .toolbar-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  [role="combobox"], .toolbar-btn {
    display: inline-flex;
    align-items: center;
    padding: 6px 12px;
    min-height: 32px;
    border: 1px solid #ccc;
    border-radius: 6px;
    background: #f8f8f8;
    cursor: pointer;
  }
  [data-content-generator-references="true"] {
    display: flex;
    gap: 8px;
    min-height: 56px;
    align-items: center;
  }
  .reference-item-se7IKP {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 56px;
    min-height: 56px;
  }
  .reference-upload-Jp_yFQ {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 56px;
    height: 56px;
    border: 1px dashed #999;
    cursor: pointer;
  }
  .reference-item-se7IKP img { width: 48px; height: 48px; object-fit: cover; display: block; }
  button[data-testid="dreamina.generator.submit"] {
    width: 84px;
    height: 36px;
    background: #111;
    color: #fff;
    border: none;
    border-radius: 6px;
    cursor: pointer;
  }
  .lv-select-popup, .lv-popover-inner-content {
    position: fixed;
    left: 40px;
    top: 260px;
    background: #fff;
    border: 1px solid #ccc;
    padding: 10px;
    z-index: 900;
    min-width: 240px;
  }
  .lv-select-popup ul { list-style: none; margin: 0; padding: 0; }
  .lv-select-popup li { padding: 6px 10px; cursor: pointer; }
  .lv-modal-wrapper {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.45);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }
  .lv-modal {
    width: 420px;
    min-height: 180px;
    background: #fff;
    padding: 20px;
    border-radius: 10px;
    position: relative;
  }
  .lv-modal-close-icon {
    position: absolute;
    right: 12px;
    top: 12px;
    width: 24px;
    height: 24px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  #results { margin-top: 24px; min-height: 220px; }
  .loading-container-e2e { width: 180px; height: 180px; border: 1px solid #ddd; display: flex; align-items: center; justify-content: center; }
  .image-card-container-x0UuDY img { width: 220px; height: 220px; display: block; }
  .prompt-tooltip-content-ref img { width: 64px; height: 64px; display: block; }
</style>
</head>
<body>
<div id="results"></div>
<div data-testid="dreamina.generator">
  <div class="prompt-editor-sizer-abc" aria-hidden="true" data-generator-preview-ignore="true">
    <div class="sizer-box" role="textbox" aria-label="提示词" contenteditable="true"></div>
  </div>
  <div data-content-generator-references="true">
    <div class="reference-item-se7IKP" data-index="0">
      <div class="reference-upload-Jp_yFQ" role="button" aria-label="上传参考" aria-busy="false">
        <span>+</span>
      </div>
    </div>
  </div>
  <div id="prompt-box" role="textbox" aria-label="提示词" contenteditable="true"></div>
  <div class="toolbar-row">
    <div id="mode-box" role="combobox" aria-label="创作类型">Agent 模式</div>
    <div id="model-box" role="combobox" aria-label="模型" style="display:none">Seedream 5.5</div>
    <button id="ratio-btn" type="button" class="toolbar-btn" style="display:none">1:1 · 1.5K</button>
    <button id="count-btn" type="button" class="toolbar-btn" aria-label="选择生成数量，当前 4张" style="display:none">4张</button>
    <button id="submit-btn" type="button" data-testid="dreamina.generator.submit" data-generator-submit-available="true">生成</button>
  </div>
</div>
<script>
(function () {
  var params = new URLSearchParams(location.search);
  var domOnly = params.get('mode') === 'dom_only';

  // Ensure showOpenFilePicker is defined so tests prove composer.js bypasses it cleanly.
  window.__openFilePickerCalled = false;
  window.showOpenFilePicker = async function () {
    window.__openFilePickerCalled = true;
    throw new DOMException('Intercepted by CDP file chooser', 'AbortError');
  };

  window.__showPromoModal = function (text) {
    var old = document.querySelector('.lv-modal-wrapper');
    if (old && old.parentNode) old.parentNode.removeChild(old);
    var wrap = document.createElement('div');
    wrap.className = 'lv-modal-wrapper';
    var modal = document.createElement('div');
    modal.className = 'lv-modal';
    var p = document.createElement('div');
    p.textContent = text || '不只是更划算，会员4.2折起 立即抢购';
    var closeSpan = document.createElement('span');
    closeSpan.className = 'lv-modal-close-icon';
    var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('aria-label', '关闭');
    svg.setAttribute('width', '16');
    svg.setAttribute('height', '16');
    closeSpan.appendChild(svg);
    closeSpan.addEventListener('click', function () {
      if (wrap.parentNode) wrap.parentNode.removeChild(wrap);
    });
    modal.appendChild(p);
    modal.appendChild(closeSpan);
    wrap.appendChild(modal);
    document.body.appendChild(wrap);
  };
  window.__showPromoModal('不只是更划算，会员4.2折起 立即抢购');

  var state = {
    mode: 'Agent 模式',
    model: 'Seedream 5.5',
    ratio: '1:1',
    res: '1.5K',
    count: 4
  };
  var activePopup = null;
  function closePopup() {
    if (activePopup && activePopup.parentNode) activePopup.parentNode.removeChild(activePopup);
    activePopup = null;
  }
  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') closePopup();
  });

  var modeBox = document.getElementById('mode-box');
  var modelBox = document.getElementById('model-box');
  var ratioBtn = document.getElementById('ratio-btn');
  var countBtn = document.getElementById('count-btn');
  var promptBox = document.getElementById('prompt-box');
  var submitBtn = document.getElementById('submit-btn');

  if (params.get('selector') === 'grouped') {
    var generator = promptBox.closest('[data-testid="dreamina.generator"]');
    generator.setAttribute('data-interactive', 'true');
    generator.insertAdjacentHTML('beforebegin', '<div data-testid="dreamina.generator" data-interactive="false"><button aria-label="模型">Seedream 5.5</button></div>');
    modelBox.outerHTML = '<button id="model-box" class="toolbar-btn" aria-label="模型" aria-expanded="false" style="display:none">Seedream 5.5</button>';
    modelBox = document.getElementById('model-box');
  }

  function syncToolbarVisibility() {
    var showImageControls = state.mode === '图片生成';
    modelBox.style.display = showImageControls ? 'inline-flex' : 'none';
    ratioBtn.style.display = showImageControls ? 'inline-flex' : 'none';
    countBtn.style.display = showImageControls ? 'inline-flex' : 'none';
  }
  function updateRatioLabel() {
    var ratioLabel = state.ratio === '智能' ? '智能比例' : state.ratio;
    ratioBtn.textContent = ratioLabel + ' · ' + state.res;
  }

  modeBox.addEventListener('click', function () {
    closePopup();
    var pop = document.createElement('div');
    pop.className = 'lv-select-popup';
    pop.setAttribute('role', 'listbox');
    var ul = document.createElement('ul');
    ['Agent 模式', '图片生成', '视频生成'].forEach(function (name) {
      var li = document.createElement('li');
      li.setAttribute('role', 'option');
      var span = document.createElement('span');
      span.className = 'option-label-x';
      span.textContent = name;
      li.appendChild(span);
      li.addEventListener('click', function () {
        state.mode = name;
        modeBox.textContent = name;
        closePopup();
        syncToolbarVisibility();
      });
      ul.appendChild(li);
    });
    pop.appendChild(ul);
    activePopup = pop;
    document.body.appendChild(pop);
  });

  modelBox.addEventListener('click', function () {
    closePopup();
    if (modelBox.tagName === 'BUTTON') {
      var panel = document.createElement('section');
      panel.id = ':rd:';
      panel.dataset.selectorPanel = 'true';
      panel.innerHTML = '<button data-selector-option="model" aria-label="Seedream 5.5 · 推荐">Seedream 5.5</button>' +
        '<button data-selector-option="group" data-selector-group="seed_image_group" aria-expanded="false">即梦 Seedream</button>';
      modelBox.setAttribute('aria-expanded', 'true');
      modelBox.setAttribute('aria-controls', panel.id);
      document.body.appendChild(panel);
      var group = panel.lastElementChild;
      group.onclick = function () {
        var sub = document.createElement('section');
        sub.id = panel.id + '-seed_image_group';
        sub.dataset.selectorSubmenu = 'seed_image_group';
        group.setAttribute('aria-expanded', 'true');
        group.setAttribute('aria-controls', sub.id);
        sub.innerHTML = '<button data-selector-option="model" aria-label="Seedream 4.7 · 2K～4K">Seedream 4.7</button>';
        sub.firstElementChild.onclick = function () {
          state.model = modelBox.textContent = 'Seedream 4.7';
          modelBox.setAttribute('aria-expanded', 'false');
          modelBox.removeAttribute('aria-controls');
          panel.remove();
          sub.remove();
        };
        document.body.appendChild(sub);
      };
      return;
    }
    var pop = document.createElement('div');
    pop.className = 'lv-select-popup';
    pop.setAttribute('role', 'listbox');
    var ul = document.createElement('ul');
    ['Seedream 5.5', 'Seedream 4.7', 'Seedream 4.0'].forEach(function (name) {
      var li = document.createElement('li');
      li.setAttribute('role', 'option');
      var main = document.createElement('div');
      main.className = 'option-main-wrap';
      var lbl = document.createElement('div');
      lbl.className = 'option-label-inner';
      lbl.textContent = name;
      main.appendChild(lbl);
      li.appendChild(main);
      li.addEventListener('click', function () {
        state.model = name;
        modelBox.textContent = name;
        closePopup();
      });
      ul.appendChild(li);
    });
    pop.appendChild(ul);
    activePopup = pop;
    document.body.appendChild(pop);
  });

  ratioBtn.addEventListener('click', function () {
    closePopup();
    var pop = document.createElement('div');
    pop.className = 'lv-popover-inner-content';
    var title = document.createElement('div');
    title.textContent = '画面比例 分辨率';
    pop.appendChild(title);
    ['智能', '1:1', '3:4', '16:9'].forEach(function (r) {
      var lbl = document.createElement('label');
      var inp = document.createElement('input');
      inp.type = 'radio';
      inp.name = 'ratio';
      inp.value = r;
      inp.checked = state.ratio === r;
      lbl.appendChild(inp);
      lbl.appendChild(document.createTextNode(r));
      lbl.addEventListener('click', function () {
        inp.checked = true;
        state.ratio = r;
        updateRatioLabel();
      });
      pop.appendChild(lbl);
    });
    ['1.5K', '2K', '4K'].forEach(function (res) {
      var lbl = document.createElement('label');
      var inp = document.createElement('input');
      inp.type = 'radio';
      inp.name = 'res';
      inp.value = res.toLowerCase();
      inp.checked = state.res.toLowerCase() === res.toLowerCase();
      lbl.appendChild(inp);
      lbl.appendChild(document.createTextNode(res));
      lbl.addEventListener('click', function () {
        inp.checked = true;
        state.res = res;
        updateRatioLabel();
      });
      pop.appendChild(lbl);
    });
    activePopup = pop;
    document.body.appendChild(pop);
  });

  countBtn.addEventListener('click', function () {
    closePopup();
    var pop = document.createElement('div');
    pop.className = 'lv-popover-inner-content';
    var title = document.createElement('div');
    title.textContent = '选择生成数量';
    pop.appendChild(title);
    [1, 2, 3, 4, 5, 6].forEach(function (n) {
      var lbl = document.createElement('label');
      var inp = document.createElement('input');
      inp.type = 'radio';
      inp.name = 'count';
      inp.value = String(n);
      inp.checked = state.count === n;
      lbl.appendChild(inp);
      lbl.appendChild(document.createTextNode(String(n)));
      lbl.addEventListener('click', function () {
        inp.checked = true;
        state.count = n;
        countBtn.setAttribute('aria-label', '选择生成数量，当前 ' + n + '张');
        countBtn.textContent = n + '张';
        closePopup();
      });
      pop.appendChild(lbl);
    });
    activePopup = pop;
    document.body.appendChild(pop);
  });

  var uploadBtn = document.querySelector('.reference-upload-Jp_yFQ');
  var refItem0 = document.querySelector('.reference-item-se7IKP');
  uploadBtn.addEventListener('click', function () {
    if (typeof window.showOpenFilePicker === 'function') {
      window.showOpenFilePicker();
      return;
    }
    var inp = document.getElementById('e2e-file-input');
    if (!inp) {
      inp = document.createElement('input');
      inp.id = 'e2e-file-input';
      inp.type = 'file';
      inp.multiple = true;
      inp.accept = 'image/*';
      inp.style.display = 'none';
      inp.addEventListener('change', function () {
        Array.from(inp.files).forEach(function (file) {
          var img = document.createElement('img');
          img.src = URL.createObjectURL(file);
          refItem0.appendChild(img);
        });
      });
      document.body.appendChild(inp);
    }
    inp.click();
  });

  function renderDOMResult(urls, promptText) {
    var results = document.getElementById('results');
    results.innerHTML = '';
    // Outer prompt-trigger wrapper intentionally contains "prompt-" substring (Jimeng live DOM).
    var promptTrigger = document.createElement('div');
    promptTrigger.className = 'loading-prompt-trigger-e2e prompt-trigger-e2e';
    var recPrompt = document.createElement('div');
    recPrompt.className = 'record-prompt-e2e';
    recPrompt.textContent = promptText;
    promptTrigger.appendChild(recPrompt);

    var tooltipRef = document.createElement('div');
    tooltipRef.className = 'prompt-tooltip-content-ref';
    var refNoise = document.createElement('img');
    refNoise.src = '/img/ref_noise.png';
    tooltipRef.appendChild(refNoise);
    promptTrigger.appendChild(tooltipRef);

    var recContainer = document.createElement('div');
    recContainer.className = 'image-record-container-zIhxEN';
    var recContent = document.createElement('div');
    recContent.className = 'image-record-content-wNUkhc';
    urls.forEach(function (u) {
      var card = document.createElement('div');
      card.className = 'image-card-container-x0UuDY';
      var img = document.createElement('img');
      img.loading = 'lazy';
      img.src = u;
      card.appendChild(img);
      recContent.appendChild(card);
    });
    recContainer.appendChild(recContent);
    promptTrigger.appendChild(recContainer);
    results.appendChild(promptTrigger);
  }

  submitBtn.addEventListener('click', function () {
    submitBtn.dataset.submits = String(Number(submitBtn.dataset.submits || 0) + 1);
    submitBtn.dataset.settings = [state.mode, state.model, state.ratio, state.res, state.count].join('|');
    var text = String(promptBox.innerText || promptBox.textContent || '').trim();
    if (!text) return;
    var results = document.getElementById('results');
    results.innerHTML = '<div class="loading-container-e2e">生成中</div>';

    if (domOnly) {
      setTimeout(function () {
        renderDOMResult([location.origin + '/img/clean_1.png'], text);
      }, 120);
      return;
    }

    // Mimic Axios/Jimeng XHR with babi_param containing "image" in query string!
    var xhrGen = new XMLHttpRequest();
    xhrGen.open('POST', '/mweb/v1/aigc_draft/generate?aid=513695&babi_param=%7B%22scenario%22%3A%22image_video_generation%22%7D');
    xhrGen.setRequestHeader('Content-Type', 'application/json; charset=utf-8');
    xhrGen.onload = function () {
      var xhrPoll1 = new XMLHttpRequest();
      xhrPoll1.open('POST', '/mweb/v1/get_history_by_ids?aid=513695&step=1');
      xhrPoll1.setRequestHeader('Content-Type', 'application/json');
      xhrPoll1.responseType = 'json';
      xhrPoll1.onload = function () {
        setTimeout(function () {
          var xhrPoll2 = new XMLHttpRequest();
          xhrPoll2.open('POST', '/mweb/v1/get_history_by_ids?aid=513695&step=2');
          xhrPoll2.setRequestHeader('Content-Type', 'application/json');
          xhrPoll2.responseType = 'json';
          xhrPoll2.onload = function () {
            renderDOMResult([location.origin + '/img/wm_1.png', location.origin + '/img/wm_2.png'], text);
          };
          xhrPoll2.send(JSON.stringify({ history_ids: ['hist-e2e-1'] }));
        }, 250);
      };
      xhrPoll1.send(JSON.stringify({ submit_ids: ['sub-e2e-1'] }));
    };
    xhrGen.send(JSON.stringify({ submit_id: 'sub-e2e-1' }));
  });
})();
</script>
</body>
</html>`

func newJimengMockServer(t *testing.T, wm1, wm2, clean1, clean2 []byte) (*httptest.Server, func() bool) {
	t.Helper()
	var mu sync.Mutex
	var sawBatchGetURL bool

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ai-tool/generate", "/ai-tool/generate/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, jimengFixtureHTML)

		case "/mweb/v1/aigc_draft/generate":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.ReadAll(r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ret": "0",
				"data": map[string]any{
					"fail_code": 0,
					"aigc_data": map[string]any{
						"history_record_id": "0",
						"submit_id":         "sub-e2e-1",
					},
				},
			})

		case "/mweb/v1/get_history_by_ids":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			rawReq, _ := io.ReadAll(r.Body)
			var reqBody struct {
				HistoryIDs []string `json:"history_ids"`
				SubmitIDs  []string `json:"submit_ids"`
				ImageInfo  struct {
					NeedTopLeftWatermark *bool `json:"need_aigc_top_left_watermark"`
				} `json:"image_info"`
			}
			_ = json.Unmarshal(rawReq, &reqBody)
			step := r.URL.Query().Get("step")
			if reqBody.ImageInfo.NeedTopLeftWatermark != nil && !*reqBody.ImageInfo.NeedTopLeftWatermark {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ret": "0",
					"data": map[string]any{
						"hist-e2e-1": map[string]any{
							"history_record_id": "hist-e2e-1",
							"is_batch_parent":   true,
							"status":            50,
							"child_history_list": []map[string]any{
								{
									"status": 50,
									"item_list": []map[string]any{
										{
											"common_attr": map[string]any{
												"id":            "item-1",
												"cover_url_map": map[string]any{"origin": srv.URL + "/img/clean_1.png"},
											},
											"image": map[string]any{
												"large_images": []map[string]any{{"image_uri": "uri-1", "image_url": srv.URL + "/img/clean_1.png", "width": 160, "height": 160}},
											},
										},
										{
											"common_attr": map[string]any{
												"id":            "item-2",
												"cover_url_map": map[string]any{"origin": srv.URL + "/img/clean_2.png"},
											},
											"image": map[string]any{
												"large_images": []map[string]any{{"image_uri": "uri-2", "image_url": srv.URL + "/img/clean_2.png", "width": 160, "height": 160}},
											},
										},
									},
								},
							},
						},
					},
				})
				return
			}
			if step == "1" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ret": "0",
					"data": map[string]any{
						"sub-e2e-1": map[string]any{
							"history_record_id": "hist-e2e-1",
							"submit_id":         "sub-e2e-1",
							"status":            20,
							"item_list":         []any{},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ret": "0",
				"data": map[string]any{
					"hist-e2e-1": map[string]any{
						"history_record_id": "hist-e2e-1",
						"is_batch_parent":   true,
						"status":            50,
						"item_list":         []any{},
						"child_history_list": []map[string]any{
							{
								"status": 50,
								"item_list": []map[string]any{
									{
										"common_attr": map[string]any{"id": "item-1", "cover_width": 160, "cover_height": 160},
										"image": map[string]any{
											"large_images": []map[string]any{{"image_uri": "uri-1", "image_url": srv.URL + "/img/wm_1.png~tplv-aigc_watermark.png"}},
										},
									},
									{
										"common_attr": map[string]any{"id": "item-2", "cover_width": 160, "cover_height": 160},
										"image": map[string]any{
											"large_images": []map[string]any{{"image_uri": "uri-2", "image_url": srv.URL + "/img/wm_2.png~tplv-aigc_watermark.png"}},
										},
									},
								},
							},
						},
					},
				},
			})

		case "/lv/v1/editor/image/batch_get_url":
			mu.Lock()
			sawBatchGetURL = true
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"BaseResp": map[string]any{"StatusCode": 0},
				"data": []map[string]any{
					{"uri": "uri-1", "full_url": srv.URL + "/img/clean_1.png"},
					{"uri": "uri-2", "full_url": srv.URL + "/img/clean_2.png"},
				},
			})

		case "/img/wm_1.png", "/img/wm_1.png~tplv-aigc_watermark.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(wm1)
		case "/img/wm_2.png", "/img/wm_2.png~tplv-aigc_watermark.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(wm2)
		case "/img/clean_1.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(clean1)
		case "/img/clean_2.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(clean2)
		case "/img/ref_noise.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(wm1)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return sawBatchGetURL
	}
}

func TestJimengImageGenE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式跳过")
	}
	client := newFixtureClient(t)
	wm1 := noisePNG(140)
	wm2 := noisePNG(150)
	clean1 := noisePNG(200)
	clean2 := noisePNG(210)
	srv, sawBatchGetURL := newJimengMockServer(t, wm1, wm2, clean1, clean2)
	defer srv.Close()

	sess, err := newFixtureIsolatedSession(client, srv.URL+"/ai-tool/generate/?type=image&selector=grouped")
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	sess.AppendNavigateScript(`window.__tulaiPageHost='jimeng.jianying.com';`)
	strat := &Jimeng{}
	if err := strat.InstallHook(sess); err != nil {
		t.Fatal(err)
	}
	if err := FreshChat(sess); err != nil {
		t.Fatalf("FreshChat: %v", err)
	}

	strat.SetImageCount(2)
	if ok, why := strat.SetOutputSize(sess, "智能", "2K"); !ok {
		t.Fatalf("SetOutputSize 失败: %s", why)
	}

	// Verify promo modal is dismissed again when covering the upload trigger, and showOpenFilePicker is bypassed.
	if _, err := sess.Evaluate(`window.__showPromoModal('会员4.2折起'); 1`); err != nil {
		t.Fatal(err)
	}
	src := makeSourcePNG(t)
	if err := strat.UploadFiles(sess, []string{src}); err != nil {
		t.Fatalf("UploadFiles 失败: %v", err)
	}
	if sess.EvaluateBool(`!!window.__openFilePickerCalled`) {
		t.Fatal("UploadFiles 不应触发被拦截的 window.showOpenFilePicker")
	}

	if err := strat.MarkTask(sess); err != nil {
		t.Fatal(err)
	}
	if err := strat.SendPrompt(sess, "保持主体构图重绘"); err != nil {
		t.Fatalf("SendPrompt 失败: %v", err)
	}

	results, err := strat.WaitForResult(sess, 20*time.Second)
	if err != nil {
		t.Fatalf("WaitForResult 失败: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("结果数量 = %d, want 2: %+v", len(results), results)
	}
	if !sess.EvaluateBool(`document.querySelector('#submit-btn').dataset.submits === '1' &&
		document.querySelector('#submit-btn').dataset.settings === '图片生成|Seedream 4.7|智能|2K|2'`) {
		t.Fatal("应按目标模型、比例、分辨率和张数只提交一次")
	}

	if !sawBatchGetURL() {
		t.Fatal("resolveCleanURLs 未触发 /lv/v1/editor/image/batch_get_url")
	}
	expectedClean := [][]byte{clean1, clean2}
	for i, res := range results {
		if res.Src != "net" {
			t.Fatalf("结果#%d 期望来自 XHR net 通道, got src=%q url=%q", i+1, res.Src, res.URL)
		}
		if !strings.Contains(res.RawURL, fmt.Sprintf("/img/clean_%d.png", i+1)) {
			t.Fatalf("结果#%d 未解析出 clean RawURL: url=%q rawUrl=%q", i+1, res.URL, res.RawURL)
		}
		gotBytes, err := strat.FetchRawResultBytes(sess, res.RawURL)
		if err != nil {
			t.Fatalf("FetchRawResultBytes #%d: %v", i+1, err)
		}
		if !bytes.Equal(gotBytes, expectedClean[i]) {
			t.Fatalf("FetchRawResultBytes #%d 字节与 clean_%d 不一致 (%d vs %d bytes)", i+1, i+1, len(gotBytes), len(expectedClean[i]))
		}
		if _, err := png.Decode(bytes.NewReader(gotBytes)); err != nil {
			t.Fatalf("PNG 解码 #%d: %v", i+1, err)
		}
	}
}

func TestJimengDOMFallbackE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式跳过")
	}
	client := newFixtureClient(t)
	domBytes := noisePNG(180)
	srv, _ := newJimengMockServer(t, domBytes, domBytes, domBytes, domBytes)
	defer srv.Close()

	sess, err := newFixtureIsolatedSession(client, srv.URL+"/ai-tool/generate/?type=image&mode=dom_only")
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	sess.AppendNavigateScript(`window.__tulaiPageHost='jimeng.jianying.com';`)
	strat := &Jimeng{}
	if err := strat.InstallHook(sess); err != nil {
		t.Fatal(err)
	}
	if err := FreshChat(sess); err != nil {
		t.Fatalf("FreshChat: %v", err)
	}

	strat.SetImageCount(1)
	if ok, why := strat.SetOutputSize(sess, "3:4", "4K"); !ok {
		t.Fatalf("SetOutputSize 失败: %s", why)
	}
	if err := strat.MarkTask(sess); err != nil {
		t.Fatal(err)
	}
	if err := strat.SendPrompt(sess, "极简电影感海报"); err != nil {
		t.Fatalf("SendPrompt 失败: %v", err)
	}

	results, err := strat.WaitForResult(sess, 20*time.Second)
	if err != nil {
		t.Fatalf("DOM 兜底 WaitForResult 失败: %v", err)
	}
	if len(results) != 1 || results[0].Src != "dom" {
		t.Fatalf("期望 1 条 dom 来源结果, got: %+v", results)
	}
	gotBytes, err := strat.FetchResultBytes(sess, results[0].URL)
	if err != nil {
		t.Fatalf("FetchResultBytes 失败: %v", err)
	}
	if !bytes.Equal(gotBytes, domBytes) {
		t.Fatalf("DOM 兜底抓取字节不一致: got %d want %d", len(gotBytes), len(domBytes))
	}
	if _, err := png.Decode(bytes.NewReader(gotBytes)); err != nil {
		t.Fatalf("DOM PNG 解码失败: %v", err)
	}
}
