// 用豆包返回的参考图 URI 关联结果；缺失或有歧义时交给主机保留为待核对。
;(function () {
  function imageKey(raw) {
    try {
      const u = new URL(raw)
      if (u.protocol === 'https:' && !u.username && !u.password && !u.port && /(^|\.)byteimg\.com$/i.test(u.hostname)) {
        return u.pathname.split('~tplv-')[0]
      }
    } catch (e) {}
    return ''
  }

  function collectLists(state) {
    const queue = [state], seen = new WeakSet(), lists = []
    let visited = 0
    while (queue.length && visited++ < 100000) {
      const value = queue.pop()
      if (!value || typeof value !== 'object' || seen.has(value)) continue
      seen.add(value)
      if (Array.isArray(value.message_list)) lists.push(value.message_list)
      Object.values(value).forEach(child => { if (child && typeof child === 'object') queue.push(child) })
    }
    return queue.length ? null : lists
  }

  function attachmentImage(entry) {
    const image = entry?.image
    if (!image || (entry.name && image.name && entry.name !== image.name)) return null
    return { name: image.name || entry.name, uri: image.uri }
  }

  function attachmentImages(blocks) {
    return blocks.flatMap(block => {
      const entries = block?.content?.attachment_block?.attachments
      return Array.isArray(entries) ? entries.map(attachmentImage) : []
    })
  }

  // 只保留本轮发送消息中的文件名与 URI，不保留请求正文、提示词或签名地址。
  function submittedAttachments(body) {
    if (typeof body !== 'string' || body.length > 2 * 1024 * 1024) return null
    try {
      const messages = JSON.parse(body)?.messages
      if (!Array.isArray(messages) || messages.length !== 1) return null
      const message = messages[0]
      const blocks = message.content_block ?? message.content_blocks ?? []
      const images = attachmentImages(blocks)
      if (Array.isArray(message.attachments) && message.attachments.length) {
        if (images.length) return null
        for (const entry of message.attachments) images.push(attachmentImage(entry))
      }
      if (images.length < 2 || images.length > 10 || images.some(img =>
        typeof img?.name !== 'string' || !img.name || typeof img.uri !== 'string' || !img.uri)) return null
      return images.map(({ name, uri }) => ({ name, uri }))
    } catch { return null }
  }

  function attachmentGroup(images, names) {
    if (images?.length !== names.length) return null
    const group = new Map()
    for (const image of images) {
      const index = names.indexOf(image?.name)
      if (index < 0 || typeof image.uri !== 'string' || !image.uri || group.has(image.uri)) return null
      group.set(image.uri, index + 1)
    }
    return new Set(group.values()).size === names.length ? group : null
  }

  // 同一次发送可能在会话页拆成两条用户消息。以正文为回合边界，只接受同组、
  // 同一发送者且序号紧邻的唯一附件消息。正文须点名本批全部文件。
  function turnAttachments(list, latest, names) {
    const { message, blocks, attachments, order } = latest
    if (attachments.length) return attachments
    const text = blocks.map(block => block?.content?.text_block?.text || '').join(' ')
    if (!names.every(name => text.includes(name))) return null
    const group = message.ext?.group
    if (typeof group !== 'string' || !group.trim() || group === '0') return []
    const peers = list.filter(other => other !== message && other?.ext?.group === group && isUserMessage(other))
    if (!peers.length) return []
    const [peer] = peers
    if (peers.length !== 1 || messageSeq(peer) !== order - 1n ||
        !message.sender || peer.sender !== message.sender || peer.conversation_id !== message.conversation_id ||
        peer.section_id !== message.section_id || peer.ext.inner_log_id !== message.ext.inner_log_id ||
        !Array.isArray(peer.content_block)) return null
    const images = attachmentImages(peer.content_block)
    return images.length ? images : null
  }

  function batchGroup(message, images, names, sent) {
    if (!images || isAssistantMessage(message)) return null
    if (!sent) return attachmentGroup(images, names)
    // 记录与发送时的证据冲突时不能用任何一方覆盖另一方。
    if (!images.length) return sent
    if (images.length !== names.length || new Set(images.map(img => img?.uri)).size !== names.length) return null
    for (const image of images) {
      const index = sent.get(image?.uri)
      if (!index || (image.name && names[index - 1] !== image.name)) return null
    }
    return sent
  }

  function analyzeList(list, names, sent) {
    let latest = null, ambiguous = false, invalidSequence = false
    const unfinished = []
    const refs = new Map()
    const keySeqs = new Map()
    const uriOwners = new Map()
    const items = []
    for (const message of list) {
      const msgSeq = messageSeq(message)
      const blocks = Array.isArray(message?.content_block) ? message.content_block : []
      const attachments = attachmentImages(blocks)
      if (attachments.length || isUserMessage(message)) {
        if (msgSeq === null) { invalidSequence = true; continue }
        if (!latest || msgSeq > latest.order) {
          latest = { order: msgSeq, message, blocks, attachments }
          ambiguous = false
        } else if (msgSeq === latest.order) ambiguous = true
        continue
      }
      if (isAssistantMessage(message) && (String(message.ext?.is_finish) === '0' ||
          blocks.some(block => block?.content?.creation_block && block.is_finish === false))) {
        unfinished.push(msgSeq)
      }
      for (const block of blocks) {
        const content = block && block.content || {}
        const creations = content.creation_block && content.creation_block.creations
        for (const creation of Array.isArray(creations) ? creations : []) {
          const image = creation && creation.image, params = image && image.gen_params
          const raw = image && image.image_ori_raw && image.image_ori_raw.url
          const urls = [raw, image && image.image_ori && image.image_ori.url, image && image.image_preview && image.image_preview.url].filter(imageKey)
          const rawUrl = imageKey(raw) ? raw : ''
          const imageKeys = new Set(urls.map(imageKey))
          const inputs = Array.isArray(params?.img_uris) ? params.img_uris : []
          const valid = imageKeys.size === 1 && inputs.length === 1 &&
            typeof inputs[0] === 'string' && inputs[0] && (!params.img_uri || params.img_uri === inputs[0])
          const outputKey = valid ? imageKey(urls[0]) : ''
          for (const key of imageKeys) {
            const uris = refs.get(key) || new Set()
            uris.add(valid ? inputs[0] : '')
            refs.set(key, uris)
            if (valid && msgSeq !== null) {
              const seqs = keySeqs.get(key) || []
              seqs.push(msgSeq)
              keySeqs.set(key, seqs)
            }
          }
          // 即使地址无效或两个引用字段冲突，也必须阻止同源的另一张冒充唯一结果。
          for (const uri of new Set([...inputs, params?.img_uri])) {
            if (typeof uri !== 'string' || !uri) continue
            const owners = uriOwners.get(uri) || []
            owners.push({ key: outputKey, seq: msgSeq })
            uriOwners.set(uri, owners)
          }
          // 未能识别的生成项也占据本轮结果，不能把它当成缺图自动重发。
          items.push({ seq: msgSeq, key: outputKey, url: urls[0], rawUrl })
        }
      }
    }
    if (latest) {
      const images = turnAttachments(list, latest, names)
      latest = { order: latest.order, group: batchGroup(latest.message, images, names, sent),
        count: images?.length || 0, named: images?.filter(img => names.includes(img?.name)).length || 0,
        uris: new Set(images?.map(img => img?.uri).filter(Boolean)).size }
    }
    const pending = latest && unfinished.some(seq => seq === null || seq > latest.order)
    return { latest, ambiguous, invalidSequence, refs, keySeqs, uriOwners, items, pending }
  }

  function sourceIndex(analysis, key) {
    const { latest, refs, keySeqs, uriOwners } = analysis
    if (!keySeqs.get(key)?.some(seq => seq > latest.order)) return 0
    const uris = refs.get(key)
    if (!uris || uris.size !== 1) return 0
    const uri = [...uris][0]
    const entries = uriOwners.get(uri) || []
    const activeOwners = new Set(entries.filter(entry => entry.seq === null || entry.seq > latest.order).map(entry => entry.key))
    if (activeOwners.size !== 1) return 0
    return latest.group.get(uri) || 0
  }

  function currentBatch(state, names, diagnostic, submitted) {
    if (!Array.isArray(names) || names.length < 2 || new Set(names).size !== names.length) return null
    const lists = collectLists(state)
    if (!lists) return null
    const sent = attachmentGroup(submitted, names)
    if (submitted && !sent) {
      if (diagnostic) diagnostic.reason = 'submission'
      return null
    }
    const analyses = lists.map(list => analyzeList(list, names, sent))
    const matched = analyses.filter(analysis => analysis.latest?.group && !analysis.ambiguous && !analysis.invalidSequence)
    if (diagnostic) {
      const latest = analyses.map(a => a.latest).filter(Boolean).sort((a, b) => b.named - a.named || b.count - a.count)[0]
      diagnostic.empty = analyses.every(a => !a.latest && !a.invalidSequence && !a.items.length)
      diagnostic.batch = { lists: lists.length, matches: matched.length, sent: sent?.size || 0,
        count: latest?.count || 0, named: latest?.named || 0, uris: latest?.uris || 0 }
    }
    return matched.length === 1 ? matched[0] : null
  }

  function match(state, names, images) {
    const result = resolve(state, names, images)
    if (!result || result.review) return null
    return result.indices.slice(0, images.length)
  }

  function resolve(state, names, images, diagnostic = {}, submitted) {
    diagnostic.empty = false
    diagnostic.reason = state ? 'batch' : 'unavailable'
    const analysis = currentBatch(state, names, diagnostic, submitted)
    if (!analysis || !Array.isArray(images) || images.length < 1 || images.length > names.length) return null
    const pending = analysis.pending && images.length < names.length
    diagnostic.reason = pending ? 'pending' : 'images'
    const keys = images.map(item => {
      const key = imageKey(item?.url)
      return item?.rawUrl && imageKey(item.rawUrl) !== key ? '' : key
    })
    if (keys.some(key => !key) || new Set(keys).size !== keys.length) return null
    diagnostic.reason = pending ? 'pending' : 'references'
    const indices = keys.map(key => sourceIndex(analysis, key))
    if (!indices.some(Boolean)) return null
    const result = { images: images.slice(), indices }
    const visible = new Set(keys)
    const extras = []
    if (pending || indices.includes(0)) result.review = true
    for (const item of analysis.items) {
      if (item.seq !== null && item.seq <= analysis.latest.order) continue
      const index = item.seq !== null && item.key && sourceIndex(analysis, item.key)
      if (!index) { result.review = true; continue }
      if (visible.has(item.key)) continue
      visible.add(item.key)
      extras.push({ item, index })
    }
    // 页面中有未知项时，它可能就是会话里多出的某一张。只保存已证实的可见项。
    if (!indices.includes(0)) {
      for (const { item, index } of extras) {
        result.images.push({ url: item.url, rawUrl: item.rawUrl || undefined })
        indices.push(index)
      }
    }
    if (!result.review) diagnostic.reason = ''
    return result
  }

  // 没有页面上的图卡时，只从会话里唯一对应本批附件的消息列表恢复。
  function recover(state, names, submitted) {
    const analysis = currentBatch(state, names, null, submitted)
    if (!analysis) return null
    const bySource = new Map()
    for (const item of analysis.items) {
      if (item.seq === null || item.seq <= analysis.latest.order || !item.key) continue
      const index = sourceIndex(analysis, item.key)
      if (index && (!bySource.has(index) || item.rawUrl)) bySource.set(index, item)
    }
    const indices = [...bySource.keys()].sort((a, b) => a - b)
    if (!indices.length) return null
    const images = indices.map(index => {
      const item = bySource.get(index)
      return { url: item.url, rawUrl: item.rawUrl || undefined }
    })
    return { images, indices }
  }

  function parse(html) {
    if (typeof html !== 'string' || html.length > 8 * 1024 * 1024) return null
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const script = Array.from(doc.scripts).map(node => node.textContent || '').find(text => /^\s*window\._ROUTER_DATA\s*=/.test(text))
    if (!script) return null
    try { return JSON.parse(script.slice(script.indexOf('=') + 1).replace(/;\s*$/, '')) } catch (e) { return null }
  }

  function validConversationURL(conversation) {
    try {
      const url = new URL(conversation)
      if (url.protocol !== 'https:' || url.username || url.password || url.port || !/(^|\.)doubao\.com$/i.test(url.hostname) ||
          !/^\/chat\/[^/]+$/.test(url.pathname) || url.search || url.hash) return null
      return url.href
    } catch (e) {
      return null
    }
  }

  async function readConversation(href) {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 4000)
    try {
      const response = await fetch(href, { credentials: 'include', cache: 'no-store', redirect: 'error', signal: controller.signal })
      return response.ok ? parse(await response.text()) : null
    } catch (e) {
      return null
    } finally {
      clearTimeout(timer)
    }
  }

  async function recoverFromConversation(conversation, names, submitted) {
    const href = validConversationURL(conversation)
    return href ? recover(await readConversation(href), names, submitted) : null
  }

  async function resolveFromConversation(conversation, names, images, diagnostic = {}, submitted) {
    const href = validConversationURL(conversation)
    diagnostic.reason = 'conversation'
    if (!href) return null
    let previous = null
    diagnostic.noHistory = true
    delete diagnostic.batch
    const sourceByKey = new Map(), keyBySource = new Map()
    for (let attempt = 0; attempt < 3; attempt++) {
      const state = await readConversation(href)
      const result = resolve(state, names, images, diagnostic, submitted)
      if (state && !diagnostic.empty) diagnostic.noHistory = false
      for (const [i, source] of (result?.indices || []).entries()) {
        if (!source) continue
        const key = imageKey(result.images[i].url)
        if ((sourceByKey.has(key) && sourceByKey.get(key) !== source) ||
            (keyBySource.has(source) && keyBySource.get(source) !== key)) {
          diagnostic.reason = 'unstable'
          return null
        }
        sourceByKey.set(key, source)
        keyBySource.set(source, key)
      }
      // 单次读到少图不代表缺图。最后两次核对都明确、且对应关系不变才允许补跑。
      if (result && !result.review && result.images.length === names.length) return result
      if (attempt === 2) {
        if (!state && previous) return { ...previous, review: true }
        if (result && !result.review && (!previous || previous.review || keyBySource.size !== result.indices.length ||
            previous.indices.length !== result.indices.length || previous.indices.some((v, i) => v !== result.indices[i]))) {
          diagnostic.reason = 'unstable'
          result.review = true
        }
        return result
      }
      previous = result
      await new Promise(resolveDelay => setTimeout(resolveDelay, 600))
    }
  }

  async function fromConversation(conversation, names, images) {
    const href = validConversationURL(conversation)
    if (!href) return null
    for (let attempt = 0; attempt < 3; attempt++) {
      const indices = match(await readConversation(href), names, images)
      if (indices) return indices
      if (attempt < 2) await new Promise(resolveDelay => setTimeout(resolveDelay, 600))
    }
    return null
  }

  // 只取生成流中的结构化图片引用。忽略提示词、正文及散落的图片链接。
  function streamCreations(text) {
    if (typeof text !== 'string' || text.length > 8 * 1024 * 1024) return null
    const creations = []
    const stack = []
    for (const line of text.split(/\r?\n/)) {
      if (!line.startsWith('data:') || !line.includes('gen_params')) continue
      stack.push(line.slice(5).trim())
    }
    let visited = 0
    while (stack.length) {
      if (++visited > 50000 || creations.length > 256) return null
      let value = stack.pop()
      if (typeof value === 'string') {
        if (!value.includes('gen_params')) continue
        try { value = JSON.parse(value) } catch { return null }
      }
      if (!value || typeof value !== 'object') continue
      if (value.gen_params && (value.image_ori_raw || value.image_ori || value.image_preview)) {
        const rawUrl = value.image_ori_raw?.url
        const url = value.image_preview?.url || value.image_ori?.url || rawUrl
        const keys = [rawUrl, value.image_ori?.url, value.image_preview?.url].filter(Boolean).map(imageKey)
        if (!keys[0] || new Set(keys).size !== 1) return null
        creations.push({ url, rawUrl, imgUris: value.gen_params.img_uris, imgUri: value.gen_params.img_uri })
        continue
      }
      for (const [key, child] of Object.entries(value)) {
        if (child && (typeof child === 'object' || key === 'event_data' || key === 'content' || key === 'data')) stack.push(child)
      }
    }
    return creations
  }

  // 同一请求的附件和响应形成一个封闭回合，复用与会话页相同的冲突检查。
  function streamState(stream) {
    if (!Array.isArray(stream?.attachments) || !Array.isArray(stream.creations)) return null
    const attachments = stream.attachments.map(image => ({ image }))
    const creations = stream.creations.map(item => ({ image: {
      image_ori_raw: { url: item?.rawUrl }, image_preview: { url: item?.url },
      gen_params: { img_uris: item?.imgUris, img_uri: item?.imgUri },
    } }))
    return { message_list: [
      { index: 1, user_type: 1, content_block: [{ content: { attachment_block: { attachments } } }] },
      { index: 2, user_type: 2, content_block: [{ content: { creation_block: { creations } } }] },
    ] }
  }

  function resolveFromSSE(stream, names, images) {
    const result = resolve(streamState(stream), names, images)
    if (!result || result.review) return null
    const originals = new Map(stream.creations.filter(item => imageKey(item.rawUrl)).map(item => [imageKey(item.rawUrl), item.rawUrl]))
    result.images = result.images.map(item => {
      const rawUrl = originals.get(imageKey(item.url))
      return rawUrl && !item.rawUrl ? { ...item, rawUrl } : item
    })
    return result
  }

  function recoverFromSSE(stream, names) {
    return recover(streamState(stream), names)
  }

  function parseBotState(ext) {
    if (!ext || typeof ext !== 'object') return { agentPsm: '', agentName: '', useCreation: false, intention: '' }
    let botState = ext.bot_state
    if (typeof botState === 'string' && botState.trim()) {
      try { botState = JSON.parse(botState) } catch (e) { botState = null }
    }
    const obj = botState && typeof botState === 'object' ? botState : null
    return {
      agentPsm: String((obj && obj.agent_psm) || ext.agent_psm || '').trim(),
      agentName: String((obj && obj.agent_name) || ext.agent_name || '').trim(),
      useCreation: String(ext.use_creation || '').trim() === '1',
      intention: String(ext.intention || '').trim(),
    }
  }

  function messageSeq(message) {
    const index = message?.index
    if (typeof index === 'number') return Number.isSafeInteger(index) && index >= 0 ? BigInt(index) : null
    return typeof index === 'string' && /^\d{1,32}$/.test(index) ? BigInt(index) : null
  }

  function isUserMessage(message) {
    if (!message || typeof message !== 'object') return false
    if (message.user_type === 1 || message.user_type === '1') return true
    if (message.user_type === 2 || message.user_type === '2') return false
    const blocks = Array.isArray(message.content_block) ? message.content_block : []
    return blocks.some(block => Array.isArray(block && block.content && block.content.attachment_block && block.content.attachment_block.attachments) && block.content.attachment_block.attachments.length > 0)
  }

  function isAssistantMessage(message) {
    if (!message || typeof message !== 'object') return false
    if (message.user_type === 2 || message.user_type === '2') return true
    if (message.user_type === 1 || message.user_type === '1') return false
    const ext = message.ext && typeof message.ext === 'object' ? message.ext : null
    if (ext && (ext.bot_state || ext.agent_psm || ext.agent_name || ext.use_creation || ext.intention)) return true
    const blocks = Array.isArray(message.content_block) ? message.content_block : []
    return blocks.some(block => {
      const content = block && block.content
      return !!(content && (content.creation_block || content.code_block))
    })
  }

  function selectTurnAssistants(list, names) {
    const withSeq = list.map(message => ({ message, seq: messageSeq(message) }))
    if (Array.isArray(names) && names.length >= 2) {
      const analysis = analyzeList(list, names)
      if (!analysis.latest || !analysis.latest.group || analysis.ambiguous || analysis.invalidSequence) return null
      let nextUserOrder = null
      for (const item of withSeq) {
        if (item.seq !== null && item.seq > analysis.latest.order && isUserMessage(item.message)) {
          if (nextUserOrder === null || item.seq < nextUserOrder) nextUserOrder = item.seq
        }
      }
      return withSeq
        .filter(item => item.seq !== null && item.seq > analysis.latest.order && (nextUserOrder === null || item.seq < nextUserOrder) && isAssistantMessage(item.message))
        .map(item => item.message)
    }
    let maxUserSeq = null
    for (const item of withSeq) {
      if (item.seq !== null && isUserMessage(item.message)) {
        if (maxUserSeq === null || item.seq > maxUserSeq) maxUserSeq = item.seq
      }
    }
    if (maxUserSeq !== null) {
      return withSeq
        .filter(item => item.seq !== null && item.seq > maxUserSeq && isAssistantMessage(item.message))
        .map(item => item.message)
    }
    const assistants = withSeq.filter(item => isAssistantMessage(item.message))
    if (!assistants.length) return []
    let maxAsstSeq = null
    for (const item of assistants) {
      if (item.seq !== null && (maxAsstSeq === null || item.seq > maxAsstSeq)) maxAsstSeq = item.seq
    }
    if (maxAsstSeq !== null) {
      return assistants.filter(item => item.seq === maxAsstSeq).map(item => item.message)
    }
    return [assistants[assistants.length - 1].message]
  }

  function summarizeTurnRoute(assistants) {
    if (!Array.isArray(assistants) || !assistants.length) return null
    let hasCreations = false
    let hasCodeBlock = false
    let sawCreationRoute = false
    let sawShellRoute = false
    let shellName = ''
    let seenPsm = ''
    let seenName = ''
    const texts = []
    for (const message of assistants) {
      const route = parseBotState(message && message.ext)
      const psmLower = route.agentPsm.toLowerCase()
      if (route.agentPsm && !seenPsm) seenPsm = route.agentPsm
      if (route.agentName && !seenName) seenName = route.agentName
      if (psmLower === 'flow.agent.creation' || route.useCreation || route.intention === 'agent_creation') {
        sawCreationRoute = true
      } else if (psmLower === 'flow.agent.shell') {
        sawShellRoute = true
        if (route.agentName && !shellName) shellName = route.agentName
      }
      for (const block of Array.isArray(message && message.content_block) ? message.content_block : []) {
        const content = block && block.content || {}
        const creations = content.creation_block && content.creation_block.creations
        if (Array.isArray(creations) && creations.length > 0) hasCreations = true
        if (content.code_block) hasCodeBlock = true
        const text = content.text_block && typeof content.text_block.text === 'string'
          ? content.text_block.text.replace(/\s+/g, ' ').trim()
          : ''
        if (text) texts.push(text)
      }
    }
    const textPreview = texts.join(' ').slice(0, 120)
    if (hasCreations || sawCreationRoute) {
      return { degraded: false, agentPsm: 'flow.agent.creation', agentName: 'Agent-Creation', hasCreations, hasCodeBlock, textPreview }
    }
    if (sawShellRoute) {
      return { degraded: true, agentPsm: 'flow.agent.shell', agentName: shellName || '豆包', hasCreations: false, hasCodeBlock, textPreview }
    }
    return { degraded: false, agentPsm: seenPsm, agentName: seenName, hasCreations: false, hasCodeBlock, textPreview }
  }

  // 检查豆包当前回合是否被服务端静默改道至纯文本代理 flow.agent.shell（剥夺生图 Agent-Creation 路由）。
  function inspectRoute(state, names) {
    const lists = collectLists(state)
    if (!lists || !lists.length) return null
    const multi = Array.isArray(names) && names.length >= 2
    const summaries = []
    for (const list of lists) {
      const assistants = selectTurnAssistants(list, names)
      if (assistants === null) continue
      const summary = summarizeTurnRoute(assistants)
      if (summary) summaries.push(summary)
    }
    if (multi) return summaries.length === 1 ? summaries[0] : null
    if (!summaries.length) return null
    if (summaries.length > 1) {
      const first = summaries[0]
      if (summaries.some(item => item.degraded !== first.degraded || item.agentPsm !== first.agentPsm)) return null
    }
    return summaries[0]
  }

  async function inspectRouteFromConversation(conversation, names) {
    const href = validConversationURL(conversation)
    if (!href) return null
    const state = await readConversation(href)
    return state ? inspectRoute(state, names) : null
  }

  globalThis.TULAIDoubaoSourceMap = { submittedAttachments, streamCreations, match, resolve, recover, parse, fromConversation, resolveFromConversation, recoverFromConversation, resolveFromSSE, recoverFromSSE, inspectRoute, inspectRouteFromConversation }
})()
