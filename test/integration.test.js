import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { setTimeout as delay } from 'node:timers/promises'
import vm from 'node:vm'
import { createHash } from 'node:crypto'
import { JSDOM } from 'jsdom'

const source = name => readFile(new URL('../extension/' + name, import.meta.url), 'utf8')
const prompt = '红色纸船'
const key = 'u/1/project/demo'
const url = 'https://flow.google.com/' + key

test('native origin matches the public key and all installed scripts exist', async () => {
  const m = JSON.parse(await source('manifest.json'))
  const id = createHash('sha256').update(Buffer.from(m.key, 'base64')).digest('hex')
    .slice(0, 32).replace(/./g, digit => String.fromCharCode(97 + parseInt(digit, 16)))
  assert.ok((await source('../cli/host.go')).includes('chrome-extension://' + id + '/'))
  for (const file of [m.background.service_worker, ...m.content_scripts[0].js]) await source(file)
})

function event() {
  const fns = []
  return {
    addListener: fn => fns.push(fn),
    emit: (...args) => Promise.all(fns.map(fn => fn(...args)))
  }
}
function port() {
  return {
    onDisconnect: event(), onMessage: event(), messages: [],
    postMessage(msg) { this.messages.push(msg) },
    disconnect() { this.closed = true; this.onDisconnect.emit() }
  }
}
async function loadBackground(chrome) {
  const sender = { id: 'test', url: 'chrome-extension://test/popup.html' }
  Object.assign(chrome.runtime, { id: sender.id, onMessage: event(), getURL: () => sender.url })
  let active
  chrome.tabs.query = async () => [active]
  chrome.tabs.sendMessage ||= async () => ({ project: 'Google Flow - test' })
  vm.runInNewContext(await source('background.js'), { chrome, setTimeout })
  return async (tab, action = 'connect', from = sender) => {
    active = tab
    let response
    const done = new Promise(resolve => { response = resolve })
    const [pending] = await chrome.runtime.onMessage.emit({ type: 'panel', action, tabId: tab.id, key }, from, response)
    return pending ? done : null
  }
}

test('only the bound tab is used, with an explicit off switch', async () => {
  const host = port(), page = port()
  let badge, tab
  const chrome = {
    runtime: { connectNative: () => host },
    action: { setBadgeText: v => { badge = v.text }, setBadgeBackgroundColor() {}, setTitle() {} },
    tabs: { onRemoved: event(), onUpdated: event(), connect: (id, options) => { tab = id; assert.equal(options.name, key); return page } }
  }
  const panel = await loadBackground(chrome)
  assert.equal(await panel({ id: 8, url }, 'connect', { id: 'test', url }), null)
  assert.equal((await panel({ id: 8, url }, 'read')).connected, false)
  await panel({ id: 5, url: 'https://example.org' })
  assert.equal(tab, undefined)
  await panel({ id: 8, url })
  assert.equal(tab, 8)
  await host.onMessage.emit({ ready: true })
  await page.onMessage.emit({ ready: true })
  assert.equal(badge, 'ON')
  await host.onMessage.emit({ id: 1, method: 'status' })
  assert.equal(page.messages[0].method, 'status')
  await chrome.tabs.onUpdated.emit(9, { url: 'https://example.org' })
  assert.equal(badge, 'ON')
  assert.equal((await panel({ id: 8, url }, 'read')).ready, true)
  await panel({ id: 8, url }, 'disconnect')
  assert.ok(host.closed && page.closed)
  assert.equal(badge, '')
})

