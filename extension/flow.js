// One isolated world per Flow document. Only the Go driver can request a click.
const createFlowDriver = (origin, key) => {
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
  const project = () => location.origin === origin && location.pathname.match(/^\/((?:u\/\d+\/)?project\/[\w-]+)\/?$/)?.[1]
  const setting = () => one('button.settings-trigger-button')
  const submit = () => one('button.generate-icon-button[type="submit"]')
  const editor = () => one(editorSelector)
  const modeSwitch = () => one('flow-agent-mode-switch button[aria-pressed]')
  const direct = () => modeSwitch()?.getAttribute('aria-pressed') === 'false' && !!setting()
  const imageModel = () => /^(?:Nano Banana|Imagen)\b/i.test(modelOf(text(setting())))
  const label = el => clean(el.getAttribute('aria-label') || el.getAttribute('title') || text(el))
  const enabled = el => el && !el.disabled && el.getAttribute('aria-disabled') !== 'true'
  const media = () => [...document.querySelectorAll(tileSelector)]
  const ingredients = el => [...(el?.closest('flow-base-prompt-box')?.querySelectorAll('flow-ingredient-chip') || [])]
  const hasInput = el => !!text(el) || !!el?.querySelector('img,[contenteditable="false"]')
  const hasDraft = el => hasInput(el) || ingredients(el).length > 0
  let job

  // Only close the agent header. Other dialogs and library panels also use "Close".
  function sidebarClose() {
    const buttons = all('button')
    const history = buttons.filter(b => /^(打开会话历史记录|Open (?:chat|conversation|session) history)$/i.test(label(b)))
    if (history.length !== 1) return null
    for (let header = history[0].parentElement; header && header !== document.body; header = header.parentElement) {
      if (header.querySelector(editorSelector)) return null
      const controls = buttons.filter(b => header.contains(b))
      if (!controls.some(b => /^(智能体设置|(?:Flow )?Agent settings)$/i.test(label(b)))) continue
      const close = controls.filter(b => /^(关闭|Close)$/i.test(label(b)))
      if (close.length) return close.length === 1 ? close[0] : null
    }
    return null
  }

  function status() {
    const field = editor()
    const settings = text(setting())
    const isDirect = direct()
    const toggle = modeSwitch()
    const draft = hasDraft(field)
    const switchable = toggle ? toggle.getAttribute('aria-pressed') === 'true' && enabled(toggle) : enabled(sidebarClose())
    const canPrepare = field && !draft && (isDirect ? !imageModel() && enabled(setting()) && submit() : switchable)
    return {
      connected: true,
      autoSubmit: true,
      originalImages: true,
      project: document.title,
      directMode: isDirect,
      canPrepare: !!canPrepare,
      editor: !!field,
      submit: !!submit(),
      draft,
      settings,
      modelName: modelOf(settings),
      aspectRatio: ratioOf(settings),
      count: count(settings),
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

  // Keep the original settings string for the pre-submit checks. A new icon
  // can hide the exact ratio without changing the model or batch size.
  const countPattern = /(?:^|\s)[x×]\s*(\d+)(?=\s|$)/gi
  const numericRatio = /(?:\b(?:crop|aspect_ratio)_|\b)([1-9]\d?)\s*[_:：/]\s*([1-9]\d?)\b/i
  const ratioIcons = { crop_square: '1:1', crop_portrait: '3:4', crop_landscape: '4:3' }

  function modelOf(value) {
    return clean(value.replace(/^🍌/u, '').replace(countPattern, ' ')
      .replace(numericRatio, ' ').replace(/\b(?:crop|aspect_ratio)_[\w-]+/gi, ' '))
  }

  function count(value = text(setting())) {
    const matches = [...value.matchAll(countPattern)]
    return matches.length === 1 && /^[1-4]$/.test(matches[0][1]) ? Number(matches[0][1]) : 0
  }

  function ratioOf(value) {
    const m = value.match(numericRatio)
    if (m) return m[1] + ':' + m[2]
    const icon = value.match(/\bcrop_\w+\b/i)?.[0].toLowerCase()
    return ratioIcons[icon] || ''
  }

  function checkEmpty() {
    checkProject()
    const field = editor()
    if (!field || (direct() && !submit())) throw new Error('请打开 Flow 项目的所有媒体页面，确保只有一个提示框。')
    if (hasDraft(field)) throw new Error('提示框中已有内容，请先处理草稿。')
  }

  async function prepareImage(allowSwitch = true) {
    checkEmpty()
    if (!direct() && !allowSwitch) throw new Error('API 预检后生成设置已变化，未提交。')
    if (!modeSwitch()) {
      const close = sidebarClose()
      if (!enabled(close)) throw new Error('无法确认智能体侧栏，请收起侧栏后再试。')
      close.click()
      await waitFor(() => modeSwitch() && editor() && (!direct() || submit()) && !sidebarClose(),
        4000, '未能收起智能体侧栏，未提交。')
      checkEmpty()
    }
    const toggle = modeSwitch()
    if (allowSwitch && toggle?.getAttribute('aria-pressed') === 'true' && enabled(toggle)) {
      toggle.click()
      await waitFor(() => direct() && editor() && submit(), 5000, '未能关闭 Flow 智能体，未提交。')
      checkEmpty()
    }
    if (!direct()) throw new Error('无法确认直接生图模式，请检查 Flow 智能体开关。')
    if (imageModel()) {
      await waitFor(() => direct() && imageModel() && count(), 3500, '图片设置未就绪，未提交。')
      checkEmpty()
      return
    }

    // Use the settings radio group, never the media library's Images filter.
    const image = () => {
      const radios = all('.cdk-overlay-container button[role="radio"]')
        .filter(el => /(?:图片|images?)$/i.test(label(el)))
      return radios.length === 1 ? radios[0] : null
    }
    if (!image() && enabled(setting())) setting().click()
    try {
      const radio = await waitFor(image, 4000, '无法确认图片模式，请检查设置菜单。')
      if (radio.getAttribute('aria-checked') !== 'true') {
        checkEmpty()
        if (!allowSwitch || !direct() || !enabled(radio) || radio.getAttribute('aria-checked') !== 'false')
          throw new Error('无法安全切换到图片模式，未提交。')
        radio.click()
        await waitFor(() => direct() && (imageModel() || image()?.getAttribute('aria-checked') === 'true'),
          4000, '未能切换到图片模式，未提交。')
      }
    } finally {
      if (!job.signal.aborted && project() === job.key) {
        image()?.dispatchEvent(new KeyboardEvent('keydown', {
          key: 'Escape', code: 'Escape', keyCode: 27, bubbles: true, cancelable: true
        }))
        if (image()) one('.cdk-overlay-backdrop.cdk-overlay-backdrop-showing')?.click()
      }
    }
    await waitFor(() => !image() && direct() && editor() && submit() && count() &&
      !/\bVeo\b|视频|\bvideo\b/i.test(text(setting())), 3500, '图片设置未就绪，未提交。')
    checkEmpty()
  }

  async function selectRatio(ratio, original) {
    if (!ratio || ratioOf(original) === ratio) return
    const trigger = () => one('.cdk-overlay-container flow-aspect-ratio-menu button')
    const value = b => ratioOf(label(b) + ' ' + text(b))
    const items = () => all('.cdk-overlay-container button[role="menuitemradio"]').filter(value)
    const unchanged = () => {
      checkEmpty()
      if (!direct() || text(setting()) !== original) throw new Error('切换比例前网页设置已变化，未提交。')
    }
    unchanged()
    if (!trigger() && enabled(setting())) setting().click()
    try {
      const menu = await waitFor(trigger, 3500, '找不到宽高比菜单，未提交。')
      unchanged()
      if (!enabled(menu)) throw new Error('宽高比菜单不可用，未提交。')
      menu.click()
      const choices = await waitFor(() => items().length && items(), 3500, '未读取到可用比例，未提交。')
      const matches = choices.filter(b => enabled(b) && value(b) === ratio)
      if (matches.length !== 1)
        throw new Error('无法选择比例 ' + ratio + '，当前可选 ' + choices.filter(enabled).map(value).join('、') + '。')
      unchanged()
      matches[0].click()
      await waitFor(() => ratioOf(text(setting())) === ratio, 4000, '未确认所选图片比例，未提交。')
    } finally {
      if (!job.signal.aborted && project() === job.key) {
        for (const el of [items()[0], trigger()]) {
          if (el?.isConnected) el.dispatchEvent(new KeyboardEvent('keydown', {
            key: 'Escape', code: 'Escape', keyCode: 27, bubbles: true, cancelable: true
          }))
        }
        if (trigger()) one('.cdk-overlay-backdrop.cdk-overlay-backdrop-showing')?.click()
      }
    }
    await waitFor(() => !trigger() && !items().length, 3500, '请关闭宽高比菜单。')
    checkEmpty()
    const current = text(setting())
    if (!direct() || ratioOf(current) !== ratio || !modelOf(original) ||
        modelOf(original) !== modelOf(current) || count(original) !== count(current))
      throw new Error('切换比例时模型或张数已变化，未提交。')
  }

  async function referenceFiles(refs) {
    if (!Array.isArray(refs) || refs.length > 4) throw new Error('最多支持 4 张参考图。')
    const files = []
    let size = 0
    for (const ref of refs) {
      const type = ref?.mimeType
      if (!['image/png', 'image/jpeg', 'image/webp'].includes(type) || !ref.data)
        throw new Error('参考图须为 PNG、JPEG 或 WebP。')
      const binary = atob(ref.data)
      size += binary.length
      if (size > 12 * 1024 * 1024) throw new Error('参考图合计超过 12 MiB。')
      const bytes = new Uint8Array(binary.length)
      for (let i = 0; i < bytes.length; i++) bytes[i] = binary.charCodeAt(i)
      const file = new File([bytes], 'reference-' + (files.length + 1) + '.' + type.slice(6), { type })
      const decoded = await createImageBitmap(file).catch(() => null)
      if (!decoded) throw new Error('第 ' + (files.length + 1) + ' 张参考图解码失败，未上传。')
      decoded.close()
      files.push(file)
    }
    return files
  }

  function referenceSource(chip) {
    const img = chip.querySelector('flow-image-ingredient-chip img')
    if (!img?.complete || !img.naturalWidth || chip.querySelector('[role="progressbar"],[aria-busy="true"]')) return ''
    return img.currentSrc || img.src
  }

  function sameReferences(field, sources) {
    const current = ingredients(field)
    return current.length === sources.length && current.every((chip, i) => referenceSource(chip) === sources[i])
  }

  async function attachReferences(files, settings) {
    const sources = []
    const before = new Set(alerts())
    const end = Date.now() + 30000
    for (const file of files) {
      checkProject()
      const field = editor()
      if (!direct() || text(setting()) !== settings || !field || hasInput(field) || !sameReferences(field, sources))
        throw new Error('上传前项目设置、草稿或素材已变化，未提交。')
      const transfer = new DataTransfer()
      transfer.items.add(file)
      field.focus()
      field.dispatchEvent(new ClipboardEvent('paste', { clipboardData: transfer, bubbles: true, cancelable: true }))
      const src = await waitFor(() => {
        if (alerts().some(s => !before.has(s) && /失败|出错|无法|不支持|error|failed|blocked/i.test(s)))
          throw new Error('Flow 提示参考图上传失败，未提交。')
        const current = ingredients(editor())
        if (current.length > sources.length + 1) throw new Error('检测到额外素材，未提交。')
        if (current.length === sources.length + 1) return referenceSource(current[current.length - 1])
      }, end - Date.now(), '未确认参考图已添加到提示框，未提交。请检查 Flow 素材栏。')
      sources.push(src)
    }
    return sources
  }

  // Only the tile's ID is used. Its img.src is a resized preview.
  async function originalFile(img) {
    const id = img.dataset.mediaId
    const card = img.closest(cardSelector)
    const menu = () => all('.cdk-overlay-container button[role="menuitem"]')
    const unique = pattern => {
      const choices = menu().filter(el => enabled(el) && pattern.test(label(el)))
      return choices.length === 1 && choices[0]
    }
    const checkTile = () => {
      checkProject()
      if (!img.isConnected || img.dataset.mediaId !== id || img.closest(cardSelector) !== card)
        throw new Error('结果卡片已变化，停止下载。')
    }
    checkTile()
    if (!/^[\da-f]{8}/i.test(id) || menu().length) throw new Error('无法确认原图或已有菜单打开，停止下载。')
    const more = card.querySelectorAll('button.mat-mdc-menu-trigger')
    if (more.length !== 1 || !enabled(more[0])) throw new Error('未找到结果卡片的下载菜单。')
    more[0].click()
    const download = await waitFor(() => unique(/(?:^|\s)(?:下载|download)$/i), 3000, '未找到 Flow 下载入口。')
    checkTile()
    download.click()
    const option = await waitFor(() => unique(/原始大小|原始尺寸|\boriginal(?: size| resolution)?\b/i),
      3000, '未找到原始大小选项，未返回预览图。')
    checkTile()
    const token = id.slice(0, 8) + ':' + crypto.randomUUID()
    const signal = job.signal
    const file = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => finish(null), 20000)
      const abort = () => finish(null)
      function receive(e) {
        if (e.detail?.token === token) finish(e.detail.file)
      }
      function finish(blob) {
        clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        document.removeEventListener('nano-flow-file', receive)
        document.dispatchEvent(new CustomEvent('nano-flow-cancel', { detail: token }))
        if (blob) resolve(blob)
        else reject(new Error('未收到 Flow 原始文件，请到项目中下载原始大小。'))
      }
      document.addEventListener('nano-flow-file', receive)
      signal.addEventListener('abort', abort, { once: true })
      option.dataset.flowOriginal = token
      try { option.click() } finally { delete option.dataset.flowOriginal }
    })
    checkProject()
    if (!['image/jpeg','image/png','application/octet-stream',''].includes(file.type) ||
        !file.size || file.size > 20 * 1024 * 1024)
      throw new Error('原图格式无效或超过 20 MiB，请在项目中下载原始大小。')
    return file
  }

  async function readOriginal(img) {
    const file = await originalFile(img)
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result.split(',')[1])
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(file)
    })
  }

  function titleKey(value) {
    const title = clean(value).normalize('NFC')
    return title.replace(/[.!?。！？]+$/u, '').trim().toLowerCase() || title
  }
  const alerts = () => all('[role="alert"],mat-snack-bar-container').map(text)

  // Take the baseline at the final measurement before the trusted click.
  function watchResults(prompt, expected, sources) {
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
      if (!sources.length && !initial.size && expected === 1 && cards.length === 1 && seen.size === 1 && visible(cards[0]))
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
        if (!eligible(id) || initial.has(card) || sources.includes(img.currentSrc || img.src)) continue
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

  async function generate({ prompt, expectedSettings, aspectRatio, references = [] }, send) {
    if (aspectRatio && !/^[1-9]\d?:[1-9]\d?$/.test(aspectRatio)) throw new Error('图片比例无效。')
    if (typeof prompt !== 'string' || !clean(prompt) || prompt.length > 10000) throw new Error('请检查提示词。')
    const files = await referenceFiles(references)
    await prepareImage(!expectedSettings)
    const expected = count()
    const original = text(setting())
    if (expectedSettings && original !== expectedSettings) throw new Error('API 预检后生成设置已变化，未提交。')
    if (!expected) throw new Error('未识别网页输出张数，未提交。')
    await selectRatio(aspectRatio, original)
    const settings = text(setting())
    const sources = await attachReferences(files, settings)
    const field = editor()
    job.signal.throwIfAborted()
    if (!direct() || !field || hasInput(field) || !sameReferences(field, sources) || text(setting()) !== settings) throw new Error('页面或草稿状态已变化。')
    field.focus()
    if (document.activeElement !== field) throw new Error('提示框未获得焦点，请将项目页切到前台。')
    const data = new DataTransfer()
    data.setData('text/plain', prompt)
    field.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
    if (!hasInput(field)) document.execCommand('insertText', false, prompt)
    // ProseMirror updates the DOM before Flow has committed the editor state.
    // Leave time for its input handlers, then verify the live button and draft again.
    await new Promise(resolve => setTimeout(resolve, 900))
    const button = await waitFor(() => {
      const btn = submit()
      return text(field) === clean(prompt) && btn && !btn.disabled && btn.getAttribute('aria-disabled') !== 'true' && btn
    }, 5000, '提示词写入未确认或生成不可用，未点击生成。')
    if (!direct() || editor() !== field || text(setting()) !== settings || !sameReferences(field, sources) || job.key !== project())
      throw new Error('生成设置已变化，未提交。')

    job.signal.throwIfAborted()
    if (document.activeElement !== field || !button.isConnected) throw new Error('编辑器焦点已变化，未提交。')
    const measure = () => {
      job.signal.throwIfAborted()
      if (project() !== job.key || !direct() || text(setting()) !== settings ||
          field !== editor() || !sameReferences(field, sources) || document.activeElement !== field || text(field) !== clean(prompt) ||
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
      job.results = watchResults(prompt, expected, sources)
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
      const data = await readOriginal(img)
      checkProject()
      results.confirm(id)
      send({ index, count: expected, original: true, data })
    }
    send({ done: true, count: expected })
  }

  // Yield one reply at a time, including the final pre-click checkpoint.
  const queue = []
  let waiting
  function send(message) {
    if (!waiting) return queue.push(message)
    const resolve = waiting
    waiting = null
    resolve(message)
  }
  function next() {
    if (queue.length) return Promise.resolve(queue.shift())
    return new Promise(resolve => { waiting = resolve })
  }
  async function run(msg) {
    try {
      if (msg.method === 'prepare') {
        await prepareImage()
        checkEmpty()
        if (!direct() || !count()) throw new Error('图片设置已变化，请检查项目。')
        send({ status: { ...status(), busy: false } })
      } else {
        await generate(msg, send)
      }
    } catch (err) {
      send({ error: err.message + (job.submitted ? ' 请先检查项目再决定是否重试。' : '') })
    } finally {
      job.results?.stop()
      job = null
    }
  }
  return {
    begin(msg) {
      if (project() !== key) return { error: '项目已切换，请重新绑定。' }
      if (job || waiting || queue.length) return { error: '已有任务执行中，未重复提交。' }
      if (msg.method === 'status') return { status: status() }
      if (!['generate', 'generateWithOptions', 'prepare'].includes(msg.method)) return { error: '请求无效。' }
      const controller = new AbortController()
      job = { id: msg.id, key, controller, signal: controller.signal }
      void run(msg)
      return next()
    },
    measure(id) {
      if (!job?.measure || id !== job.id) return { error: '无法确认生成请求。' }
      try {
        const measure = job.measure
        job.measure = null
        const point = measure()
        job.submitted = true
        return point
      } catch (err) {
        return { error: err.message }
      }
    },
    clicked(id, error) {
      if (!job || id !== job.id || job.clickResult) return { error: '点击确认已过期。' }
      job.clickResult = { error }
      job.wake?.()
      return next()
    },
    next,
    cancel() { job?.controller.abort() }
  }
}
