// 用最小 DOM 夹具核对 page.js 的锚点。豆包锚点来自 internal/strategy/js/ego.js：upload_file_button、上传文件或图片、mdbox_image。
const assert = require('assert')
const fs = require('fs')
const path = require('path')
const vm = require('vm')

globalThis.getComputedStyle = (el) => ({
  display: (el && el.display) || 'block',
  visibility: (el && el.visibility) || 'visible',
  opacity: el && el.opacity != null ? String(el.opacity) : '1',
})

class El {
  constructor(tag, attrs) {
    this.nodeType = 1
    this.tagName = String(tag || 'div').toUpperCase()
    this.attrs = Object.assign({}, attrs || {})
    this.children = []
    this.childNodes = []
    this.parentElement = null
    this.innerText = ''
    this.textContent = ''
    this.value = ''
    this.disabled = false
    this.isConnected = true
    this.complete = false
    this.naturalWidth = 0
    this.src = ''
    this.currentSrc = ''
    this.id = this.attrs.id || ''
    this.className = this.attrs.class || ''
    this.rect = { width: 80, height: 24, left: 0, top: 0 }
    this.files = null
  }

  getAttribute(name) {
    if (name === 'id') return this.id || null
    if (name === 'class') return this.className || null
    if (this.attrs[name] == null || this.attrs[name] === false) return null
    return String(this.attrs[name])
  }

  setAttribute(name, value) {
    const str = String(value)
    if (name === 'id') this.id = str
    else if (name === 'class') this.className = str
    this.attrs[name] = str
  }

  getBoundingClientRect() {
    return this.rect
  }

  contains(el) {
    for (let node = el; node; node = node.parentElement) if (node === this) return true
    return false
  }

  matches(sel) {
    return matchSelector(this, sel)
  }

  closest(sel) {
    for (let node = this; node; node = node.parentElement) {
      if (node.matches && node.matches(sel)) return node
    }
    return null
  }

  querySelectorAll(sel) {
    return descendants(this).filter((el) => matchSelector(el, sel))
  }

  querySelector(sel) {
    return this.querySelectorAll(sel)[0] || null
  }

  append(child) {
    child.parentElement = this
    this.children.push(child)
    this.childNodes.push(child)
    return child
  }

  addText(text) {
    this.childNodes.push({ nodeType: 3, nodeValue: text })
    this.innerText += text
    this.textContent += text
    return this
  }

  focus() {}
  dispatchEvent() {}
  click() { this.clicked = (this.clicked || 0) + 1 }
}

function descendants(root) {
  const out = []
  function walk(node) {
    for (const child of node.children) {
      out.push(child)
      walk(child)
    }
  }
  walk(root)
  return out
}

function splitComma(selector) {
  const parts = []
  let buf = ''
  let quote = ''
  for (const ch of selector) {
    if (quote) {
      buf += ch
      if (ch === quote) quote = ''
      continue
    }
    if (ch === '"' || ch === "'") {
      quote = ch
      buf += ch
      continue
    }
    if (ch === ',') {
      parts.push(buf)
      buf = ''
      continue
    }
    buf += ch
  }
  if (buf) parts.push(buf)
  return parts
}

function readIdent(source, index) {
  let end = index
  while (end < source.length && source[end] !== '#' && source[end] !== '.' && source[end] !== '[' && source[end] !== ' ') end++
  return { token: source.slice(index, end), next: end }
}

function matchCompound(el, raw) {
  const compound = raw.trim()
  if (!compound) return false
  let index = 0
  while (index < compound.length) {
    const ch = compound[index]
    if (ch === '#') {
      const ident = readIdent(compound, index + 1)
      if ((el.id || '') !== ident.token) return false
      index = ident.next
      continue
    }
    if (ch === '.') {
      const ident = readIdent(compound, index + 1)
      const classes = String(el.className || '').split(/\s+/).filter(Boolean)
      if (!classes.includes(ident.token)) return false
      index = ident.next
      continue
    }
    if (ch === '[') {
      const end = compound.indexOf(']', index)
      if (end < 0) return false
      const body = compound.slice(index + 1, end)
      const matched = body.match(/^([^^$*~|=]+)(\^=|\*=|=)?(?:"([^"]*)"|'([^']*)'|([^]*))?$/)
      if (!matched) return false
      const got = el.getAttribute(matched[1])
      if (got == null) return false
      const op = matched[2] || ''
      const value = matched[3] ?? matched[4] ?? matched[5] ?? ''
      if (op === '=' && got !== value) return false
      if (op === '^=' && !String(got).startsWith(value)) return false
      if (op === '*=' && !String(got).includes(value)) return false
      index = end + 1
      continue
    }
    const ident = readIdent(compound, index)
    if (!ident.token || el.tagName !== ident.token.toUpperCase()) return false
    index = ident.next
  }
  return true
}

function matchSelector(el, selector) {
  return splitComma(selector).some((part) => matchCompound(el, part))
}

function makeDoc(hostname) {
  const doc = new El('document')
  doc.hostname = hostname
  doc.body = new El('body')
  doc.append(doc.body)
  doc.querySelectorAll = (sel) => descendants(doc).filter((el) => matchSelector(el, sel))
  doc.querySelector = (sel) => doc.querySelectorAll(sel)[0] || null
  return doc
}


let rawEventListener
globalThis.document = {
  addEventListener(type, fn) { if (type === '__pb_raw_images__') rawEventListener = fn },
}
vm.runInThisContext(fs.readFileSync(path.join(__dirname, 'page.js'), 'utf8'))
delete globalThis.document
const Page = globalThis.TULAIPage
const traceScript = new vm.Script(fs.readFileSync(path.join(__dirname, '../../internal/strategy/js/selector_trace.js'), 'utf8'))

{
  const trace = traceScript.runInThisContext()
  for (let i = 0; i < 1000; i++) trace.match('入口', 'button', 1, i === 999)
  assert.strictEqual(trace.lines().length, 1)
  assert.match(trace.lines()[0], /未通过筛选 → 1 个候选，命中（1000 次，命中 1 次）/)
  for (let i = 0; i < 60; i++) trace.note('步骤' + i, '结果')
  assert.strictEqual(trace.lines().length, 33)
  assert.match(trace.lines()[32], /仅显示前 32 个不同步骤/)
  assert.deepStrictEqual(traceScript.runInThisContext().lines(), [])
}

const EMPTY_SVG = "<svg xmlns='http://www.w3.org/2000/svg' version='1.1' width='1536' height='1536'/>"
const EMPTY_SVG_URL = 'data:image/svg+xml,' + EMPTY_SVG

function surface() {
  const doc = makeDoc('www.doubao.com')
  const old = doc.body.append(new El('div'))
  const oldInput = old.append(new El('input', { type: 'file', id: 'old' }))
  oldInput.id = 'old'
  const twin = doc.body.append(new El('button', { 'data-testid': 'upload_file_button', id: 'twin' }))
  twin.id = 'twin'
  const wrap = doc.body.append(new El('div', { class: 'guidance-input-surface' }))
  wrap.className = 'guidance-input-surface'
  const box = wrap.append(new El('textarea'))
  const entry = wrap.append(new El('button', { 'data-testid': 'upload_file_button', id: 'entry' }))
  entry.id = 'entry'
  const hidden = wrap.append(new El('input', { type: 'file', id: 'new', accept: 'image/*' }))
  hidden.id = 'new'
  hidden.rect = { width: 0, height: 0, left: 0, top: 0 }
  return { doc, box, entry, hidden, twin }
}

function message(doc, role, text) {
  const el = doc.body.append(new El('div', { 'data-role': role }))
  if (text) el.addText(text)
  return el
}

{
  const { doc } = surface()
  const login = doc.body.append(new El('button', { 'data-testid': 'to_login_button' }))
  login.addText('登录')
  assert.strictEqual(Page.loginWall(doc), true, '未登录时即使有输入框，也不能当作已登录')
  login.display = 'none'
  assert.strictEqual(Page.loginWall(doc), false, '隐藏的登录按钮不应影响已登录页面')
}

{
  const { doc, hidden, entry, twin } = surface()
  const comp = Page.composer(doc)
  assert.strictEqual(Page.fileInput(doc, comp), hidden)
  assert.strictEqual(Page.uploadEntry(doc, comp), entry)
  assert.notStrictEqual(Page.uploadEntry(doc, comp), twin)
  boxSet(doc, '还没发送')
  assert.strictEqual(Page.unsentBlocksUpload(doc, comp), '')
}

function boxSet(doc, value) {
  Page.composer(doc).value = value
}

for (const attrs of [{ class: 'guidance-input-surface' }, { 'data-chat-input-body': '1' }]) {
  const doc = makeDoc('www.doubao.com')
  doc.body.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': 'old.png' }))
  const wrap = doc.body.append(new El('div', attrs))
  const input = wrap.append(new El('div'))
  input.append(new El('textarea'))
  input.append(new El('button'))
  const baseline = new Set(descendants(doc))
  wrap.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': 'source.png' }))
  assert.strictEqual(Page.uploadEntry(doc, Page.composer(doc)), null)
  assert.deepStrictEqual(Page.attachmentNames(doc), ['source.png'], '图像模式没有旧上传按钮标识时，仍须读取同一输入壳内的附件')
  assert.strictEqual(Page.freshAttachment(doc, baseline), true)
}

for (const prefix of ['生成图片：', '生成图片: ']) {
  const { doc, box } = surface()
  const prompt = '橙色陶瓷杯静物图片'
  box.value = prompt
  message(doc, 'user', prefix + prompt)
  const old = message(doc, 'assistant', '')
  rasterImg(old.append(new El('div', { 'data-testid': 'mdbox_image' })), 'https://cdn.example/old-mode.png', 1024)
  const marked = Page.mark(doc, prompt)
  assert.strictEqual(Page.sendAccepted(doc, marked), false, '旧的带前缀消息不能算新发送')
  assert.strictEqual(Page.resultImages(doc, marked).length, 0)
  const user = message(doc, 'user', '')
  user.append(new El('p')).addText(prefix + prompt)
  user.append(new El('span')).addText('今天 19:32')
  const answer = message(doc, 'assistant', '')
  rasterImg(answer.append(new El('div', { 'data-testid': 'mdbox_image' })), 'https://cdn.example/new-mode.png', 1024)
  assert.strictEqual(Page.sendAccepted(doc, marked), true)
  assert.deepStrictEqual(Page.newAssistants(doc, marked), [answer])
  assert.deepStrictEqual(Page.resultImages(doc, marked).map(image => image.url), ['https://cdn.example/new-mode.png'])
}

async function testHomeImageMode() {
  const doc = makeDoc('www.doubao.com')
  const home = doc.body.append(new El('div', { 'data-testid': 'flow_chat_guidance_page' }))
  // 新首页把快捷卡片和输入区分列在不同分支，距离超过旧技能栏的查找范围。
  let container = home
  for (let i = 0; i < 5; i++) container = container.append(new El('div'))
  const input = container.append(new El('div', { 'data-testid': 'chat_input' }))
  input.append(new El('textarea'))
  const cards = parent => parent.append(new El('div', { 'data-testid': 'work-home-scene-suggestions' }))
  const another = doc.body.append(new El('div', { 'data-testid': 'flow_chat_guidance_page' }))
  const ignored = [
    cards(another).append(new El('button')).addText('图片生成'),
    cards(home.append(new El('div', { 'data-role': 'assistant' }))).append(new El('button')).addText('图片生成'),
    cards(home.append(new El('aside'))).append(new El('button')).addText('图片生成'),
    cards(home.append(new El('div', { 'aria-hidden': 'true' }))).append(new El('button')).addText('图片生成'),
    home.append(new El('button')).addText('图片生成'),
  ]
  const row = cards(home)
  ignored.push(row.append(new El('button')).addText('图片生成教程'))
  ignored.push(row.append(new El('button', { 'aria-disabled': 'true' })).addText('图像生成'))
  const workspace = doc.body.append(new El('button', { 'data-testid': 'workspace-switch-chip' })).addText('豆包工作')
  const tabs = home.append(new El('div', { 'data-testid': 'work-home-scene-tabs' }))
  const visual = tabs.append(new El('button')).addText('视觉创作')
  const unavailable = await Page.ensureImageMode(doc, null, 100)
  assert.strictEqual(unavailable.code, 'E_DOUBAO_WORK_MODE')
  assert.match(unavailable.error, /豆包工作.*个人账号.*未开始任务/)
  const caps = await Page.probeOutputCaps(doc, 100)
  assert.strictEqual(caps.ok, false)
  assert.strictEqual(caps.code, unavailable.code)
  assert.ok(!workspace.clicked && !visual.clicked, '不切换账号身份，也不把视觉创作当成图片生成入口')
  workspace.opacity = '0'
  assert.doesNotMatch((await Page.ensureImageMode(doc, null, 100)).error, /豆包工作/)
  workspace.opacity = '1'
  // 即使处于工作版，能找到真实的图片生成入口时仍应正常使用。
  const entry = row.append(new El('button')).addText('图片生成')
  entry.click = function () {
    this.clicked = (this.clicked || 0) + 1
    input.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图片生成')
  }
  const trace = traceScript.runInThisContext()
  assert.strictEqual(Page.imageModeActive(doc), false, '首页推荐卡片不代表已经选中图片生成')
  assert.strictEqual((await Page.ensureImageMode(doc, null, 500, trace)).ok, true, trace.lines().join('\n'))
  assert.strictEqual((await Page.ensureImageMode(doc, null, 250)).already, true)
  assert.strictEqual(entry.clicked, 1)
  assert.ok(ignored.every(el => !el.clicked), '只允许操作当前输入区所属首页的可用图片生成卡片')
  assert.match(trace.lines().join('\n'), /work-home-scene-suggestions/)
}