async function fixture(t) {
  const dom = new JSDOM(`
    <flow-rich-text-editor><div class="ProseMirror" role="textbox" contenteditable="true" tabindex="0"></div></flow-rich-text-editor>
    <flow-agent-mode-switch><button aria-pressed="false"></button></flow-agent-mode-switch>
    <button class="generate-icon-button" type="submit" disabled>开始生成</button>
    <button class="settings-trigger-button">Nano Banana 3 crop_16_9 x2</button>
    <div class="cdk-overlay-container"></div>`, { url, runScripts: 'outside-only' })
  const w = dom.window, doc = w.document, field = doc.querySelector('.ProseMirror')
  const submit = doc.querySelector('button[type=submit]')
  w.HTMLElement.prototype.getClientRects = () => [{}]
  t.after(() => w.close())
  const state = { doc, field, submits: 0, captured: [] }
  function tile(id, label, tile = doc.createElement('flow-grid-tile-container'), loaded = true) {
    tile.setAttribute('aria-label', label)
    tile.innerHTML = '<flow-image-tile><img data-media-id="' + id + '" src="/asb/' + id + '"></flow-image-tile>'
    const img = tile.querySelector('img')
    Object.defineProperties(img, { naturalWidth: { value: 1344 }, naturalHeight: { value: 756 }, complete: { value: loaded, configurable: true } })
    doc.body.append(tile)
    return tile
  }
  state.tile = tile
  state.old = tile('old', prompt)
  state.expire = () => {
    // Skip the result deadline after the click acknowledgement has been processed.
    w.setTimeout(() => { w.Date.now = () => Date.now() + 180000 }, 50)
  }
  w.HTMLCanvasElement.prototype.getContext = () => ({ drawImage: img => state.captured.push(img.dataset.mediaId) })
  w.HTMLCanvasElement.prototype.toBlob = cb => cb(new w.Blob(['sample']))
  doc.execCommand = (_, __, text) => {
    field.textContent = text
    submit.disabled = false
    return true
  }
  w.DataTransfer = class { setData() {} }
  w.ClipboardEvent = w.Event
  doc.elementFromPoint = () => submit
  submit.getBoundingClientRect = () => ({ x: 100, y: 120, width: 20, height: 30 })
  submit.onclick = () => {
    state.submits++
    const label = field.textContent
    field.textContent = ''
    submit.disabled = true
    if (state.onSubmit) return state.onSubmit(label)
    tile('wrong', '其他')
    tile('one', label)
    tile('two', label)
  }
  const connection = port()
  connection.sender = { id: 'test' }
  connection.name = key
  w.chrome = { runtime: { id: 'test', getManifest: () => ({version:'test'}), onConnect: event(), onMessage: event() } }
  w.eval(await source('flow.js'))
  await w.chrome.runtime.onConnect.emit(connection)
  const host = port(), page = port()
  state.calls = []
  state.tabUrl = url
  const chrome = {
    runtime: { connectNative: () => host },
    action: { setBadgeText() {}, setBadgeBackgroundColor() {}, setTitle() {} },
    tabs: {
      onRemoved: event(), onUpdated: event(), connect: () => page,
      get: async () => ({ url: state.tabUrl }),
      async sendMessage(tab, msg, opts) {
        assert.equal(tab, 8)
        assert.equal(opts.frameId, 0)
        if (msg.method === 'inspect') return {}
        let point
        await w.chrome.runtime.onMessage.emit(msg, { id: 'test' }, value => { point = value })
        return point
      }
    },
    debugger: {
      async attach(target) {
        assert.equal(target.tabId, 8)
        state.calls.push('attach')
        state.onAttach?.()
      },
      async sendCommand(target, cmd, data) {
        assert.equal(target.tabId, 8)
        assert.equal(cmd, 'Input.dispatchMouseEvent')
        assert.deepEqual([data.x, data.y], [110, 135])
        state.calls.push(data.type)
        if (state.fail) throw new Error('input failed')
        if (data.type === 'mouseReleased') submit.click()
      },
      async detach() { state.calls.push('detach') }
    }
  }
  const panel = await loadBackground(chrome)
  await panel({ id: 8, url })
  await page.onMessage.emit({ ready: true })
  await host.onMessage.emit({ ready: true })
  page.postMessage = msg => connection.onMessage.emit(msg)
  connection.postMessage = msg => {
    page.onMessage.emit(msg)
    if (msg.submit) page.onMessage.emit(msg) // replay must never trigger a second click
  }
  state.call = async (method = 'generate', options = {}) => {
    await host.onMessage.emit({ id: 'test', method, prompt, ...options })
    return host.messages.at(-1)
  }
  state.messages = host.messages
  state.port = connection
  return state
}

