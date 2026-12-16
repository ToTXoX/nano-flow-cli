const $ = id => document.getElementById(id)
const toggle = $('toggle')
const openFlow = $('open')
$('version').textContent = 'v' + chrome.runtime.getManifest().version
let state, refreshTimer, feedbackTimer, request = 0

function render(data) {
  state = data
  const { connected, ready, paused, info, busy, key, error } = data
  const phase = error ? 'error' : paused ? 'paused' : busy ? 'busy' : ready ? 'on' : connected ? 'pending' : 'off'
  document.body.dataset.state = phase
  $('state').textContent = { error: '连接失败', busy: '生成中', on: '已连接', pending: '连接中', paused: '已暂停', off: '未连接' }[phase]
  toggle.disabled = !connected && !info
  toggle.setAttribute('aria-checked', String(!!connected))
  toggle.title = connected ? '断开本机连接' : '允许本机 CLI 调用当前项目'
  openFlow.querySelector('span').textContent = connected ? '查看项目' : '打开 Flow'
  $('projectLabel').textContent = connected ? '绑定项目' : '当前项目'
  $('details').hidden = !info

  let note = error || ''
  if (!note && paused) note = '正在查看图片，返回项目主页后自动恢复。'
  else if (!note && connected && !ready) note = '正在连接项目主页，开关保持开启。'
  else if (!note && !key) note = '请先打开 Google Flow 项目，再开启连接。'
  else if (!note && !info) note = '请刷新项目页，再打开扩展。'
  else if (!note && busy) note = '正在等待图片，断开连接将中止回传。'
  else if (!note && info.draft) note = '提示框中有草稿，请先处理后再生成。'
  else if (!note && info.canPrepare) note = '生成前将自动切换到直接生图模式，沿用图片设置。'
  else if (!note && !info.directMode) note = '无法识别模式开关，请进入所有媒体并检查侧栏。'
  else if (!note && (!info.editor || !info.submit || !info.count)) note = '请切换到“所有媒体”，检查图片生成设置。'
  $('notice').textContent = note
  $('notice').hidden = !note
  $('command').textContent = error?.includes('flow install') ? 'flow install' : 'flow status'
  if (!info) return
  const title = info.project.replace(/^Google Flow\s*[-–—]\s*/i, '').trim() || 'Google Flow'
  const settings = info.settings || ''
  const ratio = settings.match(/(?:crop_|aspect_ratio_)?(\d+)\s*[_:：/]\s*(\d+)/i)
  const model = settings.replace(/[x×]\s*[1-4]\s*$/i, '').replace(ratio?.[0] || '', '')
    .replace(/^🍌\s*/u, '').trim()
  $('project').textContent = $('project').title = title
  $('model').textContent = $('model').title = model || '—'
  $('output').textContent = [ratio && ratio[1] + ':' + ratio[2], info.count && info.count + ' 张']
    .filter(Boolean).join('   ·   ') || '—'
}

async function update(action = 'read') {
  clearTimeout(refreshTimer)
  const seq = ++request
  if (action !== 'read') toggle.disabled = true
  try {
    const data = await chrome.runtime.sendMessage({ type: 'panel', action, tabId: state?.tabId, key: state?.key })
    if (seq === request) render(data)
  } catch {
    if (seq === request) render({ error: '扩展连接已中断，请重新打开扩展。' })
  }
  if (seq === request) refreshTimer = setTimeout(update, state?.connected && !state.ready && !state.paused ? 300 : 1500)
}

toggle.addEventListener('click', () => update(state.connected ? 'disconnect' : 'connect'))
openFlow.addEventListener('click', async event => {
  if (state?.connected) {
    event.preventDefault()
    await update('focus')
    window.close()
  }
})
$('copy').addEventListener('click', async () => {
  clearTimeout(feedbackTimer)
  try {
    await navigator.clipboard.writeText($('command').textContent)
    $('feedback').textContent = '已复制'
    $('copy').classList.add('success')
  } catch {
    $('feedback').textContent = '复制失败'
  }
  feedbackTimer = setTimeout(() => {
    $('feedback').textContent = '复制命令'
    $('copy').classList.remove('success')
  }, 1600)
})
update()
