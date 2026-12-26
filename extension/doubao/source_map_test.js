const assert = require('assert')
const fs = require('fs')
const path = require('path')
const vm = require('vm')

vm.runInThisContext(fs.readFileSync(path.join(__dirname, 'source_map.js'), 'utf8'))

const names = ['01-a.png', '02-b.png', '03-c.png']
const raw = i => `https://p3.byteimg.com/tos-images/output-${i}~tplv-raw.png?sig=private`
const preview = i => `https://p6.byteimg.com/tos-images/output-${i}~tplv-preview.png?sig=other`
const input = (name, uri) => ({ image: { name, uri } })
const output = (i, uris) => ({ image: { image_ori_raw: { url: raw(i) }, gen_params: { img_uri: uris[0], img_uris: uris } } })
const state = (attachments, creations) => ({ loaderData: { page: { messageList: { message_list: [
  { index: '3', content_block: [{ content: { creation_block: { creations } } }] },
  { index: '1', content_block: [{ content: { attachment_block: { attachments } } }] },
] } } } })
const attachments = names.map((name, i) => input(name, `tos-input/${i + 1}`))
const creations = names.map((_, i) => output(i + 1, [`tos-input/${i + 1}`]))
const images = [3, 1, 2].map(i => ({ url: preview(i), rawUrl: raw(i) }))

assert.deepStrictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations), names, images), [3, 1, 2], '返回顺序变化时按参考 URI 关联')
assert.deepStrictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations), names, images.map(x => ({ url: x.url }))), [3, 1, 2], '没有原图地址时用预览路径匹配')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations.slice(0, 2)), names, images), null, '缺少元数据不能猜测')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, [creations[0], output(2, ['tos-input/1']), creations[2]]), names, images), null, '两个结果引用同一源图不能猜测')
assert.strictEqual(TULAIDoubaoSourceMap.match(state([attachments[0], input(names[1], 'tos-input/1'), attachments[2]], creations), names, images), null, '相同 URI 的源图不能按顺序猜测')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, [creations[0], output(2, ['tos-input/1', 'tos-input/2']), creations[2]]), names, images), null, '多个参考图不能当作唯一关联')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations.concat(output(2, ['tos-input/3']))), names, images), null, '同一结果存在冲突的来源时不能猜测')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations.concat(output(2, ['tos-input/1', 'tos-input/2']))), names, images), null, '同一结果存在模糊来源时不能忽略')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations), names, [images[0], images[0], images[2]]), null, '重复结果地址不能猜测')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations), [names[0], names[0], names[2]], images), null, '重复附件名不能猜测')
const stale = state(attachments, creations)
stale.loaderData.page.messageList.message_list.unshift({ index: '4', content_block: [{ content: { attachment_block: { attachments: names.map((name, i) => input(name, `new-input/${i}`)) } } }] })
assert.strictEqual(TULAIDoubaoSourceMap.match(stale, names, images), null, '不能用旧消息的同名附件匹配新任务')
const unknownOrder = state(attachments, creations)
delete unknownOrder.loaderData.page.messageList.message_list[1].index
assert.strictEqual(TULAIDoubaoSourceMap.match(unknownOrder, names, images), null, '不能确定消息先后时不能猜测')

assert.deepStrictEqual(TULAIDoubaoSourceMap.match(state(attachments, creations), names, images.slice(0, 2)), [3, 1], '少返回结果时仍应准确关联已生成的图')
assert.strictEqual(TULAIDoubaoSourceMap.match(state(attachments, [creations[0], output(2, ['tos-input/1']), creations[2]]), names, [{ url: preview(1), rawUrl: raw(1) }]), null, '少返回结果时同源冲突仍不能猜测')

const resolved = TULAIDoubaoSourceMap.resolve(state(attachments, creations), names, images.slice(0, 2))
assert.ok(resolved && resolved.images.length === 3, 'resolve 应从会话状态补全屏外漏采的生成图')
assert.deepStrictEqual(resolved.indices, [3, 1, 2], 'resolve 补全后应返回完整源图索引')