test('respects count and filters old and unrelated tiles', async t => {
  const f = await fixture(t)
  assert.equal((await f.call('status')).status.count, 2)
  assert.equal((await f.call()).done, true)
  assert.deepEqual(f.captured, ['one','two'])
  assert.equal(f.submits, 1)
  assert.deepEqual(f.calls, ['attach', 'mousePressed', 'mouseReleased', 'detach'])
})

const single = 'Nano Banana 3 crop_16_9 x1'
async function apiFixture(t) {
  const f = await fixture(t)
  f.doc.querySelector('.settings-trigger-button').textContent = single
  f.generate = (input = prompt) => f.call('generate', { prompt: input, expectedSettings: single })
  return f
}

test('API returns a new image despite title formatting and a late history load', async t => {
  const f = await apiFixture(t)
  const title = 'Manga sketch of banana'
  f.onAttach = () => f.tile('late-history', title)
  f.onSubmit = () => {
    f.old.remove()
    f.tile('old', title)
    f.tile('new', title)
  }
  assert.equal((await f.generate('manga sketch of banana.')).done, true)
  assert.deepEqual(f.captured, ['new'])
  assert.equal(f.messages.find(m => m.index === 1).data, Buffer.from('sample').toString('base64'))
  assert.equal(f.submits, 1)
})

test('tracks a prompt placeholder through title rewrite, remount and final load', async t => {
  const f = await apiFixture(t)
  f.onSubmit = label => {
    const card = f.doc.createElement('flow-grid-tile-container')
    card.setAttribute('aria-label', label)
    f.doc.body.append(card)
    setTimeout(() => {
      f.tile('result', 'rewritten', card, false)
      setTimeout(() => {
        card.remove()
        const img = f.tile('result', '', undefined, false).querySelector('img')
        setTimeout(() => {
          Object.defineProperty(img, 'complete', { value: true })
          img.dispatchEvent(new f.doc.defaultView.Event('load'))
        }, 10)
      }, 10)
    }, 10)
  }
  assert.equal((await f.generate()).done, true)
  assert.deepEqual(f.captured, ['result'])
})

test('empty x1 project accepts a sole new image after Flow replaces the whole title', async t => {
  const f = await apiFixture(t)
  f.old.remove()
  f.onSubmit = () => f.tile('banana', 'Manga sketch of banana')
  assert.equal((await f.generate('Draw a banana in manga style')).done, true)
  assert.deepEqual(f.captured, ['banana'])
})

test('empty project does not pick the first of two staggered new images', async t => {
  const f = await apiFixture(t)
  f.old.remove()
  f.onSubmit = () => {
    f.tile('other', 'changed')
    setTimeout(() => f.tile('another', 'changed again'), 20)
    f.expire()
  }
  assert.match((await f.generate()).error, /无法确认属于本次提交/)
  assert.deepEqual(f.captured, [])
})

test('a new progress card can complete without a matching title', async t => {
  const f = await apiFixture(t)
  f.old.remove()
  f.onSubmit = () => {
    const card = f.doc.createElement('flow-grid-tile-container')
    card.innerHTML = '<div role="progressbar"></div>'
    f.doc.body.append(card)
    setTimeout(() => f.tile('result', 'Flow generated title', card), 10)
  }
  assert.equal((await f.generate()).done, true)
  assert.deepEqual(f.captured, ['result'])
})

test('refuses ambiguous progress results and ignores an existing pending card', async t => {
  const f = await apiFixture(t)
  f.old.innerHTML = '<progress></progress>'
  f.onSubmit = label => {
    f.tile('previous-job', label, f.old)
    for (const id of ['one', 'two']) {
      const card = f.doc.createElement('flow-grid-tile-container')
      card.setAttribute('aria-busy', 'true')
      f.doc.body.append(card)
      setTimeout(() => {
        card.removeAttribute('aria-busy')
        f.tile(id, 'other', card)
      }, 10)
    }
    f.expire()
  }
  assert.match((await f.generate()).error, /无法确认属于本次提交/)
  assert.deepEqual(f.captured, [])
  assert.equal(f.submits, 1)
})

