// Bind exactly one project document for the lifetime of its port.
const project = url => url?.match(/^https:\/\/flow\.google\.com\/((?:u\/\d+\/)?project\/[\w-]+)\/?(?:[?#].*)?$/)?.[1]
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
  const active = () => binding === current && current.task === task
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
  if (active()) page.postMessage({ method: 'clicked', id: task.id, error })
}

function stop(reason) {
  lastError = reason || ''
  const old = binding
  binding = undefined
  old?.page.disconnect()
  old?.host.disconnect()
  badge(reason ? '!' : '', reason || 'Flow CLI · 未连接')
}

function connect(tab) {
  if (binding) return
  lastError = ''
  const key = project(tab.url)
  if (!key) return stop('请在 Google Flow 项目主页点击')
  badge('…', '正在连接 Flow CLI')
  const page = chrome.tabs.connect(tab.id, { frameId: 0, name: key })
  const host = chrome.runtime.connectNative('com.googleflow.bridge')
  const current = binding = { tabId: tab.id, key, page, host }
  function ready() {
    if (current.pageReady && current.hostReady) badge('ON', 'Flow CLI · 已连接')
  }
  page.onDisconnect.addListener(() => {
    const error = chrome.runtime.lastError
    if (binding === current) stop(error ? '请刷新 Flow 项目页后重新点击' : '')
  })
  host.onDisconnect.addListener(() => {
    const error = chrome.runtime.lastError
    if (binding === current) stop('请运行 flow install 并检查其他浏览器是否已连接。' + (error?.message || ''))
  })
  page.onMessage.addListener(msg => {
    if (binding !== current) return
    if (msg.ready) {
      current.pageReady = true
      return ready()
    }
    const task = current.task
    if (msg.submit) {
      if (task && task.id === msg.id && !task.started) {
        task.started = true
        return clickGenerate(current, task)
      }
      return
    }
    if (task && task.id === msg.id && (msg.done || msg.error)) current.task = null
    host.postMessage(msg)
  })
  // Frames arrive in order on a single native port. Never forward a partial request.
  let chunks
  host.onMessage.addListener(msg => {
    if (binding !== current) return
    if (msg.ready) {
      current.hostReady = true
      return ready()
    }
    if (!current.pageReady) return host.postMessage({ id: msg.id, error: '项目正在连接，请稍后再试。' })
    if (msg.method === 'requestChunk') {
      if (msg.index === 0 && !chunks) chunks = { id: msg.id, parts: [], size: 0 }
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
      chunks = null
    } else if (chunks) return stop('图片传输中断，请重新连接')
    if (msg.method === 'generate' || msg.method === 'generateWithOptions') {
      if (current.task) return host.postMessage({ id: msg.id, error: '已有任务执行中。' })
      current.task = { id: msg.id }
    }
    return page.postMessage(msg)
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
    if (binding === session && project(bound.url) === session.key) {
      await chrome.windows.update(bound.windowId, { focused: true })
      await chrome.tabs.update(tabId, { active: true })
    }
  }
  let info
  if (target.key) {
    info = await chrome.tabs.sendMessage(tabId, { method: 'inspect', key: target.key }, { frameId: 0 }).catch(() => null)
  }
  return {
    tabId, key: target.key, info, error: lastError,
    connected: !!session, ready: !!(session?.hostReady && session.pageReady),
    busy: !!session?.task
  }
}

chrome.runtime.onMessage.addListener((msg, sender, respond) => {
  if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL('popup.html') || msg.type !== 'panel') return
  panel(msg).then(respond, () => respond({ error: '无法读取标签页，请重新打开扩展。' }))
  return true
})

chrome.tabs.onUpdated.addListener((tabId, change) => {
  if (binding?.tabId === tabId && change.url && project(change.url) !== binding.key) stop()
})
chrome.tabs.onRemoved.addListener(tabId => {
  if (binding?.tabId === tabId) stop()
})