// 10 张附件，页面只显示 8 张。先核对当前回合，绝不按图卡顺序改名。
{
  const batch = Array.from({ length: 10 }, (_, i) => 'batch-' + (i + 1) + '.png')
  const uploads = batch.map((name, i) => input(name, 'src/' + (i + 1)))
  const order = [10, 2, 7, 8, 5, 1, 4, 3]
  const visible = order.map(i => ({ url: preview(i) }))
  const outputs = order.map(i => output(i, ['src/' + i]))
  const resolve = items => TULAIDoubaoSourceMap.resolve(state(uploads, items), batch, visible)
  const short = resolve(outputs)
  assert.deepStrictEqual(short.indices, order)
  assert.ok(!short.review)
  assert.deepStrictEqual(resolve(outputs.concat(output(9, ['src/9']), output(6, ['src/6']))).indices, order.concat(9, 6))
  const unfinished = state(uploads, outputs)
  const assistant = unfinished.loaderData.page.messageList.message_list[0]
  const diagnostic = {}
  assistant.ext = { is_finish: '0' }
  assert.ok(TULAIDoubaoSourceMap.resolve(unfinished, batch, visible, diagnostic).review)
  assert.strictEqual(diagnostic.reason, 'pending', '会话明确标记未完成时必须继续等待')
  assistant.ext.is_finish = '1'
  assistant.content_block[0].is_finish = false
  assert.ok(TULAIDoubaoSourceMap.resolve(unfinished, batch, visible, diagnostic).review)
  assert.strictEqual(diagnostic.reason, 'pending', '生成块仍在更新时不能补跑')

  const mixed = resolve(outputs.slice(0, 7).concat(output(3, ['src/4'])))
  assert.deepStrictEqual(mixed.indices, [10, 2, 7, 8, 5, 1, 0, 0], '同源冲突的两张均不命名，保留其余已核对的结果')
  assert.strictEqual(mixed.review, true, '有歧义时不得判定有哪几张源图没生成')
  assert.deepStrictEqual(mixed.images.map(x => x.url), visible.map(x => x.url))
  const missing = resolve(outputs.slice(0, 7))
  assert.deepStrictEqual(missing.indices, [10, 2, 7, 8, 5, 1, 4, 0])
  assert.strictEqual(missing.review, true)
  assert.strictEqual(resolve(outputs.concat(output(11, ['src/6', 'src/9']))).review, true, '屏外还有多源结果，不能按少图补跑')
  const split = state(uploads, outputs)
  split.loaderData.page.messageList.message_list[1].content_block = [uploads.slice(0, 5), uploads.slice(5)].map(group => ({
    content: { attachment_block: { attachments: group } },
  }))
  assert.deepStrictEqual(TULAIDoubaoSourceMap.resolve(split, batch, visible).indices, order, '同一条消息的分组附件可以一起核对')
  const contradictory = output(3, ['src/3'])
  contradictory.image.gen_params.img_uri = 'src/4'
  assert.deepStrictEqual(resolve(outputs.slice(0, 7).concat(contradictory)).indices, [10, 2, 7, 8, 5, 1, 0, 0])
  const unknown = output(11, ['src/4'])
  delete unknown.image.image_ori_raw
  assert.strictEqual(resolve(outputs.concat(unknown)).indices[6], 0, '没有地址的同源生成项也会阻止误配')
  const wrongRaw = [{ ...visible[0], rawUrl: raw(2) }, ...visible.slice(1)]
  assert.strictEqual(TULAIDoubaoSourceMap.resolve(state(uploads, outputs), batch, wrongRaw), null, '预览与原图地址不一致时不能核对')
  const nextTurn = state(uploads, outputs)
  nextTurn.loaderData.page.messageList.message_list.push({ index: '4', user_type: 1, content_block: [] })
  assert.strictEqual(TULAIDoubaoSourceMap.resolve(nextTurn, batch, visible), null, '后续无附件用户消息也会结束原回合')
  const repeated = state(uploads, outputs)
  assert.strictEqual(TULAIDoubaoSourceMap.resolve({ a: repeated, b: state(uploads, outputs) }, batch, visible), null, '多个候选回合不得混配')
}