async function testImageMode() {
  await testHomeImageMode()
  const { doc, box } = surface()
  const outside = doc.body.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  const bar = box.parentElement.append(new El('div', { 'data-testid': 'guidance-skill-bar' }))
  const button = bar.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  let clicks = 0
  let replacement
  button.click = function () {
    clicks++
    setTimeout(function () {
      box.isConnected = false
      replacement = box.parentElement.append(new El('textarea'))
      box.parentElement.append(new El('span')).addText('图像生成')
    }, 10)
  }
  assert.strictEqual(Page.imageModeActive(doc), false, '工具栏的同名入口不代表模式已选中')
  assert.strictEqual((await Page.ensureImageMode(doc)).ok, true)
  assert.strictEqual(Page.composer(doc), replacement, '切换模式后须使用重绘的输入框')
  assert.strictEqual(Page.imageModeActive(doc), true)
  assert.strictEqual((await Page.ensureImageMode(doc)).ok, true)
  assert.strictEqual(clicks, 1, '模式已经选中时不能再次点击')
  assert.strictEqual(outside.clicked, undefined, '不能点击输入区外的同名按钮')

  const selected = surface()
  const pressed = selected.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3', 'aria-pressed': 'true' })).addText('图像生成')
  assert.strictEqual((await Page.ensureImageMode(selected.doc)).ok, true)
  assert.strictEqual(pressed.clicked, undefined)

  const unchanged = surface()
  const entry = unchanged.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  assert.strictEqual((await Page.ensureImageMode(unchanged.doc, null, 250)).code, 'E_SELECTOR_MISS', '只有点击、没有选中证据时必须停止')
  assert.strictEqual(entry.clicked, 1, '等待模式生效时不能反复点击')

  // 点击后 2 秒多才出现已选标签（2026-11 冷加载实测）：默认窗口要等到它。
  const slow = surface()
  const slowEntry = slow.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  slowEntry.click = function () {
    slowEntry.clicked = (slowEntry.clicked || 0) + 1
    setTimeout(function () {
      slow.box.parentElement.append(new El('span')).addText('图像生成')
    }, 2200)
  }
  assert.strictEqual((await Page.ensureImageMode(slow.doc)).ok, true, '慢页面在默认窗口内生效')
  assert.strictEqual(slowEntry.clicked, 1)

  // 页面没挂载完时第一次点击会被吞掉（2026-11 冷加载实测）：间隔 3.5 秒补点。
  const swallowed = surface()
  const swallowEntry = swallowed.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  swallowEntry.click = function () {
    swallowEntry.clicked = (swallowEntry.clicked || 0) + 1
    if (swallowEntry.clicked < 2) return
    setTimeout(function () {
      swallowed.box.parentElement.append(new El('span')).addText('图像生成')
    }, 10)
  }
  assert.strictEqual((await Page.ensureImageMode(swallowed.doc)).ok, true, '被吞掉的点击要在补点后生效')
  assert.strictEqual(swallowEntry.clicked, 2, '只允许一次补点')

  const missing = surface()
  missing.doc.body.append(new El('span')).addText('图像生成')
  assert.strictEqual((await Page.ensureImageMode(missing.doc, null, 250)).code, 'E_SELECTOR_MISS', '输入区外的文字不能代表模式已选中')
  assert.strictEqual((await Page.ensureImageMode(missing.doc, () => true)).code, 'E_CANCELLED')
  missing.doc.body.append(new El('button', { 'data-testid': 'to_login_button' }))
  assert.strictEqual((await Page.ensureImageMode(missing.doc)).code, 'E_NOT_LOGGED_IN')

  // 2026-11 起已选模式挂固定 testid 的退出按钮，是最直接的「已进入图像模式」证据。
  const exitChip = surface()
  exitChip.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图像生成')
  assert.strictEqual(Page.imageModeActive(exitChip.doc), true, '退出按钮代表图像模式已选中')
  assert.strictEqual((await Page.ensureImageMode(exitChip.doc, null, 250)).ok, true, '已有退出按钮时不再点击入口')

  // 入口仍为 skill_bar_button_3，选中后显示「图片生成」，不依赖独立的比例按钮。
  const renamed = surface()
  const input = renamed.box.parentElement
  const renamedBtn = input.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图片生成')
  const hiddenChip = input.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图片生成')
  hiddenChip.display = 'none'
  const activeChip = input.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('视频生成')
  assert.strictEqual(Page.imageModeActive(renamed.doc), false, '隐藏的标签、未点击的入口和其他技能均不算已选中')
  activeChip.innerText = '图片生成教程'
  assert.strictEqual(Page.imageModeActive(renamed.doc), false, '技能名称必须完整匹配')
  renamedBtn.click = function () {
    renamedBtn.clicked = (renamedBtn.clicked || 0) + 1
    renamedBtn.isConnected = false
    activeChip.innerText = '图片生成'
  }
  const renamedTrace = traceScript.runInThisContext()
  assert.strictEqual((await Page.ensureImageMode(renamed.doc, null, 500, renamedTrace)).ok, true, '新版图片生成标签应确认切换成功')
  assert.strictEqual((await Page.ensureImageMode(renamed.doc, null, 250)).already, true)
  assert.strictEqual(renamedBtn.clicked, 1)
  assert.match(renamedTrace.lines().join('\n'), /点击「图片生成」.*已执行/)
  assert.match(renamedTrace.lines().join('\n'), /skill_input_exit_button.*2 个候选，命中/)
  assert.match(renamedTrace.lines().join('\n'), /已选技能 → 图片生成/)
  assert.doesNotMatch(renamedTrace.lines().join('\n'), /图片生成教程|视频生成/)

  // 按钮没有固定标识时，入口和已选标签也可能使用不同版本的文案。
  const mixed = surface()
  const mixedBar = mixed.box.parentElement.append(new El('div', { 'data-testid': 'guidance-skill-bar' }))
  const mixedEntry = mixedBar.append(new El('button')).addText('图片生成')
  mixedEntry.click = function () {
    mixed.box.parentElement.append(new El('span')).addText('图像生成')
  }
  assert.strictEqual(Page.imageModeActive(mixed.doc), false)
  assert.strictEqual((await Page.ensureImageMode(mixed.doc, null, 500)).ok, true, '新文案技能栏应能进入旧文案的图像模式')

  // 「更多」折叠菜单与技能栏文本按钮，以及游客态无入口的未登录归类。
  const overflow = surface()
  const moreBtn = overflow.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_more' })).addText('更多')
  moreBtn.click = function () {
    moreBtn.clicked = (moreBtn.clicked || 0) + 1
    const menu = overflow.doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
    const entry = menu.append(new El('div', { role: 'menuitem' })).addText('图片生成')
    entry.click = function () {
      entry.clicked = (entry.clicked || 0) + 1
      overflow.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
    }
  }
  assert.strictEqual((await Page.ensureImageMode(overflow.doc, null, 800)).ok, true, '更多菜单里的图像生成也要能点开')
  assert.strictEqual(moreBtn.clicked, 1)

  const skillBar = surface()
  const guidanceBar = skillBar.box.parentElement.append(new El('div', { 'data-testid': 'guidance-skill-bar' }))
  const guidanceBtn = guidanceBar.append(new El('button')).addText('图像生成')
  guidanceBtn.click = function () {
    guidanceBtn.clicked = (guidanceBtn.clicked || 0) + 1
    skillBar.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
  }
  assert.strictEqual((await Page.ensureImageMode(skillBar.doc, null, 800)).ok, true, '技能栏文本按钮也要能点击')
  assert.strictEqual(guidanceBtn.clicked, 1)

  const newBar = surface()
  const row = newBar.box.parentElement.append(new El('div'))
  const imgBtn = row.append(new El('button')).addText('图像生成')
  row.append(new El('button')).addText('PPT生成')
  row.append(new El('button')).addText('更多技能')
  imgBtn.click = function () {
    imgBtn.clicked = (imgBtn.clicked || 0) + 1
    newBar.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
  }
  assert.strictEqual(Page.imageModeActive(newBar.doc), false, '新版技能栏未选中图像生成时不能误判已激活')
  assert.strictEqual((await Page.ensureImageMode(newBar.doc, null, 800)).ok, true, '新版技能栏应能点击图像生成并激活')
  assert.strictEqual(imgBtn.clicked, 1)

  const editableDoc = makeDoc('www.doubao.com')
  const editableWrap = editableDoc.body.append(new El('div', { class: 'guidance-input-surface' }))
  const editableComp = editableWrap.append(new El('div', { contenteditable: 'true' }))
  editableComp.append(new El('div', { 'data-testid': 'skill_input_exit_button', contenteditable: 'false' })).addText('图像生成')
  assert.strictEqual(Page.setComposer(editableComp, '数字油画洗图'), true, '含技能退出标签的 contenteditable 输入框应能写入提示词')
  assert.strictEqual(Page.readComposer(editableComp), '数字油画洗图')
  assert.strictEqual(Page.imageModeActive(editableDoc), true, '写入提示词后不能抹掉图像生成模式标签')
  assert.strictEqual(Page.setComposer(editableComp, '第二轮洗图'), true)
  assert.strictEqual(Page.readComposer(editableComp), '第二轮洗图')
  assert.strictEqual(Page.imageModeActive(editableDoc), true)

  const guest = surface()
  guest.doc.body.append(new El('button')).addText('登录')
  assert.strictEqual(Page.loginWall(guest.doc), false, '仅有底部输入框和登录按钮时不直接破坏原有判定')
  assert.strictEqual((await Page.ensureImageMode(guest.doc, null, 250)).code, 'E_NOT_LOGGED_IN', '游客态无图像入口应归类为未登录')

  const modalGuest = surface()
  modalGuest.doc.body.append(new El('div', { role: 'dialog' })).addText('扫码登录')
  assert.strictEqual(Page.loginWall(modalGuest.doc), true, '出现登录弹窗时即使有输入框也要判为未登录')

  // 2026-11 新版 deterministic-overflow-list：深层嵌套（6 层）且无 testid 时不得误判已激活，
  // 且 opacity=0 的测量副本会被忽略，窄屏自动点击「技能」展开菜单并选中带副标题的「图像生成」。
  const deepBar = surface()
  const overflowList = deepBar.box.parentElement.append(new El('div', { class: 'deterministic-overflow-list-pbp6Jr' }))
  const itemWrap = overflowList.append(new El('div', { class: 'overflow-visible-item-SVWIz6' }))
  const spanWrap = itemWrap.append(new El('span'))
  const deepBtn = spanWrap.append(new El('button')).addText('图像生成')
  const layoutSpan = deepBtn.append(new El('span'))
  const contentSpan = layoutSpan.append(new El('span'))
  contentSpan.append(new El('div')).addText('图像生成')
  overflowList.append(new El('button')).addText('PPT 生成')
  assert.strictEqual(Page.imageModeActive(deepBar.doc), false, '新版深层嵌套技能栏未点击前不得误判已进入图像模式')

  const narrow = surface()
  const narrowList = narrow.box.parentElement.append(new El('div', { class: 'deterministic-overflow-list-pbp6Jr' }))
  const ghost3 = narrowList.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  ghost3.opacity = '0'
  const narrowMore = narrowList.append(new El('button', { 'data-testid': 'skill_bar_button_more' })).addText('技能')
  narrowMore.click = function () {
    narrowMore.clicked = (narrowMore.clicked || 0) + 1
    const menu = narrow.doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
    const entry = menu.append(new El('div', { role: 'menuitem' }))
    entry.append(new El('span')).addText('图像生成')
    entry.append(new El('span')).addText('描述画面生成图片')
    entry.innerText = '图像生成\n描述画面生成图片'
    entry.click = function () {
      entry.clicked = (entry.clicked || 0) + 1
      narrow.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
    }
  }
  const trace = traceScript.runInThisContext()
  narrow.box.value = '私密提示词'
  assert.strictEqual((await Page.ensureImageMode(narrow.doc, null, 800, trace)).ok, true, '窄屏隐藏测量副本后应通过「技能」菜单激活图像生成')
  assert.strictEqual(ghost3.clicked, undefined, 'opacity=0 的测量副本不得被点击')
  assert.strictEqual(narrowMore.clicked, 1)
  const detail = trace.lines().join('\n')
  assert.match(detail, /工具栏图像生成入口.*skill_bar_button_3.*1 个候选，不可见/)
  assert.match(detail, /点击「更多技能」.*已执行/)
  assert.match(detail, /菜单文字「图像生成」.*命中/)
  assert.match(detail, /点击「图像生成」.*已执行/)
  assert.match(detail, /skill_input_exit_button.*0 个候选，未命中 → 1 个候选，命中/)
  assert.doesNotMatch(detail, /私密提示词|描述画面生成图片/)

  // 下载电脑版推广弹窗（含「下载电脑版」+「立即下载」+「关闭」）应先关闭再点击「图像生成」。
  const promoCase = surface()
  const promoDlg = promoCase.doc.body.append(new El('div', { role: 'dialog' })).addText('下载电脑版 新用户领 30 天订阅权益')
  promoDlg.append(new El('button')).addText('立即下载')
  const promoClose = promoDlg.append(new El('button', { 'aria-label': '关闭' }))
  promoClose.click = function () {
    promoClose.clicked = (promoClose.clicked || 0) + 1
    promoDlg.isConnected = false
  }
  const promoImgBtn = promoCase.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  promoImgBtn.click = function () {
    promoImgBtn.clicked = (promoImgBtn.clicked || 0) + 1
    if (promoDlg.isConnected) return
    promoCase.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
  }
  assert.strictEqual((await Page.ensureImageMode(promoCase.doc, null, 1000)).ok, true, '关闭下载电脑版推广弹窗后应成功激活图像生成')
  assert.strictEqual(promoClose.clicked, 1)
  assert.strictEqual(promoImgBtn.clicked, 1)

  // 处于「工作 / 云电脑」模式时，应先切回「对话」再点击「图像生成」。
  const workCase = surface()
  const topSwitch = workCase.doc.body.append(new El('div'))
  const topChat = topSwitch.append(new El('button')).addText('对话')
  topSwitch.append(new El('button')).addText('工作')
  const modeBtn = workCase.box.parentElement.append(new El('button', { 'data-testid': 'chat_input_action_mode' })).addText('云电脑')
  workCase.box.parentElement.append(new El('button', { 'data-testid': 'general-agent-skill-button' })).addText('技能')
  topChat.click = function () {
    topChat.clicked = (topChat.clicked || 0) + 1
    modeBtn.innerText = '对话'
    const btn3 = workCase.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
    btn3.click = function () {
      btn3.clicked = (btn3.clicked || 0) + 1
      workCase.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
    }
  }
  assert.strictEqual((await Page.ensureImageMode(workCase.doc, null, 1200)).ok, true, '从云电脑工作模式切回对话后应成功进入图像生成')
  assert.strictEqual(topChat.clicked, 1)

  // 只有下拉菜单可切换模式时，点开 chat_input_action_mode 后应立刻选中菜单内的「对话」。
  const workMenuCase = surface()
  const menuModeBtn = workMenuCase.box.parentElement.append(new El('button', { 'data-testid': 'chat_input_action_mode' })).addText('云电脑')
  menuModeBtn.click = function () {
    menuModeBtn.clicked = (menuModeBtn.clicked || 0) + 1
    const menu = workMenuCase.doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
    const chatOpt = menu.append(new El('div', { role: 'menuitem' })).addText('对话')
    chatOpt.click = function () {
      chatOpt.clicked = (chatOpt.clicked || 0) + 1
      menu.isConnected = false
      menuModeBtn.innerText = '对话'
      const btn3 = workMenuCase.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
      btn3.click = function () {
        workMenuCase.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
      }
    }
  }
  assert.strictEqual((await Page.ensureImageMode(workMenuCase.doc, null, 1200)).ok, true, '通过模式下拉菜单切回对话后应立即进入图像生成')
  assert.strictEqual(menuModeBtn.clicked, 1)

  // 可信点击 window.tulaiClick 存在时，ensureImageMode 应优先走 tulaiClick。
  const trustedCase = surface()
  const trustedBtn = trustedCase.box.parentElement.append(new El('button', { 'data-testid': 'skill_bar_button_3' })).addText('图像生成')
  let trustedHits = 0
  const prevWindow = globalThis.window
  globalThis.window = {
    tulaiClick: async (el) => {
      if (el !== trustedBtn) return false
      trustedHits++
      trustedCase.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
      return true
    },
  }
  try {
    assert.strictEqual((await Page.ensureImageMode(trustedCase.doc, null, 800)).ok, true, '有 window.tulaiClick 时应通过可信点击激活图像生成')
    assert.strictEqual(trustedHits, 1)
    assert.strictEqual(trustedBtn.clicked, undefined, '可信点击成功时不再回退合成 click')
  } finally {
    if (prevWindow === undefined) delete globalThis.window
    else globalThis.window = prevWindow
  }
}

