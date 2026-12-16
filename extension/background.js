// Only the bound account and project may resume. Detail pages never submit.
function projectRoute(url) {
  const match = url?.match(/^https:\/\/flow\.google\.com\/((?:u\/\d+\/)?project\/[\w-]+)(\/edit\/[\w-]+)?\/?(?:[?#].*)?$/)
  if (match) return { key: match[1], detail: !!match[2] }
}
function project(url) {
  const route = projectRoute(url)
  return route?.detail ? undefined : route?.key
}
let binding
let lastError = ''

function badge(text, title) {
  chrome.action.setBadgeText({ text })
  chrome.action.setBadgeBackgroundColor({ color: text === 'ON' ? '#11724d' : '#b45309' })
  chrome.action.setTitle({ title })
}

// A generation permits exactly one click. Neither coordinates nor debugger
// commands come from the native client. Measure after the infobar resizes Flow.
async function clickGenerate(current, task) {
  const { tabId, key, page } = current
  const target = { tabId }
  const active = () => binding === current && current.page === page && current.task === task
  async function checkProject() {
    const tab = await chrome.tabs.get(tabId)
    if (!active() || project(tab.url) !== key || tab.pendingUrl)
      throw new Error('绑定的项目已变化，取消自动点击。')
  }
  let attached = false
  let error
  try {
    await checkProject()
    await chrome.debugger.attach(target, '1.3')
    attached = true
    await new Promise(resolve => setTimeout(resolve, 400))
    await checkProject()
    const point = await chrome.tabs.sendMessage(tabId, { method: 'measure', id: task.id }, { frameId: 0 })
    if (point?.error) throw new Error(point.error)
    if (!point || ![point.x, point.y].every(n => Number.isFinite(n) && n > 0))
      throw new Error('未定位到生成按钮。')
    await checkProject()
    const mouse = (type, buttons) => chrome.debugger.sendCommand(target, 'Input.dispatchMouseEvent', {
      x: point.x, y: point.y, button: 'left', clickCount: 1, type, buttons
    })
    await mouse('mousePressed', 1)
    if (!active()) return
    await mouse('mouseReleased', 0)
  } catch (err) {
    error = '自动点击失败，请检查项目及浏览器调试权限。' + err.message
  } finally {
    if (attached) await chrome.debugger.detach(target).catch(() => {})
  }
  if (active()) {
    try { page.postMessage({ method: 'clicked', id: task.id, error }) }
    catch { lostPage(current, page) }
  }
}

// Keep the native port for the lifetime of the switch. A page port belongs
// only to the current project homepage and may be replaced many times.
function updateBadge(s) {
  if (s.paused) badge('Ⅱ', 'Flow CLI · 返回项目主页后自动恢复')
  else if (s.pageReady && s.hostReady) badge('ON', 'Flow CLI · 已连接')
  else badge('…', 'Flow CLI · 正在连接项目')
}

function cancelRetry(s) {
  clearTimeout(s.retry)
  s.retry = null
}

function finishRequest(s) {
  clearTimeout(s.task?.timer)
  s.task = null
}

function dropPage(s) {
  const page = s.page
  s.page = null
  s.pageReady = false
  clearTimeout(s.handshake)
  page?.disconnect()
  // The host has a single pending request. Release it immediately, including
  // status and prepare, rather than letting its timeout kill the native port.
  if (s.task) {
    const { id, generate } = s.task
    finishRequest(s)
    const error = generate ? '项目页连接中断，生成可能已提交。请先检查项目，避免重复生成。' : '项目页连接中断，请等待主页恢复。'
    s.host.postMessage({ id, error })
  }
}

function stop(reason) {
  lastError = reason || ''
  const old = binding
  binding = undefined
  if (old) {
    cancelRetry(old)
    finishRequest(old)
    dropPage(old)
    old.host.disconnect()
  }
  badge(reason ? '!' : '', reason || 'Flow CLI · 未连接')
}

function retryPage(s) {
  if (binding !== s || s.paused || s.retry != null || s.page) return
  updateBadge(s)
  const retry = s.retry = setTimeout(async () => {
    const tab = await chrome.tabs.get(s.tabId).catch(() => null)
    // Navigation or an explicit OFF may have invalidated this lookup.
    if (binding !== s || s.retry !== retry) return
    s.retry = null
    if (!tab) return stop()
    syncPage(s, tab)
  }, Math.min(5000, 250 * 2 ** Math.min(s.attempt++, 5)))
}

function lostPage(s, page) {
  if (binding !== s || s.page !== page) return
  dropPage(s)
  retryPage(s)
}

function syncPage(s, tab) {
  const route = projectRoute(tab.url)
  if (route?.key !== s.key) return stop()
  cancelRetry(s)
  s.paused = route.detail
  if (s.paused || tab.discarded) {
    dropPage(s)
    return updateBadge(s)
  }
  if (s.page) return
  if (tab.status === 'loading' || tab.pendingUrl) return retryPage(s)
  updateBadge(s)
  let page
  try {
    page = chrome.tabs.connect(s.tabId, { frameId: 0, name: s.key })
  } catch {
    return retryPage(s)
  }
  s.page = page
  s.handshake = setTimeout(() => lostPage(s, page), 5000)
  page.onDisconnect.addListener(() => {
    // A reload may temporarily leave the tab without a content script.
    void chrome.runtime.lastError
    lostPage(s, page)
  })
  page.onMessage.addListener(msg => {
    if (binding !== s || s.page !== page) return
    if (msg.ready) {
      clearTimeout(s.handshake)
      s.attempt = 0
      s.pageReady = true
      return updateBadge(s)
    }
    const task = s.task
    if (!task || task.id !== msg.id) return
    if (msg.submit) {
      if (task.generate && !task.started) {
        task.started = true
        return clickGenerate(s, task)
      }
      return
    }
    if (msg.done || msg.error || msg.status) finishRequest(s)
    s.host.postMessage(msg)
  })
}

function connect(tab) {
  if (binding) return
  lastError = ''
  const key = project(tab.url)
  if (!key) return stop('请在 Google Flow 项目主页点击')
  const host = chrome.runtime.connectNative('com.googleflow.bridge')
  const current = binding = { tabId: tab.id, key, host, attempt: 0 }
  syncPage(current, tab)
  host.onDisconnect.addListener(() => {
    const error = chrome.runtime.lastError
    if (binding !== current) return
    if (current.hostReady) {
      return stop(current.task?.generate
        ? '本机宿主已退出，请先核对生成结果，再重新开启连接。'
        : '本机宿主已退出，请在项目主页重新开启连接。')
    }
    stop('请运行 flow install 并检查其他浏览器是否已连接。' + (error?.message || ''))
  })
  // Frames arrive in order on a single native port. Never forward a partial request.
  let chunks
  host.onMessage.addListener(msg => {
    if (binding !== current) return
    if (msg.ready) {
      current.hostReady = true
      return updateBadge(current)
    }
    if (msg.method === 'requestChunk') {
      if (msg.index === 0 && !chunks) chunks = { id: msg.id, parts: [], size: 0, page: current.pageReady && current.page }
      if (!chunks || chunks.id !== msg.id || msg.index !== chunks.parts.length ||
          typeof msg.data !== 'string' || !msg.data || (chunks.size += msg.data.length) > 18 * 1024 * 1024)
        return stop('图片传输不完整，请重新连接')
      chunks.parts.push(msg.data)
      if (!msg.last) return
      try {
        msg = JSON.parse(chunks.parts.join(''))
        if (msg.id !== chunks.id || msg.method !== 'generateWithOptions') throw new Error()
      } catch {
        return stop('图片传输失败，请重新连接')
      }
      const samePage = chunks.page && chunks.page === current.page
      chunks = null
      if (!samePage) return host.postMessage({ id: msg.id, error: '传图期间项目页连接变化，未提交。' })
    } else if (chunks) return stop('图片传输中断，请重新连接')
    if (current.task) return host.postMessage({ id: msg.id, error: '已有任务执行中。' })
    const page = current.page
    if (!current.pageReady) {
      const reason = current.paused ? '正在查看图片，返回项目主页后自动恢复。' : '正在重新连接项目主页，请稍后再试。'
      if (msg.method === 'status') {
        return host.postMessage({ id: msg.id, status: {
          connected: true, ready: false, paused: current.paused, reason,
          version: chrome.runtime.getManifest().version, originalImages: true, autoSubmit: true
        } })
      }
      return host.postMessage({ id: msg.id, error: reason })
    }
    // Leave time to reply before the native host's 10/30/210 second limits.
    const generate = msg.method === 'generate' || msg.method === 'generateWithOptions'
    const timeout = generate ? 205000 : msg.method === 'prepare' ? 28000 : 8000
    const task = current.task = { id: msg.id, generate }
    task.timer = setTimeout(() => {
      if (current.task === task) lostPage(current, page)
    }, timeout)
    try {
      return page.postMessage(msg)
    } catch {
      lostPage(current, page)
    }
  })
}

// Only the bundled popup can control the switch. Read settings independently
// of the native request queue, so opening the popup never interrupts a job.
async function panel(msg) {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true })
  const key = project(tab?.url)
  if (msg.action === 'connect' && key && tab.id === msg.tabId && key === msg.key) connect(tab)
  if (msg.action === 'disconnect' && binding && binding.tabId === msg.tabId && binding.key === msg.key) stop()
  const session = binding
  const target = session || { tabId: tab?.id, key }
  const { tabId } = target
  if (msg.action === 'focus' && session && session.tabId === msg.tabId && session.key === msg.key) {
    const bound = await chrome.tabs.get(tabId)
    if (binding === session && projectRoute(bound.url)?.key === session.key) {
      await chrome.windows.update(bound.windowId, { focused: true })
      await chrome.tabs.update(tabId, { active: true })
    }
  }
  let info
  if (target.key && (!session || session.pageReady)) {
    info = await chrome.tabs.sendMessage(tabId, { method: 'inspect', key: target.key }, { frameId: 0 }).catch(() => null)
  }
  return {
    tabId, key: target.key, info, error: lastError,
    connected: !!session, ready: !!(session?.hostReady && session.pageReady),
    paused: !!session?.paused, busy: !!session?.task?.generate
  }
}

chrome.runtime.onMessage.addListener((msg, sender, respond) => {
  if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL('popup.html') || msg.type !== 'panel') return
  panel(msg).then(respond, () => respond({ error: '无法读取标签页，请重新打开扩展。' }))
  return true
})

chrome.tabs.onUpdated.addListener((tabId, change, tab) => {
  const s = binding
  if (s?.tabId !== tabId) return
  if (change.url != null || change.status === 'complete' || change.discarded != null) {
    syncPage(s, { ...tab, url: change.url ?? tab?.url })
  }
})
chrome.tabs.onRemoved.addListener(tabId => {
  if (binding?.tabId === tabId) stop()
})