// 豆包有时把同一次发送拆成相邻的附件、正文两条用户消息，列表倒序返回。
{
  const map = TULAIDoubaoSourceMap
  const base = { user_type: 1, sender: 'sender', conversation_id: 'chat', section_id: 'section',
    ext: { group: '1234567890', inner_log_id: 'request' } }
  const [reply, upload] = state([...attachments].reverse(), creations).loaderData.page.messageList.message_list
  const files = { ...base, ...upload }
  const text = { ...base, index: '2', content_block: [{ content: { text_block: { text: names.join('\n') } } }] }
  const turn = { message_list: [{ ...reply, index: '4', user_type: 2 }, text, files] }
  const diagnostic = {}
  assert.deepStrictEqual(map.resolve(turn, names, images, diagnostic)?.indices, [3, 1, 2])
  assert.deepStrictEqual(diagnostic.batch, { lists: 1, matches: 1, sent: 0, count: 3, named: 3, uris: 3 })
  assert.deepStrictEqual(map.recover(turn, names)?.indices, [1, 2, 3])
  assert.ok(map.inspectRoute(turn, names)?.hasCreations)
  assert.deepStrictEqual(map.match({ message_list: [files, text, reply] }, names, images), [3, 1, 2])
  const check = (fileMessage, prompt = text, sent) =>
    map.resolve({ message_list: [reply, prompt, fileMessage] }, names, images, {}, sent)
  for (const change of [
    { ext: {} }, { ext: { ...base.ext, group: 'other' } }, { ext: { ...base.ext, inner_log_id: 'other' } },
    { sender: 'other' }, { section_id: 'other' }, { conversation_id: 'other' }, { user_type: 2 },
    { index: '0' }, { index: '2' }, { index: 'unknown' },
  ]) assert.strictEqual(check({ ...files, ...change }), null, '不能拼接其他回合或顺序不明的附件')
  assert.strictEqual(check(files, { ...text, content_block: [] }), null, '正文必须点名本批所有附件')
  assert.strictEqual(map.match({ message_list: [...turn.message_list, { ...files, index: '0' }] }, names, images), null)
  const sent = attachments.map(a => a.image)
  assert.strictEqual(check(files, text, [{ ...sent[0], uri: 'different' }, ...sent.slice(1)]), null,
    '同组附件与提交证据冲突时不能退回到仅凭正文匹配')
}

// 会话页可能丢掉附件名；只允许使用本次实际提交的名称和 URI，不能按位置推断。
{
  const map = TULAIDoubaoSourceMap
  const sent = map.submittedAttachments(JSON.stringify({ messages: [{ content_block: [
    { content: { attachment_block: { attachments: [...attachments].reverse() } } },
  ] }] }))
  const unnamed = attachments.map(a => input('', a.image.uri))
  const diagnostic = {}
  const check = (entries, proof = sent) => map.resolve(state(entries, creations), names, images, diagnostic, proof)
  assert.strictEqual(check(unnamed, null), null)
  assert.deepStrictEqual(diagnostic.batch, { lists: 1, matches: 0, sent: 0, count: 3, named: 0, uris: 3 })
  const outer = attachments.map(({image}) => ({name: image.name, image: {uri: image.uri}}))
  assert.deepStrictEqual(check(outer, null).indices, [3, 1, 2])
  assert.strictEqual(check([{...attachments[0], name: names[1]}, ...attachments.slice(1)], null), null)
  const zero = state(attachments, creations)
  zero.loaderData.page.messageList.message_list[1].index = 0
  assert.deepStrictEqual(map.resolve(zero, names, images).indices, [3, 1, 2])
  assert.deepStrictEqual(check(unnamed).indices, [3, 1, 2])
  assert.deepStrictEqual(check([unnamed[1], unnamed[2], unnamed[0]]).indices, [3, 1, 2])
  assert.strictEqual(check([input(names[2], 'tos-input/1'), ...unnamed.slice(1)]), null)
  assert.strictEqual(check([input('', 'old/1'), ...unnamed.slice(1)]), null)
  assert.strictEqual(check(unnamed, sent.slice(1)), null)
  assert.strictEqual(check(unnamed, [sent[0], sent[0], sent[2]]), null)
  assert.strictEqual(check(attachments, [sent[0], { name: names[1], uri: 'other' }, sent[2]]), null)
  assert.strictEqual(check([]), null, '没有本轮附件或提示词，不能用旧对话中的图')
  const stripped = state([], creations)
  const user = stripped.loaderData.page.messageList.message_list[1]
  user.user_type = 1
  user.content_block = [{ content: { text_block: { text: names.join('\n') } } }]
  assert.deepStrictEqual(map.resolve(stripped, names, images, diagnostic, sent).indices, [3, 1, 2])
  user.content_block[0].content.text_block.text = names.slice(1).join(' ')
  assert.strictEqual(map.resolve(stripped, names, images, diagnostic, sent), null)
  assert.strictEqual(map.submittedAttachments('bad json'), null)
  assert.strictEqual(map.submittedAttachments(JSON.stringify({messages:[{attachments},{attachments}]})), null)
}