{
  const doc = makeDoc('www.doubao.com')
  const hiddenMenu = doc.body.append(new El('div', { role: 'listbox' }))
  hiddenMenu.rect = { width: 0, height: 0, left: 0, top: 0 }
  const stale = hiddenMenu.append(new El('div', { role: 'option' }))
  stale.addText('上传文件或图片')
  assert.strictEqual(Page.uploadImageItem(doc), null)
  const menu = doc.body.append(new El('div', { role: 'listbox' }))
  const other = menu.append(new El('div', { role: 'option' }))
  other.addText('上传文档')
  const image = menu.append(new El('div', { role: 'option' }))
  image.addText('上传文件或图片')
  assert.strictEqual(Page.uploadImageItem(doc), image)
}

{
  const { doc, box } = surface()
  const comp = Page.composer(doc)
  assert.strictEqual(Page.setComposer(comp, '水彩风格'), true)
  assert.strictEqual(box.value, '水彩风格')
  const send = box.parentElement.append(new El('button', { 'aria-label': '发送' }))
  assert.strictEqual(Page.sendButton(doc, comp), send)
}

{
  const doc = makeDoc('www.doubao.com')
  const wrap = doc.body.append(new El('div', { class: 'guidance-input-surface' }))
  wrap.className = 'guidance-input-surface'
  const box = wrap.append(new El('textarea'))
  const preview = wrap.append(new El('img'))
  preview.complete = true
  preview.naturalWidth = 40
  preview.src = 'https://cdn.example/source.png'
  preview.currentSrc = preview.src
  message(doc, 'user', '旧问题')
  const oldAnswer = message(doc, 'assistant', '')
  const oldCard = oldAnswer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const oldImg = oldCard.append(new El('img'))
  oldImg.complete = true
  oldImg.naturalWidth = 32
  oldImg.src = 'https://cdn.example/old.png'
  oldImg.currentSrc = oldImg.src
  box.value = '水彩风格'
  const marked = Page.mark(doc, '水彩风格')
  assert.strictEqual(Page.sendAccepted(doc, marked), false)
  message(doc, 'user', '水彩风格')
  assert.strictEqual(Page.sendAccepted(doc, marked), true)
  const answer = message(doc, 'assistant', '正在生成')
  const userMedia = answer.append(new El('div', { 'data-testid': 'message_image_content' }))
  const userImg = userMedia.append(new El('img'))
  userImg.complete = true
  userImg.naturalWidth = 200
  userImg.src = 'https://cdn.example/user.png'
  userImg.currentSrc = userImg.src
  const loose = answer.append(new El('img'))
  loose.complete = true
  loose.naturalWidth = 400
  loose.src = 'https://cdn.example/loose.png'
  loose.currentSrc = loose.src
  const card = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const thumb = card.append(new El('img'))
  thumb.complete = true
  thumb.naturalWidth = 64
  thumb.src = 'https://cdn.example/thumb.png'
  thumb.currentSrc = thumb.src
  const full = card.append(new El('img'))
  full.complete = true
  full.naturalWidth = 1024
  full.src = 'https://cdn.example/full.png'
  full.currentSrc = full.src
  const echo = card.append(new El('img'))
  echo.complete = true
  echo.naturalWidth = 2000
  echo.src = preview.src
  echo.currentSrc = preview.src
  const outside = doc.body.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const outsideImg = outside.append(new El('img'))
  outsideImg.complete = true
  outsideImg.naturalWidth = 900
  outsideImg.src = 'https://cdn.example/outside.png'
  outsideImg.currentSrc = outsideImg.src
  const found = Page.resultImages(doc, marked)
  assert.deepStrictEqual(found.map((item) => item.url), ['https://cdn.example/full.png'])
  assert.strictEqual(Page.resultsBusy(doc, marked), true)
}

{
  const doc = makeDoc('www.doubao.com')
  const promo = doc.body.append(new El('div'))
  const cta = promo.append(new El('button'))
  cta.addText('立即下载电脑版')
  const close = promo.append(new El('button', { 'aria-label': '关闭' }))
  assert.strictEqual(Page.dismissClientPromo(doc, null), close)
  const comp = doc.body.append(new El('textarea'))
  promo.append(comp)
  assert.strictEqual(Page.dismissClientPromo(doc, comp), null)
}

{
  const doc = makeDoc('www.doubao.com')
  const widget = doc.body.append(new El('div', { class: 'captcha-widget' }))
  widget.className = 'captcha-widget'
  widget.addText('请完成下方验证码')
  const canvas = widget.append(new El('canvas'))
  canvas.rect = { width: 120, height: 80, left: 0, top: 0 }
  canvas.toDataURL = () => 'data:image/png;base64,aGVsbG8='
  const found = Page.detectCaptcha(doc)
  assert.strictEqual(found.blocked, true)
  assert.strictEqual(Page.captchaCrop(widget), 'data:image/png;base64,aGVsbG8=')
}

{
  const doc = makeDoc('www.doubao.com')
  const login = doc.body.append(new El('button'))
  login.addText('登录')
  assert.strictEqual(Page.loginWall(doc), true)
  doc.body.append(new El('textarea'))
  assert.strictEqual(Page.loginWall(doc), false)
}

function rasterImg(parent, src, width) {
  const img = parent.append(new El('img'))
  img.complete = true
  img.naturalWidth = width
  img.src = src
  img.currentSrc = src
  return img
}

function generatedCard(prompt) {
  const doc = makeDoc('www.doubao.com')
  const wrap = doc.body.append(new El('div', { class: 'guidance-input-surface' }))
  wrap.className = 'guidance-input-surface'
  const box = wrap.append(new El('textarea'))
  box.value = prompt
  const marked = Page.mark(doc, prompt)
  message(doc, 'user', prompt)
  const answer = message(doc, 'assistant', '已转成水彩风格')
  const card = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  return { doc, marked, card }
}