test('an unrelated new image alone does not qualify as a result', async t => {
  const f = await apiFixture(t)
  f.onSubmit = () => {
    f.tile('other', prompt + ' in another project')
    f.expire()
  }
  assert.match((await f.generate()).error, /无法确认属于本次提交/)
  assert.deepEqual(f.captured, [])
})

test('waits for the busy preview to finish and follows its ID across card replacement', async t => {
  const f = await apiFixture(t)
  let preview = true
  f.onSubmit = () => {
    const card = f.tile('stable', 'preview')
    card.setAttribute('aria-busy', 'true')
    setTimeout(() => {
      card.remove()
      preview = false
      f.tile('stable', 'generated title')
    }, 25)
  }
  assert.equal((await f.generate()).done, true)
  assert.equal(preview, false)
  assert.deepEqual(f.captured, ['stable'])
})

test('a repeated media ID is never returned twice for a multi-image job', async t => {
  const f = await fixture(t)
  f.onSubmit = label => {
    f.tile('first', label)
    f.tile('first', label)
    f.tile('second', label)
  }
  assert.equal((await f.call()).done, true)
  assert.deepEqual(f.captured, ['first', 'second'])
})

test('project switch during PNG encoding prevents returning any pixels', async t => {
  const f = await apiFixture(t)
  const w = f.doc.defaultView
  f.onSubmit = label => f.tile('new', label)
  w.HTMLCanvasElement.prototype.toBlob = cb => {
    w.history.pushState({}, '', '/project/another')
    cb(new w.Blob(['sample']))
  }
  assert.match((await f.generate()).error, /项目已变更/)
  assert.equal(f.messages.some(m => m.data || m.done), false)
})

function agentMode(f) {
  const toggle = f.doc.querySelector('flow-agent-mode-switch button')
  const settings = f.doc.querySelector('.settings-trigger-button')
  settings.remove()
  toggle.setAttribute('aria-pressed', 'true')
  const clicks = []
  toggle.onclick = () => {
    clicks.push('agent')
    setTimeout(() => {
      toggle.setAttribute('aria-pressed', 'false')
      f.doc.body.append(settings)
    }, 10)
  }
  return { toggle, settings, clicks }
}

test('status is read-only and CLI switches the agent off once before filling the prompt', async t => {
  const f = await fixture(t)
  const { clicks } = agentMode(f)
  const { status } = await f.call('status')
  assert.equal(status.directMode, false)
  assert.equal(status.canPrepare, true)
  assert.deepEqual(clicks, [])
  assert.equal((await f.call()).done, true)
  assert.deepEqual(clicks, ['agent'])
  assert.equal(f.submits, 1)
})

test('prepare closes only the agent sidebar, switches mode and reports actual API settings', async t => {
  const f = await apiFixture(t)
  const { toggle, clicks } = agentMode(f)
  toggle.remove()
  const unrelated = f.doc.createElement('button')
  unrelated.textContent = '关闭'
  unrelated.onclick = () => clicks.push('wrong')
  const header = f.doc.createElement('header')
  header.innerHTML = '<button aria-label="打开会话历史记录"></button><button aria-label="智能体设置"></button><button aria-label="关闭"></button>'
  f.doc.body.append(unrelated, header)
  header.lastChild.onclick = () => {
    clicks.push('sidebar')
    header.remove()
    f.doc.querySelector('flow-agent-mode-switch').append(toggle)
  }
  assert.equal((await f.call('status')).status.canPrepare, true)
  const prepared = await f.call('prepare')
  assert.equal(prepared.status.settings, single)
  assert.equal(prepared.status.directMode, true)
  assert.equal(prepared.status.busy, false)
  assert.equal(f.field.textContent, '')
  assert.equal(f.submits, 0)
  assert.deepEqual(f.calls, [])
  f.onSubmit = label => f.tile('result', label)
  assert.equal((await f.generate()).done, true)
  assert.deepEqual(clicks, ['sidebar', 'agent'])
  assert.equal(f.submits, 1)
})