const recovered = TULAIDoubaoSourceMap.recover(state(attachments, [creations[2], creations[0], creations[1]]), names)
assert.deepStrictEqual(recovered.indices, [1, 2, 3], '没有图卡时以会话附件名和引用 URI 恢复')
assert.deepStrictEqual(recovered.images.map(item => item.rawUrl), [raw(1), raw(2), raw(3)])
const recoverPartial = TULAIDoubaoSourceMap.recover(state(attachments, [creations[0], output(2, ['tos-input/1']), creations[2]]), names)
assert.deepStrictEqual(recoverPartial.indices, [3], '冲突的源图不能妨碍其他唯一关联')
assert.strictEqual(TULAIDoubaoSourceMap.recover(stale, names), null, '不能从后续附件消息之前恢复')
assert.strictEqual(TULAIDoubaoSourceMap.recover(unknownOrder, names), null, '不能恢复无法确定先后的批次')
assert.strictEqual(TULAIDoubaoSourceMap.recover(state([attachments[0], input(names[0], 'tos-input/2'), attachments[2]], creations), names), null, '重复附件名不能当成完整批次')
assert.strictEqual(TULAIDoubaoSourceMap.recover({ first: state(attachments, creations), second: state(attachments, creations) }, names), null, '多个消息列表命中时不能选其中一个')
const unsafeURL = output(1, ['tos-input/1'])
unsafeURL.image.image_ori_raw.url = 'https://other.example/output-1.png'
unsafeURL.image.image_ori = { url: preview(1) }
const safe = TULAIDoubaoSourceMap.recover(state(attachments, [unsafeURL]), names)
assert.deepStrictEqual(safe.images, [{ url: preview(1), rawUrl: undefined }], '仅返回已核对的图片域名')

const reusedState = {
  loaderData: {
    page: {
      messageList: {
        message_list: [
          { index: '1', content_block: [{ content: { attachment_block: { attachments } } }] },
          { index: '2', content_block: [{ content: { creation_block: { creations: [output(9, ['tos-input/1'])] } } }] },
          { index: '4', content_block: [{ content: { attachment_block: { attachments } } }] },
          { index: '5', content_block: [{ content: { creation_block: { creations: [output(10, ['tos-input/1']), output(11, ['tos-input/2']), output(12, ['tos-input/3'])] } } }] },
        ],
      },
    },
  },
}
assert.deepStrictEqual(
  TULAIDoubaoSourceMap.match(reusedState, names, [
    { url: preview(10), rawUrl: raw(10) },
    { url: preview(11), rawUrl: raw(11) },
    { url: preview(12), rawUrl: raw(12) },
  ]),
  [1, 2, 3],
  '复用会话中前几轮的源图 URI 不应误判为本轮冲突'
)