{
  const fixture = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'strategy', 'testdata', 'doubao', '9336-1', 'page.html'), 'utf8')
  const rawMatch = fixture.match(/"image_ori_raw"\s*:\s*\{\s*"url"\s*:\s*("(?:\\.|[^"\\])*")/)
  assert.ok(rawMatch, '豆包页面夹具必须含无水印原图')
  const raw = JSON.parse(rawMatch[1])
  const imagePath = new URL(raw).pathname.split('~tplv-')[0]
  const tag = Array.from(fixture.matchAll(/<img\b[^>]*>/g), (match) => match[0]).find((value) => value.includes(imagePath))
  assert.ok(tag, '豆包页面夹具必须含对应的展示图')
  const display = tag.match(/\bsrc="([^"]+)"/)[1].replace(/&amp;/g, '&')
  const { doc, marked, card } = generatedCard('原图')
  rasterImg(card, display, 1024)
  const main = vm.createContext({ URL, CustomEvent, location: { href: 'https://www.doubao.com/chat/', hostname: 'www.doubao.com', origin: 'https://www.doubao.com' } })
  main.window = main
  main.document = {
    dispatchEvent(ev) {
      if (ev && ev.type === '__pb_raw_images__' && rawEventListener) rawEventListener(ev)
      return true
    },
  }
  const origInfo = vm.runInContext('({ name: JSON.parse.name, len: JSON.parse.length, str: JSON.parse.toString(), callStr: Function.prototype.toString.call(JSON.parse), toStrSelf: Function.prototype.toString.toString() })', main)
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'raw.js'), 'utf8'), main)
  assert.strictEqual(main.__tulaiDoubaoRaw, undefined, '非作用域环境不得向页面 window 挂载 __tulaiDoubaoRaw')
  const patchedInfo = vm.runInContext('({ name: JSON.parse.name, len: JSON.parse.length, str: JSON.parse.toString(), callStr: Function.prototype.toString.call(JSON.parse), toStrSelf: Function.prototype.toString.toString() })', main)
  assert.deepStrictEqual(patchedInfo, origInfo, '包装后的 JSON.parse 与 Function.prototype.toString 必须保持原生特征')
  main.payload = JSON.stringify({ creations: [{ image: { image_preview: { url: display }, image_ori_raw: { url: raw } } }] })
  vm.runInContext('JSON.parse(payload)', main)
  assert.strictEqual(Page.resultImages(doc, marked)[0].rawUrl, raw, '扩展应按真实页面图片路径匹配响应原图')
  rawEventListener({ detail: JSON.stringify([{ source: display, raw: 'https://evil.example/wrong.png' }]) })
  assert.strictEqual(Page.resultImages(doc, marked)[0].rawUrl, raw, '不得接受非 byteimg 原图事件')
  Page.mark(doc, '下一轮')
  assert.strictEqual(Page.resultImages(doc, marked)[0].rawUrl, '', '新任务应清除旧原图')

  const scoped = vm.createContext({ URL, CustomEvent, location: { href: 'https://127.0.0.1/', hostname: '127.0.0.1' } })
  scoped.window = scoped
  scoped.__tulaiAddResult = () => {}
  scoped.__tulaiPageHost = 'www.doubao.com'
  scoped.document = { dispatchEvent() { return true } }
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'raw.js'), 'utf8'), scoped)
  assert.ok(scoped.__tulaiDoubaoRaw && typeof scoped.__tulaiDoubaoRaw.get === 'function', '作用域回调存在时应挂载 __tulaiDoubaoRaw')
  scoped.payload = main.payload
  vm.runInContext('JSON.parse(payload)', scoped)
  assert.strictEqual(scoped.__tulaiDoubaoRaw.get(display), raw)
}

{
  const { doc, hidden } = surface()
  const named = hidden.parentElement.append(new El('input', { type: 'file', 'data-testid': 'upload-file-input', accept: 'image/*' }))
  named.rect = { width: 0, height: 0, left: 0, top: 0 }
  const extra = hidden.parentElement.append(new El('input', { type: 'file', accept: 'image/*' }))
  extra.rect = { width: 0, height: 0, left: 0, top: 0 }
  assert.strictEqual(Page.fileInput(doc, Page.composer(doc)), named)
}

{
  const doc = makeDoc('www.doubao.com')
  const decoy = doc.body.append(new El('textarea'))
  decoy.value = '别写这里'
  const slot = doc.body.append(new El('div', { 'data-testid': 'chat_input_input' }))
  const box = slot.append(new El('div', { contenteditable: 'true' }))
  assert.strictEqual(Page.composer(doc), box)
  assert.notStrictEqual(Page.composer(doc), decoy)
}

{
  assert.strictEqual(EMPTY_SVG.length, 82)
  assert.strictEqual(Page.isPlaceholderURL(EMPTY_SVG_URL), true)
  assert.strictEqual(Page.isPlaceholderURL('data:image/svg+xml;charset=utf-8,' + encodeURIComponent(EMPTY_SVG)), true)
  assert.strictEqual(Page.isPlaceholderURL('blob:https://www.doubao.com/11111111-2222-3333-4444-555555555555'), true)
  assert.strictEqual(Page.isPlaceholderURL('https://cdn.example/shell.svg'), true)
  assert.strictEqual(Page.isPlaceholderURL('https://p3-flow-imagex-sign.byteimg.com/ocean-cloud-tos/a.jpeg'), false)
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const shell = rasterImg(card, EMPTY_SVG_URL, 1536)
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), [])
  shell.src = 'https://cdn.example/watercolor.png'
  shell.currentSrc = shell.src
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://cdn.example/watercolor.png'])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  rasterImg(card, EMPTY_SVG_URL, 1536)
  rasterImg(card, 'https://cdn.example/thumb.png', 64)
  rasterImg(card, 'https://cdn.example/full.png', 1024)
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://cdn.example/full.png'])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const shell = rasterImg(card, EMPTY_SVG_URL, 1536)
  shell.attrs['data-src'] = 'https://p3-flow-imagex-sign.byteimg.com/ocean-cloud-tos/watercolor.jpeg'
  assert.strictEqual(Page.imageURL(shell), shell.attrs['data-src'])
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), [shell.attrs['data-src']])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const shell = rasterImg(card, 'blob:https://www.doubao.com/placeholder', 1536)
  shell.attrs.srcset = 'https://cdn.example/small.png 480w, https://cdn.example/full.png 1536w'
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://cdn.example/full.png'])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const picture = card.append(new El('picture'))
  picture.append(new El('source', { srcset: 'https://cdn.example/full.webp 1536w, https://cdn.example/small.webp 480w' }))
  rasterImg(picture, EMPTY_SVG_URL, 1536)
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://cdn.example/full.webp'])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const frame = card.append(new El('div'))
  frame.style = { backgroundImage: 'url("https://cdn.example/bg.png")' }
  rasterImg(frame, EMPTY_SVG_URL, 1536)
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://cdn.example/bg.png'])
}

{
  const { doc, marked, card } = generatedCard('水彩风格')
  const link = card.append(new El('a', { href: 'https://p9-flow-imagex-sign.byteimg.com/ocean-cloud-tos/full.image', download: '' }))
  link.addText('下载')
  rasterImg(link, EMPTY_SVG_URL, 1536)
  assert.deepStrictEqual(Page.resultImages(doc, marked).map((item) => item.url), ['https://p9-flow-imagex-sign.byteimg.com/ocean-cloud-tos/full.image'])
}

assert.strictEqual(Page.attachLocalImage, undefined)
assert.strictEqual(Page.createChooserBridge, undefined)

console.log('doubao page.js anchors ok')

{
  const doc = makeDoc('www.doubao.com')
  const button = doc.body.append(new El('button', { 'aria-label': '发送' }))
  const order = []
  button.dispatchEvent = function (ev) {
    order.push(ev.type)
    if (ev.type === 'pointerdown' && ev.preventDefault) ev.preventDefault()
  }
  button.click = function () {
    order.push('click')
    this.clicked = (this.clicked || 0) + 1
  }
  assert.strictEqual(Page.activate(button), true)
  assert.deepStrictEqual(order, ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'])
  assert.strictEqual(button.clicked, 1)
}

{
  const { doc, box } = surface()
  const wrap = box.parentElement
  const entry = wrap.append(new El('button', { 'data-testid': 'upload_file_button' }))
  const baseline = new Set()
  assert.strictEqual(Page.freshAttachment(doc, baseline), false)
  const card = wrap.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': '01-first.png' }))
  const pending = card.append(new El('img'))
  pending.complete = false
  pending.naturalWidth = 0
  pending.src = 'blob:https://www.doubao.com/pending'
  pending.currentSrc = pending.src
  assert.strictEqual(Page.freshAttachment(doc, baseline), true)
  baseline.add(card)
  baseline.add(pending)
  assert.strictEqual(Page.freshAttachment(doc, baseline), false, '已有附件不能当作新上传')
  const second = wrap.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': '02-second.png' }))
  assert.strictEqual(Page.freshAttachment(doc, baseline), true)
  assert.deepStrictEqual(Array.from(Page.attachmentNames(doc)), ['01-first.png', '02-second.png'])
  void second
  void entry
}

{
  const doc = makeDoc('www.doubao.com')
  const marked = Page.mark(doc, '水彩风格')
  message(doc, 'user', '水彩风格')
  const answer = message(doc, 'assistant', '')
  const card = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const shell = card.append(new El('img'))
  shell.complete = true
  shell.naturalWidth = 1536
  shell.src = 'data:image/svg+xml,%3csvg xmlns=%27http://www.w3.org/2000/svg%27/%3e'
  shell.currentSrc = shell.src
  let scrolled = 0
  card.scrollIntoView = function () { scrolled += 1 }
  Page.revealResults(doc, marked)
  assert.ok(scrolled >= 1)
  const real = card.append(new El('img'))
  real.complete = true
  real.naturalWidth = 384
  real.loading = 'lazy'
  real.src = 'https://p6-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/x.jpeg~tplv-a9rns2rl98-cthumb_lwm3.png'
  real.currentSrc = real.src
  const chosen = Page.resultImages(doc, marked)
  assert.strictEqual(chosen.length, 1)
  assert.ok(/byteimg/.test(chosen[0].url))
  const full = card.append(new El('img'))
  full.complete = true
  full.naturalWidth = 1024
  full.src = 'https://p26-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/x.jpeg~tplv-a9rns2rl98-cgen_lwm3.png'
  full.currentSrc = full.src
  const prefer = Page.resultImages(doc, marked)
  assert.strictEqual(prefer.length, 1)
  assert.ok(/cgen_lwm/.test(prefer[0].url))
}

{
  const doc = makeDoc('www.doubao.com')
  const marked = Page.mark(doc, '水彩风格')
  message(doc, 'user', '旧问题')
  const old = message(doc, 'assistant', '')
  const oldCard = old.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const oldImg = oldCard.append(new El('img'))
  oldImg.complete = true
  oldImg.naturalWidth = 800
  oldImg.src = 'https://cdn.example/old.png'
  oldImg.currentSrc = oldImg.src
  old.append(new El('button')).addText('重新生成')
  message(doc, 'user', '水彩风格')
  const answer = message(doc, 'assistant', '')
  function card(url) {
    const box = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
    const img = box.append(new El('img'))
    img.complete = true
    img.naturalWidth = 1024
    img.src = url
    img.currentSrc = url
  }
  card('https://cdn.example/n1.png')
  assert.strictEqual(Page.replyDone(doc, marked).done, true, '实图在、没有生成指示，就可以交给 3 秒稳定判断')
  card('https://cdn.example/n2.png')
  card('https://cdn.example/n3.png')
  card('https://cdn.example/n4.png')
  assert.strictEqual(Page.replyDone(doc, marked).done, true, '没有重新生成按钮也要结束')
  assert.strictEqual(Page.resultImages(doc, marked).length, 4)
  answer.innerText = '生成中'
  assert.strictEqual(Page.replyDone(doc, marked).done, false, '还在生成时不能结束')
  answer.innerText = ''
  const counted = makeDoc('www.doubao.com')
  const mark2 = Page.mark(counted, '格子')
  message(counted, 'user', '格子')
  const grid = message(counted, 'assistant', '')
  const box = grid.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const img = box.append(new El('img'))
  img.complete = true
  img.naturalWidth = 1024
  img.src = 'https://cdn.example/g0.png'
  img.currentSrc = img.src
  assert.strictEqual(Page.replyDone(counted, mark2).done, true, '没有声明张数时，一张实图也算候选')

  answer.attrs['data-streaming'] = 'true'
  assert.strictEqual(Page.replyDone(doc, marked).done, false, '流式属性为 true 时不能结束')
  answer.attrs['data-streaming'] = 'false'
  assert.strictEqual(Page.replyDone(doc, marked).done, true)

  marked.anchorConfirmed = true
  const brk = doc.body.append(new El('button', { 'data-testid': 'chat_input_local_break_button' }))
  assert.strictEqual(Page.resultsBusy(doc, marked), true, '停止生成按钮可见时代表仍在出图')
  assert.strictEqual(Page.replyDone(doc, marked).done, false)
  brk.className = '!hidden'
  assert.strictEqual(Page.resultsBusy(doc, marked), false)
  assert.strictEqual(Page.replyDone(doc, marked).done, true)

  const lazyBox = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const lazyImg = lazyBox.append(new El('img'))
  lazyImg.src = 'data:image/svg+xml;base64,PHN2Zz48L3N2Zz4='
  lazyImg.currentSrc = lazyImg.src
  const pendingSignal = Page.replyDone(doc, marked)
  assert.strictEqual(pendingSignal.done, false, '仍有 SVG 占位卡片待揭开时应等待')
  assert.strictEqual(pendingSignal.pendingCards, 1)
  marked.pendingSince = Date.now() - 16000
  assert.strictEqual(Page.replyDone(doc, marked).done, true, '占位卡片宽限到期后放行，避免永久卡死')
}

// 同一对话里重复洗图指令，旧消息重绘后也不能归到下一张源图。
{
  const doc = makeDoc('www.doubao.com')
  doc.readyState = 'complete'
  doc.addEventListener = () => {}
  const oldUser = message(doc, 'user', '洗图指令')
  const oldReply = message(doc, 'assistant', '')
  oldReply.attrs['data-finished'] = 'true'
  const oldCard = oldReply.append(new El('div', { 'data-testid': 'mdbox_image' }))
  rasterImg(oldCard, 'https://cdn.example/old.png', 1024).naturalHeight = 1024
  const context = vm.createContext({
    document: doc,
    location: { hostname: 'www.doubao.com', href: 'https://www.doubao.com/chat/test' },
    URL,
    XMLHttpRequest: class { open() {} send() {} },
    MutationObserver: class { observe() {} },
  })
  context.window = context
  context.__tulaiWashPage = Page
  vm.runInContext(fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'strategy', 'js', 'hook.js'), 'utf8'), context)
  context.__tulaiMarkTask()
  assert.strictEqual(context.__tulaiMarkDoubaoTurn('洗图指令'), true)
  assert.strictEqual(context.__tulaiLiveImages().images.length, 0)

  oldUser.isConnected = false
  oldReply.isConnected = false
  doc.body.children = []
  doc.body.childNodes = []
  message(doc, 'user', '洗图指令')
  const redrawn = message(doc, 'assistant', '')
  redrawn.attrs['data-finished'] = 'true'
  const redrawnCard = redrawn.append(new El('div', { 'data-testid': 'mdbox_image' }))
  rasterImg(redrawnCard, 'https://cdn.example/old.png', 1024).naturalHeight = 1024
  assert.strictEqual(context.__tulaiLiveImages().images.length, 0, '旧消息重绘不能算作本次结果')

  message(doc, 'user', '洗图指令')
  const answer = message(doc, 'assistant', '')
  answer.attrs['data-finished'] = 'true'
  const card = answer.append(new El('div', { 'data-testid': 'mdbox_image' }))
  rasterImg(card, 'https://cdn.example/new.png', 1024).naturalHeight = 1024
  const live = context.__tulaiLiveImages()
  assert.strictEqual(live.done, true)
  assert.deepStrictEqual(Array.from(live.images, (image) => image.url), ['https://cdn.example/new.png'])
}

