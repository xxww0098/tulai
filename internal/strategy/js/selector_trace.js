// 每次页面操作独享一份记录。只传脚本内固定的步骤名和选择器，不读取节点正文、属性值或输入内容。
(() => {
  const rows = new Map()
  const start = Date.now()
  let truncated = false

  function note(step, result, hit) {
    const at = Date.now() - start
    let row = rows.get(step)
    if (!row) {
      if (rows.size >= 32) {
        truncated = true
        return
      }
      row = { count: 0, hits: 0, first: result, at }
      rows.set(step, row)
    }
    row.count++
    if (hit) row.hits++
    row.query = hit !== undefined
    row.last = result
    row.lastAt = at
  }

  function match(step, selector, count, hit, reason) {
    const state = hit ? '命中' : (reason || (count ? '未通过筛选' : '未命中'))
    note(step + ' · CSS ' + selector, count == null ? state : count + ' 个候选，' + state, !!hit)
  }

  function find(step, scope, selector, test) {
    const nodes = Array.from(scope.querySelectorAll(selector))
    const hit = nodes.find(test)
    match(step, selector, nodes.length, hit)
    return hit
  }

  function filter(step, scope, selector, test) {
    const nodes = Array.from(scope.querySelectorAll(selector))
    const hits = nodes.filter(test)
    match(step, selector, nodes.length, hits.length > 0)
    return hits
  }

  function click(step, ok) {
    note('点击' + step, ok ? '已执行' : '点击失败')
    return ok
  }

  function lines() {
    const out = Array.from(rows, ([step, row]) => {
      const change = row.first === row.last ? row.last : row.first + ' → ' + row.last
      const repeated = row.count > 1 ? '（' + row.count + ' 次' + (row.query ? '，命中 ' + row.hits + ' 次' : '') + '）' : ''
      const at = row.at === row.lastAt ? row.at : row.at + '–' + row.lastAt
      return '+' + at + 'ms ' + step + ' → ' + change + repeated
    })
    if (truncated) out.push('仅显示前 32 个不同步骤')
    return out
  }

  return { match, find, filter, click, note, lines }
})()
