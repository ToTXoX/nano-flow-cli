// A short-lived port belongs to a single task in this top-level document.
let running
chrome.runtime.onConnect.addListener(port => {
  if (port.name !== 'nano-flow' || port.sender?.id !== chrome.runtime.id) return
  let task
  port.onDisconnect.addListener(() => {
    void chrome.runtime.lastError
    if (task) {
      task.closed = true
      task.driver.cancel()
      task.ack?.({ error: '连接中断' })
    }
  })
  async function pump(msg) {
    const send = reply => port.postMessage({ ...reply, id: msg.id })
    if (running || !msg.expectedProject) return send({ error: '已有任务执行中或项目未确认。' })
    const driver = createFlowDriver('https://flow.google.com', msg.expectedProject)
    running = task = { driver, id: msg.id }
    try {
      let result = await driver.begin(msg)
      while (!task.closed) {
        if (result.status) result.status.projectKey = msg.expectedProject
        send(result)
        if (result.status || result.error || result.done) return
        if (result.submit) {
          result = await new Promise(resolve => { task.ack = resolve })
          if (task.closed) return
          result = await driver.clicked(msg.id, result.error)
        } else {
          result = await driver.next()
        }
      }
    } finally {
      driver.cancel()
      if (running === task) running = undefined
    }
  }
  port.onMessage.addListener(msg => {
    if (!task) {
      pump(msg).catch(() => { if (!task?.closed) port.disconnect() })
    } else if (msg.id === task.id && msg.method === 'clicked') {
      task.ack?.(msg)
    }
  })
})

chrome.runtime.onMessage.addListener((msg, sender, respond) => {
  if (sender.id === chrome.runtime.id && msg.method === 'measure' && running?.id === msg.id) {
    respond(running.driver.measure(msg.id))
  }
})