async function testSetOutputRatio() {
  // 图像模式激活后的「比例」触发按钮与下拉菜单（2026-11 页面结构）。
  const { doc, box } = surface()
  box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图像生成')
  const trigger = box.parentElement.append(new El('button', { 'aria-haspopup': 'menu' }))
  trigger.addText('比例 自动')
  let open = false
  const menu = doc.body.append(new El('div', { role: 'menu', 'data-state': 'closed' }))
  const setOpen = function (value) {
    open = value
    menu.attrs['data-state'] = open ? 'open' : 'closed'
  }
  trigger.click = function () {
    trigger.clicked = (trigger.clicked || 0) + 1
    setOpen(!open)
  }
  const items = ['自动', '9:16', '2:3', '3:4', '1:1', '4:3', '3:2', '16:9'].map(function (text) {
    const item = menu.append(new El('button'))
    item.addText(text)
    item.rect = { width: 64, height: 56, left: 0, top: 0 }
    item.click = function () {
      item.clicked = (item.clicked || 0) + 1
      setOpen(false)
      trigger.innerText = '比例 ' + text
    }
    return item
  })
  menu.rect = { width: 368, height: 240, left: 0, top: 0 }

  assert.strictEqual(Page.ratioControl(doc), trigger, '比例入口按文本与 aria-haspopup 识别')
  assert.strictEqual(Page.ratioValue(trigger), '', '「自动」不返回具体比例')
  let out = await Page.setOutputRatio(doc, '4:5', null, 3000)
  assert.strictEqual(out.error, '「比例」菜单没有 4:5', '菜单没有的比例要明确报错')
  assert.strictEqual(menu.attrs['data-state'], 'closed', '报错后菜单必须关上')

  out = await Page.setOutputRatio(doc, '4:3')
  assert.strictEqual(out.ok, true, '选中 4:3 后以触发按钮标签确认')
  assert.strictEqual(Page.ratioValue(Page.ratioControl(doc)), '4:3')

  out = await Page.setOutputRatio(doc, '4:3')
  assert.strictEqual(out.ok && out.already, true, '已是目标比例时不再点开菜单')

  out = await Page.setOutputRatio(doc, '自动')
  assert.strictEqual(out.ok && !out.already, true, '允许从具体比例重置回「自动」')
  assert.strictEqual(Page.ratioValue(Page.ratioControl(doc)), '')

  out = await Page.setOutputRatio(doc, '自动')
  assert.strictEqual(out.ok && out.already, true, '已是「自动」时不再重复打开菜单')

  // 无空格的「比例4:3」也必须正常识别
  trigger.innerText = '比例4:3'
  assert.strictEqual(Page.ratioControl(doc), trigger, '「比例4:3」无空格标签也能识别')
  assert.strictEqual(Page.ratioValue(trigger), '4:3')

  // 实时探测网页支持的比例列表（含动态新增的 21:9）且探测完毕自动关闭菜单
  const dyn = surface()
  dyn.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图像生成')
  const dynTrigger = dyn.box.parentElement.append(new El('button', { 'aria-haspopup': 'menu' }))
  dynTrigger.addText('比例 16:9')
  const dynMenu = dyn.doc.body.append(new El('div', { role: 'menu', 'data-state': 'closed' }))
  dynMenu.rect = { width: 320, height: 220, left: 0, top: 0 }
  dynTrigger.click = () => {
    dynMenu.attrs['data-state'] = dynMenu.attrs['data-state'] === 'open' ? 'closed' : 'open'
  }
  ;['自动', '21:9', '16:9', '1:1', '9:16'].forEach((label) => {
    const it = dynMenu.append(new El('button'))
    it.addText(label)
    it.rect = { width: 64, height: 48, left: 0, top: 0 }
  })
  const probed = await Page.probeOutputCaps(dyn.doc, 2000)
  assert.strictEqual(probed.ok, true, 'probeOutputCaps 应成功读取豆包网页动态比例')
  assert.strictEqual(probed.supportsAuto, true)
  assert.strictEqual(probed.autoLabel, '自动')
  assert.strictEqual(probed.currentRatio, '16:9')
  assert.deepStrictEqual(probed.ratios, ['21:9', '16:9', '1:1', '9:16'])
  assert.strictEqual(dynMenu.attrs['data-state'], 'closed', '探测完成后应自动关闭比例菜单')

  // 选中后按钮文本始终不更新导致超时时，必须收起已打开的菜单，避免挡住输入区
  const stuck = surface()
  stuck.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图像生成')
  const stuckTrigger = stuck.box.parentElement.append(new El('button', { 'aria-haspopup': 'menu' }))
  stuckTrigger.addText('比例 1:1')
  const stuckMenu = stuck.doc.body.append(new El('div', { role: 'menu', 'data-state': 'closed' }))
  stuckMenu.rect = { width: 240, height: 180, left: 0, top: 0 }
  const setStuckOpen = (isOpen) => {
    stuckMenu.attrs['data-state'] = isOpen ? 'open' : 'closed'
  }
  stuckTrigger.click = () => setStuckOpen(stuckMenu.attrs['data-state'] !== 'open')
  ;['自动', '1:1', '3:4'].forEach((label) => {
    const it = stuckMenu.append(new El('button'))
    it.addText(label)
    it.rect = { width: 64, height: 48, left: 0, top: 0 }
    // 故意不改写 trigger.innerText 且不关闭菜单，模拟页面未响应
  })
  const stuckOut = await Page.setOutputRatio(stuck.doc, '3:4', null, 300)
  assert.strictEqual(stuckOut.error, '比例 3:4 未生效')
  assert.strictEqual(stuckMenu.attrs['data-state'], 'closed', '超时未生效时必须关闭比例菜单')

  const none = surface()
  const missing = await Page.setOutputRatio(none.doc, '1:1', null, 150)
  assert.strictEqual(missing.error, '未找到「比例」入口')
  assert.strictEqual(missing.lostMode, true, '技能丢失时仍允许重新进入生图模式')
  none.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图片生成')
  const active = await Page.setOutputRatio(none.doc, '9:16', null, 150)
  assert.strictEqual(active.error, '未找到「比例」入口')
  assert.strictEqual(active.lostMode, false, '图片生成仍在时不能把比例入口缺失当成技能丢失再等一轮')

  const malformed = surface()
  assert.strictEqual((await Page.setOutputRatio(malformed.doc, '宽高比 4:3', null, 250)).error, '比例格式应为 4:3')
}