// SSE 结构化流直连映射：完整匹配、乱序匹配、以及缺失/歧义严格拒绝。
{
  const sseState = {
    attachments: names.map((name, i) => ({ name, uri: `tos-input/${i + 1}` })),
    creations: [3, 1, 2].map(i => ({
      key: `/tos-images/output-${i}`,
      url: preview(i),
      rawUrl: raw(i),
      imgUris: [`tos-input/${i}`],
      imgUri: `tos-input/${i}`,
    })),
  }
  const res = TULAIDoubaoSourceMap.resolveFromSSE(sseState, names, images)
  assert.ok(res && res.images.length === 3)
  assert.deepStrictEqual(res.indices, [3, 1, 2], 'SSE 完整映射应按参考 URI 正确关联')

  // DOM 仅见 2 张时 SSE 应补全屏外第 3 张并附带 rawUrl
  const sup = TULAIDoubaoSourceMap.resolveFromSSE(sseState, names, [{ url: preview(3) }, { url: preview(1) }])
  assert.ok(sup && sup.images.length === 3)
  assert.deepStrictEqual(sup.indices, [3, 1, 2])
  assert.strictEqual(sup.images[0].rawUrl, raw(3))

  const rec = TULAIDoubaoSourceMap.recoverFromSSE(sseState, names)
  assert.deepStrictEqual(rec.indices, [1, 2, 3])
  assert.deepStrictEqual(rec.images.map(x => x.rawUrl), [raw(1), raw(2), raw(3)])

  // 附件不完整或 URI 冲突必须返回 null，严禁猜测
  assert.strictEqual(TULAIDoubaoSourceMap.resolveFromSSE({ attachments: sseState.attachments.slice(0, 2), creations: sseState.creations }, names, images), null)
  const conflict = {
    attachments: sseState.attachments,
    creations: [
      sseState.creations[0],
      { key: '/tos-images/output-1', url: preview(1), rawUrl: raw(1), imgUris: ['tos-input/3'], imgUri: 'tos-input/3' },
      sseState.creations[2],
    ],
  }
  assert.strictEqual(TULAIDoubaoSourceMap.resolveFromSSE(conflict, names, images), null)
  assert.strictEqual(TULAIDoubaoSourceMap.resolveFromSSE(sseState, names, [{url: preview(1), rawUrl: raw(3)}]), null)
  assert.strictEqual(TULAIDoubaoSourceMap.streamCreations('data: {"gen_params":'), null)
  const wrong = structuredClone(creations)
  wrong[0].image.image_preview = {url: preview(2)}
  assert.strictEqual(TULAIDoubaoSourceMap.streamCreations('data: ' + JSON.stringify(wrong)), null)
  const repeated = { ...sseState, creations: [...sseState.creations, { ...sseState.creations[0], imgUri: 'tos-input/2' }] }
  assert.strictEqual(TULAIDoubaoSourceMap.resolveFromSSE(repeated, names, images), null)
}

// 服务端静默路由降级检测：区分 flow.agent.shell（纯文本代理）与 flow.agent.creation（生图代理）。
{
  const degradedBatch = {
    loaderData: {
      page: {
        messageList: {
          message_list: [
            { index: '1', user_type: 1, content_block: [{ content: { attachment_block: { attachments } } }] },
            {
              index: '2',
              user_type: 2,
              ext: {
                bot_state: JSON.stringify({ agent_id: '19457456070409730', agent_name: '豆包', agent_psm: 'flow.agent.shell' }),
                before_content_type: '1',
              },
              content_block: [{ content: { text_block: { text: '很抱歉，我目前没办法直接生成图片。' } } }],
            },
          ],
        },
      },
    },
  }
  const route = TULAIDoubaoSourceMap.inspectRoute(degradedBatch, names)
  assert.ok(route && route.degraded === true && route.agentPsm === 'flow.agent.shell', '多图洗图被路由至 flow.agent.shell 必须判定为降级')
  assert.ok(route.textPreview.includes('没办法直接生成图片'))

  const creationBatch = {
    loaderData: {
      page: {
        messageList: {
          message_list: [
            { index: '1', user_type: 1, content_block: [{ content: { attachment_block: { attachments } } }] },
            {
              index: '2',
              user_type: 2,
              ext: {
                bot_state: { agent_id: '747548995167490123', agent_name: 'Agent-Creation', agent_psm: 'flow.agent.creation' },
                intention: 'agent_creation',
                use_creation: '1',
              },
              content_block: [{ content: { creation_block: { creations } } }],
            },
          ],
        },
      },
    },
  }
  const okRoute = TULAIDoubaoSourceMap.inspectRoute(creationBatch, names)
  assert.ok(okRoute && okRoute.degraded === false && okRoute.agentPsm === 'flow.agent.creation' && okRoute.hasCreations === true)

  // 复用对话中前几轮正常、最新一轮翻转为 flow.agent.shell 时必须准确识别当前轮降级。
  const reusedFlipped = {
    loaderData: {
      page: {
        messageList: {
          message_list: [
            { index: '1', user_type: 1, content_block: [{ content: { attachment_block: { attachments } } }] },
            {
              index: '2',
              user_type: 2,
              ext: { bot_state: JSON.stringify({ agent_psm: 'flow.agent.creation' }), use_creation: '1' },
              content_block: [{ content: { creation_block: { creations } } }],
            },
            { index: '4', user_type: 1, content_block: [{ content: { attachment_block: { attachments } } }] },
            {
              index: '5',
              user_type: 2,
              ext: { bot_state: JSON.stringify({ agent_psm: 'flow.agent.shell', agent_name: '豆包' }) },
              content_block: [{ content: { code_block: { code: '<svg/>' } } }],
            },
          ],
        },
      },
    },
  }
  const flipped = TULAIDoubaoSourceMap.inspectRoute(reusedFlipped, names)
  assert.ok(flipped && flipped.degraded === true && flipped.hasCodeBlock === true, '复用对话最新轮翻转降级必须识别')

  // 单图/文生图（无多图 names）同样按最新一轮助手消息判定路由降级。
  const singleDegraded = {
    loaderData: {
      page: {
        messageList: {
          message_list: [
            { index: '1', user_type: 1, content_block: [{ content: { text_block: { text: '画一只橘猫' } } }] },
            {
              index: '2',
              user_type: 2,
              ext: { bot_state: JSON.stringify({ agent_psm: 'flow.agent.shell', agent_name: '豆包' }) },
              content_block: [{ content: { text_block: { text: '很抱歉，我目前没办法直接生成图片。' } } }],
            },
          ],
        },
      },
    },
  }
  const singleRes = TULAIDoubaoSourceMap.inspectRoute(singleDegraded, [])
  assert.ok(singleRes && singleRes.degraded === true && singleRes.agentPsm === 'flow.agent.shell')
  assert.strictEqual(TULAIDoubaoSourceMap.inspectRoute(creationBatch, []).degraded, false)
}