test('video settings switch to images and read the new count without changing the library filter', async t => {
  const f = await fixture(t)
  const settings = f.doc.querySelector('.settings-trigger-button')
  settings.textContent = 'Veo 3 crop_16_9 x2'
  const overlay = f.doc.querySelector('.cdk-overlay-container')
  const library = f.doc.createElement('button')
  library.setAttribute('role', 'radio')
  library.textContent = '图片'
  f.doc.body.append(library)
  const clicks = []
  library.onclick = () => clicks.push('wrong')
  settings.onclick = () => {
    overlay.innerHTML = '<button role="radio" aria-checked="false">图片</button><button role="radio" aria-checked="true">视频</button>'
    const radio = overlay.firstChild
    radio.onclick = () => {
      clicks.push('image')
      radio.setAttribute('aria-checked', 'true')
      setTimeout(() => { settings.textContent = single }, 20)
    }
    radio.onkeydown = e => { if (e.key === 'Escape') overlay.replaceChildren() }
  }
  assert.equal((await f.call('status')).status.canPrepare, true)
  const result = await f.call('prepare')
  assert.equal(result.status.settings, single)
  assert.equal(result.status.count, 1)
  assert.deepEqual(clicks, ['image'])
  assert.equal(f.submits, 0)
})

test('preserves drafts and reference material before and after switching modes', async t => {
  const f = await fixture(t)
  const { toggle, settings, clicks } = agentMode(f)
  f.field.textContent = 'draft'
  assert.match((await f.call()).error, /草稿/)
  assert.equal(f.field.textContent, 'draft')
  f.field.innerHTML = '<img alt="reference">'
  assert.match((await f.call('prepare')).error, /草稿/)
  assert.deepEqual(clicks, [])
  f.field.replaceChildren()
  toggle.onclick = () => {
    toggle.setAttribute('aria-pressed', 'false')
    f.doc.body.append(settings)
    f.field.textContent = 'existing image draft'
  }
  assert.match((await f.call()).error, /草稿/)
  assert.equal(f.field.textContent, 'existing image draft')
  assert.equal(f.submits, 0)
})

test('a disabled switch, ambiguous controls and mode drift after API preflight never submit', async t => {
  const f = await apiFixture(t)
  const { toggle, clicks } = agentMode(f)
  assert.match((await f.generate()).error, /设置已变化/)
  toggle.disabled = true
  assert.match((await f.call()).error, /智能体/)
  toggle.disabled = false
  toggle.after(toggle.cloneNode())
  assert.equal((await f.call('status')).status.canPrepare, false)
  assert.match((await f.call()).error, /无法确认/)
  assert.deepEqual(clicks, [])
  assert.equal(f.field.textContent, '')
  assert.equal(f.submits, 0)
})

test('prepare tolerates a different agent send button and waits for the direct controls', async t => {
  const f = await fixture(t)
  const { toggle, settings } = agentMode(f)
  const generate = f.doc.querySelector('.generate-icon-button')
  generate.remove()
  toggle.onclick = () => {
    toggle.setAttribute('aria-pressed', 'false')
    f.doc.body.append(settings)
    setTimeout(() => f.doc.body.append(generate), 15)
  }
  assert.equal((await f.call('status')).status.canPrepare, true)
  assert.equal((await f.call('prepare')).status.directMode, true)
  assert.equal(f.submits, 0)
})

test('disconnect during an agent transition cancels the job before typing', async t => {
  const f = await fixture(t)
  const { toggle } = agentMode(f)
  toggle.onclick = () => setTimeout(() => f.port.disconnect(), 5)
  await f.call()
  assert.equal(f.field.textContent, '')
  assert.equal(f.submits, 0)
})

test('disconnect prevents submission and simultaneous requests are refused', async t => {
  const f = await fixture(t)
  const first = f.call()
  await delay(10)
  assert.match((await f.call()).error, /执行中/)
  f.port.disconnect()
  await first
  assert.equal(f.submits, 0)
})

test('changing the count before submission cancels the request', async t => {
  const f = await fixture(t)
  const result = f.call()
  await delay(50)
  f.doc.querySelector('.settings-trigger-button').textContent = 'Nano Banana 3 x4'
  assert.match((await result).error, /设置已变化/)
  assert.equal(f.submits, 0)
})

