// Runs in the extension's isolated world on flow.google.com.
(() => {
  const editorSelector = 'flow-rich-text-editor .ProseMirror[role="textbox"][contenteditable="true"]'
  const cardSelector = 'flow-grid-tile-container'
  const tileSelector = cardSelector + ' flow-image-tile img[data-media-id]'
  const visible = el => !!el?.getClientRects().length && getComputedStyle(el).visibility !== 'hidden'
  const all = selector => [...document.querySelectorAll(selector)].filter(visible)
  const one = selector => {
    const items = all(selector)
    return items.length === 1 ? items[0] : null
  }
  const clean = value => (value || '').replace(/\s+/g, ' ').trim()
  const text = el => clean(el?.innerText ?? el?.textContent)
  const project = () => location.pathname.match(/^\/((?:u\/\d+\/)?project\/[\w-]+)\/?$/)?.[1]
  const setting = () => one('button.settings-trigger-button')
  const submit = () => one('button.generate-icon-button[type="submit"]')
  const editor = () => one(editorSelector)
  const direct = () => !!one('flow-agent-mode-switch button[aria-pressed="false"]') && !!setting()
  const media = () => [...document.querySelectorAll(tileSelector)]
  const hasDraft = el => !!text(el) || !!el?.querySelector('img,[contenteditable="false"]')
  let job

  function status() {
    return {
      connected: true,
      autoSubmit: true,
      version: chrome.runtime.getManifest().version,
      project: document.title,
      directMode: direct(),
      editor: !!editor(),
      submit: !!submit(),
      draft: hasDraft(editor()),
      settings: text(setting()),
      count: count(),
      visibleImages: media().filter(visible).length,
      busy: !!job
    }
  }

  function checkProject() {
    job.signal.throwIfAborted()
    if (project() !== job.key) throw new Error('Flow 项目已变更，停止执行。')
  }

  async function waitFor(check, timeout, message) {
    const end = Date.now() + timeout
    do {
      checkProject()
      const result = check()
      if (result) return result
      // DOM and load events can wake us even when background timers are throttled.
      await new Promise(resolve => {
        const wake = () => {
          clearTimeout(timer)
          job.wake = null
          job.signal.removeEventListener('abort', wake)
          resolve()
        }
        const timer = setTimeout(wake, 250)
        job.wake = wake
        job.signal.addEventListener('abort', wake, { once: true })
      })
    } while (Date.now() < end)
    throw new Error(typeof message === 'function' ? message() : message)
  }

  function count() {
    return Number(text(setting()).match(/[x×]\s*([1-4])\s*$/i)?.[1] || 0)
  }

  async function checkImageMode() {
    // Known image-only models have an unambiguous label on the closed trigger.
    if (/Nano Banana|\bImagen\b/i.test(text(setting()))) return
    const image = () => all('.cdk-overlay-container button[role="radio"]')
      .find(el => /(?:图片|images?)$/i.test(text(el)))
    if (!image()) setting().click()
    try {
      const radio = await waitFor(image, 4000, '无法确认图片模式，请检查设置菜单。')
      if (radio.getAttribute('aria-checked') !== 'true') throw new Error('请在 Flow 设置中选择图片模式。')
    } finally {
      image()?.dispatchEvent(new KeyboardEvent('keydown', {
        key: 'Escape', code: 'Escape', keyCode: 27, bubbles: true, cancelable: true
      }))
      if (image()) document.querySelector('.cdk-overlay-backdrop.cdk-overlay-backdrop-showing')?.click()
    }
    await waitFor(() => !image(), 3500, '请先关闭设置菜单。')
  }

  async function png(img) {
    const url = new URL(img.currentSrc || img.src)
    if (url.origin !== location.origin || !['https:', 'blob:'].includes(url.protocol))
      throw new Error('图片来源已变化，请在项目中查看结果。')
    // Capture the loaded pixels before Flow recycles or replaces the grid tile.
    const canvas = document.createElement('canvas')
    canvas.width = img.naturalWidth
    canvas.height = img.naturalHeight
    canvas.getContext('2d').drawImage(img, 0, 0)
    const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'))
    if (!blob?.size || blob.size > 20 * 1024 * 1024) throw new Error('图片为空或超过 20 MiB。')
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result.split(',')[1])
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(blob)
    })
  }

  function titleKey(value) {
    const title = clean(value).normalize('NFC')
    return title.replace(/[.!?。！？]+$/u, '').trim().toLowerCase() || title
  }
  const alerts = () => all('[role="alert"],mat-snack-bar-container').map(text)

  // Take the baseline at the final measurement, after the debugger has attached.
  function watchResults(prompt, expected) {
    const initial = new Set(document.querySelectorAll(cardSelector))
    const cardID = card => card.querySelector('flow-image-tile img[data-media-id]')?.dataset.mediaId ||
      card.dataset.mediaId || card.querySelector('flow-image-tile')?.dataset.mediaId
    const known = new Set(media().map(img => img.dataset.mediaId))
    for (const card of initial) {
      const id = cardID(card)
      if (id) known.add(id)
    }
    const busy = card => card.matches('[aria-busy="true"]') ||
      !!card.querySelector('[role="progressbar"],progress,[aria-busy="true"]')
    const before = new Set(alerts())
    const key = titleKey(prompt)
    const pending = new Map()
    const matched = new Set()
    const inferred = new Set()
    const seen = new Set()
    const sent = new Set()
    const acceptUntil = Date.now() + 15000
    let singleSince = 0

    function scan() {
      const cards = document.querySelectorAll(cardSelector)
      for (const card of cards) {
        if (initial.has(card)) continue
        const id = cardID(card)
        if (known.has(id)) {
          pending.delete(card)
          continue
        }
        const same = titleKey(card.getAttribute('aria-label')) === key
        // Follow a pending card to its first ID only. Flow may then replace the
        // entire element or rewrite its title while the image is still loading.
        if (same) pending.set(card, matched)
        else if (!pending.has(card) && Date.now() <= acceptUntil && busy(card)) pending.set(card, inferred)
        if (!id) continue
        seen.add(id)
        pending.get(card)?.add(id)
        pending.delete(card)
      }
      // Empty x1 projects have no history to confuse with a sole new result.
      // Wait briefly for competing cards before relying on that signal alone.
      if (!initial.size && expected === 1 && cards.length === 1 && seen.size === 1 && visible(cards[0]))
        singleSince ||= Date.now()
      else singleSince = 0
      job.wake?.()
    }

    function eligible(id) {
      if (sent.has(id) || known.has(id)) return false
      if (matched.has(id)) return true
      // Count unfinished cards too: the first of two simultaneous results
      // must not win merely because its pixels loaded first.
      if (seen.size !== expected || pending.size || !seen.has(id)) return false
      const field = editor()
      if (!field || hasDraft(field)) return false
      return inferred.has(id) || (singleSince && Date.now() - singleSince >= 1000)
    }

    function next() {
      if (alerts().some(s => !before.has(s) && /失败|出错|无法|不足|error|failed|blocked/i.test(s)))
        throw new Error('Flow 提示生成失败。')
      if (matched.size > expected) throw new Error('匹配的新图片超过预期张数，无法确认归属。')
      for (const img of media()) {
        const id = img.dataset.mediaId
        const card = img.closest(cardSelector)
        if (!eligible(id) || initial.has(card)) continue
        if (img.loading === 'lazy') img.loading = 'eager'
        if (!busy(card) && img.complete && img.naturalWidth && img.naturalHeight) return img
      }
    }

    const observer = new MutationObserver(scan)
    observer.observe(document.body, {
      subtree: true, childList: true,
      attributeFilter: ['data-media-id', 'aria-label', 'aria-busy', 'role', 'src']
    })
    document.addEventListener('load', scan, true)
    return {
      accepted: () => (editor() && !hasDraft(editor())) || matched.size || [...pending.values()].includes(matched),
      next,
      confirm(id) {
        if (!eligible(id) || matched.size > expected) throw new Error('图片归属已变化，停止回传。')
        sent.add(id)
      },
      timeout: () => {
        if ([...seen].some(eligible)) return '新图片尚未加载完成，请将 Flow 项目页切到前台。'
        if (seen.size > sent.size) return '检测到新图片，但无法确认属于本次提交。'
        return '未等到全部新图片。'
      },
      stop() {
        observer.disconnect()
        document.removeEventListener('load', scan, true)
      }
    }
  }

  async function generate(prompt, send, expectedSettings) {
    if (typeof prompt !== 'string' || !clean(prompt) || prompt.length > 10000) throw new Error('请检查提示词。')
    if (!direct()) throw new Error('请收起侧栏、关闭 Flow 智能体并切到图片模式。')
    if (!editor() || !submit()) throw new Error('请打开 Flow 项目的所有媒体页面。')
    if (hasDraft(editor())) throw new Error('提示框中已有内容，请先处理草稿。')
    await checkImageMode()
    const expected = count()
    const settings = text(setting())
    if (expectedSettings && settings !== expectedSettings) throw new Error('API 预检后生成设置已变化，未提交。')
    if (!expected) throw new Error('未识别网页输出张数，未提交。')
    const field = editor()
    job.signal.throwIfAborted()
    if (!direct() || !field || hasDraft(field)) throw new Error('页面或草稿状态已变化。')
    field.focus()
    if (document.activeElement !== field) throw new Error('提示框未获得焦点，请将项目页切到前台。')
    const data = new DataTransfer()
    data.setData('text/plain', prompt)
    field.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
    if (!hasDraft(field)) document.execCommand('insertText', false, prompt)
    // ProseMirror updates the DOM before Flow has committed the editor state.
    // Leave time for its input handlers, then verify the live button and draft again.
    await new Promise(resolve => setTimeout(resolve, 900))
    const button = await waitFor(() => {
      const btn = submit()
      return text(field) === clean(prompt) && btn && !btn.disabled && btn.getAttribute('aria-disabled') !== 'true' && btn
    }, 5000, '提示词写入未确认或生成不可用，未点击生成。')
    if (!direct() || editor() !== field || text(setting()) !== settings || job.key !== project())
      throw new Error('生成设置已变化，未提交。')

    job.signal.throwIfAborted()
    if (document.activeElement !== field || !button.isConnected) throw new Error('编辑器焦点已变化，未提交。')
    const measure = () => {
      job.signal.throwIfAborted()
      if (project() !== job.key || !direct() || text(setting()) !== settings ||
          field !== editor() || document.activeElement !== field || text(field) !== clean(prompt) ||
          submit() !== button || button.disabled || button.getAttribute('aria-disabled') === 'true')
        throw new Error('项目、提示词或生成设置已变化，未提交。')
      const rect = button.getBoundingClientRect()
      const x = rect.x + rect.width / 2
      const y = rect.y + rect.height / 2
      if (!button.contains(document.elementFromPoint(x, y))) throw new Error('生成按钮被遮挡，请检查页面。')
      return { x, y }
    }
    measure()
    job.measure = () => {
      const point = measure()
      job.results = watchResults(prompt, expected)
      return point
    }
    send({ submit: true })
    const reply = await waitFor(() => job.clickResult, 10000, '自动点击超时。')
    if (reply.error) throw new Error(reply.error)
    const results = job.results
    await waitFor(results.accepted, 15000, '网页未确认提交。')
    const deadline = Date.now() + 150000
    for (let index = 1; index <= expected; index++) {
      const img = await waitFor(results.next, deadline - Date.now(), results.timeout)
      const id = img.dataset.mediaId
      const data = await png(img)
      checkProject()
      results.confirm(id)
      send({ index, count: expected, data })
    }
    send({ done: true, count: expected })
  }

  chrome.runtime.onMessage.addListener((msg, sender, respond) => {
    if (sender.id !== chrome.runtime.id) return
    if (msg.method === 'inspect') {
      if (project() && project() === msg.key) respond(status())
      return
    }
    if (msg.method !== 'measure' || !job?.measure || msg.id !== job.id) return
    try {
      const point = job.measure()
      job.measure = null
      job.submitted = true
      respond(point)
    } catch (err) {
      respond({ error: err.message })
    }
  })

  chrome.runtime.onConnect.addListener(port => {
    if (port.sender?.id !== chrome.runtime.id || !project() || port.name !== project()) return port.disconnect()
    const controller = new AbortController()
    port.onDisconnect.addListener(() => controller.abort())
    port.onMessage.addListener(async msg => {
      const send = fields => {
        if (!controller.signal.aborted) port.postMessage({ id: msg.id, ...fields })
      }
      if (msg.method === 'clicked') {
        if (job && job.id === msg.id && job.signal === controller.signal) {
          job.clickResult = msg
          job.wake?.()
        }
        return
      }
      if (port.name !== project()) return send({ error: '项目已切换，请重新绑定。' })
      if (msg.method === 'status') return send({ status: status() })
      if (msg.method !== 'generate' || job) return send({ error: '已有任务执行中，未重复提交。' })
      job = { id: msg.id, key: port.name, signal: controller.signal }
      try {
        await generate(msg.prompt, send, msg.expectedSettings)
      } catch (err) {
        send({ error: err.message + (job.submitted ? ' 请先检查项目再决定是否重试。' : '') })
      } finally {
        job.results?.stop()
        job = null
      }
    })
    port.postMessage({ ready: true })
  })
})()