async function testImageParamsPanel() {
  const { doc, box } = surface()
  const input = box.parentElement
  input.setAttribute('data-testid', 'chat_input')
  input.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图片生成')
  const key = 'data-input-engine-actionbar-render-entry-key'
  const id = 'data-creation-params-panel-id'
  const attrs = { 'aria-haspopup': 'menu', [key]: 'image-generation-params-panel', [id]: ':r3:' }
  const hidden = input.append(new El('button', attrs)).addText('模型 · 9:16 · 2K')
  hidden.opacity = '0'
  const other = input.append(new El('button', { 'aria-haspopup': 'menu' })).addText('自动')
  const trigger = input.append(new El('button', attrs)).addText('模型 · 自动比例 · 2K')
  const video = doc.body.append(new El('div', { role: 'menu', [id]: ':video:' }))
  const unrelated = video.append(new El('button')).addText('9:16')
  video.append(new El('button')).addText('自动')
  const menu = doc.body.append(new El('div', { role: 'menu', [id]: ':r3:', 'data-state': 'closed' }))
  const models = menu.append(new El('section'))
  models.append(new El('span')).addText('模型')
  const autoModel = models.append(new El('button')).addText('自动')
  const ratios = menu.append(new El('section'))
  ratios.append(new El('span')).addText('比例')
  for (const label of ['自动', '9:16', '1:1', '16:9']) {
    const item = ratios.append(new El('button')).addText(label)
    item.click = () => {
      trigger.innerText = '模型 · ' + label + ' · 2K'
      menu.attrs['data-state'] = 'closed'
    }
  }
  trigger.click = () => {
    trigger.clicked = (trigger.clicked || 0) + 1
    menu.attrs['data-state'] = menu.attrs['data-state'] === 'closed' ? 'open' : 'closed'
  }
  assert.strictEqual(Page.ratioControl(doc), trigger, '应定位图片生成参数面板，忽略隐藏副本和普通自动按钮')
  const trace = traceScript.runInThisContext()
  assert.strictEqual((await Page.setOutputRatio(doc, '9:16', null, 800, trace)).ok, true)
  assert.strictEqual(Page.ratioValue(trigger), '9:16')
  assert.strictEqual((await Page.setOutputRatio(doc, '9:16', null, 250)).already, true)
  assert.strictEqual(trigger.clicked, 1)
  assert.match(trace.lines().join('\n'), /图片生成参数面板.*命中/)
  assert.doesNotMatch(trace.lines().join('\n'), /模型|2K|:r3:/, '选择器日志不输出面板内容或动态标识')
  const caps = await Page.probeOutputCaps(doc, 1000)
  assert.deepStrictEqual(caps.ratios, ['9:16', '1:1', '16:9'])
  assert.strictEqual(caps.currentRatio, '9:16')
  assert.strictEqual(caps.supportsAuto, true)
  assert.strictEqual(menu.attrs['data-state'], 'closed')
  assert.strictEqual((await Page.setOutputRatio(doc, '自动', null, 800)).ok, true)
  assert.strictEqual(trigger.innerText, '模型 · 自动 · 2K')
  assert.strictEqual(autoModel.clicked, undefined, '重置比例不能点击模型分组里的「自动」')
  assert.strictEqual(unrelated.clicked, undefined, '不能操作其他面板里的同名比例')
  assert.strictEqual(other.clicked, undefined)
  assert.strictEqual(hidden.clicked, undefined)
  trigger.innerText = '自动 · 9 ： 16 · 2K'
  assert.strictEqual(Page.ratioValue(trigger), '9:16', '其他参数的自动不能盖过明确的比例')
  assert.deepStrictEqual(await Page.setOutputRatio(doc, '自动', null, 800), { ok: true })
  assert.strictEqual(trigger.innerText, '模型 · 自动 · 2K')
  delete trigger.attrs[key]
  assert.strictEqual(Page.ratioControl(doc), trigger, '缺少入口键时按已选图片技能和参数面板标识查找')
  assert.strictEqual((await Page.setOutputRatio(doc, '5:4', null, 800)).error, '「比例」菜单没有 5:4')
  assert.strictEqual(menu.attrs['data-state'], 'closed')
  ratios.children = ratios.children.filter(el => el.innerText === '9:16')
  assert.strictEqual((await Page.setOutputRatio(doc, '9:16', null, 800)).ok, true, '已配对的面板可只有一个可选比例')
  ratios.children = []
  const unavailable = await Page.setOutputRatio(doc, '自动', null, 800)
  assert.strictEqual(unavailable.error, '「比例」菜单没有 自动')
  assert.strictEqual(autoModel.clicked, undefined, '比例分组不可用时不能回退到模型的自动选项')
  assert.strictEqual(menu.attrs['data-state'], 'closed')

  const wrong = surface()
  const bar = wrong.box.parentElement
  bar.append(new El('button', { 'aria-haspopup': 'menu', [key]: 'video-generation-params-panel', [id]: ':v:' })).addText('视频 · 9:16 · 5s')
  bar.append(new El('button', { 'aria-haspopup': 'menu', [id]: ':unknown:' })).addText('自动 · 9:16')
  bar.append(new El('button', { 'aria-haspopup': 'menu' })).addText('项目 · 9:16')
  bar.append(new El('button')).addText('自动')
  assert.strictEqual(Page.ratioControl(wrong.doc), null)
  assert.strictEqual(Page.imageModeActive(wrong.doc), false, '视频参数和无关文字不能作为进入图片生成的证据')
}

// 豆包长提示词折叠（「展开全部」）时，仍能定位本轮用户气泡与助手额度回复，并区分同前缀的上一轮消息。
{
  const { doc, box } = surface()
  const basePrompt = '我需要提取这个商品中的图片，每张图单独按以下要求生成一张图。反推图生文要求：以数字油画作为画面主体，全文将该对象称作主体，中文详尽描述主体表面全部图案细节。'
  const prompt1 = basePrompt + '\n请按上传顺序依次对应以下源图生成：\n第 1 张：tulai-11111111'
  const prompt2 = basePrompt + '\n请按上传顺序依次对应以下源图生成：\n第 1 张：tulai-22222222'

  const u1 = message(doc, 'user', '')
  u1.append(new El('p')).addText('生成图片：' + basePrompt.slice(0, 65))
  const btn1 = u1.append(new El('button')).addText('展开全部')
  u1.innerText = '生成图片：' + basePrompt.slice(0, 65) + '\n' + btn1.innerText
  u1.textContent = u1.innerText
  const a1 = message(doc, 'assistant', '上一轮旧回复')

  box.value = prompt2
  const marked2 = Page.mark(doc, prompt2)
  assert.strictEqual(Page.sendAccepted(doc, marked2), false, '同前缀折叠旧气泡不能算作本轮已发送')
  assert.strictEqual(Page.assistantText(doc, marked2), '', '未出现新折叠气泡前不能读取旧回复')

  box.value = ''
  const u2 = message(doc, 'user', '')
  u2.append(new El('div')).addText('生成图片：' + basePrompt.slice(0, 65))
  const span2 = u2.append(new El('span')).addText('展开全部')
  u2.innerText = '生成图片：' + basePrompt.slice(0, 65) + ' ' + span2.innerText
  u2.textContent = '生成图片：' + basePrompt.slice(0, 65) + span2.textContent
  const a2 = message(doc, 'assistant', '近 7 天额度已用完，预计明天恢复。升级到标准套餐畅享更多额度。\n升级正式订阅 ->')

  assert.strictEqual(Page.sendAccepted(doc, marked2), true, '新折叠用户气泡出现后应判定发送被接受')
  assert.deepStrictEqual(Page.newAssistants(doc, marked2), [a2])
  assert.ok(Page.assistantText(doc, marked2).includes('近 7 天额度已用完，预计明天恢复'), Page.assistantText(doc, marked2))
  assert.ok(!Page.assistantText(doc, marked2).includes('上一轮旧回复'))
  void a1
}

// SPA 新对话入口、多选检测、click 拟人偏移、以及 raw.js 的 Response.prototype.json 拦截。
async function testDoubaoPageOptimizations() {
  const { doc, box } = surface()
  // 消息内的「新对话」和 target=_blank 链接都不能点
  const msg = message(doc, 'assistant', '')
  const fakeInMsg = msg.append(new El('button'))
  fakeInMsg.addText('新对话')
  const blankLink = doc.body.append(new El('a', { target: '_blank' }))
  blankLink.addText('新对话')
  assert.strictEqual(Page.clickNewChat(doc), false, '不应误点消息区或新标签入口')

  const sidebar = surface().doc
  const outer = sidebar.body.append(new El('div', { 'data-testid': 'create_conversation_button' }))
  const blank = outer.append(new El('a', { target: '_blank' })).addText('新对话')
  const disabled = outer.append(new El('button', { 'aria-disabled': 'true' })).addText('新对话')
  const other = outer.append(new El('div', { role: 'button' })).addText('新工作任务')
  assert.strictEqual(Page.clickNewChat(sidebar), false, '不能用外层标识绕过禁用或新标签限制')
  const action = outer.append(new El('div', { role: 'button' })).addText('新对话\n⇧ ⌘ K\n⇧\n⌘\nK')
  assert.strictEqual(Page.clickNewChat(sidebar), true)
  assert.strictEqual(action.clicked, 1, '侧栏的点击处理器在带快捷键的内部按钮上')
  assert.ok([outer, blank, disabled, other].every(el => !el.clicked))

  const realNew = doc.body.append(new El('button', { 'data-testid': 'create_conversation_button' }))
  realNew.addText('新对话')
  realNew.click = function () { realNew.clicked = (realNew.clicked || 0) + 1 }
  assert.strictEqual(Page.clickNewChat(doc), true)
  assert.strictEqual(realNew.clicked, 1)

  const multiInput = box.parentElement.append(new El('input', { type: 'file', 'data-testid': 'upload-file-input' }))
  multiInput.multiple = false
  assert.strictEqual(Page.canMultiUpload(doc, box), false)
  multiInput.multiple = true
  assert.strictEqual(Page.canMultiUpload(doc, box), true)

  // 点击偏移应落在按钮矩形范围内（Node 下临时提供 MouseEvent 验证 clientX/clientY 构造）
  const btn = doc.body.append(new El('button'))
  btn.rect = { left: 100, top: 200, width: 80, height: 40 }
  const points = []
  btn.dispatchEvent = function (ev) {
    if (ev.type === 'pointerdown') points.push({ x: ev.clientX, y: ev.clientY })
  }
  btn.click = function () {}
  const prevMouseEvent = globalThis.MouseEvent
  globalThis.MouseEvent = class MouseEvent {
    constructor(type, init) {
      this.type = type
      Object.assign(this, init)
    }
  }
  try {
    for (let i = 0; i < 8; i++) Page.activate(btn)
  } finally {
    if (prevMouseEvent === undefined) delete globalThis.MouseEvent
    else globalThis.MouseEvent = prevMouseEvent
  }
  assert.strictEqual(points.length, 8)
  for (const pt of points) {
    assert.ok(pt.x >= 100 && pt.x <= 180 && pt.y >= 200 && pt.y <= 240, '点击坐标必须在按钮矩形内: ' + JSON.stringify(pt))
  }

  // raw.js：同时拦截 Response.prototype.json，并保持 Function.prototype.toString 呈原生形态
  const dispatched = []
  function FakeResponse(data) { this._data = data }
  FakeResponse.prototype.json = function json() { return Promise.resolve(this._data) }
  const rawCtx = vm.createContext({
    URL,
    Response: FakeResponse,
    location: { hostname: 'www.doubao.com', href: 'https://www.doubao.com/chat/1' },
    CustomEvent: class CustomEvent { constructor(type, init) { this.type = type; this.detail = init && init.detail } },
    document: { dispatchEvent(ev) { dispatched.push(ev) } },
    __tulaiAddResult() {},
  })
  rawCtx.window = rawCtx
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'raw.js'), 'utf8'), rawCtx)
  const rawURL = 'https://p3.byteimg.com/tos-images/from-res-json~tplv-raw.png?x-expires=1&x-signature=1'
  const prevURL = 'https://p6.byteimg.com/tos-images/from-res-json~tplv-prev.png?x-expires=1&x-signature=2'
  const res = new rawCtx.Response({ image_ori_raw: { url: rawURL }, image_preview: { url: prevURL } })
  await res.json()
  assert.strictEqual(rawCtx.__tulaiDoubaoRaw.get(prevURL), rawURL, 'Response.prototype.json 应捕获 image_ori_raw')
  assert.ok(dispatched.length >= 1, 'Response.prototype.json 捕获后应派发 __pb_raw_images__ 事件')
  assert.ok(!rawCtx.Response.prototype.json.toString().includes('scanRaw'), 'toString 不得暴露拦截代码')

  // orderedMessages O(M) 祖先去重与 pollResults 单轮扫描一致性校验
  const nestedDoc = makeDoc('www.doubao.com')
  const outerUser = message(nestedDoc, 'user', '')
  outerUser.append(new El('div', { 'data-role': 'user' })).addText('单轮巡检提示词')
  const outerAsst = message(nestedDoc, 'assistant', '')
  const outerInnerAsst = outerAsst.append(new El('div', { 'data-role': 'assistant' }))
  const outerCard = outerInnerAsst.append(new El('div', { 'data-testid': 'mdbox_image' }))
  outerCard.append(new El('img')).src = EMPTY_SVG_URL
  const nestedMark = Page.mark(nestedDoc, '单轮巡检提示词')
  assert.strictEqual(nestedMark.baseline.length, 2, 'orderedMessages 祖先去重后应只保留外层消息节点')
  assert.strictEqual(nestedMark.userBodies.length, 1)

  // mark 后再发一条用户消息与回复（模拟发送新轮次）
  const pDoc = makeDoc('www.doubao.com')
  const pMark = Page.mark(pDoc, '新轮次提示词')
  const uMsg = message(pDoc, 'user', '')
  uMsg.append(new El('div', { 'data-role': 'user' })).addText('新轮次提示词')
  const aMsg = message(pDoc, 'assistant', '')
  aMsg.attrs['data-streaming'] = 'true'
  const c1 = aMsg.append(new El('div', { 'data-testid': 'mdbox_image' }))
  const c1Svg = c1.append(new El('img'))
  c1Svg.src = EMPTY_SVG_URL
  c1Svg.currentSrc = c1Svg.src
  let cardScrolled = 0
  c1.scrollIntoView = function () { cardScrolled += 1 }

  const p1 = Page.pollResults(pDoc, pMark)
  assert.strictEqual(p1.assistants.length, 1)
  assert.strictEqual(p1.busy, true)
  assert.strictEqual(p1.images.length, 0)
  assert.strictEqual(p1.signal.done, false)
  assert.strictEqual(cardScrolled, 1, 'pollResults 遇到 SVG 占位卡片应就地触发揭开滚动')

  aMsg.attrs['data-streaming'] = 'false'
  const c1Real = c1.append(new El('img'))
  c1Real.complete = true
  c1Real.naturalWidth = 1024
  c1Real.src = 'https://p26-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/poll.png~tplv-a9rns2rl98-cgen_lwm3.png'
  c1Real.currentSrc = c1Real.src
  const p2 = Page.pollResults(pDoc, pMark)
  assert.strictEqual(p2.busy, false)
  assert.strictEqual(p2.images.length, 1)
  assert.strictEqual(p2.signal.done, true)
  assert.strictEqual(pMark.anchor, uMsg)
  assert.strictEqual(pMark.anchorConfirmed, true)
}