async function verifyConversationReads() {
  const pending = []
  const env = vm.createContext({
    URL, AbortController,
    DOMParser: class {
      parseFromString(html) { return { scripts: [{ textContent: html }] } }
    },
    setTimeout(fn, delay) { if (delay === 600) queueMicrotask(fn) },
    clearTimeout() {},
    fetch: async () => {
      const data = pending.shift()
      return { ok: !!data, text: async () => 'window._ROUTER_DATA = ' + JSON.stringify(data) }
    },
  })
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'source_map.js'), 'utf8'), env)
  const visible = images.slice(0, 2)
  const read = (...states) => {
    pending.splice(0, pending.length, ...states)
    return env.TULAIDoubaoSourceMap.resolveFromConversation('https://www.doubao.com/chat/1', names, visible)
  }
  const diag = {}
  const noHistory = async (...states) => {
    pending.splice(0, pending.length, ...states)
    await env.TULAIDoubaoSourceMap.resolveFromConversation('https://www.doubao.com/chat/1', names, images, diag)
    return diag.noHistory
  }
  assert.strictEqual(await noHistory(null, {}, null), true)
  assert.strictEqual(await noHistory(stale, null, {}), false, '早先读到的冲突不能因末次记录为空而被流覆盖')
  const partial = state(attachments, [creations[2], creations[0]])
  const conflict = state(attachments, [output(3, ['tos-input/1']), output(1, ['tos-input/3'])])
  assert.ok(!(await read(null, partial, partial)).review, '连续两次一致才判为明确缺图')
  assert.strictEqual((await read(partial, partial, null)).review, true, '最后一次读取失败时不能自动补跑')
  assert.strictEqual((await read(null, null, partial)).review, true, '只有一次少图证据时需要核对')
  assert.strictEqual(await read(partial, conflict, conflict), null, '同一张图的源图序号发生变化时不得采信')
  const late = await read(partial, state(attachments, creations))
  assert.deepStrictEqual(Array.from(late.indices), [3, 1, 2], '核对期间出现的屏外生成图不能漏掉')
  visible.pop()
  const one = state(attachments, [creations[2]])
  assert.strictEqual((await read(partial, one, one)).review, true, '曾出现的屏外结果消失后不能当作明确缺图')
}

verifyConversationReads().then(() => console.log('doubao source mapping ok')).catch(err => {
  console.error(err)
  process.exitCode = 1
})
