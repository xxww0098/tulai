// 豆包完成信号和基准图排除。1 张、2 张、4 张陆续出现时不能结束。
const assert = require('assert')
const fs = require('fs')
const path = require('path')
const vm = require('vm')

function match(node, sel) {
  sel = String(sel || '').trim()
  if (!sel) return false
  let tag = ''
  const tagMatch = sel.match(/^[a-zA-Z][\w-]*/)
  if (tagMatch) {
    tag = tagMatch[0].toUpperCase()
    sel = sel.slice(tagMatch[0].length)
  }
  if (tag && node.tagName !== tag) return false
  const takeAttrs = () => {
    while (sel.startsWith('[')) {
      const end = sel.indexOf(']')
      if (end < 0) return false
      const body = sel.slice(1, end)
      sel = sel.slice(end + 1)
      let name, op, value
      if (body.includes('*=')) {
        const at = body.indexOf('*=')
        name = body.slice(0, at)
        op = '*='
        value = body.slice(at + 2).replace(/^["']|["']$/g, '')
      } else if (body.includes('=')) {
        const at = body.indexOf('=')
        name = body.slice(0, at)
        op = '='
        value = body.slice(at + 1).replace(/^["']|["']$/g, '')
      } else {
        name = body
        op = 'has'
      }
      const got = node.attrs && node.attrs[name]
      if (op === 'has' && (got == null || got === '')) return false
      if (op === '=' && String(got) !== value) return false
      if (op === '*=' && String(got || '').indexOf(value) < 0) return false
    }
    return true
  }
  if (!takeAttrs()) return false
  if (sel.startsWith('.')) {
    const m = sel.match(/^\.([^[.#:\s]+)/)
    if (!m || !String(node.attrs.class || '').split(/\s+/).includes(m[1])) return false
    sel = sel.slice(m[0].length)
  }
  if (!takeAttrs()) return false
  return sel === ''
}

function queryAll(root, selector) {
  const parts = String(selector || '').split(',')
  const out = []
  const seen = new Set()
  function walk(node) {
    for (const child of node.childNodes || []) {
      if (parts.some((part) => match(child, part))) {
        if (!seen.has(child)) {
          seen.add(child)
          out.push(child)
        }
      }
      walk(child)
    }
  }
  walk(root)
  return out
}

function el(tag) {
  const node = {
    tagName: String(tag || 'div').toUpperCase(),
    nodeType: 1,
    childNodes: [],
    attrs: {},
    innerText: '',
    src: '',
    currentSrc: '',
    naturalWidth: 512,
    naturalHeight: 512,
    parentElement: null,
    clicked: 0,
    setAttribute(name, value) { this.attrs[name] = String(value) },
    getAttribute(name) { return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null },
    appendChild(child) {
      child.parentElement = this
      this.childNodes.push(child)
      return child
    },
    querySelectorAll(selector) { return queryAll(this, selector) },
    querySelector(selector) { return queryAll(this, selector)[0] || null },
    closest(selector) {
      let cur = this
      while (cur) {
        if (match(cur, selector)) return cur
        cur = cur.parentElement
      }
      return null
    },
    getBoundingClientRect() { return { width: 200, height: 200, left: 0, top: 0 } },
    click() { this.clicked++ },
  }
  return node
}

function imageCard(src, href) {
  const card = el('div')
  card.attrs['data-testid'] = 'mdbox_image'
  const link = el('a')
  if (href) link.attrs.href = href
  const img = el('img')
  img.src = src
  img.currentSrc = src
  link.appendChild(img)
  card.appendChild(img.closest ? img : img)
  card.appendChild(link)
  link.appendChild(img)
  // link.appendChild already set parent; card.appendChild(link) below if not
  if (link.parentElement !== card) card.appendChild(link)
  return { card, img }
}

function reply(images, opts) {
  const box = el('div')
  box.attrs['data-message-author-role'] = 'assistant'
  if (opts && opts.count) box.attrs['data-count'] = String(opts.count)
  if (opts && opts.text) box.innerText = opts.text
  for (const item of images) {
    const made = imageCard(item.src, item.href)
    box.appendChild(made.card)
  }
  if (opts && opts.action) {
    const button = el('button')
    button.innerText = opts.action
    box.appendChild(button)
  }
  return box
}

const body = el('body')
const doc = {
  body,
  readyState: 'complete',
  childNodes: [body],
  addEventListener() {},
  querySelectorAll(selector) { return queryAll(this, selector) },
  querySelector(selector) { return queryAll(this, selector)[0] || null },
}
body.parentElement = doc

const assigned = []
const location = {
  hostname: 'www.doubao.com',
  href: 'https://www.doubao.com/chat/old-thread',
  reloads: 0,
  assign(url) { assigned.push(url); this.href = url },
  reload() { this.reloads++ },
}

class XMLHttpRequest {
  open() {}
  send() {}
  addEventListener() {}
}
const context = vm.createContext({
  console,
  URL,
  WeakSet,
  Set,
  document: doc,
  location,
  XMLHttpRequest,
  fetch() { return Promise.resolve({ headers: { get() { return '' } }, clone() { return this }, text() { return Promise.resolve('') }, blob() { return Promise.resolve({ size: 0 }) } }) },
  MutationObserver: class { observe() {} },
})
context.window = context
context.globalThis = context
vm.runInContext(fs.readFileSync(path.join(__dirname, '..', '..', '..', 'extension', 'doubao', 'raw.js'), 'utf8'), context)
vm.runInContext(fs.readFileSync(path.join(__dirname, 'hook.js'), 'utf8'), context)
vm.runInContext(fs.readFileSync(path.join(__dirname, 'composer.js'), 'utf8'), context)

const live = () => context.__tulaiLiveImages()
const urls = (state) => Array.from(state.images, (item) => item.url)

// 豆包额度拦截卡没有复制按钮，实测只有 message_text_content 的 data-streaming=false。
{
  const message = '今日图片生成免费额度已用完。开通订阅畅享更多额度。\n开通豆包订阅'
  context.__tulaiMarkTask()
  const notice = body.appendChild(el('div'))
  notice.attrs.role = 'alert'
  notice.innerText = message
  assert.strictEqual(context.tulaiAccountFault().quota, true)
  assert.notStrictEqual(live().reason, 'quota-reply', '提示条不能证明本轮拒绝')
  const rejected = body.appendChild(reply([], { text: message }))
  const text = rejected.appendChild(el('div'))
  text.attrs['data-testid'] = 'message_text_content'
  text.attrs['data-streaming'] = 'true'
  assert.notStrictEqual(live().reason, 'quota-reply', '回复仍在生成')
  assert.strictEqual(live().pending, true, '不能让同时出现的账号提示抢先结束本轮等待')
  text.attrs['data-streaming'] = 'false'
  assert.strictEqual(live().reason, 'quota-reply')
  rejected.innerText = '近 7 天额度已用完，预计明天恢复。'
  assert.strictEqual(live().reason, 'quota-reply')
  rejected.innerText = '当前账号图片生成额度不足，请明天再试。'
  assert.strictEqual(live().reason, 'quota-reply')
  rejected.innerText = '如果额度不足，可以稍后再试。'
  assert.notStrictEqual(live().reason, 'quota-reply', '普通说明不可触发换号重发')
  rejected.innerText = '额度已用完？'
  assert.notStrictEqual(live().reason, 'quota-reply')
  rejected.innerText = message
  context.__tulaiMarkTask()
  assert.notStrictEqual(live().reason, 'quota-reply', '旧对话的额度回复不可复用')
  const partial = body.appendChild(reply([], { text: message, action: '复制' }))
  const slot = partial.appendChild(el('div'))
  slot.attrs['data-testid'] = 'mdbox_image'
  assert.notStrictEqual(live().reason, 'quota-reply', '有图格不能重新派发')
  body.childNodes.length = 0
}

const old = []
for (let i = 0; i < 5; i++) old.push({ src: 'https://cdn.example/old-' + i + '.png' })
body.appendChild(reply(old, { action: '重新生成' }))
context.__tulaiMarkTask()
let state = live()
assert.strictEqual(state.done, false, '上一轮对话不能在提交前就算完成')
assert.deepStrictEqual(urls(state), [], '基准里的 5 张不能进入本轮')

const current = reply([])
body.appendChild(current)
function addImage(src, href) {
  const made = imageCard(src, href)
  current.appendChild(made.card)
  return made
}
addImage('https://p3-flow-imagex-sign.byteimg.com/tos/a.jpeg~tplv-a9rns2rl98-cthumb.png', 'https://p3-flow-imagex-sign.byteimg.com/tos/a.jpeg~tplv-a9rns2rl98-cgen_lwm.png')
state = live()
assert.strictEqual(state.done, false, '图已经出来但格子还没 data-finished，不能结束')
assert.strictEqual(state.reason, 'unfinished')
assert.strictEqual(state.images.length, 1)
assert.ok(state.images[0].url.includes('cgen_lwm'), '应选用原图地址而不是缩略图: ' + state.images[0].url)
current.attrs['data-finished'] = 'true'
state = live()
assert.strictEqual(state.done, true, 'data-finished=true 后这一轮才算完成')
assert.strictEqual(state.reason, 'images-ready')

addImage('https://cdn.example/new-2.png')
addImage('https://cdn.example/new-3.png')
addImage('https://cdn.example/new-4.png')
state = live()
assert.strictEqual(state.done, true, '没有重新生成按钮也要能结束')
assert.strictEqual(state.bar, false)
assert.strictEqual(state.images.length, 4)
for (const url of urls(state)) assert.ok(!url.includes('/old-'), url)

const stop = el('button')
stop.innerText = '停止'
body.appendChild(stop)
state = live()
assert.strictEqual(state.done, false, '停止按钮还在时不能把半成品收走')
stop.parentElement = null
body.childNodes.pop()

context.__tulaiMarkTask()
const counted = reply([
  { src: 'https://cdn.example/grid-1.png' },
  { src: 'https://cdn.example/grid-2.png' },
], { count: 4 })
body.appendChild(counted)
state = live()
assert.strictEqual(state.done, false, '声明张数不是完成信号，格子没写 data-finished 不能结束')
counted.attrs['data-finished'] = 'true'
state = live()
assert.strictEqual(state.done, true, 'data-finished 之后不再等声明张数')
assert.deepStrictEqual(urls(state).filter((url) => url.includes('/old-') || url.includes('/new-')), [])

context.__tulaiMarkTask()
const shell = reply([])
const shellCard = imageCard('data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg"/>')
shell.appendChild(shellCard.card)
body.appendChild(shell)
context.__tulaiMarkTask()
shellCard.img.src = 'https://p3-flow-imagex-sign.byteimg.com/tos/cat.png'
shellCard.img.currentSrc = shellCard.img.src
shell.attrs['data-streaming'] = 'false'
state = live()
assert.deepStrictEqual(urls(state), ['https://p3-flow-imagex-sign.byteimg.com/tos/cat.png'], '占位壳换成实图后不能被基准元素 id 丢掉')
assert.strictEqual(state.done, true)

const bare = el('div')
bare.attrs['data-testid'] = 'receive_message'
bare.attrs['data-finished'] = 'true'
const grid = el('div')
grid.attrs.class = 'image-box-grid-item-FTeESI'
grid.attrs['data-testid'] = 'message_image_content'
const bareCard = imageCard('https://p3-flow-imagex-sign.byteimg.com/tos/rc_gen_image/bare.jpeg~tplv-a9rns2rl98-cthumb.png', 'https://p3-flow-imagex-sign.byteimg.com/tos/rc_gen_image/bare.jpeg~tplv-a9rns2rl98-cgen_lwm.png')
grid.appendChild(bareCard.card)
bare.appendChild(grid)
body.appendChild(bare)
state = live()
assert.ok(urls(state).some((url) => url.includes('cgen_lwm') && url.includes('rc_gen_image')), 'receive_message 里 message_image_content 的原图要留下: ' + urls(state).join(','))

const user = el('div')
user.attrs['data-testid'] = 'send_message'
user.attrs['data-message-role'] = 'user'
const userMedia = el('div')
userMedia.attrs['data-testid'] = 'message_image_content'
const userCard = imageCard('https://cdn.example/user-upload.png')
userMedia.appendChild(userCard.card)
user.appendChild(userMedia)
body.appendChild(user)
state = live()
assert.ok(!urls(state).includes('https://cdn.example/user-upload.png'), '用户消息上的 message_image_content 不是生成图')

const icon = el('button')
icon.attrs['aria-label'] = ''
bare.appendChild(icon)
state = live()
assert.strictEqual(state.done, true, '图标按钮没有重新生成文案也要结束')
assert.strictEqual(state.bar, false)
const copy = el('button')
copy.attrs['data-testid'] = 'message_action_copy'
copy.innerText = ''
bare.appendChild(copy)
bare.attrs['data-finished'] = 'false'
state = live()
assert.strictEqual(state.bar, true, 'message_action_copy 即使没有文案也是完成条')
assert.strictEqual(state.done, false, '复制按钮不能代替尚未全部 data-finished 的图格')
bare.attrs['data-finished'] = 'true'
state = live()
assert.strictEqual(state.done, true, '图格重新 data-finished 后才能下载')

context.__tulaiMarkTask()
const batch = el('div')
batch.attrs['data-testid'] = 'receive_message'
body.appendChild(batch)
const cells = []
for (let i = 0; i < 4; i++) {
  const item = el('div')
  item.attrs.class = 'image-box-grid-item-FTeESI'
  item.attrs['data-testid'] = 'message_image_content'
  item.attrs['data-finished'] = 'false'
  const made = imageCard(
    'https://p3-flow-imagex-sign.byteimg.com/tos/rc_gen_image/p' + i + '.jpeg~tplv-a9rns2rl98-cthumb.png',
    'https://p3-flow-imagex-sign.byteimg.com/tos/rc_gen_image/p' + i + '.jpeg~tplv-a9rns2rl98-cgen_lwm.png',
  )
  item.appendChild(made.card)
  batch.appendChild(item)
  cells.push(item)
}
cells[0].attrs['data-finished'] = 'true'
state = live()
assert.strictEqual(state.done, false, '四张里只有一张 data-finished 不能下载')
assert.strictEqual(state.images.length, 4, '未完成时也要看见全部原图，不能只留 1 张')
for (const item of cells) item.attrs['data-finished'] = 'true'
state = live()
assert.strictEqual(state.done, true, '四张 data-finished 之后才算完成')
assert.strictEqual(state.images.length, 4)
for (const url of urls(state)) {
  assert.ok(url.includes('rc_gen_image') && url.includes('cgen_lwm') && !url.includes('cthumb'), url)
}

const raw0 = 'https://p6-flow-imagex-sign.byteimg.com/tos/rc_gen_image/p0.jpeg~tplv-a9rns2rl98-image_raw.png?signature=raw0'
const raw1 = 'https://p6-flow-imagex-sign.byteimg.com/tos/rc_gen_image/p1.jpeg~tplv-a9rns2rl98-image_raw.png?signature=raw1'
context.rawPayload = JSON.stringify({ creations: [
  { image: { image_ori: { url: urls(state)[1] }, image_ori_raw: { url: raw1 } } },
  { image: { image_ori: { url: urls(state)[0] }, image_ori_raw: { url: raw0 } } },
] })
vm.runInContext('JSON.parse(rawPayload)', context)
state = live()
assert.strictEqual(state.images[0].rawUrl, raw0, '必须按图片关联原图，而不是按响应顺序')
assert.strictEqual(state.images[1].rawUrl, raw1)
assert.strictEqual(state.images[2].rawUrl, '', '没有对应原图时不能套用其他图片')
context.__tulaiMarkTask()
const sameImage = reply([{ src: urls(state)[0] }])
sameImage.attrs['data-finished'] = 'true'
body.appendChild(sameImage)
assert.strictEqual(live().images[0].rawUrl, '', '新任务不能沿用上次的原图映射')

const button = el('button')
button.innerText = '新对话'
body.appendChild(button)
assert.strictEqual(context.__tulaiFreshChat(), 'url')
assert.strictEqual(button.clicked, 0, '不能点新对话，那会再开一个标签并把窗口拉到前面')
assert.deepStrictEqual(assigned, ['https://www.doubao.com/chat/'])

location.href = 'https://www.doubao.com/chat/'
assert.strictEqual(context.__tulaiFreshChat(), 'reload', '地址是 /chat/ 但旧回复还在，同一标签重新打开')
assert.strictEqual(button.clicked, 0)
assert.strictEqual(location.reloads, 1)

body.childNodes = []
const box = el('textarea')
box.value = '雪山下的小木屋，油画风格'
body.appendChild(box)
assert.strictEqual(context.__tulaiChatReady().ready, false, '输入框里还有草稿不能打字')
assert.strictEqual(context.__tulaiFreshChat(), 'reload', '草稿还在且没有新对话按钮时要重新打开空白页')

box.value = ''
let ready = context.__tulaiChatReady()
assert.strictEqual(ready.ready, true)
assert.strictEqual(ready.id, '')
assert.strictEqual(ready.chars, 0)
const node = ready.node
ready = context.__tulaiChatReady()
assert.strictEqual(ready.node, node, '输入框没被换掉时节点要稳定')
assert.strictEqual(context.__tulaiFreshChat(), 'ready', '空白新对话不要再点')

location.href = 'https://www.doubao.com/chat/still-old'
ready = context.__tulaiChatReady()
assert.strictEqual(ready.ready, false)
assert.strictEqual(ready.id, 'still-old', '旧对话 id 还在就不能当成新对话已经准备好')
assert.ok(String(ready.why).includes('url'), '没准备好要写明是地址还挂着旧对话: ' + ready.why)

context.__tulaiPageHost = 'www.qianwen.com'
location.hostname = 'www.qianwen.com'
location.href = 'https://www.qianwen.com/chat/5e6b3a5d14dd4f25996b2abb4203c942'
const beforeAssign = assigned.length
const qwenShell = context.__tulaiChatReady()
assert.strictEqual(qwenShell.ready, true, '千问地址挂着对话但没有问答卡，就是空白首页: ' + JSON.stringify(qwenShell))
assert.strictEqual(qwenShell.why, '')
assert.strictEqual(qwenShell.cards, 0)
assert.strictEqual(context.__tulaiFreshChat(), 'ready')
assert.strictEqual(assigned.length, beforeAssign, '空白首页不能再导航')

const pair = el('div')
pair.attrs.class = 'chat-answers-card-wrap'
pair.setAttribute('data-chat-answers-wrap', '9d6za8GJXYrgCGrzLZb49-Jt_cRKc9nn')
body.appendChild(pair)
const blocked = context.__tulaiChatReady()
assert.strictEqual(blocked.ready, false)
assert.ok(String(blocked.why).includes('cards'), blocked.why)
assert.strictEqual(context.__tulaiFreshChat(), 'url')
assert.strictEqual(assigned[assigned.length - 1], 'https://www.qianwen.com/')

location.href = 'https://www.qianwen.com/chat/78241e13b27e48a2868f7133437ca28f'
context.__tulaiQwenURL = '78241e13b27e48a2868f7133437ca28f'
context.__tulaiQwenChat = ''
let shot = context.__tulaiLiveImages()
assert.notStrictEqual(shot.reason, 'off-chat', '还在这条对话上就不能当成离开了')
context.__tulaiQwenURL = 'ffffffffffffffffffffffffffffffff'
shot = context.__tulaiLiveImages()
assert.strictEqual(shot.reason, 'off-chat')
assert.strictEqual(shot.replies, 0)
assert.strictEqual(shot.images.length, 0)

// 同一标签的第二句。上一轮的完成卡还在，绑定也还指着它。
body.childNodes = []
location.href = 'https://www.qianwen.com/chat/78241e13b27e48a2868f7133437ca28f'
function qwenTurn(wrap, prompt, src, status) {
  const question = el('div')
  question.attrs.class = 'chat-question-card-wrap'
  question.setAttribute('data-chat-question-wrap', wrap)
  question.innerText = prompt
  const answer = el('div')
  answer.attrs.class = 'chat-answers-card-wrap'
  answer.setAttribute('data-chat-answers-wrap', wrap)
  const card = el('div')
  card.setAttribute('data-qianwen-card', 'ai_generate_image_list')
  card.setAttribute('data-exposure-extra', JSON.stringify({ card_status: status }))
  const script = el('script')
  script.setAttribute('data-used-by', 'hydrate')
  script.textContent = JSON.stringify({ data: { originalData: { content: { image_num: 1 } } } })
  const img = el('img')
  img.src = src
  img.setAttribute('data-image-resource-id', wrap)
  card.appendChild(script)
  card.appendChild(img)
  answer.appendChild(card)
  body.appendChild(question)
  body.appendChild(answer)
  return answer
}
qwenTurn('9d6za8GJXYrgCGrzLZb49-Jt_cRKc9nn', '画一只橘猫坐在窗台上，水彩风格', 'https://workspace-zb-cdn.qianwen.com/o/cat.png', 'complete')
context.__tulaiQwenURL = '78241e13b27e48a2868f7133437ca28f'
context.__tulaiQwenChat = '9d6za8GJXYrgCGrzLZb49-Jt_cRKc9nn'
context.__tulaiMarkTask()
shot = context.__tulaiLiveImages()
assert.strictEqual(shot.done, false, '第二句还没出现时不能收下上一轮的橘猫: ' + JSON.stringify(shot))
assert.ok(!urls(shot).some((url) => url.includes('cat.png')), JSON.stringify(shot))
qwenTurn('cabin-wrap', '雪山下的小木屋，油画风格', 'https://workspace-zb-cdn.qianwen.com/o/cabin.png', 'complete')
shot = context.__tulaiLiveImages()
assert.strictEqual(shot.done, true, JSON.stringify(shot))
assert.deepStrictEqual(urls(shot), ['https://workspace-zb-cdn.qianwen.com/o/cabin.png'])
context.__tulaiQwenChat = 'cabin-wrap'
shot = context.__tulaiLiveImages()
assert.deepStrictEqual(urls(shot), ['https://workspace-zb-cdn.qianwen.com/o/cabin.png'])

// 指纹时钟可把相邻任务压到同一毫秒；任务边界也必须承受时钟回退。
body.childNodes = []
vm.runInContext('Date.now = () => 1000', context)
context.__tulaiMarkTask()
const repeatedURL = 'https://cdn.example/repeated-result.png'
context.__tulaiAddResult(repeatedURL, 'net')
context.__tulaiMarkTask()
assert.strictEqual(context.__tulaiResultsSince().length, 0, '相同时间戳不能把上一轮结果带进新任务')
context.__tulaiAddResult(repeatedURL, 'net')
context.__tulaiAddResult(repeatedURL, 'net')
assert.strictEqual(context.__tulaiResultsSince().length, 1, '同一 URL 应按任务去重')
vm.runInContext('Date.now = () => 900', context)
context.__tulaiAddResult('https://cdn.example/after-clock-change.png', 'net')
assert.strictEqual(context.__tulaiResultsSince().length, 2, '时钟回退不能丢掉本轮结果')

// 豆包可见输入框旁的 invisible ProseMirror 克隆体不应被 __tulaiChatReady 选中
body.childNodes = []
location.hostname = 'www.doubao.com'
location.href = 'https://www.doubao.com/chat/'
const visibleBox = el('div')
visibleBox.setAttribute('contenteditable', 'true')
visibleBox.setAttribute('data-testid', 'chat_input_input')
visibleBox.getBoundingClientRect = () => ({ width: 320, height: 48 })
const invisibleWrap = el('div')
invisibleWrap.className = 'pointer-events-none invisible'
const ghostBox = el('div')
ghostBox.setAttribute('contenteditable', 'true')
ghostBox.setAttribute('data-testid', 'chat_input_input')
ghostBox.innerText = '幽灵残留草稿'
ghostBox.getBoundingClientRect = () => ({ width: 320, height: 48 })
invisibleWrap.appendChild(ghostBox)
body.appendChild(visibleBox)
body.appendChild(invisibleWrap)
const readyWithGhost = context.__tulaiChatReady()
assert.strictEqual(readyWithGhost.ready, true, 'invisible 克隆输入框里的内容不应阻塞新对话就绪: ' + JSON.stringify(readyWithGhost))
assert.strictEqual(readyWithGhost.chars, 0)

// 豆包服务端返回「出了点问题，请稍后重试。」且已完成流式输出时，应立即识别为 error-reply 触发换新对话重试
body.childNodes = []
context.__tulaiPageHost = 'www.doubao.com'
location.hostname = 'www.doubao.com'
location.href = 'https://www.doubao.com/chat/12345'
context.__tulaiMarkTask()
const errReply = el('div')
errReply.setAttribute('data-testid', 'receive_message')
errReply.innerText = '出了点问题，请稍后重试。'
const errText = el('div')
errText.setAttribute('data-testid', 'message_text_content')
errText.setAttribute('data-streaming', 'false')
errText.innerText = '出了点问题，请稍后重试。'
errReply.appendChild(errText)
body.appendChild(errReply)
const doubaoErrShot = context.__tulaiLiveImages()
assert.strictEqual(doubaoErrShot.reason, 'error-reply', '豆包纯文字报错回复应识别为 error-reply: ' + JSON.stringify(doubaoErrShot))
assert.strictEqual(doubaoErrShot.fault, '出了点问题，请稍后重试。')

// 豆包额度提示回复优先于“请稍后重试”，不走临时报错恢复。
errReply.innerText = '今日免费额度已用完，请稍后重试。'
errText.innerText = errReply.innerText
const doubaoQuotaShot = context.__tulaiLiveImages()
assert.strictEqual(doubaoQuotaShot.reason, 'quota-reply', '额度话术不应被 doubaoFault 拦截: ' + JSON.stringify(doubaoQuotaShot))

// 豆包自由生图（未启用 doubaoTurn）多图网格中未就绪的 lazy 卡片也必须主动切 eager 并滚入视口
body.childNodes = []
context.__tulaiMarkTask()
const multiReply = el('div')
multiReply.setAttribute('data-testid', 'receive_message')
const scrolledSlots = []
for (let i = 0; i < 4; i++) {
  const slot = el('div')
  slot.setAttribute('class', 'image-box-grid-item')
  slot.setAttribute('data-finished', i < 2 ? 'true' : 'false')
  slot.scrollIntoView = () => { scrolledSlots.push(i) }
  const im = el('img')
  im.setAttribute('loading', 'lazy')
  im.loading = 'lazy'
  if (i < 2) {
    im.src = 'https://p3-flow-imagex-sign.byteimg.com/tos-cn-i-a9rns2rl98/rc_gen_image/ready' + i + '.png'
    im.naturalWidth = 2048
    im.naturalHeight = 2048
  } else {
    im.src = 'data:image/svg+xml;utf8,<svg></svg>'
    im.naturalWidth = 0
    im.naturalHeight = 0
  }
  slot.appendChild(im)
  multiReply.appendChild(slot)
}
body.appendChild(multiReply)
const multiShot = context.__tulaiLiveImages()
assert.strictEqual(multiShot.done, false, '4 格仅完成 2 格时不得提前结束')
assert.strictEqual(multiReply.childNodes[2].childNodes[0].getAttribute('loading'), 'eager', '未就绪第 3 格 lazy 图必须被切成 eager')
assert.strictEqual(multiReply.childNodes[3].childNodes[0].getAttribute('loading'), 'eager', '未就绪第 4 格 lazy 图必须被切成 eager')
assert.deepStrictEqual(scrolledSlots, [2], '应将首个未就绪图格滚入视口促发渲染')

// 豆包服务端静默降级为纯文本（无图格、流已结束）：应识别为 text-only，并标记 cannotDraw / hasCode。
body.childNodes = []
context.__tulaiPageHost = 'www.doubao.com'
location.hostname = 'www.doubao.com'
location.href = 'https://www.doubao.com/chat/67890'
const oldTextReply = el('div')
oldTextReply.setAttribute('data-testid', 'receive_message')
oldTextReply.setAttribute('data-finished', 'true')
oldTextReply.innerText = '历史纯文本回复，不能在下一轮刚发送时误判为本轮降级。'
body.appendChild(oldTextReply)
context.__tulaiMarkTask()
const baselineOnlyShot = context.__tulaiLiveImages()
assert.strictEqual(baselineOnlyShot.reason, 'no-new-image', '发送前的旧纯文本回复不得触发 text-only 早停: ' + JSON.stringify(baselineOnlyShot))

const cannotDrawReply = el('div')
cannotDrawReply.setAttribute('data-testid', 'receive_message')
cannotDrawReply.innerText = '很抱歉，我目前没办法直接生成、重绘输出图片哦。你可以把下面这段提示词复制到支持文生图的绘图工具里使用。'
const cannotDrawText = el('div')
cannotDrawText.setAttribute('data-testid', 'message_text_content')
cannotDrawText.setAttribute('data-streaming', 'false')
cannotDrawText.innerText = cannotDrawReply.innerText
cannotDrawReply.appendChild(cannotDrawText)
body.appendChild(cannotDrawReply)
const textOnlyShot = context.__tulaiLiveImages()
assert.strictEqual(textOnlyShot.reason, 'text-only', '豆包纯文本无图回复应识别为 text-only: ' + JSON.stringify(textOnlyShot))
assert.strictEqual(textOnlyShot.cannotDraw, true, '明确声明无法生成图片应标记 cannotDraw')

// 代码块（HTML/SVG）无图回复应标记 hasCode 并触发 text-only
body.childNodes = []
context.__tulaiMarkTask()
const codeReply = el('div')
codeReply.setAttribute('data-testid', 'receive_message')
codeReply.setAttribute('data-finished', 'true')
const pre = el('pre')
pre.innerText = '<svg viewBox="0 0 100 100"></svg>'
codeReply.appendChild(pre)
body.appendChild(codeReply)
const codeShot = context.__tulaiLiveImages()
assert.strictEqual(codeShot.reason, 'text-only')
assert.strictEqual(codeShot.hasCode, true)

// SSE 响应体里直接出现 flow.agent.shell 时，流结束后应直接上报 degraded-reply（即使回复带拒绝措辞）
;(async () => {
  body.childNodes = []
  let sseText = ''
  context.fetch = null
  // 重新使用被 hook.js Proxy 包装前的底层行为不可直接改 origFetch，直接验证 __tulaiDoubaoRoute 状态复位与 SSE 解析
  // 通过在独立上下文里加载 hook.js 验证 fetch SSE 截获 flow.agent.shell 与 flow.agent.creation。
  const sseCtx = vm.createContext({
    location: { hostname: 'www.doubao.com', href: 'https://www.doubao.com/chat/99999' },
    URL,
    setTimeout,
    clearTimeout,
    XMLHttpRequest: class { open() {} send() {} addEventListener() {} },
    MutationObserver: class { observe() {} },
    document: {
      readyState: 'complete',
      body,
      images: [],
      addEventListener() {},
      querySelectorAll: sel => body.querySelectorAll(sel),
      querySelector: sel => body.querySelector(sel),
    },
    fetch: async () => ({
      headers: { get: () => 'text/event-stream' },
      bodyUsed: false,
      clone() { return { text: async () => sseText } },
    }),
  })
  sseCtx.window = sseCtx
  sseCtx.globalThis = sseCtx
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'hook.js'), 'utf8'), sseCtx)

  sseCtx.__tulaiMarkTask()
  sseText = 'event: STREAM_CHUNK\ndata: {"ext":{"bot_state":"{\\"agent_psm\\":\\"flow.agent.shell\\",\\"agent_name\\":\\"豆包\\"}"}}\n'
  await sseCtx.fetch('https://www.doubao.com/samantha/chat/completion')
  await new Promise(r => setImmediate(r))
  body.childNodes = []
  const shellReply = el('div')
  shellReply.setAttribute('data-testid', 'receive_message')
  shellReply.setAttribute('data-finished', 'true')
  shellReply.innerText = '抱歉，我无法为您生成图片，请使用绘图工具。'
  body.appendChild(shellReply)
  const degradedShot = sseCtx.__tulaiLiveImages()
  assert.strictEqual(degradedShot.reason, 'degraded-reply', 'SSE 确认 flow.agent.shell 后应直接返回 degraded-reply: ' + JSON.stringify(degradedShot))
  assert.strictEqual(degradedShot.routePsm, 'flow.agent.shell')

  sseCtx.__tulaiMarkTask()
  sseText = 'event: STREAM_CHUNK\ndata: {"ext":{"bot_state":"{\\"agent_psm\\":\\"flow.agent.creation\\"}","use_creation":"1"}}\n'
  await sseCtx.fetch('https://www.doubao.com/samantha/chat/completion')
  await new Promise(r => setImmediate(r))
  const normalShot = sseCtx.__tulaiLiveImages()
  assert.notStrictEqual(normalShot.reason, 'degraded-reply', 'flow.agent.creation 不得误判为 degraded-reply')

  body.childNodes = []
  sseCtx.__tulaiMarkTask()
  sseCtx.__tulaiWashPage = {
    mark: () => ({}),
    revealResults() {},
    newAssistants: () => body.childNodes,
  }
  assert.ok(sseCtx.__tulaiMarkDoubaoTurn('本批'))
  const current = reply([{ src: 'https://p3.byteimg.com/rc_gen_image/current.png' }], { action: '复制' })
  current.setAttribute('data-finished', 'true')
  body.appendChild(current)
  const live = () => sseCtx.__tulaiLiveImages()
  assert.strictEqual(live().done, true)
  assert.strictEqual(live().pending, false)
  current.setAttribute('data-streaming', 'true')
  assert.strictEqual(live().pending, true, '有操作栏但回复仍在流式更新')
  current.setAttribute('data-streaming', 'false')
  body.appendChild(reply([]))
  assert.strictEqual(live().pending, true, '另一条回复还没完成')
  body.childNodes.pop()
  delete current.attrs['data-finished']
  const placeholder = current.appendChild(el('div'))
  placeholder.setAttribute('data-testid', 'mdbox_image')
  assert.strictEqual(live().pending, true, '有复制按钮但还存在空图格时不能收图')
  current.childNodes.pop()
  const history = sseCtx.fetch('/chat/99999')
  assert.strictEqual(live().pending, false, '读取会话本身不影响少图计时')
  vm.runInContext(fs.readFileSync(path.join(__dirname, '../../../extension/doubao/source_map.js'), 'utf8'), sseCtx)
  const attachments = [1, 2].map(i => ({ image: { name: i + '.png', uri: 'src/' + i } }))
  const send = url => sseCtx.fetch(url, { method: 'POST', body: JSON.stringify({ messages: [{ attachments }] }) })
  await send('https://other.example/chat/completion')
  assert.strictEqual(sseCtx.__tulaiDoubaoTurn.sentAttachments, undefined)
  const outputs = [2, 1].map(i => ({ image: {
    image_ori_raw: { url: 'https://p3.byteimg.com/path/' + i }, gen_params: { img_uris: ['src/' + i] },
  } }))
  sseText = 'event: STREAM_CHUNK\ndata: ' + JSON.stringify({ event_data: JSON.stringify({ creations: outputs }) }) + '\n'
  const completion = send('/samantha/chat/completion')
  assert.strictEqual(live().pending, true, '当前生成请求还未结束')
  await Promise.all([history, completion])
  await new Promise(r => setImmediate(r))
  assert.strictEqual(live().pending, false, '流结束后允许进入少图核对')
  const turn = sseCtx.__tulaiDoubaoTurn
  const mapped = sseCtx.TULAIDoubaoSourceMap.resolveFromSSE({ attachments: turn.sentAttachments, creations: turn.creations },
    ['1.png', '2.png'], outputs.map(item => item.image.image_ori_raw))
  assert.deepStrictEqual(Array.from(mapped.indices), [2, 1])
  sseText = 'data: ' + JSON.stringify({creations: outputs.slice(0, 1)}) + '\n'
  await send('https://other.example/chat/completion')
  await new Promise(r => setImmediate(r))
  assert.strictEqual(turn.creations.length, 2, '其他站点的响应不能覆盖本次提交结果')
  await send('/samantha/chat/completion')
  assert.strictEqual(turn.sentAttachments, null, '同一轮出现第二次提交时不混用两次请求')
  sseCtx.__tulaiMarkTask()
  sseCtx.__tulaiMarkDoubaoTurn('下一批')
  assert.strictEqual(sseCtx.__tulaiDoubaoTurn.sentAttachments, undefined)
  assert.strictEqual(sseCtx.__tulaiDoubaoTurn.creations, undefined)
})().catch(err => {
  console.error(err)
  process.exit(1)
})

console.log('hook live images ok')