async function testLiveDoubao2026DOMUpdates() {
  // 1) 新版图像生成模式下无 data-testid 的上传按钮（与 input[type="file"][data-testid="upload-file-input"] 同容器）
  const upDoc = makeDoc('www.doubao.com')
  const upShell = upDoc.body.append(new El('div', { class: 'guidance-input-surface' }))
  const upBox = upShell.append(new El('textarea'))
  const wrap = upShell.append(new El('div', { class: 'relative flex h-36 w-36' }))
  const upBtn = wrap.append(new El('button', { type: 'button' }))
  wrap.append(new El('input', { type: 'file', 'data-testid': 'upload-file-input', multiple: '' }))
  assert.strictEqual(Page.uploadEntry(upDoc, upBox), upBtn, '新版图像生成模式应识别 file input 旁的上传按钮')

  // 2) 新版删除附件图标 <svg data-testid="attachment-delete-btn" aria-label="delete">
  // 真实豆包未悬停卡片时该 <svg> 为 display:none（0x0 rect），且卡片位于 [data-testid="chat_input"] 下而非 [data-chat-input-body] 内。
  const card = upShell.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': 'a.png' }))
  const delSvg = card.append(new El('svg', { 'data-testid': 'attachment-delete-btn', 'aria-label': 'delete' }))
  delSvg.rect = { width: 0, height: 0, left: 0, top: 0 }
  delSvg.style = { display: 'none', visibility: 'visible' }
  assert.deepStrictEqual(Page.removeButtons(upDoc, upBox), [delSvg], '未悬停的 display:none svg attachment-delete-btn 只要所属卡片可见仍应被识别')

  const chatDoc = makeDoc('www.doubao.com')
  const chatInput = chatDoc.body.append(new El('div', { 'data-testid': 'chat_input' }))
  const chatCard = chatInput.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': 'b.png' }))
  const chatDel = chatCard.append(new El('svg', { 'data-testid': 'attachment-delete-btn', 'aria-label': 'delete' }))
  chatDel.rect = { width: 0, height: 0, left: 0, top: 0 }
  chatDel.style = { display: 'none', visibility: 'visible' }
  const chatBody = chatInput.append(new El('div', { 'data-chat-input-body': '' }))
  const chatBox = chatBody.append(new El('textarea'))
  assert.deepStrictEqual(Page.removeButtons(chatDoc, chatBox), [chatDel], '附件卡在 chat_input 内但不在 data-chat-input-body 内时也应命中')

  // 3) 新版比例控件文案「自动比例」/「3:4」与 aria-haspopup="menu"
  const rt = surface()
  const ratioBtn = rt.box.parentElement.append(new El('button', { 'aria-haspopup': 'menu' }))
  ratioBtn.addText('自动比例')
  assert.strictEqual(Page.ratioControl(rt.doc, rt.box), ratioBtn)
  assert.strictEqual(Page.ratioValue(ratioBtn), '', '自动比例在 ratioValue 中返回空串')
  ratioBtn.click = function () {
    ratioBtn.clicked = (ratioBtn.clicked || 0) + 1
    const menu = rt.doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
    for (const label of ['自动', '3:4', '16:9']) {
      const opt = menu.append(new El('div', { role: 'menuitem' })).addText(label)
      opt.click = function () {
        ratioBtn.innerText = label === '自动' ? '自动比例' : label
        ratioBtn.textContent = ratioBtn.innerText
        menu.isConnected = false
        menu.parentElement.children = menu.parentElement.children.filter(c => c !== menu)
      }
    }
  }
  const setRes = await Page.setOutputRatio(rt.doc, '3:4', null, 800)
  assert.strictEqual(setRes.ok, true, '新版比例按钮应能从 自动比例 切换到 3:4: ' + JSON.stringify(setRes))
  assert.strictEqual(Page.ratioValue(ratioBtn), '3:4')
  const nextRes = await Page.setOutputRatio(rt.doc, '16:9', null, 800)
  assert.strictEqual(nextRes.ok, true, '新版比例按钮应能从 3:4 切换到 16:9: ' + JSON.stringify(nextRes))
  assert.strictEqual(Page.ratioValue(ratioBtn), '16:9')

  // 4) 2026-11 豆包官方 2×4 卡片 Popover（「自动比例 >」+ role="dialog" / popover-content + div 卡片网格）
  const pop = surface()
  pop.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button', 'data-value': '3' })).addText('图像生成')
  const popTrigger = pop.box.parentElement.append(new El('div', { 'aria-haspopup': 'dialog', 'data-state': 'closed' }))
  popTrigger.addText('自动比例')
  assert.strictEqual(Page.ratioControl(pop.doc), popTrigger, '新版 div Popover 触发器应被识别')
  let popWrap = null
  const closePop = () => {
    if (!popWrap) return
    popWrap.isConnected = false
    pop.doc.body.children = pop.doc.body.children.filter((c) => c !== popWrap)
    popWrap = null
    popTrigger.attrs['data-state'] = 'closed'
  }
  popTrigger.click = function () {
    if (popWrap) { closePop(); return }
    popTrigger.attrs['data-state'] = 'open'
    popWrap = pop.doc.body.append(new El('div', { 'data-radix-popper-content-wrapper': '' }))
    popWrap.rect = { width: 380, height: 240, left: 0, top: 0 }
    const dialog = popWrap.append(new El('div', { role: 'dialog', 'data-slot': 'popover-content', 'data-state': 'open' }))
    dialog.rect = { width: 380, height: 240, left: 0, top: 0 }
    dialog.append(new El('div')).addText('比例')
    const grid = dialog.append(new El('div'))
    grid.rect = { width: 360, height: 180, left: 0, top: 0 }
    for (const label of ['自动', '9:16', '2:3', '3:4', '1:1', '4:3', '3:2', '16:9']) {
      const card = grid.append(new El('div', { class: 'ratio-card' }))
      card.rect = { width: 80, height: 64, left: 0, top: 0 }
      const lblSpan = card.append(new El('span')).addText(label)
      lblSpan.rect = { width: 40, height: 18, left: 0, top: 0 }
      card.innerText = label
      card.textContent = label
      card.click = function () {
        card.clicked = (card.clicked || 0) + 1
        popTrigger.innerText = label === '自动' ? '自动比例' : label
        popTrigger.textContent = popTrigger.innerText
        closePop()
      }
    }
  }
  const popSet1 = await Page.setOutputRatio(pop.doc, '16:9', null, 1200)
  assert.strictEqual(popSet1.ok, true, '2×4 Popover 应能从 自动比例 切到 16:9: ' + JSON.stringify(popSet1))
  assert.strictEqual(Page.ratioValue(popTrigger), '16:9')
  const popSet2 = await Page.setOutputRatio(pop.doc, '3:2', null, 1200)
  assert.strictEqual(popSet2.ok, true, '2×4 Popover 应能从 16:9 切到 3:2: ' + JSON.stringify(popSet2))
  assert.strictEqual(Page.ratioValue(popTrigger), '3:2')
  const popAuto = await Page.setOutputRatio(pop.doc, '自动', null, 1200)
  assert.strictEqual(popAuto.ok, true, '2×4 Popover 应能从 3:2 切回 自动: ' + JSON.stringify(popAuto))
  assert.strictEqual(Page.ratioValue(popTrigger), '')
  const popMiss = await Page.setOutputRatio(pop.doc, '5:4', null, 1200)
  assert.strictEqual(popMiss.error, '「比例」菜单没有 5:4')
  assert.strictEqual(popWrap, null, '2×4 Popover 报错后必须关闭')
}

async function testDoubaoHistoryDeletion() {
  const doc = makeDoc('www.doubao.com')
  const sidebar = doc.body.append(new El('div', { 'data-testid': 'flow_chat_sidebar' }))
  const listWrap = sidebar.append(new El('div', { 'data-testid': 'chat_list_wrapper' }))
  // 按真实豆包 DOM 嵌套：conversation-list-v2-project 是根容器，同时包裹 project-grouped-section 与 conversation-section
  const v2Root = listWrap.append(new El('div', {
    'data-conversation-list-v2-root': 'true',
    'data-empty-conversation': 'false',
    'data-testid': 'conversation-list-v2-project',
  }))
  const projectSec = v2Root.append(new El('section', { 'data-testid': 'project-grouped-section' }))
  const projLink = projectSec.append(new El('a', { href: '/chat/proj-1' }))
  projLink.append(new El('div', { 'data-testid': 'conversation-list-v2-item', 'data-conversation-id': 'proj-1' })).addText('项目会话')
  const convSec = v2Root.append(new El('section', { 'data-testid': 'conversation-section' }))

  const removedIds = []
  function addConv(id, title, active) {
    const link = convSec.append(new El('a', { href: '/chat/' + id }))
    const row = link.append(new El('div', {
      'data-testid': 'conversation-list-v2-item',
      'data-conversation-id': id,
      'data-conversation-active': active ? 'true' : 'false',
    })).addText(title)
    const more = row.append(new El('button', {
      'data-testid': 'chat_list_item_more_button',
      'aria-label': '更多',
      'aria-haspopup': 'menu',
    }))
    more.click = function () {
      const menu = doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
      menu.append(new El('div', { role: 'menuitem' })).addText('重命名')
      const del = menu.append(new El('div', { role: 'menuitem' })).addText('删除')
      del.click = function () {
        menu.isConnected = false
        doc.body.children = doc.body.children.filter(c => c !== menu)
        const dlg = doc.body.append(new El('div', { role: 'alertdialog', 'data-state': 'open' }))
        dlg.append(new El('button')).addText('取消')
        const okBtn = dlg.append(new El('button')).addText('确认删除')
        okBtn.click = function () {
          dlg.isConnected = false
          doc.body.children = doc.body.children.filter(c => c !== dlg)
          row.isConnected = false
          link.isConnected = false
          convSec.children = convSec.children.filter(c => c !== link)
          removedIds.push(id)
        }
      }
    }
    return { link, row, more }
  }

  addConv('c1', '第一条生图', true)
  addConv('c2', '第二条洗图', false)
  addConv('c3', '第三条裂变', false)

  const items = Page.conversationItems(doc)
  assert.deepStrictEqual(items.map(i => i.id), ['c1', 'c2', 'c3'], '应排除项目分组中的对话')

  // keepRecent=1 时应跳过 c1，删除 c2
  const r1 = await Page.deleteNextHistoryItem(doc, [], 1, null, 2000)
  assert.strictEqual(r1.ok, true, 'deleteNextHistoryItem 应成功: ' + JSON.stringify(r1))
  assert.strictEqual(r1.id, 'c2')
  assert.strictEqual(r1.remaining, 2)

  // 继续 keepRecent=1 应删 c3
  const r2 = await Page.deleteNextHistoryItem(doc, [], 1, null, 2000)
  assert.strictEqual(r2.ok, true)
  assert.strictEqual(r2.id, 'c3')
  assert.strictEqual(r2.remaining, 1)

  // 只剩 1 条时 keepRecent=1 应完成不再删 c1
  const r3 = await Page.deleteNextHistoryItem(doc, [], 1, null, 2000)
  assert.strictEqual(r3.ok, true)
  assert.strictEqual(r3.done, true)
  assert.deepStrictEqual(removedIds, ['c2', 'c3'])

  // 直接按 ID 删除 c1
  const r4 = await Page.deleteConversation(doc, 'c1', null, 2000)
  assert.strictEqual(r4.ok, true)
  assert.deepStrictEqual(removedIds, ['c2', 'c3', 'c1'])
}

