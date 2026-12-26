// 即梦（jimeng.jianying.com）页面脚本集成单测：覆盖 composer.js、hook.js 以及 jimeng.go 中的参数选择脚本（图片生成、Seedream 4.7、3:4 · 2K、1..6张）。
const assert = require('assert')
const fs = require('fs')
const path = require('path')
const vm = require('vm')

function splitSelectorParts(sel) {
  return String(sel || '').split(',').map((s) => s.trim()).filter(Boolean)
}

function matchSimple(node, sel) {
  if (!node || node.nodeType !== 1) return false
  let rest = String(sel || '').trim().replace(/\s+i\]/g, ']')
  if (!rest) return false
  if (/\s+/.test(rest)) {
    const chain = rest.split(/\s+/)
    const last = chain.pop()
    if (!matchSimple(node, last)) return false
    let cur = node.parentElement
    while (cur && chain.length) {
      if (matchSimple(cur, chain[chain.length - 1])) {
        chain.pop()
      }
      cur = cur.parentElement
    }
    return chain.length === 0
  }
  const tagM = rest.match(/^[a-zA-Z][\w-]*/)
  if (tagM) {
    if (node.tagName !== tagM[0].toUpperCase()) return false
    rest = rest.slice(tagM[0].length)
  }
  while (rest.length) {
    if (rest.startsWith(':not(')) {
      const end = rest.indexOf(')')
      if (end < 0) return false
      const inner = rest.slice(5, end)
      rest = rest.slice(end + 1)
      if (matchSimple(node, inner)) return false
    } else if (rest.startsWith('#')) {
      const m = rest.match(/^#([^\s.#[:]+)/)
      if (!m || node.id !== m[1]) return false
      rest = rest.slice(m[0].length)
    } else if (rest.startsWith('.')) {
      const m = rest.match(/^\.([^\s.#[:]+)/)
      const classes = String(node.className || '').split(/\s+/).filter(Boolean)
      if (!m || !classes.includes(m[1])) return false
      rest = rest.slice(m[0].length)
    } else if (rest.startsWith('[')) {
      const end = rest.indexOf(']')
      if (end < 0) return false
      const body = rest.slice(1, end).replace(/\s+i$/, '')
      rest = rest.slice(end + 1)
      let name, op, val
      if (body.includes('^=')) {
        const i = body.indexOf('^=')
        name = body.slice(0, i); op = '^='; val = body.slice(i + 2).replace(/^["']|["']$/g, '')
      } else if (body.includes('*=')) {
        const i = body.indexOf('*=')
        name = body.slice(0, i); op = '*='; val = body.slice(i + 2).replace(/^["']|["']$/g, '')
      } else if (body.includes('=')) {
        const i = body.indexOf('=')
        name = body.slice(0, i); op = '='; val = body.slice(i + 1).replace(/^["']|["']$/g, '')
      } else {
        name = body; op = 'has'
      }
      const got = name === 'id' ? node.id : (name === 'class' ? node.className : node.getAttribute(name))
      if (op === 'has' && got == null) return false
      if (op === '=' && String(got || '').toLowerCase() !== val.toLowerCase()) return false
      if (op === '^=' && !String(got || '').startsWith(val)) return false
      if (op === '*=' && !String(got || '').toLowerCase().includes(val.toLowerCase())) return false
    } else {
      return false
    }
  }
  return true
}

function matchAny(node, selector) {
  return splitSelectorParts(selector).some((part) => matchSimple(node, part))
}

function queryAll(root, selector) {
  const out = []
  const seen = new Set()
  const walk = (n) => {
    for (const c of n.childNodes || []) {
      if (c.nodeType === 1) {
        if (matchAny(c, selector) && !seen.has(c)) {
          seen.add(c)
          out.push(c)
        }
        walk(c)
      }
    }
  }
  walk(root)
  return out
}

function el(tag, opts = {}) {
  const attrs = Object.assign({}, opts.attrs || {})
  const node = {
    tagName: String(tag || 'div').toUpperCase(),
    nodeType: 1,
    id: opts.id || attrs.id || '',
    className: opts.className || attrs.class || '',
    childNodes: [],
    parentElement: null,
    _text: opts.text || '',
    get innerText() {
      const childText = node.childNodes.map((c) => c.innerText || '').filter(Boolean).join(' ')
      return [node._text, childText].filter(Boolean).join(' ')
    },
    set innerText(v) { node._text = String(v || '') },
    get textContent() {
      const childText = node.childNodes.map((c) => c.textContent || '').filter(Boolean).join(' ')
      return [node._text, childText].filter(Boolean).join(' ')
    },
    set textContent(v) { node._text = String(v || '') },
    value: opts.value || '',
    checked: Boolean(opts.checked),
    src: opts.src || '',
    currentSrc: opts.src || '',
    complete: opts.complete !== false,
    naturalWidth: opts.naturalWidth != null ? opts.naturalWidth : 1024,
    naturalHeight: opts.naturalHeight != null ? opts.naturalHeight : 1365,
    disabled: Boolean(opts.disabled),
    readOnly: Boolean(opts.readOnly),
    hidden: Boolean(opts.hidden),
    offsetParent: opts.hidden ? null : {},
    clientWidth: opts.hidden ? 0 : (opts.width || 120),
    clientHeight: opts.hidden ? 0 : (opts.height || 36),
    isConnected: true,
    attrs,
    classList: {
      contains(c) { return String(node.className || '').split(/\s+/).includes(c) },
    },
    getAttribute(k) {
      if (k === 'id') return node.id || null
      if (k === 'class') return node.className || null
      if (k === 'value' && node.value !== '') return String(node.value)
      return Object.prototype.hasOwnProperty.call(node.attrs, k) ? node.attrs[k] : null
    },
    setAttribute(k, v) {
      if (k === 'id') node.id = String(v)
      else if (k === 'class') node.className = String(v)
      else node.attrs[k] = String(v)
    },
    hasAttribute(k) { return node.getAttribute(k) !== null },
    getAttributeNames() { return Object.keys(node.attrs) },
    appendChild(child) {
      child.parentElement = node
      child.isConnected = true
      node.childNodes.push(child)
      return child
    },
    removeChild(child) {
      const i = node.childNodes.indexOf(child)
      if (i >= 0) node.childNodes.splice(i, 1)
      child.parentElement = null
      child.isConnected = false
    },
    contains(other) {
      let cur = other
      while (cur) {
        if (cur === node) return true
        cur = cur.parentElement
      }
      return false
    },
    matches(sel) { return matchAny(node, sel) },
    closest(sel) {
      let cur = node
      while (cur && cur.nodeType === 1) {
        if (matchAny(cur, sel)) return cur
        cur = cur.parentElement
      }
      return null
    },
    querySelectorAll(sel) { return queryAll(node, sel) },
    querySelector(sel) { return queryAll(node, sel)[0] || null },
    getBoundingClientRect() {
      if (node.hidden) return { width: 0, height: 0, left: 0, top: 0 }
      return { width: node.clientWidth, height: node.clientHeight, left: 100, top: 100 }
    },
    scrollIntoView() {},
    focus() {},
    click() { if (opts.onClick) opts.onClick(node) },
    dispatchEvent(ev) {
      if (opts.onDispatch) opts.onDispatch(ev, node)
      if (ev && ev.bubbles && node.parentElement && typeof node.parentElement.dispatchEvent === 'function') {
        node.parentElement.dispatchEvent(ev)
      }
    },
  }
  return node
}

function makeEnv(initialHref, fetchHandler, xhrHandler) {
  const body = el('body')
  const doc = {
    body,
    documentElement: body,
    readyState: 'complete',
    childNodes: [body],
    get images() { return queryAll(body, 'img') },
    querySelectorAll(sel) { return queryAll(body, sel) },
    querySelector(sel) { return queryAll(body, sel)[0] || null },
    getElementById(id) { return queryAll(body, '[id]').find(node => node.id === id) || null },
    contains(n) { return body.contains(n) },
    createElement(tag) { return el(tag) },
    createTreeWalker(root) {
      const texts = []
      const walk = (n) => {
        if (n && n._text) texts.push({ nodeType: 3, nodeValue: n._text, parentElement: n })
        for (const c of (n && n.childNodes) || []) {
          if (c.nodeType === 3) texts.push(c)
          else if (c.nodeType === 1) walk(c)
        }
      }
      walk(root)
      let i = 0
      return { nextNode() { return i < texts.length ? texts[i++] : null } }
    },
    elementFromPoint() { return null },
    _listeners: {},
    dispatchEvent(ev) {
      const list = (doc._listeners && ev && doc._listeners[ev.type]) || []
      for (const fn of list) fn(ev)
    },
    addEventListener(type, fn) {
      if (!doc._listeners[type]) doc._listeners[type] = []
      doc._listeners[type].push(fn)
    },
  }
  body.parentElement = doc
  const loc = new URL(initialHref)
  const assigned = []
  const location = {
    reloads: 0,
    get href() { return loc.href },
    set href(v) { const u = new URL(v, loc.href); loc.href = u.href },
    get hostname() { return loc.hostname },
    get pathname() { return loc.pathname },
    get search() { return loc.search },
    get origin() { return loc.origin },
    assign(v) { assigned.push(String(v)); const u = new URL(v, loc.href); loc.href = u.href },
    reload() { location.reloads++ },
  }
  function MockXHR() {
    this._method = 'GET'
    this._url = ''
    this._headers = {}
    this._resHeaders = { 'content-type': 'application/json; charset=utf-8' }
    this._listeners = {}
    this.responseType = ''
    this.responseText = ''
    this.response = null
    this.responseURL = ''
    this.status = 200
  }
  MockXHR.prototype.open = function (method, url) {
    this._method = String(method || 'GET')
    this._url = String(url || '')
    this.responseURL = this._url
  }
  MockXHR.prototype.setRequestHeader = function (k, v) {
    this._headers[String(k || '').toLowerCase()] = String(v || '')
  }
  MockXHR.prototype.getResponseHeader = function (k) {
    return this._resHeaders[String(k || '').toLowerCase()] || null
  }
  MockXHR.prototype.addEventListener = function (type, fn) {
    if (!this._listeners[type]) this._listeners[type] = []
    this._listeners[type].push(fn)
  }
  MockXHR.prototype._emit = function (type) {
    const list = this._listeners[type] || []
    for (const fn of list) fn({ type, target: this })
  }
  MockXHR.prototype.send = function (body) {
    const self = this
    const finish = (res) => {
      if (res && typeof res === 'object') {
        self.status = res.status != null ? res.status : 200
        if (res.headers) {
          for (const [k, v] of Object.entries(res.headers)) {
            self._resHeaders[String(k).toLowerCase()] = String(v)
          }
        }
        if (res.responseType != null) self.responseType = res.responseType
        if (Object.prototype.hasOwnProperty.call(res, 'json')) {
          const txt = JSON.stringify(res.json)
          if (self.responseType === 'json') {
            self.response = res.json
            self.responseText = undefined
          } else {
            self.responseText = txt
            self.response = txt
          }
        } else {
          self.responseText = res.responseText != null ? String(res.responseText) : ''
          self.response = Object.prototype.hasOwnProperty.call(res, 'response') ? res.response : self.responseText
        }
      }
      self._emit('load')
      self._emit('loadend')
    }
    if (!xhrHandler) {
      Promise.resolve({ json: {} }).then(finish)
      return
    }
    Promise.resolve().then(() => xhrHandler({ method: self._method, url: self._url, headers: self._headers, body, xhr: self })).then(finish)
  }

  const sandbox = {
    document: doc,
    location,
    URL,
    URLSearchParams,
    Date,
    Math,
    Promise,
    Set,
    WeakSet,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    JSON,
    Error,
    setTimeout,
    clearTimeout,
    console,
    NodeFilter: { SHOW_TEXT: 4 },
    MutationObserver: class { observe() {} disconnect() {} },
    MouseEvent: function (t, o) { return { type: t, ...o } },
    KeyboardEvent: function (t, o) { return { type: t, ...o } },
    Event: function (t, o) { return { type: t, ...o } },
    InputEvent: function (t, o) { return { type: t, ...o } },
    XMLHttpRequest: MockXHR,
    fetch: fetchHandler || (async () => ({
      ok: true,
      headers: { get: () => 'application/json' },
      clone() { return this },
      text: async () => '{}',
      json: async () => ({}),
    })),
    getComputedStyle(n) {
      if (n.hidden) return { display: 'none', visibility: 'hidden', opacity: '0', pointerEvents: 'none' }
      return { display: 'block', visibility: 'visible', opacity: '1', pointerEvents: 'auto' }
    },
    tulaiClick(target) {
      if (target && typeof target.click === 'function') target.click()
      return Promise.resolve(true)
    },
    requestAnimationFrame(fn) { return setTimeout(fn, 0) },
  }
  sandbox.window = sandbox
  sandbox.self = sandbox
  sandbox.globalThis = sandbox
  vm.createContext(sandbox)

  const refuseJS = fs.readFileSync(path.join(__dirname, '..', '..', '..', 'extension', 'refuse.js'), 'utf8')
  const hookJS = fs.readFileSync(path.join(__dirname, 'hook.js'), 'utf8')
  const composerJS = fs.readFileSync(path.join(__dirname, 'composer.js'), 'utf8')
  vm.runInContext(refuseJS, sandbox)
  vm.runInContext(hookJS, sandbox)
  vm.runInContext(composerJS, sandbox)
  return { sandbox, doc, body, location, assigned }
}

function extractGoBacktickConst(filePath, constName) {
  const src = fs.readFileSync(filePath, 'utf8')
  const marker = 'const ' + constName + ' = `'
  const start = src.indexOf(marker)
  assert.ok(start >= 0, 'missing const ' + constName)
  let from = start + marker.length, result = ''
  for (;;) {
    const end = src.indexOf('`', from)
    assert.ok(end >= from, 'unterminated const ' + constName)
    result += src.slice(from, end)
    const part = /^` \+ (?:cdp\.)?(JimengSelectJS|JimengToolbarControlJS|jimengConfigControlsJS) \+ `/.exec(src.slice(end))
    if (!part) return result
    const source = part[1] === 'jimengConfigControlsJS' ? filePath : path.join(__dirname, '..', '..', 'cdp', 'jimeng_select.go')
    result += extractGoBacktickConst(source, part[1])
    from = end + part[0].length
  }
}

async function testComposerIgnoresSizerAndHandlesSixRefs() {
  const { sandbox, body, location, assigned } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image')
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  body.appendChild(gen)

  // Hidden sizer clone that must be ignored
  const sizerWrap = el('div', { className: 'prompt-editor-sizer-abc', attrs: { 'aria-hidden': 'true', 'data-generator-preview-ignore': 'true' } })
  const sizerBox = el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 40 })
  sizerWrap.appendChild(sizerBox)
  gen.appendChild(sizerWrap)

  // Real ProseMirror editor
  const realBox = el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 })
  gen.appendChild(realBox)

  // Empty upload trigger slot inside reference-item-* (must NOT trigger why=files)
  let uploadClicks = 0
  const refsBar = el('div', { attrs: { 'data-content-generator-references': 'true' }, width: 200, height: 64 })
  const refItem0 = el('div', { className: 'reference-item-se7IKP', attrs: { 'data-index': '0' }, width: 48, height: 64 })
  const uploadBtn = el('div', {
    className: 'reference-upload-Jp_yFQ',
    attrs: { role: 'button', 'aria-label': '上传参考', 'aria-busy': 'false' },
    width: 56,
    height: 56,
    onClick: () => {
      uploadClicks++
      sandbox.__tulaiChooserOpened = true
    },
  })
  uploadBtn.appendChild(el('svg'))
  refItem0.appendChild(uploadBtn)
  refsBar.appendChild(refItem0)
  gen.appendChild(refsBar)

  // 0. Empty upload slot must report ready=true and __tulaiFreshChat()='ready'
  const cleanReady = sandbox.__tulaiChatReady()
  assert.strictEqual(cleanReady.ready, true, 'empty upload slot must not trigger why=files: ' + JSON.stringify(cleanReady))
  assert.strictEqual(cleanReady.why, '')
  assert.strictEqual(sandbox.__tulaiFreshChat(), 'ready')

  // Uploading / non-empty reference item must report why=files
  uploadBtn.setAttribute('aria-busy', 'true')
  const busyReady = sandbox.__tulaiChatReady()
  assert.strictEqual(busyReady.ready, false)
  assert.strictEqual(busyReady.why, 'files')
  uploadBtn.setAttribute('aria-busy', 'false')

  const tempImg = el('img', { src: 'blob:https://jimeng.jianying.com/temp', naturalWidth: 512, naturalHeight: 512 })
  refItem0.appendChild(tempImg)
  assert.strictEqual(sandbox.__tulaiChatReady().why, 'files')
  refItem0.removeChild(tempImg)
  assert.strictEqual(sandbox.__tulaiChatReady().ready, true)

  // Non-image generation type (?type=agentic / ?type=video) must navigate back to ?type=image
  for (const modeType of ['agentic', 'video']) {
    location.href = 'https://jimeng.jianying.com/ai-tool/generate/?type=' + modeType
    const via = sandbox.__tulaiFreshChat()
    assert.strictEqual(via, 'url', 'type=' + modeType + ' must navigate via url')
    assert.strictEqual(assigned[assigned.length - 1], 'https://jimeng.jianying.com/ai-tool/generate/?type=image')
    assert.strictEqual(location.href, 'https://jimeng.jianying.com/ai-tool/generate/?type=image')
  }

  // Collapsed hidden submit + visible submit
  const hiddenSubmit = el('button', { attrs: { 'data-testid': 'dreamina.generator.submit', 'data-generator-submit-available': 'true' }, hidden: true })
  let submitClicks = 0
  const visibleSubmit = el('button', {
    attrs: { 'data-testid': 'dreamina.generator.submit', 'data-generator-submit-available': 'true' },
    width: 36,
    height: 36,
    onClick: () => {
      submitClicks++
      location.href = 'https://jimeng.jianying.com/ai-tool/generate/?type=image&workspace=99887766'
    },
  })
  gen.appendChild(hiddenSubmit)
  gen.appendChild(visibleSubmit)
  // An inactive copy of the toolbar can follow the real editor during hydration.
  const preview = body.appendChild(el('div', { attrs: { 'data-testid': 'dreamina.generator', 'data-interactive': 'false' } }))
  preview.appendChild(el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' } }))
  preview.appendChild(el('button', { attrs: { 'data-testid': 'dreamina.generator.submit', 'aria-busy': 'true' } }))
  const other = body.appendChild(el('div', { attrs: { 'data-testid': 'dreamina.generator' } }))
  let otherClicks = 0
  other.appendChild(el('button', { attrs: { 'data-testid': 'dreamina.generator.submit' }, onClick: () => otherClicks++ }))
  sandbox.document.elementFromPoint = () => visibleSubmit

  // 1. Composer finds realBox (not hidden sizer)
  assert.strictEqual(sandbox.tulaiMarkComposer(), true, 'tulaiMarkComposer must locate realBox')
  assert.strictEqual(sandbox.__tulaiComposer, realBox, 'tulaiMarkComposer must skip hidden prompt-editor-sizer')

  // 2. Upload button click
  const openRes = JSON.parse(await sandbox.tulaiOpenUpload())
  assert.strictEqual(openRes.opened, true, 'tulaiOpenUpload must find Jimeng reference upload button')
  assert.strictEqual(uploadClicks, 1)

  // 3. Wait for 6 reference items when React reuses pre-existing refItem0 in place for #1
  refItem0.appendChild(el('img', { src: 'blob:https://jimeng.jianying.com/0', naturalWidth: 512, naturalHeight: 512 }))
  for (let i = 1; i < 6; i++) {
    const refItem = el('div', { className: 'reference-item-card-' + i, width: 56, height: 56 })
    refItem.appendChild(el('img', { src: 'blob:https://jimeng.jianying.com/' + i, naturalWidth: 512, naturalHeight: 512 }))
    refsBar.appendChild(refItem)
  }
  const uploaded = JSON.parse(await sandbox.tulaiWaitForUpload(6))
  assert.strictEqual(uploaded.ready, true, 'tulaiWaitForUpload must confirm 6 reference items even when slot 0 is reused')

  // 4. Send picks visible submit button & accepts via workspace change
  realBox.innerText = '保持构图重绘'
  assert.strictEqual(sandbox.tulaiSendAccepted(location.href, realBox.innerText, 0), false, 'inactive toolbar must not confirm a send')
  const sendRes = JSON.parse(await sandbox.tulaiSendPrompt())
  assert.strictEqual(sendRes.sent, true, 'tulaiSendPrompt must succeed: ' + JSON.stringify(sendRes))
  assert.strictEqual(submitClicks, 1)
  assert.strictEqual(otherClicks, 0)
  sandbox.document.elementFromPoint = () => other
  let enters = 0
  sandbox.tulaiPressEnter = () => enters++
  const blocked = JSON.parse(await sandbox.tulaiSendPrompt())
  assert.strictEqual(blocked.attempted, false)
  assert.match(blocked.error, /遮挡/)
  assert.strictEqual(enters, 0)
  assert.strictEqual(submitClicks, 1)
}

async function testHookInterceptsJimengAPIForSixImagesAndFaults() {
  const urls = Array.from({ length: 6 }, (_, i) => `https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/out_${i + 1}.jpeg?x-signature=ok`)
  const mkResp = (body) => ({
    ok: true,
    headers: { get: () => 'application/json' },
    clone() { return this },
    text: async () => JSON.stringify(body),
    json: async () => body,
  })
  let pollStep = 0
  const fakeFetch = async (input) => {
    const u = typeof input === 'string' ? input : input.url
    if (u.includes('/mweb/v1/aigc_draft/generate')) {
      return mkResp({
        ret: '0',
        data: { aigc_data: { history_record_id: 'hist-666' } },
      })
    }
    if (u.includes('/mweb/v1/get_history_by_ids')) {
      pollStep++
      const body = pollStep === 1
        ? { ret: '0', data: { 'hist-666': { status: 20, item_list: [] } } }
        : {
            ret: '0',
            data: {
              'hist-666': {
                status: 50,
                item_list: urls.map((url) => ({ image: { large_images: [{ image_url: url }] } })),
              },
            },
          }
      return mkResp(body)
    }
    return mkResp({ ret: '0' })
  }

  const { sandbox, body } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image', fakeFetch)
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  gen.appendChild(el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 }))
  body.appendChild(gen)

  assert.strictEqual(sandbox.__tulaiChatReady().ready, true)
  sandbox.__tulaiMarkTask()

  await sandbox.fetch('https://jimeng.jianying.com/mweb/v1/aigc_draft/generate', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  assert.strictEqual(sandbox.__tulaiJimengTurn.submitted, true)
  assert.deepStrictEqual(Array.from(sandbox.__tulaiJimengTurn.historyIds), ['hist-666'])

  // First poll: generating (status 20) -> busy=true, done=false, images=[]
  await sandbox.fetch('https://jimeng.jianying.com/mweb/v1/get_history_by_ids', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  const live1 = sandbox.__tulaiLiveImages()
  assert.strictEqual(live1.busy, true, 'status 20 should report busy=true')
  assert.strictEqual(live1.done, false, 'status 20 should report done=false')
  assert.deepStrictEqual(Array.from(live1.images), [])

  // Second poll: finished (status 50) -> done=true, returns all 6 ordered URLs with empty rawUrl (not blindly copied from preview url)
  await sandbox.fetch('https://jimeng.jianying.com/mweb/v1/get_history_by_ids', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  const live2 = sandbox.__tulaiLiveImages()
  assert.strictEqual(live2.busy, false, 'status 50 should report busy=false')
  assert.strictEqual(live2.done, true, 'status 50 should report done=true')
  assert.deepStrictEqual(Array.from(live2.images, (x) => x.url), urls)
  assert.deepStrictEqual(Array.from(live2.images, (x) => x.rawUrl), ['', '', '', '', '', ''])

  // Clean URL resolution via need_aigc_top_left_watermark=false & /lv/v1/editor/image/batch_get_url
  let sawCleanHistoryReq = false
  let sawBatchGetUrlReq = false
  const cleanEnv = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image', async (input, init) => {
    const u = typeof input === 'string' ? input : input.url
    const reqBody = init && init.body ? JSON.parse(init.body) : {}
    if (u.includes('/mweb/v1/aigc_draft/generate')) {
      return mkResp({ ret: '0', data: { aigc_data: { history_record_id: 'hist-wm' } } })
    }
    if (u.includes('/mweb/v1/get_history_by_ids')) {
      if (reqBody && reqBody.image_info && reqBody.image_info.need_aigc_top_left_watermark === false) {
        sawCleanHistoryReq = true
        return mkResp({
          ret: '0',
          data: {
            'hist-wm': {
              status: 50,
              item_list: [
                {
                  common_attr: { id: 'item-1', cover_url_map: { origin: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/clean_1.png?x-signature=clean1' } },
                  image: { large_images: [{ image_uri: 'tos-cn-i-tb4s082cfz/uri_1', image_url: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/clean_1.png?x-signature=clean1' }] },
                },
                {
                  common_attr: { id: 'item-2' },
                  image: { large_images: [{ image_uri: 'tos-cn-i-tb4s082cfz/uri_2', image_url: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/out_2~tplv-tb4s082cfz-aigc_watermark.webp?x-signature=wm2' }] },
                },
              ],
            },
          },
        })
      }
      return mkResp({
        ret: '0',
        data: {
          'hist-wm': {
            status: 50,
            item_list: [
              {
                common_attr: { id: 'item-1' },
                image: { large_images: [{ image_uri: 'tos-cn-i-tb4s082cfz/uri_1', image_url: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/preview_1~tplv-tb4s082cfz-aigc_resize:1080:1080.webp?x-signature=p1' }] },
              },
              {
                common_attr: { id: 'item-2' },
                image: { large_images: [{ image_uri: 'tos-cn-i-tb4s082cfz/uri_2', image_url: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/preview_2~tplv-tb4s082cfz-aigc_watermark.webp?x-signature=p2' }] },
              },
            ],
          },
        },
      })
    }
    if (u.includes('/lv/v1/editor/image/batch_get_url')) {
      sawBatchGetUrlReq = true
      assert.strictEqual(reqBody.uri_info[0].biz, 'editor')
      return mkResp({
        BaseResp: { StatusCode: 0 },
        data: [
          { uri: 'tos-cn-i-tb4s082cfz/uri_2', full_url: 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/editor_full_2.png?x-signature=ed2' },
        ],
      })
    }
    return mkResp({ ret: '0' })
  })
  cleanEnv.sandbox.__tulaiMarkTask()
  await cleanEnv.sandbox.fetch('https://jimeng.jianying.com/mweb/v1/aigc_draft/generate', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  await cleanEnv.sandbox.fetch('https://jimeng.jianying.com/mweb/v1/get_history_by_ids?aid=513695&web_version=7.5.0', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  const resolved = JSON.parse(await cleanEnv.sandbox.__tulaiJimengResolveClean())
  assert.strictEqual(sawCleanHistoryReq, true, 'must query get_history_by_ids with need_aigc_top_left_watermark=false')
  assert.strictEqual(sawBatchGetUrlReq, true, 'must query /lv/v1/editor/image/batch_get_url with image_uri')
  assert.strictEqual(resolved.byIndex[0], 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/clean_1.png?x-signature=clean1')
  assert.strictEqual(resolved.byIndex[1], 'https://p26-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/editor_full_2.png?x-signature=ed2')

  // Quota fault interception
  const quotaEnv = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image', async () =>
    mkResp({ ret: '1006', errmsg: '积分不足，请充值' }),
  )
  quotaEnv.sandbox.__tulaiMarkTask()
  await quotaEnv.sandbox.fetch('https://jimeng.jianying.com/mweb/v1/aigc_draft/generate', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  const fault = quotaEnv.sandbox.tulaiAccountFault()
  assert.strictEqual(fault.quota, true, 'expected quota=true fault from Jimeng API response')

  // Moderation failure interception (status 30)
  let modStep = 0
  const modEnv = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image', async (input) => {
    const u = typeof input === 'string' ? input : input.url
    if (u.includes('/mweb/v1/aigc_draft/generate')) {
      return mkResp({ ret: '0', data: { aigc_data: { history_record_id: 'hist-mod' } } })
    }
    modStep++
    return mkResp({
      ret: '0',
      data: { 'hist-mod': { status: 30, fail_starling_message: '内容审核未通过', item_list: [] } },
    })
  })
  modEnv.sandbox.__tulaiMarkTask()
  await modEnv.sandbox.fetch('https://jimeng.jianying.com/mweb/v1/aigc_draft/generate', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  await modEnv.sandbox.fetch('https://jimeng.jianying.com/mweb/v1/get_history_by_ids', { method: 'POST' })
  await new Promise((r) => setTimeout(r, 10))
  assert.strictEqual(modStep, 1)
  const modFault = modEnv.sandbox.tulaiAccountFault()
  assert.ok(modFault.moderation.includes('审核'), 'expected moderation fault: ' + JSON.stringify(modFault))
}

async function testEnsureConfigSelectsToolbarParamsAndSkipsWhenMatched() {
  const goPath = path.join(__dirname, '..', 'jimeng.go')
  const ensureSrc = extractGoBacktickConst(goPath, 'jimengEnsureConfigJS')
  const activeSrc = extractGoBacktickConst(goPath, 'jimengConfigActiveJS')

  const { sandbox, body } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image')
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  body.appendChild(gen)

  const state = {
    mode: '图片生成',
    model: 'Seedream 5.5',
    ratio: '智能比例',
    res: '1.5K',
    count: 4,
    clicks: 0,
  }

  let activePopup = null
  const closePopup = () => {
    if (activePopup && activePopup.parentElement) activePopup.parentElement.removeChild(activePopup)
    activePopup = null
  }
  sandbox.document.addEventListener('keydown', (ev) => {
    if (ev && ev.key === 'Escape') closePopup()
  })

  const modeBox = el('div', {
    attrs: { role: 'combobox', 'aria-label': '创作类型' },
    text: state.mode,
    onClick: () => {
      state.clicks++
      closePopup()
      const pop = el('div', { className: 'lv-select-popup', attrs: { role: 'listbox' } })
      for (const m of ['图片生成', '视频生成']) {
        const opt = el('li', {
          attrs: { role: 'option' },
          onClick: () => { state.mode = m; modeBox.innerText = m; closePopup() },
        })
        opt.appendChild(el('span', { className: 'option-label-x', text: m }))
        pop.appendChild(opt)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const modelBox = el('button', {
    attrs: { 'aria-label': '模型', 'aria-controls': ':rh:', 'aria-expanded': 'false' },
    text: state.model,
    onClick: () => {
      state.clicks++
      const wasOpen = modelBox.getAttribute('aria-expanded') === 'true'
      closePopup()
      modelBox.setAttribute('aria-expanded', String(!wasOpen))
      if (wasOpen) return
      const pop = el('section', { attrs: { id: ':rh:', 'aria-label': '模型' } })
      pop.appendChild(el('button', { attrs: { 'aria-label': '置顶 · Seedream 4.7' }, onClick: () => assert.fail('pin action') }))
      for (const m of ['Seedream 5.5', 'Seedream 4.70', 'Seedream 4.7']) {
        const opt = el('button', {
          attrs: { 'aria-label': m + ' · 2K～4K' },
          onClick: () => {
            state.model = m
            modelBox.innerText = m
            modelBox.setAttribute('aria-expanded', 'false')
            closePopup()
          },
        })
        opt.appendChild(el('span', { text: m }))
        opt.appendChild(el('span', { text: '2K～4K' }))
        pop.appendChild(opt)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const ratioBtn = el('button', {
    text: `${state.ratio} ${state.res}`,
    onClick: () => {
      state.clicks++
      closePopup()
      const pop = el('div', { className: 'lv-popover-inner-content', text: '画面比例 分辨率' })
      const smartLbl = el('label', { text: '智能', onClick: () => { state.ratio = '智能比例'; ratioBtn.innerText = `${state.ratio} · ${state.res}` } })
      smartLbl.appendChild(el('input', { attrs: { type: 'radio' }, value: '智能', checked: state.ratio === '智能比例' }))
      pop.appendChild(smartLbl)
      for (const r of ['21:9', '1:1', '3:4', '4:3', '16:9', '9:16']) {
        const lbl = el('label', { text: r, onClick: () => { state.ratio = r; ratioBtn.innerText = `${state.ratio} · ${state.res}` } })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: r, checked: state.ratio === r }))
        pop.appendChild(lbl)
      }
      for (const res of ['1.5k', '2k', '4k']) {
        const lbl = el('label', { text: res.toUpperCase(), onClick: () => { state.res = res.toUpperCase(); ratioBtn.innerText = `${state.ratio} · ${state.res}` } })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: res, checked: state.res.toLowerCase() === res }))
        pop.appendChild(lbl)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const countBtn = el('button', {
    attrs: { 'aria-label': `选择生成数量：${state.count}张` },
    text: `${state.count}张`,
    onClick: () => {
      state.clicks++
      closePopup()
      const pop = el('div', { className: 'lv-popover-inner-content', text: '选择生成数量' })
      for (const n of [1, 2, 3, 4, 5, 6]) {
        const lbl = el('label', {
          text: String(n),
          onClick: () => {
            state.count = n
            countBtn.setAttribute('aria-label', `选择生成数量：${n}张`)
            countBtn.innerText = `${n}张`
            closePopup()
          },
        })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: String(n), checked: state.count === n }))
        pop.appendChild(lbl)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  gen.appendChild(modeBox)
  gen.appendChild(modelBox)
  gen.appendChild(ratioBtn)
  gen.appendChild(countBtn)

  const runEnsure = vm.runInContext(ensureSrc, sandbox)
  const runActive = vm.runInContext(activeSrc, sandbox)

  const targetCfg = { mode: '图片生成', model: 'Seedream 4.7', ratio: '3:4', resolution: '2k', count: 6, timeoutMs: 3000 }
  assert.strictEqual(runActive(targetCfg), false)

  const res1 = JSON.parse(await runEnsure(targetCfg))
  assert.strictEqual(res1.ok, true, 'ensureConfig failed: ' + JSON.stringify(res1))
  assert.strictEqual(state.mode, '图片生成')
  assert.strictEqual(state.model, 'Seedream 4.7')
  assert.strictEqual(state.ratio, '3:4')
  assert.strictEqual(state.res, '2K')
  assert.strictEqual(state.count, 6)
  assert.strictEqual(runActive(targetCfg), true)

  // Already matched -> zero clicks!
  const clicksBefore = state.clicks
  const res2 = JSON.parse(await runEnsure(targetCfg))
  assert.strictEqual(res2.ok, true)
  assert.strictEqual(state.clicks, clicksBefore, 'already matched config must skip toolbar clicks')

  // Switching count to 3张 for a 3-image batch
  const batch3Cfg = { mode: '图片生成', model: 'Seedream 4.7', ratio: '3:4', resolution: '2k', count: 3, timeoutMs: 3000 }
  const res3 = JSON.parse(await runEnsure(batch3Cfg))
  assert.strictEqual(res3.ok, true)
  assert.strictEqual(state.count, 3)
  assert.strictEqual(runActive(batch3Cfg), true)

  // Selecting 智能比例 + 4K must switch both radio controls and report active
  const smart4kCfg = { mode: '图片生成', model: 'Seedream 4.7', ratio: '智能', resolution: '4k', count: 3, timeoutMs: 3000 }
  assert.strictEqual(runActive(smart4kCfg), false)
  const res4 = JSON.parse(await runEnsure(smart4kCfg))
  assert.strictEqual(res4.ok, true, 'ensureConfig 智能+4K failed: ' + JSON.stringify(res4))
  assert.strictEqual(state.ratio, '智能比例')
  assert.strictEqual(state.res, '4K')
  assert.strictEqual(runActive(smart4kCfg), true)

  // Live probe (jimengOutputCapsProbeJS) reads actual webpage ratios, 智能比例, resolutions and closes popover
  const capsGoPath = path.join(__dirname, '..', '..', 'cdp', 'output_caps.go')
  const probeSrc = extractGoBacktickConst(capsGoPath, 'jimengOutputCapsProbeJS')
  const capsRes = await vm.runInContext(probeSrc, sandbox)
  assert.strictEqual(capsRes.ok, true, 'jimengOutputCapsProbeJS failed: ' + JSON.stringify(capsRes))
  assert.strictEqual(capsRes.model, 'Seedream 4.7')
  assert.strictEqual(capsRes.supportsAuto, true)
  assert.strictEqual(capsRes.autoLabel, '智能比例')
  assert.deepStrictEqual(Array.from(capsRes.ratios), ['21:9', '1:1', '3:4', '4:3', '16:9', '9:16'])
  assert.deepStrictEqual(Array.from(capsRes.resolutions), ['1.5K', '2K', '4K'])
  assert.strictEqual(capsRes.currentResolution, '4K')
  assert.strictEqual(activePopup, null, 'probe must close popover after reading options')
}

async function testGroupedSeedreamMenu() {
  const { sandbox, body } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image')
  const goPath = path.join(__dirname, '..', 'jimeng.go')
  const ensure = vm.runInContext(extractGoBacktickConst(goPath, 'jimengEnsureConfigJS'), sandbox)
  const active = vm.runInContext(extractGoBacktickConst(goPath, 'jimengConfigActiveJS'), sandbox)
  const cfg = { mode: '图片生成', model: 'Seedream 4.7', ratio: '3:4', resolution: '2k', count: 6, timeoutMs: 900 }
  const preview = body.appendChild(el('div', { attrs: { 'data-testid': 'dreamina.generator', 'data-interactive': 'false' } }))
  preview.appendChild(el('button', { attrs: { 'aria-label': '模型' }, text: 'Seedream 5.5' }))
  const gen = body.appendChild(el('div', { attrs: { 'data-testid': 'dreamina.generator', 'data-interactive': 'true', 'data-generator-type': 'image' } }))
  const mode = gen.appendChild(el('div', { attrs: { role: 'combobox', 'aria-label': '创作类型' }, text: cfg.mode }))
  const clicks = []
  let root, group, sub, now = 0, readyAt, disabled = false
  function close() {
    if (root) body.removeChild(root)
    if (sub) body.removeChild(sub)
    root = group = sub = null
    model.setAttribute('aria-expanded', 'false')
  }
  const model = gen.appendChild(el('button', {
    attrs: { 'aria-label': '模型', 'aria-expanded': 'false' }, text: 'Seedream 5.5',
    onClick() {
      if (root) return close()
      model.setAttribute('aria-expanded', 'true')
      model.setAttribute('aria-controls', ':rd:')
      root = body.appendChild(el('section', { id: ':rd:', attrs: { 'data-selector-panel': 'true' } }))
      const list = root.appendChild(el('div', { className: 'scroll-abc' }))
      list.appendChild(el('button', { attrs: { 'data-selector-option': 'model', 'aria-label': 'Seedream 4.70 · 2K～4K' }, onClick: () => clicks.push('4.70') }))
      list.appendChild(el('button', { attrs: { 'data-selector-option': 'group', 'data-selector-group': 'gpt_image_group' }, text: 'GPT', onClick: () => clicks.push('GPT') }))
      group = list.appendChild(el('button', {
        attrs: { 'data-selector-option': 'group', 'data-selector-group': 'seed_image_group', 'aria-expanded': 'false' },
        text: '即梦 Seedream\n9个模型',
        onClick() {
          clicks.push('Seedream')
          group.setAttribute('aria-expanded', 'true')
          group.setAttribute('aria-controls', ':rd:-seed_image_group')
          readyAt = now + 160
        },
      }))
    },
  }))
  gen.appendChild(el('button', { text: '3:4\n2K' }))
  const count = gen.appendChild(el('button', { attrs: { 'aria-label': '选择生成数量: 6' }, text: '6张' }))
  sandbox.Date = { now: () => now }
  sandbox.setTimeout = (fn, ms) => {
    now += ms
    if (group && group.getAttribute('aria-expanded') === 'true' && !sub && now >= readyAt) {
      // The second panel is a sibling portal, not a child of the primary list.
      sub = body.appendChild(el('section', { id: ':rd:-seed_image_group', attrs: { 'data-selector-submenu': 'seed_image_group' } }))
      sub.appendChild(el('button', { attrs: { 'data-selector-pin': 'true', 'aria-label': '置顶 · Seedream 4.7' }, onClick: () => clicks.push('pin') }))
      sub.appendChild(el('button', {
        attrs: { 'data-selector-option': 'model', 'aria-label': 'Seedream 4.7 · 2K～4K' }, disabled,
        onClick() { clicks.push(cfg.model); model.innerText = cfg.model; close() },
      }))
    }
    queueMicrotask(fn)
  }
  const result = JSON.parse(await ensure(cfg))
  assert.strictEqual(result.ok, true, result.error)
  assert.deepStrictEqual(clicks, ['Seedream', cfg.model])
  assert.ok(active(cfg))
  assert.strictEqual(sub, null)

  // React can reset the count after the post-insert guard, while the button settles.
  const editor = gen.appendChild(el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, text: '画一只猫' }))
  const submit = gen.appendChild(el('button', { attrs: { 'data-testid': 'dreamina.generator.submit' }, onClick: () => clicks.push('submit') }))
  sandbox.__tulaiComposer = editor
  sandbox.document.elementFromPoint = () => submit
  const tick = sandbox.setTimeout
  sandbox.setTimeout = (fn, ms) => {
    count.setAttribute('aria-label', '选择生成数量: 4')
    count.innerText = '4张'
    tick(fn, ms)
  }
  const reset = JSON.parse(await sandbox.tulaiSendPrompt())
  assert.strictEqual(reset.attempted, false)
  assert.match(reset.error, /参数|张数/)
  assert.deepStrictEqual(clicks, ['Seedream', cfg.model])
  sandbox.setTimeout = tick
  count.setAttribute('aria-label', '选择生成数量: 6')
  count.innerText = '6张'

  // No acceptance signal after clicking must stay uncertain, with no second action.
  sandbox.tulaiPressEnter = () => clicks.push('enter')
  const noAck = JSON.parse(await sandbox.tulaiSendPrompt())
  assert.strictEqual(noAck.attempted, true)
  assert.ok(!noAck.sent)
  assert.deepStrictEqual(clicks, ['Seedream', cfg.model, 'submit'])

  gen.removeChild(mode)
  assert.ok(active(cfg), 'image toolbar without a mode switch should pass the pre-send check')
  gen.setAttribute('data-generator-type', 'video')
  assert.ok(!active(cfg))
  gen.setAttribute('data-generator-type', 'image')
  model.innerText = 'Seedream 5.5'
  disabled = true
  const failure = JSON.parse(await ensure(cfg))
  assert.strictEqual(failure.ok, false)
  assert.match(failure.error, /不可选/)
  assert.deepStrictEqual(clicks, ['Seedream', cfg.model, 'submit', 'Seedream'])
  assert.strictEqual(root, null)
  assert.strictEqual(sub, null)
}

async function testSlowScrollableModelMenu() {
  const { sandbox, doc, body } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image')
  const gen = body.appendChild(el('div', { attrs: { 'data-testid': 'dreamina.generator' } }))
  const cfg = { mode: '图片生成', model: 'Seedream 4.7', ratio: '3:4', resolution: '2k', count: 6, timeoutMs: 6000 }
  const runEnsure = vm.runInContext(extractGoBacktickConst(path.join(__dirname, '..', 'jimeng.go'), 'jimengEnsureConfigJS'), sandbox)
  const clicks = []
  let now = 0, openedAt = 0, opens = 0, menu = null
  let scenario = 'available'
  function close() {
    if (menu) menu.parentElement.removeChild(menu)
    menu = null
  }
  doc.addEventListener('keydown', ev => { if (ev.key === 'Escape') close() })
  gen.appendChild(el('div', { attrs: { role: 'combobox', 'aria-label': '创作类型' }, text: cfg.mode }))
  const model = gen.appendChild(el('div', {
    attrs: { role: 'combobox', 'aria-label': '模型' }, text: 'Seedream 5.5',
    onClick() {
      opens++
      if (menu) return close()
      if (scenario === 'closed') return
      openedAt = now
      menu = model.appendChild(el('div', { className: 'lv-select-popup-inner', attrs: { role: 'listbox' }, height: 128 }))
      menu.scrollTop = 0
      menu.scrollHeight = 384
    },
  }))
  gen.appendChild(el('button', { text: '3:4 · 2K' }))
  gen.appendChild(el('button', { text: '6张' }))
  function addOption(name, description, disabled = false) {
    const opt = menu.appendChild(el('li', {
      attrs: { role: 'option', 'aria-disabled': String(disabled) },
      onClick() {
        assert.ok(!disabled, 'disabled options must never be clicked')
        clicks.push(name)
        if (scenario !== 'stuck') model.innerText = name
        close()
      },
    }))
    opt.appendChild(el('div', { className: 'option-label-title', text: name }))
    opt.appendChild(el('div', { text: description }))
  }
  sandbox.Date = { now: () => now }
  sandbox.setTimeout = (fn, ms) => {
    now += ms
    if (menu && now - openedAt >= 2400) {
      if (!menu.childNodes.length) addOption('Seedream 4.70', '对比 Seedream 4.7')
      if (menu.scrollTop > 0 && menu.childNodes.length === 1 && scenario !== 'absent') {
        if (scenario === 'available') addOption(cfg.model, '不可选', true)
        addOption(cfg.model, '画质全面优化', scenario === 'disabled')
      }
    }
    queueMicrotask(fn)
  }
  const result = JSON.parse(await runEnsure(cfg))
  assert.strictEqual(result.ok, true, result.error)
  assert.strictEqual(opens, 1, 'leave the open menu mounted while its options load')
  assert.deepStrictEqual(clicks, [cfg.model])
  assert.strictEqual(model.innerText, cfg.model)

  for (const [state, reason] of [['absent', '未找到'], ['disabled', '不可选'], ['stuck', '点击'], ['closed', '未展开']]) {
    scenario = state
    model.innerText = 'Seedream 5.5'
    clicks.length = 0
    const failure = JSON.parse(await runEnsure(cfg))
    assert.strictEqual(failure.ok, false)
    assert.ok(failure.error.includes(reason) && failure.error.includes(model.innerText), failure.error)
    assert.ok(clicks.every(name => state === 'stuck' && name === cfg.model), 'only click an enabled, matching title')
    assert.strictEqual(menu, null)
  }
  scenario = 'absent'
  const caps = extractGoBacktickConst(path.join(__dirname, '..', '..', 'cdp', 'output_caps.go'), 'jimengOutputCapsProbeJS')
  const failure = await vm.runInContext(caps, sandbox)
  assert.strictEqual(failure.ok, false)
  assert.ok(failure.error.includes(cfg.model) && failure.error.includes('Seedream 5.5'), failure.error)
}

async function testEnsureConfigAndCapsFromAgentModeWithPromoAndOutsideClick() {
  const goPath = path.join(__dirname, '..', 'jimeng.go')
  const ensureSrc = extractGoBacktickConst(goPath, 'jimengEnsureConfigJS')
  const activeSrc = extractGoBacktickConst(goPath, 'jimengConfigActiveJS')
  const capsGoPath = path.join(__dirname, '..', '..', 'cdp', 'output_caps.go')
  const probeSrc = extractGoBacktickConst(capsGoPath, 'jimengOutputCapsProbeJS')

  const { sandbox, doc, body, location } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=agentic')
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  const promptBox = el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 })
  gen.appendChild(promptBox)
  body.appendChild(gen)

  // Unrelated promo popover that must be ignored by toolbar closePopups()
  const promo = el('div', { className: 'lv-popover-inner-content', text: '登录领好礼 注册最高可领 235 积分' })
  body.appendChild(promo)

  const state = {
    mode: 'Agent 模式',
    model: 'Seedream 5.5',
    ratio: '智能比例',
    res: '1.5K',
    count: 4,
  }
  let activePopup = null
  const closeToolbarPopup = () => {
    if (activePopup && activePopup.parentElement) activePopup.parentElement.removeChild(activePopup)
    activePopup = null
  }
  // Arco popovers in live Jimeng do NOT close on Escape, only on outside mousedown/click
  doc.addEventListener('mousedown', () => { closeToolbarPopup() })

  const modeBox = el('div', {
    attrs: { role: 'combobox', 'aria-label': '创作类型' },
    text: state.mode,
    onClick: () => {
      closeToolbarPopup()
      const pop = el('div', { className: 'lv-select-popup', attrs: { role: 'listbox' } })
      for (const m of ['Agent 模式', '图片生成', '视频生成']) {
        const opt = el('li', {
          attrs: { role: 'option' },
          onClick: () => {
            state.mode = m
            modeBox.innerText = m
            closeToolbarPopup()
            mountModeControls()
          },
        })
        opt.appendChild(el('span', { className: 'select-option-label-x', text: m }))
        pop.appendChild(opt)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const skillBox = el('div', { attrs: { role: 'combobox', 'aria-label': '技能' }, text: '技能' })
  const agentModelBox = el('div', { attrs: { role: 'combobox', 'aria-label': 'Doubao 2.1 Lite' }, text: 'Doubao 2.1 Lite' })

  const modelBox = el('div', {
    attrs: { role: 'combobox', 'aria-label': '模型' },
    text: state.model,
    onClick: () => {
      closeToolbarPopup()
      const pop = el('div', { className: 'lv-select-popup', attrs: { role: 'listbox' } })
      const models = [
        { name: 'Seedream 5.5', desc: '全新模型', res: '1.5K' },
        { name: 'Seedream 5.0 Flash', desc: '轻量化版 Seedream 5.0 Pro，更快更便宜', res: '2K' },
        { name: 'Seedream 5.0 Pro', desc: '商业设计、高密度图文', res: '2K' },
        { name: 'Seedream 4.7', desc: '画质全面优化（对比 Seedream 5.5 更稳定）', res: '2K' },
      ]
      for (const m of models) {
        const opt = el('li', {
          attrs: { role: 'option' },
          onClick: () => {
            state.model = m.name
            state.res = m.res
            modelBox.innerText = m.name
            ratioBtn.innerText = `${state.ratio} ${state.res}`
            closeToolbarPopup()
          },
        })
        const outerLbl = el('span', { className: 'select-option-label-outer' })
        const mainWrap = el('div', { className: 'option-main-wrap' })
        mainWrap.appendChild(el('div', { className: 'option-label-inner', text: m.name }))
        mainWrap.appendChild(el('div', { className: 'option-desc-inner', text: m.desc }))
        outerLbl.appendChild(mainWrap)
        opt.appendChild(outerLbl)
        pop.appendChild(opt)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const ratioBtn = el('button', {
    text: `${state.ratio} ${state.res}`,
    onClick: () => {
      closeToolbarPopup()
      const pop = el('div', { className: 'lv-popover-inner-content', text: '画面比例 分辨率' })
      const smartLbl = el('label', { text: '智能', onClick: () => { state.ratio = '智能比例'; ratioBtn.innerText = `${state.ratio} ${state.res}` } })
      smartLbl.appendChild(el('input', { attrs: { type: 'radio' }, value: '', checked: state.ratio === '智能比例' }))
      pop.appendChild(smartLbl)
      for (const r of ['1:1', '3:4', '16:9', '4:3', '9:16', '2:3', '3:2', '21:9']) {
        const lbl = el('label', { text: r, onClick: () => { state.ratio = r; ratioBtn.innerText = `${state.ratio} ${state.res}` } })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: r, checked: state.ratio === r }))
        pop.appendChild(lbl)
      }
      const resChoices = state.model === 'Seedream 4.7' ? ['2k', '4k'] : ['1.5k', '2k', '3k']
      for (const res of resChoices) {
        const lbl = el('label', { text: res.toUpperCase(), onClick: () => { state.res = res.toUpperCase(); ratioBtn.innerText = `${state.ratio} ${state.res}` } })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: res, checked: state.res.toLowerCase() === res }))
        pop.appendChild(lbl)
      }
      const customLbl = el('label', { text: '自定义', attrs: { 'aria-disabled': 'true' } })
      customLbl.appendChild(el('input', { attrs: { type: 'radio' }, value: 'custom', disabled: true }))
      pop.appendChild(customLbl)
      activePopup = pop
      body.appendChild(pop)
    },
  })
  const countBtn = el('button', {
    attrs: { 'aria-label': `选择生成数量: ${state.count}` },
    text: `${state.count}张`,
    onClick: () => {
      closeToolbarPopup()
      const pop = el('div', { className: 'lv-popover-inner-content', text: '选择生成数量' })
      for (const n of [1, 2, 3, 4, 5, 6, 7, 8]) {
        const lbl = el('label', {
          text: String(n),
          onClick: () => {
            state.count = n
            countBtn.setAttribute('aria-label', `选择生成数量: ${n}`)
            countBtn.innerText = `${n}张`
          },
        })
        lbl.appendChild(el('input', { attrs: { type: 'radio' }, value: String(n), checked: state.count === n }))
        pop.appendChild(lbl)
      }
      activePopup = pop
      body.appendChild(pop)
    },
  })

  function mountModeControls() {
    for (const c of [skillBox, agentModelBox, modelBox, ratioBtn, countBtn]) {
      if (c.parentElement) c.parentElement.removeChild(c)
    }
    if (state.mode === '图片生成') {
      location.href = 'https://jimeng.jianying.com/ai-tool/generate/?type=image'
      setTimeout(() => {
        gen.appendChild(modelBox)
        gen.appendChild(ratioBtn)
        gen.appendChild(countBtn)
      }, 60)
    } else {
      location.href = 'https://jimeng.jianying.com/ai-tool/generate/?type=agentic'
      gen.appendChild(skillBox)
      gen.appendChild(agentModelBox)
    }
  }
  gen.appendChild(modeBox)
  mountModeControls()

  const runEnsure = vm.runInContext(ensureSrc, sandbox)
  const runActive = vm.runInContext(activeSrc, sandbox)

  // 1. Switch from Agent 模式 -> 图片生成 -> Seedream 5.0 Pro (must not hit Seedream 5.0 Flash)
  const resPro = JSON.parse(await runEnsure({ mode: '图片生成', model: 'Seedream 5.0 Pro', ratio: '16:9', resolution: '2k', count: 2, timeoutMs: 5000 }))
  assert.strictEqual(resPro.ok, true, 'switch to Seedream 5.0 Pro failed: ' + JSON.stringify(resPro))
  assert.strictEqual(state.model, 'Seedream 5.0 Pro')
  assert.strictEqual(activePopup, null, 'outside click must dismiss toolbar popover')
  assert.strictEqual(promo.isConnected, true, 'promo popover must stay harmlessly ignored')

  // 2. Switch from Agent 模式 -> 图片生成 -> Seedream 4.7 -> 3:4 · 2K · 6张
  state.mode = 'Agent 模式'
  modeBox.innerText = 'Agent 模式'
  mountModeControls()
  const cfg47 = { mode: '图片生成', model: 'Seedream 4.7', ratio: '3:4', resolution: '2k', count: 6, timeoutMs: 5000 }
  const res47 = JSON.parse(await runEnsure(cfg47))
  assert.strictEqual(res47.ok, true, 'Agent -> Seedream 4.7 failed: ' + JSON.stringify(res47))
  assert.strictEqual(state.mode, '图片生成')
  assert.strictEqual(state.model, 'Seedream 4.7')
  assert.strictEqual(state.ratio, '3:4')
  assert.strictEqual(state.res, '2K')
  assert.strictEqual(state.count, 6)
  assert.strictEqual(runActive(cfg47), true)
  assert.strictEqual(activePopup, null)

  // 3. Probe output caps starting from Agent 模式
  state.mode = 'Agent 模式'
  modeBox.innerText = 'Agent 模式'
  state.model = 'Seedream 5.5'
  state.res = '1.5K'
  modelBox.innerText = 'Seedream 5.5'
  ratioBtn.innerText = '智能比例 1.5K'
  mountModeControls()

  const caps = await vm.runInContext(probeSrc, sandbox)
  assert.strictEqual(caps.ok, true, 'jimengOutputCapsProbeJS from Agent 模式 failed: ' + JSON.stringify(caps))
  assert.strictEqual(caps.model, 'Seedream 4.7')
  assert.strictEqual(caps.supportsAuto, true)
  assert.strictEqual(caps.autoLabel, '智能比例')
  assert.deepStrictEqual(Array.from(caps.resolutions), ['2K', '4K'])
  assert.strictEqual(activePopup, null, 'probe must close toolbar popover via outside click')
}

async function testUploadDismissesPromoModalAndBypassesShowOpenFilePicker() {
  const { sandbox, doc, body } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image')
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  body.appendChild(gen)
  const realBox = el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 })
  gen.appendChild(realBox)

  let fsaCalls = 0
  let fallbackInputClicks = 0
  const origShowOpenFilePicker = function showOpenFilePicker() {
    fsaCalls++
    return Promise.reject(Object.assign(new Error('Intercepted by Page.setInterceptFileChooserDialog()'), { name: 'AbortError' }))
  }
  sandbox.showOpenFilePicker = origShowOpenFilePicker

  const refsBar = el('div', { attrs: { 'data-content-generator-references': 'true' }, width: 200, height: 64 })
  const refItem0 = el('div', { className: 'reference-item-se7IKP', attrs: { 'data-index': '0' }, width: 48, height: 64 })
  const uploadBtn = el('div', {
    className: 'reference-upload-Jp_yFQ',
    attrs: { role: 'button', 'aria-label': '上传参考', 'aria-busy': 'false' },
    width: 56,
    height: 70,
    onClick: () => {
      // Simulate Jimeng's live tu.*.js file picker: prefers window.showOpenFilePicker when callable, else falls back to <input type="file">
      const picker = Reflect.get(sandbox, 'showOpenFilePicker')
      if (typeof picker === 'function') {
        picker()
        return
      }
      fallbackInputClicks++
      sandbox.__tulaiChooserOpened = true
    },
  })
  refItem0.appendChild(uploadBtn)
  refsBar.appendChild(refItem0)
  gen.appendChild(refsBar)

  // Blocking Arco/Lavie promo modal covering the upload button
  const modalWrapper = el('div', { className: 'lv-modal-wrapper lv-modal-wrapper-align-center', width: 1200, height: 800 })
  const modal = el('div', { className: 'lv-modal lv-modal-simple lv-modal-closable', text: '不只是更划算，更适合团队管理 会员4.2折起 立即抢购', width: 520, height: 320 })
  const closeIcon = el('span', {
    className: 'lv-modal-close-icon',
    width: 24,
    height: 24,
    onClick: () => {
      if (modalWrapper.parentElement) modalWrapper.parentElement.removeChild(modalWrapper)
    },
  })
  // Simulate inline <span> with clientWidth=0 but valid bounding rect
  closeIcon.clientWidth = 0
  closeIcon.clientHeight = 0
  closeIcon.getBoundingClientRect = () => ({ width: 24, height: 24, left: 600, top: 120 })
  closeIcon.appendChild(el('svg', { attrs: { 'aria-label': '关闭' }, width: 16, height: 16 }))
  modal.appendChild(closeIcon)
  modalWrapper.appendChild(modal)
  body.appendChild(modalWrapper)

  doc.elementFromPoint = () => (modalWrapper.isConnected ? modalWrapper : uploadBtn)
  sandbox.tulaiClick = (target) => {
    if (target === uploadBtn && modalWrapper.isConnected) return Promise.resolve(false)
    if (target && typeof target.click === 'function') target.click()
    return Promise.resolve(true)
  }

  // 1. tulaiOpenUpload must dismiss blocking promo modal, bypass showOpenFilePicker, trigger <input type="file"> fallback, and restore showOpenFilePicker
  const openRes = JSON.parse(await sandbox.tulaiOpenUpload())
  assert.strictEqual(openRes.opened, true, 'tulaiOpenUpload must succeed after dismissing promo modal')
  assert.strictEqual(modalWrapper.isConnected, false, 'promo modal must be dismissed')
  assert.strictEqual(fsaCalls, 0, 'window.showOpenFilePicker must be suppressed during upload click')
  assert.strictEqual(fallbackInputClicks, 1, 'Jimeng must fall back to <input type="file">')
  assert.strictEqual(sandbox.showOpenFilePicker, origShowOpenFilePicker, 'window.showOpenFilePicker must be restored after upload click')

  // 2. Login/captcha modal must NOT be dismissed, and showOpenFilePicker must still be restored on failure
  const loginModal = el('div', { className: 'lv-modal-wrapper', width: 1200, height: 800 })
  const loginInner = el('div', { className: 'lv-modal', text: '请先登录 扫码登录', width: 420, height: 320 })
  loginInner.appendChild(el('span', {
    className: 'lv-modal-close-icon',
    width: 24,
    height: 24,
    onClick: () => { if (loginModal.parentElement) loginModal.parentElement.removeChild(loginModal) },
  }))
  loginModal.appendChild(loginInner)
  body.appendChild(loginModal)
  doc.elementFromPoint = () => (loginModal.isConnected ? loginModal : uploadBtn)
  sandbox.tulaiClick = (target) => {
    if (target === uploadBtn && loginModal.isConnected) return Promise.resolve(false)
    if (target && typeof target.click === 'function') target.click()
    return Promise.resolve(true)
  }
  let failed = false
  try {
    await sandbox.tulaiOpenUpload()
  } catch (e) {
    failed = /点击上传入口失败/.test(String(e && e.message))
  }
  assert.strictEqual(failed, true, 'protected login modal must not be bypassed')
  assert.strictEqual(loginModal.isConnected, true, 'protected login modal must remain open')
  assert.strictEqual(sandbox.showOpenFilePicker, origShowOpenFilePicker, 'window.showOpenFilePicker must be restored even when openUpload fails')

  // 3. jimengEnsureConfigJS also dismisses blocking promo modal before interacting with toolbar
  body.removeChild(loginModal)
  const promoModal2 = el('div', { className: 'lv-modal-wrapper', width: 1200, height: 800 })
  const promoInner2 = el('div', { className: 'lv-modal', text: '限时抢购 会员4.2折起', width: 500, height: 300 })
  promoInner2.appendChild(el('span', {
    className: 'lv-modal-close-icon',
    width: 24,
    height: 24,
    onClick: () => { if (promoModal2.parentElement) promoModal2.parentElement.removeChild(promoModal2) },
  }))
  promoModal2.appendChild(promoInner2)
  body.appendChild(promoModal2)

  gen.appendChild(el('div', { attrs: { role: 'combobox', 'aria-label': '创作类型' }, text: '图片生成' }))
  gen.appendChild(el('div', { attrs: { role: 'combobox', 'aria-label': '模型' }, text: 'Seedream 4.7' }))
  gen.appendChild(el('button', { text: '智能 2K' }))
  gen.appendChild(el('button', { attrs: { 'aria-label': '选择生成数量: 1' }, text: '1张' }))

  const ensureSrc = extractGoBacktickConst(path.join(__dirname, '..', 'jimeng.go'), 'jimengEnsureConfigJS')
  const runEnsure = vm.runInContext(ensureSrc, sandbox)
  const ensureRes = JSON.parse(await runEnsure({ mode: '图片生成', model: 'Seedream 4.7', ratio: '智能', resolution: '2k', count: 1, timeoutMs: 3000 }))
  assert.strictEqual(ensureRes.ok, true)
  assert.strictEqual(promoModal2.isConnected, false, 'jimengEnsureConfigJS must dismiss blocking promo modal')
}

async function testHookInterceptsJimengXHRWithImageQueryParam() {
  const cleanUrl1 = 'https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/clean_xhr_1.png?x-signature=c1'
  const cleanUrl2 = 'https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/clean_xhr_2.png?x-signature=c2'
  const outUrl1 = 'https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/out_xhr_1~tplv-tb4s082cfz-aigc_watermark.webp?x-signature=w1'
  const outUrl2 = 'https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/out_xhr_2~tplv-tb4s082cfz-aigc_watermark.webp?x-signature=w2'
  let pollStep = 0
  const env = makeEnv(
    'https://jimeng.jianying.com/ai-tool/generate/?type=image',
    async (input, init) => {
      const u = typeof input === 'string' ? input : input.url
      const reqBody = init && init.body ? JSON.parse(init.body) : {}
      if (u.includes('/mweb/v1/get_history_by_ids')) {
        assert.strictEqual(reqBody.submit_ids[0], 'sub-only-1', 'must fall back to submit_ids when historyIds empty')
        return {
          ok: true,
          headers: { get: () => 'application/json' },
          clone() { return this },
          json: async () => ({
            ret: '0',
            data: {
              'sub-only-1': {
                is_batch_parent: true,
                child_history_list: [
                  {
                    status: 50,
                    item_list: [
                      {
                        common_attr: { id: 'it-clean-1', cover_url_map: { origin: cleanUrl1 } },
                        image: { large_images: [{ image_uri: 'tos/uri1', image_url: outUrl1 }] },
                      },
                    ],
                  },
                ],
              },
            },
          }),
        }
      }
      if (u.includes('/lv/v1/editor/image/batch_get_url')) {
        return {
          ok: true,
          headers: { get: () => 'application/json' },
          clone() { return this },
          json: async () => ({ BaseResp: { StatusCode: 0 }, data: [] }),
        }
      }
      return { ok: true, headers: { get: () => 'application/json' }, clone() { return this }, json: async () => ({}) }
    },
    async ({ url }) => {
      if (url.includes('/mweb/v1/aigc_draft/generate')) {
        return {
          headers: { 'content-type': 'application/json; charset=utf-8' },
          json: {
            ret: '0',
            data: {
              fail_code: 0,
              aigc_data: {
                history_record_id: '0',
                submit_id: 'sub-999',
              },
            },
          },
        }
      }
      if (url.includes('/mweb/v1/get_history_by_ids')) {
        pollStep++
        if (pollStep === 1) {
          return {
            responseType: 'json',
            headers: { 'content-type': 'application/json; charset=utf-8' },
            json: {
              ret: '0',
              data: {
                'sub-999': {
                  history_record_id: 'hist-real-1',
                  submit_id: 'sub-999',
                  status: 20,
                  item_list: [],
                },
              },
            },
          }
        }
        return {
          responseType: 'json',
          headers: { 'content-type': 'application/json; charset=utf-8' },
          json: {
            ret: '0',
            data: {
              'hist-real-1': {
                history_record_id: 'hist-real-1',
                is_batch_parent: true,
                status: 50,
                item_list: [],
                child_history_list: [
                  {
                    status: 50,
                    item_list: [
                      {
                        common_attr: { id: 'it-1', cover_width: 1536, cover_height: 2048 },
                        image: { large_images: [{ image_uri: 'tos/uri1', image_url: outUrl1 }] },
                      },
                      {
                        common_attr: { id: 'it-2', cover_width: 1536, cover_height: 2048 },
                        image: { large_images: [{ image_uri: 'tos/uri2', image_url: outUrl2 }] },
                      },
                    ],
                  },
                ],
              },
            },
          },
        }
      }
      return { json: { ret: '0' } }
    },
  )

  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  gen.appendChild(el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 }))
  env.body.appendChild(gen)
  env.sandbox.__tulaiMarkTask()

  // Live Jimeng URL carries `babi_param={"scenario":"image_video_generation"}` which contains "image" twice!
  const xGen = new env.sandbox.XMLHttpRequest()
  xGen.open('POST', 'https://jimeng.jianying.com/mweb/v1/aigc_draft/generate?aid=513695&babi_param=%7B%22scenario%22%3A%22image_video_generation%22%7D')
  xGen.send(JSON.stringify({ submit_id: 'sub-999' }))
  await new Promise((r) => setTimeout(r, 15))
  assert.strictEqual(env.sandbox.__tulaiJimengTurn.submitted, true, 'XHR generate with babi_param=image must mark submitted=true')
  assert.deepStrictEqual(Array.from(env.sandbox.__tulaiJimengTurn.submitIds), ['sub-999'])
  assert.deepStrictEqual(Array.from(env.sandbox.__tulaiJimengTurn.historyIds), [], 'history_record_id="0" must be ignored')

  // First XHR poll (responseType='json', keyed by submit_id, status=20)
  const xPoll1 = new env.sandbox.XMLHttpRequest()
  xPoll1.open('POST', 'https://jimeng.jianying.com/mweb/v1/get_history_by_ids?aid=513695')
  xPoll1.send(JSON.stringify({ submit_ids: ['sub-999'] }))
  await new Promise((r) => setTimeout(r, 15))
  assert.deepStrictEqual(Array.from(env.sandbox.__tulaiJimengTurn.historyIds), ['hist-real-1'], 'must learn real history_record_id from matched poll record')
  const live1 = env.sandbox.__tulaiLiveImages()
  assert.strictEqual(live1.busy, true)
  assert.strictEqual(live1.done, false)

  // Second XHR poll (is_batch_parent + child_history_list + cover_width/cover_height fallback)
  const xPoll2 = new env.sandbox.XMLHttpRequest()
  xPoll2.open('POST', 'https://jimeng.jianying.com/mweb/v1/get_history_by_ids?aid=513695')
  xPoll2.send(JSON.stringify({ history_ids: ['hist-real-1'] }))
  await new Promise((r) => setTimeout(r, 15))
  const live2 = env.sandbox.__tulaiLiveImages()
  assert.strictEqual(live2.busy, false)
  assert.strictEqual(live2.done, true)
  assert.deepStrictEqual(Array.from(live2.images, (x) => x.url), [outUrl1, outUrl2])
  assert.strictEqual(live2.images[0].w, 1536)
  assert.strictEqual(live2.images[0].h, 2048)

  // __tulaiJimengResolveClean with only submitIds + is_batch_parent
  env.sandbox.__tulaiJimengTurn.historyIds.length = 0
  env.sandbox.__tulaiJimengTurn.submitIds.length = 0
  env.sandbox.__tulaiJimengTurn.submitIds.push('sub-only-1')
  const cleanRes = JSON.parse(await env.sandbox.__tulaiJimengResolveClean())
  assert.strictEqual(cleanRes.byIndex[0], cleanUrl1)

  // fail_code != 0 on XHR generate fails tulaiSendPrompt early with attempted=false
  const failEnv = makeEnv(
    'https://jimeng.jianying.com/ai-tool/generate/?type=image',
    null,
    async ({ url }) => {
      if (url.includes('/mweb/v1/aigc_draft/generate')) {
        return {
          headers: { 'content-type': 'application/json; charset=utf-8' },
          json: { ret: '0', data: { fail_code: 4001, fail_starling_message: '今日生成额度已用完' } },
        }
      }
      return { json: { ret: '0' } }
    },
  )
  const fGen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  const fBox = el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, text: '测试', width: 600, height: 48 })
  const fSubmit = el('button', {
    attrs: { 'data-testid': 'dreamina.generator.submit', 'data-generator-submit-available': 'true' },
    width: 36,
    height: 36,
    onClick: () => {
      const x = new failEnv.sandbox.XMLHttpRequest()
      x.open('POST', 'https://jimeng.jianying.com/mweb/v1/aigc_draft/generate?aid=513695&babi_param=%7B%22scenario%22%3A%22image_video_generation%22%7D')
      x.send('{}')
    },
  })
  fGen.appendChild(fBox)
  fGen.appendChild(fSubmit)
  failEnv.body.appendChild(fGen)
  failEnv.doc.elementFromPoint = () => fSubmit
  failEnv.sandbox.__tulaiMarkTask()
  assert.strictEqual(failEnv.sandbox.tulaiMarkComposer(), true)
  const tStart = Date.now()
  const sendFail = JSON.parse(await failEnv.sandbox.tulaiSendPrompt())
  assert.ok(Date.now() - tStart < 3000, 'tulaiSendPrompt must fail fast instead of hanging 15s on API error')
  assert.strictEqual(sendFail.attempted, false)
  assert.ok(sendFail.error.includes('今日生成额度已用完'), 'got error: ' + sendFail.error)

  // status 10 and nested task.status 40 both map to failed / error-reply
  for (const [stCode, useTask] of [[10, false], [40, true]]) {
    const stEnv = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=image', null, async ({ url }) => {
      if (url.includes('/mweb/v1/aigc_draft/generate')) {
        return { json: { ret: '0', data: { aigc_data: { history_record_id: 'h-fail' } } } }
      }
      const rec = useTask
        ? { task: { status: stCode, fail_msg: '敏感内容被拦截' }, item_list: [] }
        : { status: stCode, fail_msg: '生成任务异常终止', item_list: [] }
      return { json: { ret: '0', data: { 'h-fail': rec } } }
    })
    stEnv.sandbox.__tulaiMarkTask()
    const xg = new stEnv.sandbox.XMLHttpRequest()
    xg.open('POST', 'https://jimeng.jianying.com/mweb/v1/aigc_draft/generate')
    xg.send('{}')
    await new Promise((r) => setTimeout(r, 10))
    const xp = new stEnv.sandbox.XMLHttpRequest()
    xp.open('POST', 'https://jimeng.jianying.com/mweb/v1/get_history_by_ids')
    xp.send('{}')
    await new Promise((r) => setTimeout(r, 10))
    const liveErr = stEnv.sandbox.__tulaiLiveImages()
    assert.strictEqual(liveErr.reason, 'error-reply', 'status ' + stCode + ' must produce error-reply')
    assert.strictEqual(stEnv.sandbox.__tulaiJimengTurn.failed, true)
  }
}

async function testJimengDOMFallbackInsidePromptTriggerWrapper() {
  const { sandbox, body, location } = makeEnv('https://jimeng.jianying.com/ai-tool/generate/?type=agentic')
  const gen = el('div', { attrs: { 'data-testid': 'dreamina.generator' }, width: 900, height: 140 })
  gen.appendChild(el('div', { attrs: { role: 'textbox', 'aria-label': '提示词', contenteditable: 'true' }, width: 600, height: 48 }))
  // Image inside generator must be ignored
  gen.appendChild(el('img', { src: 'https://p3-dreamina-sign.byteimg.com/tos/gen_noise.png', width: 200, height: 200, naturalWidth: 512, naturalHeight: 512 }))
  body.appendChild(gen)

  // Non-image query type must fail __tulaiChatReady with why='url'
  const agenticReady = sandbox.__tulaiChatReady()
  assert.strictEqual(agenticReady.ready, false)
  assert.ok(agenticReady.why.split(',').includes('url'), 'expected why=url on ?type=agentic: ' + JSON.stringify(agenticReady))

  location.href = 'https://jimeng.jianying.com/ai-tool/generate/?type=image'
  const imgReady = sandbox.__tulaiChatReady()
  assert.strictEqual(imgReady.ready, true, 'expected ready=true on ?type=image: ' + JSON.stringify(imgReady))

  sandbox.__tulaiMarkTask()

  // New result card wrapped inside loading-prompt-trigger-* (class contains "prompt-")
  const promptTrigger = el('div', { className: 'loading-prompt-trigger-abc prompt-trigger-def', width: 600, height: 400 })
  const recordWrap = el('div', { className: 'image-record-container-zIhxEN', width: 580, height: 380 })
  const recordContent = el('div', { className: 'image-record-content-wNUkhc', width: 580, height: 360 })
  const card = el('div', { className: 'image-card-container-x0UuDY', width: 320, height: 420 })
  const genImg = el('img', {
    src: 'https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/dom_generated_1.png?x-signature=dom1',
    attrs: { loading: 'lazy' },
    width: 320,
    height: 420,
    naturalWidth: 1024,
    naturalHeight: 1365,
  })
  genImg.loading = 'lazy'
  card.appendChild(genImg)

  // Download button icon/thumb inside card must still be excluded
  const dlBtn = el('button', { attrs: { 'aria-label': '下载原图' }, width: 32, height: 32 })
  dlBtn.appendChild(el('img', { src: 'https://p3-dreamina-sign.byteimg.com/tos/dl_btn.png', width: 200, height: 200, naturalWidth: 200, naturalHeight: 200 }))
  card.appendChild(dlBtn)

  // Prompt-tooltip reference thumbnail must still be excluded
  const tooltipRef = el('div', { className: 'prompt-tooltip-content-xyz', width: 200, height: 140 })
  tooltipRef.appendChild(el('img', { src: 'https://p3-dreamina-sign.byteimg.com/tos/ref_thumb.png', width: 128, height: 128, naturalWidth: 512, naturalHeight: 512 }))
  promptTrigger.appendChild(tooltipRef)

  recordContent.appendChild(card)
  recordWrap.appendChild(recordContent)
  promptTrigger.appendChild(recordWrap)
  body.appendChild(promptTrigger)

  const domLive = sandbox.__tulaiLiveImages()
  assert.strictEqual(domLive.done, true, 'DOM result inside loading-prompt-trigger must set done=true')
  assert.strictEqual(genImg.loading, 'eager', 'lazy result image must be flipped to eager')
  assert.deepStrictEqual(
    Array.from(domLive.images, (x) => x.url),
    ['https://p3-dreamina-sign.byteimg.com/tos-cn-i-tb4s082cfz/dom_generated_1.png?x-signature=dom1'],
  )

  // Active DOM loading containers outside generator must keep busy=true
  const loader1 = el('div', { className: 'loading-container-a1b2', width: 160, height: 160 })
  body.appendChild(loader1)
  assert.strictEqual(sandbox.__tulaiLiveImages().busy, true, 'loading-container-* must set busy=true')
  body.removeChild(loader1)

  const badge = el('div', { className: 'progress-badge-c3d4', width: 72, height: 24 })
  body.appendChild(badge)
  assert.strictEqual(sandbox.__tulaiLiveImages().busy, true, 'progress-badge-* must set busy=true')
  body.removeChild(badge)
  assert.strictEqual(sandbox.__tulaiLiveImages().busy, false)
}

;(async () => {
  await testComposerIgnoresSizerAndHandlesSixRefs()
  await testHookInterceptsJimengAPIForSixImagesAndFaults()
  await testHookInterceptsJimengXHRWithImageQueryParam()
  await testJimengDOMFallbackInsidePromptTriggerWrapper()
  await testEnsureConfigSelectsToolbarParamsAndSkipsWhenMatched()
  await testGroupedSeedreamMenu()
  await testSlowScrollableModelMenu()
  await testEnsureConfigAndCapsFromAgentModeWithPromoAndOutsideClick()
  await testUploadDismissesPromoModalAndBypassesShowOpenFilePicker()
  console.log('jimeng_dom_test.js: all checks passed')
})().catch((err) => {
  console.error(err)
  process.exit(1)
})