test('changing project during editing stops submission', async t => {
  const f = await fixture(t)
  const result = f.call()
  await delay(50)
  f.doc.defaultView.history.pushState({}, '', '/project/another')
  assert.match((await result).error, /项目已变更/)
  assert.equal(f.submits, 0)
})

test('failed input detaches and never retries', async t => {
  const f = await fixture(t)
  f.fail = true
  assert.match((await f.call()).error, /input failed/)
  assert.deepEqual(f.calls, ['attach','mousePressed','detach'])
  assert.equal(f.submits, 0)
})

test('project changed during attach prevents dispatch', async t => {
  const f = await fixture(t)
  f.onAttach = () => { f.tabUrl = 'https://example.org/' }
  assert.match((await f.call()).error, /项目已变化/)
  assert.deepEqual(f.calls, ['attach','detach'])
})

test('new draft after attach prevents dispatch', async t => {
  const f = await fixture(t)
  f.onAttach = () => { f.field.textContent = 'different' }
  assert.match((await f.call()).error, /提示词/)
  assert.deepEqual(f.calls, ['attach','detach'])
})

test('obscured generate button is never clicked', async t => {
  const f = await fixture(t)
  f.doc.elementFromPoint = () => f.doc.body
  assert.match((await f.call()).error, /遮挡/)
  assert.equal(f.submits, 0)
})

test('popup follows live project data and only changes connection on demand', async t => {
  const dom = new JSDOM(await source('popup.html'), { runScripts: 'outside-only' })
  const w = dom.window
  t.after(() => w.close())
  const el = id => w.document.getElementById(id)
  const requests = []
  let data = { key, tabId: 8, info: { project: 'Google Flow - 林间', settings: '🍌 Nano Banana 3 crop_16_9 x1', count: 1, editor: true, submit: true, directMode: true } }
  w.chrome = { runtime: {
    getManifest: () => ({version: 'test'}),
    sendMessage: async msg => {
      requests.push(msg)
      if (msg.action === 'connect') data.connected = data.ready = true
      if (msg.action === 'disconnect') data.connected = data.ready = false
      return data
    }
  } }
  w.eval(await source('popup.js'))
  await delay(5)
  assert.equal(requests.length, 1)
  assert.equal(requests[0].action, 'read')
  assert.equal(el('state').textContent, '未连接')
  assert.equal(el('model').textContent, 'Nano Banana 3')
  assert.equal(el('project').textContent, '林间')
  assert.equal(el('output').textContent, '16:9   ·   1 张')
  el('toggle').click()
  await delay(5)
  assert.equal(requests.at(-1).tabId, 8)
  assert.equal(el('toggle').getAttribute('aria-checked'), 'true')
  assert.equal(el('state').textContent, '已连接')
  data.info.directMode = false
  data.info.canPrepare = true
  await w.update()
  assert.match(el('notice').textContent, /自动切换/)
  data.busy = true
  await w.update()
  assert.equal(el('state').textContent, '生成中')
  data.busy = false
  el('toggle').click()
  await delay(5)
  assert.equal(el('state').textContent, '未连接')
  data = {}
  await w.update()
  assert.ok(el('toggle').disabled && el('details').hidden)
  assert.match(el('notice').textContent, /打开 Google Flow/)
})

test('all toolbar icons are PNGs at the declared sizes', async () => {
  const m = JSON.parse(await source('manifest.json'))
  assert.deepEqual(m.action.default_icon, m.icons)
  for (const [size, file] of Object.entries(m.icons)) {
    const data = await readFile(new URL('../extension/' + file, import.meta.url))
    assert.equal(data.toString('ascii', 1, 4), 'PNG')
    assert.equal(data.readUInt32BE(16), +size)
    assert.equal(data.readUInt32BE(20), +size)
  }
})

test('API setting mismatch rejects the request before filling the editor', async t => {
  const f = await fixture(t)
  const reply = await f.call('generate', {expectedSettings: 'Nano Banana 3 crop_16_9 x1'})
  assert.match(reply.error, /预检/)
  assert.equal(f.field.textContent, '')
  assert.equal(f.submits, 0)
  assert.deepEqual(f.calls, [])
})