async function testDoubaoThreadListBatchDelete() {
  // 模拟 /chat/thread/list「管理历史对话」页：右上角 ... → 批量删除对话 → 全选/按 keep 勾选 → 删除(N) → 确认
  function buildThreadListPage(initialIds) {
    const doc = makeDoc('www.doubao.com')
    const sidebar = doc.body.append(new El('div', { id: 'flow_chat_sidebar', 'data-testid': 'flow_chat_sidebar' }))
    const listWrap = sidebar.append(new El('div', { 'data-testid': 'chat_list_wrapper' }))
    const v2Root = listWrap.append(new El('div', { 'data-testid': 'conversation-list-v2-project' }))
    const convSec = v2Root.append(new El('section', { 'data-testid': 'conversation-section' }))
    const main = doc.body.append(new El('main'))
    const header = main.append(new El('header'))
    header.append(new El('div')).addText('管理历史对话')
    const moreBtn = header.append(new El('button', { 'aria-haspopup': 'menu', 'aria-label': '更多' }))
    moreBtn.rect = { left: 1120, top: 20, width: 32, height: 32 }

    let currentIds = [...initialIds]
    const listArea = main.append(new El('div'))
    let batchControls = null

    function renderSidebar() {
      convSec.children = []
      for (const id of currentIds) {
        const a = convSec.append(new El('a', { href: '/chat/' + id }))
        a.append(new El('div', { 'data-testid': 'conversation-list-v2-item', 'data-conversation-id': id })).addText('对话 ' + id)
      }
    }
    renderSidebar()

    moreBtn.click = function () {
      const menu = doc.body.append(new El('div', { role: 'menu', 'data-state': 'open' }))
      const batchItem = menu.append(new El('div', { role: 'menuitem' })).addText('批量删除对话')
      batchItem.click = function () {
        menu.isConnected = false
        doc.body.children = doc.body.children.filter(c => c !== menu)
        batchControls = main.append(new El('div'))
        const selectAll = batchControls.append(new El('button', { role: 'checkbox', 'aria-checked': 'false' })).addText('全选')
        selectAll.rect = { left: 260, top: 130, width: 60, height: 24 }
        const boxes = []
        const delBtn = batchControls.append(new El('button')).addText('删除(0)')
        delBtn.rect = { left: 960, top: 130, width: 80, height: 30 }
        function syncBtn() {
          const n = boxes.filter(b => b.el.getAttribute('aria-checked') === 'true').length
          delBtn.innerText = '删除(' + n + ')'
          delBtn.textContent = delBtn.innerText
        }
        currentIds.forEach((id, idx) => {
          const cb = listArea.append(new El('button', { role: 'checkbox', 'aria-checked': 'false' }))
          cb.rect = { left: 260, top: 180 + idx * 50, width: 20, height: 20 }
          cb.click = function () {
            const next = cb.getAttribute('aria-checked') === 'true' ? 'false' : 'true'
            cb.setAttribute('aria-checked', next)
            syncBtn()
          }
          boxes.push({ id, el: cb })
        })
        selectAll.click = function () {
          selectAll.setAttribute('aria-checked', 'true')
          boxes.forEach(b => b.el.setAttribute('aria-checked', 'true'))
          syncBtn()
        }
        delBtn.click = function () {
          const dlg = doc.body.append(new El('div', { role: 'alertdialog', 'data-state': 'open' }))
          dlg.append(new El('button')).addText('取消')
          const confirmBtn = dlg.append(new El('button')).addText('确认删除')
          confirmBtn.click = function () {
            dlg.isConnected = false
            doc.body.children = doc.body.children.filter(c => c !== dlg)
            const toRemove = new Set(boxes.filter(b => b.el.getAttribute('aria-checked') === 'true').map(b => b.id))
            currentIds = currentIds.filter(id => !toRemove.has(id))
            renderSidebar()
            listArea.children.forEach(c => { c.isConnected = false })
            listArea.children = []
            if (batchControls) {
              batchControls.isConnected = false
              main.children = main.children.filter(c => c !== batchControls)
              batchControls = null
            }
          }
        }
      }
    }
    return { doc, remaining: () => [...currentIds] }
  }

  // 1) keepRecent=0：走全选一次性清空
  const p1 = buildThreadListPage(['t1', 't2', 't3', 't4'])
  const r1 = await Page.batchDeleteOnThreadList(p1.doc, 0, 100, null, 3000)
  assert.strictEqual(r1.ok, true, '全选批量删除应成功: ' + JSON.stringify(r1))
  assert.strictEqual(r1.done, true)
  assert.strictEqual(r1.deletedCount, 4)
  assert.deepStrictEqual(p1.remaining(), [])

  // 2) keepRecent=1：跳过第 1 条 t1，只勾选并删除 t2/t3/t4
  const p2 = buildThreadListPage(['t1', 't2', 't3', 't4'])
  const r2 = await Page.batchDeleteOnThreadList(p2.doc, 1, 100, null, 3000)
  assert.strictEqual(r2.ok, true, 'keepRecent=1 批量删除应成功: ' + JSON.stringify(r2))
  assert.strictEqual(r2.done, true)
  assert.strictEqual(r2.deletedCount, 3)
  assert.deepStrictEqual(p2.remaining(), ['t1'])
}

async function testImageModeFalsePositiveAndLockedRatio() {
  // 1) 冷加载期间只有未选中按钮（无已知类名/无 testid/无兄弟技能按钮）时绝不可误判为已进入图像模式
  const cold = surface()
  const outer = cold.box.parentElement.append(new El('div', { class: 'renamed-wrapper' }))
  const innerSpan = outer.append(new El('span'))
  const btn = innerSpan.append(new El('button')).addText('图像生成')
  btn.append(new El('span')).append(new El('div')).addText('图像生成')
  outer.innerText = '图像生成'
  innerSpan.innerText = '图像生成'
  assert.strictEqual(Page.imageModeActive(cold.doc), false, '未选中的工具栏按钮及外层容器不得误判为已激活图像模式')

  // 2) 上传参考图后比例按钮若被页面置为 disabled，仍应识别处于图像模式，匹配时 0ms 确认、不匹配时快速报错
  const locked = surface()
  locked.box.parentElement.append(new El('div', { 'data-testid': 'skill_input_exit_button' })).addText('图像生成')
  const ratioBtn = locked.box.parentElement.append(new El('button', { 'aria-haspopup': 'dialog' })).addText('16:9')
  ratioBtn.disabled = true
  assert.strictEqual(Page.imageModeActive(locked.doc), true, '禁用态比例按钮仍代表处于图像模式')
  const okRes = await Page.setOutputRatio(locked.doc, '16:9', null, 1500)
  assert.strictEqual(okRes.ok, true, '已锁定且等于目标比例时应立刻返回 ok')
  assert.strictEqual(okRes.already, true)
  const trace = traceScript.runInThisContext()
  const missRes = await Page.setOutputRatio(locked.doc, '4:3', null, 1500, trace)
  assert.match(trace.lines().join('\n'), /比例入口 → 已禁用，比例锁定/)
  assert.strictEqual(Boolean(missRes.ok), false, '已锁定且不等于目标比例时应快速返回失败')
  assert.ok(String(missRes.error || '').includes('已锁定'), '错误应写明比例已锁定: ' + JSON.stringify(missRes))
  assert.notStrictEqual(missRes.lostMode, true, '比例锁定不应误判为 lostMode')
}

async function testAttachmentStatusAndToasts() {
  // 1) attachment-image-card 无 aria-label 时回退读子 <img alt>，忽略通用占位 alt="image"
  const altDoc = makeDoc('www.doubao.com')
  const altShell = altDoc.body.append(new El('div', { class: 'guidance-input-surface' }))
  const altBox = altShell.append(new El('textarea'))
  altShell.append(new El('button', { 'data-testid': 'upload_file_button' }))
  const c1 = altShell.append(new El('div', { 'data-testid': 'attachment-image-card' }))
  c1.append(new El('img', { alt: 'tulai-01.png' }))
  const c2 = altShell.append(new El('div', { 'data-testid': 'attachment-image-card' }))
  c2.append(new El('img', { alt: 'image' }))
  assert.strictEqual(Page.attachmentCount(altDoc), 2)
  assert.deepStrictEqual(Array.from(Page.attachmentNames(altDoc)), ['tulai-01.png', ''])
  const altSt = Page.attachmentStatus(altDoc)
  assert.strictEqual(altSt.cardCount, 2)
  assert.strictEqual(altSt.docCardCount, 2)
  assert.strictEqual(altSt.unnamedCount, 1)
  void altBox

  // 2) 附件区挂在 chat_input 下、与 guidance-input-surface 同级时自动扩大作用域
  const sibDoc = makeDoc('www.doubao.com')
  const sibChat = sibDoc.body.append(new El('div', { 'data-testid': 'chat_input' }))
  const sibSurface = sibChat.append(new El('div', { class: 'guidance-input-surface' }))
  const sibBox = sibSurface.append(new El('textarea'))
  const sibEntry = sibSurface.append(new El('button', { 'data-testid': 'upload_file_button' }))
  const sibCard = sibChat.append(new El('div', { 'data-testid': 'attachment-image-card', 'aria-label': 'sib-01.png' }))
  assert.strictEqual(Page.attachmentScope(sibBox, sibEntry), sibChat, '卡片位于 chat_input 兄弟节点时应提升作用域')
  assert.deepStrictEqual(Array.from(Page.attachmentNames(sibDoc)), ['sib-01.png'])
  assert.strictEqual(Page.freshAttachment(sibDoc, new Set()), true)

  // 3) retryMask 或 progressbar 期间 freshAttachment 返回 false，清除后返回 true
  const mask = sibCard.append(new El('div', { class: 'retryMask-abc' }))
  assert.strictEqual(Page.freshAttachment(sibDoc, new Set()), false, '失败重试态卡片不得判定为就绪')
  assert.strictEqual(Page.attachmentStatus(sibDoc).retryCount, 1)
  mask.display = 'none'
  const bar = sibCard.append(new El('div', { role: 'progressbar', 'aria-valuenow': '42' })).addText('42%')
  assert.strictEqual(Page.freshAttachment(sibDoc, new Set()), false, '上传进度条可见时不得判定为就绪')
  const busySt = Page.attachmentStatus(sibDoc)
  assert.strictEqual(busySt.uploadingCount, 1)
  assert.deepStrictEqual(Array.from(busySt.progressSample), ['42%'])
  bar.display = 'none'
  assert.strictEqual(Page.freshAttachment(sibDoc, new Set()), true, '进度条和重试态清除后应恢复就绪')

  // 4) 上传拒收 toast 分类、基线过滤与消息区隔离
  const toastDoc = makeDoc('www.doubao.com')
  const stale = toastDoc.body.append(new El('div', { role: 'alert' })).addText('未上传暂不支持的格式类型')
  const baseline = new Set(Page.uploadToastNodes(toastDoc))
  assert.strictEqual(Page.uploadToastCode(toastDoc, baseline), '', '基线内已有旧提示不应触发')
  const msg = toastDoc.body.append(new El('div', { 'data-role': 'assistant' }))
  msg.append(new El('div', { class: 'toast-msg' })).addText('未上传暂不支持的格式类型')
  const compWrap = toastDoc.body.append(new El('div', { 'data-testid': 'chat_input' }))
  compWrap.append(new El('div', { class: 'notice-inline' })).addText('最多支持 10 张图片')
  toastDoc.body.append(new El('div', { class: 'semi-toast' })).addText('一切正常')
  assert.strictEqual(Page.uploadToastCode(toastDoc, baseline), '', '消息区、输入区与无关提示不得误报')
  void stale

  const cases = [
    ['未上传暂不支持的格式类型', 'format'],
    ['图片尺寸不能小于 40x40，大小不超过 10M', 'size_or_dim'],
    ['最多支持 10 张图片', 'max_count'],
    ['部分文件上传失败', 'upload_failed'],
    ['请清空当前附件内容后再添加', 'clear_first'],
  ]
  for (const [text, want] of cases) {
    const d = makeDoc('www.doubao.com')
    d.body.append(new El('div', { role: 'alert' })).addText(text)
    assert.strictEqual(Page.uploadToastCode(d, new Set()), want, 'toast=' + text)
  }
}

testImageMode().then(testSetOutputRatio).then(testImageParamsPanel).then(testImageModeFalsePositiveAndLockedRatio).then(testDoubaoPageOptimizations).then(testLiveDoubao2026DOMUpdates).then(testAttachmentStatusAndToasts).then(testDoubaoHistoryDeletion).then(testDoubaoThreadListBatchDelete).then(function () { console.log('doubao image mode ok') }).catch(function (err) { console.error(err); process.exitCode = 1 })
