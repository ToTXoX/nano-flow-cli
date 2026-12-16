// Only the bound account and project may resume. Detail pages never submit.
function projectRoute(url) {
  const match = url?.match(/^https:\/\/flow\.google\.com\/((?:u\/\d+\/)?project\/[\w-]+)(\/edit\/[\w-]+)?\/?(?:[?#].*)?$/)
  if (match) return { key: match[1], detail: !!match[2] }
}
function project(url) {
  const route = projectRoute(url)
  return route?.detail ? undefined : route?.key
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
    await checkProject()
    await mouse('mouseReleased', 0)
  } catch (err) {
    error = '自动点击失败，请检查项目及浏览器调试权限。' + err.message
  } finally {
    if (attached) await chrome.debugger.detach(target).catch(() => {})
  }
  if (active()) {
    try { page.postMessage({ method: 'clicked', id: task.id, error }) }
    catch { finish(current, { error: interrupted }) }
  }
}

const interrupted = '项目页连接中断，生成可能已提交。请检查项目，避免重复生成。'
const version = chrome.runtime.getManifest().version
const browser = /Edg\//.test(navigator.userAgent) ? 'edge' : 'chrome'
let socket, binding, retry, attempts = 0, connecting = false

function badge(text, title) {
  chrome.action.setBadgeText({ text })
  chrome.action.setBadgeBackgroundColor({ color: text === 'ON' ? '#11724d' : '#b45309' })
  chrome.action.setTitle({ title: 'Nano Flow · ' + title })
}

function finish(current, result) {
  if (binding !== current) return
  binding = undefined
  clearTimeout(current.timer)
  current.page?.disconnect()
  if (result && current.ws.readyState === WebSocket.OPEN) {
    current.ws.send(JSON.stringify({ ...result, id: current.task.id }))
  }
}

async function dispatch(ws, msg) {
  if (ws !== socket || !msg.id || !['status','prepare','generate','generateWithOptions'].includes(msg.method)) return
  if (binding) return ws.send(JSON.stringify({ id: msg.id, error: '已有任务执行中。' }))
  const generate = msg.method.startsWith('generate')
  const current = binding = { ws, task: { id: msg.id, generate } }
  const fail = (code, error) => finish(current, { code, error })
  const lost = () => fail('PAGE_NOT_READY', generate ? interrupted : '页面正在恢复。首次加载扩展后请刷新 Flow 项目页。')
  current.timer = setTimeout(lost, generate ? 205000 : msg.method === 'prepare' ? 26000 : 8000)
  try {
    if (!msg.expectedProject && msg.method !== 'status') return fail('BIND_REQUIRED', '请先绑定项目。')
    const tabs = await chrome.tabs.query({ url: 'https://flow.google.com/*' })
    if (binding !== current) return
    const candidates = tabs.filter(t => !t.incognito && projectRoute(t.url) &&
      (!msg.expectedProject || projectRoute(t.url).key === msg.expectedProject))
    const homes = candidates.filter(t => project(t.url))
    if (homes.length > 1) return fail('MULTIPLE_PROJECTS', '检测到多个项目主页，请只保留一个目标主页。')
    if (!homes.length) {
      if (candidates.length) return fail('PROJECT_DETAIL', '正在查看图片，返回原项目主页后自动恢复。')
      if (msg.expectedProject) return fail('PROJECT_CHANGED', '请重新打开原项目，或先断开连接再切换项目。')
      return fail('PROJECT_REQUIRED', '请在所选浏览器中打开一个 Flow 项目主页。')
    }
    const tab = homes[0]
    if (tab.discarded || tab.frozen || tab.pendingUrl || tab.status === 'loading') {
      return fail('PAGE_NOT_READY', '请切回 Flow 项目页并等待加载完成。')
    }
    current.tabId = tab.id
    current.key = project(tab.url)
    const page = current.page = chrome.tabs.connect(tab.id, { name: 'nano-flow', frameId: 0 })
    page.onDisconnect.addListener(() => { void chrome.runtime.lastError; lost() })
    page.onMessage.addListener(reply => {
      if (binding !== current || reply.id !== msg.id) return
      if (reply.submit) {
        if (generate && !current.task.started) {
          current.task.started = true
          void clickGenerate(current, current.task)
        }
        return
      }
      if (reply.error || reply.done || reply.status) return finish(current, reply)
      if (generate && reply.original && current.task.started) ws.send(JSON.stringify(reply))
    })
    page.postMessage({ ...msg, expectedProject: current.key })
  } catch { lost() }
}

function hex(bytes) {
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

const randomID = () => hex(crypto.getRandomValues(new Uint8Array(16)))
const encode = text => new TextEncoder().encode(text)

async function connect() {
  if (socket || connecting) return
  clearTimeout(retry)
  connecting = true
  try {
    const secret = await (await fetch(chrome.runtime.getURL('pair.json'), { cache: 'no-store' })).json()
    if (!/^[a-f0-9]{64}$/.test(secret)) throw Error()
    const key = await crypto.subtle.importKey('raw', encode(secret), {name:'HMAC', hash:'SHA-256'}, false, ['sign'])
    const sign = async text => hex(new Uint8Array(await crypto.subtle.sign('HMAC', key, encode(text))))
    let { profile } = await chrome.storage.local.get('profile')
    if (!profile) {
      profile = randomID()
      await chrome.storage.local.set({ profile })
    }
    const nonce = randomID()
    const ws = socket = new WebSocket('ws://127.0.0.1:8768/bridge')
    let phase = 'challenge', lastSeen = Date.now(), heartbeat
    const timeout = setTimeout(() => ws.close(), 8000)
    ws.onopen = () => ws.send(JSON.stringify({ browser, profile, version, nonce }))
    ws.onmessage = async event => {
      if (socket !== ws) return
      try {
        const msg = JSON.parse(event.data)
        if (phase === 'challenge') {
          phase = 'verifying'
          const session = [browser, profile, nonce, msg.nonce, version].join(':')
          if (!/^[a-f0-9]{24}$/.test(msg.nonce) || msg.proof !== await sign('server:' + session)) return ws.close()
          const proof = await sign('extension:' + session)
          phase = 'waiting'
          ws.send(JSON.stringify({ proof }))
          return
        }
        if (phase === 'waiting' && msg.ready) {
          phase = 'ready'
          clearTimeout(timeout)
          attempts = 0
          badge('ON', '已连接本机客户端')
          heartbeat = setInterval(() => {
            if (Date.now() - lastSeen > 45000) return ws.close()
            if (ws.readyState === WebSocket.OPEN) ws.send('ping')
          }, 18000)
          return
        }
        if (phase !== 'ready') return ws.close()
        lastSeen = Date.now()
        if (!msg.pong) await dispatch(ws, msg)
      } catch { ws.close() }
    }
    ws.onclose = () => {
      clearInterval(heartbeat)
      clearTimeout(timeout)
      if (socket !== ws) return
      socket = undefined
      if (binding?.ws === ws) finish(binding)
      badge('', '等待本机客户端')
      retry = setTimeout(connect, Math.min(8000, 500 * 2 ** Math.min(4, attempts++)))
    }
  } catch {
    badge('!', '请加载安装后的扩展目录，并检查客户端版本')
  } finally {
    connecting = false
  }
}

// Alarms and tab events can wake a suspended MV3 worker. Never replay a task.
chrome.runtime.onStartup.addListener(connect)
chrome.runtime.onInstalled.addListener(connect)
chrome.action.onClicked.addListener(connect)
chrome.alarms.onAlarm.addListener(a => { if (a.name === 'reconnect') void connect() })
chrome.tabs.onUpdated.addListener((id, change, tab) => {
  if (binding?.tabId === id && (change.status === 'loading' || (change.url && project(change.url) !== binding.key))) {
    finish(binding, { code: 'PAGE_NOT_READY', error: binding.task.generate ? interrupted : '请等待项目主页恢复。' })
  }
  if (!socket && change.status === 'complete' && project(tab.url)) void connect()
})
chrome.alarms.create('reconnect', { periodInMinutes: 0.5 })
void connect()
