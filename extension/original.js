// Runs in the page world because Flow creates and clicks a detached download
// link. Arm only for the specific original-size menu action marked by flow.js.
(() => {
  const installed = Symbol.for('nano-flow.original')
  if (document[installed]) return
  document[installed] = true
  let pending
  document.addEventListener('click', event => {
    const option = event.target.closest?.('button[role="menuitem"][data-flow-original]')
    const token = option?.dataset.flowOriginal
    if (pending || !/^[a-f0-9]{8}:[a-f0-9-]{36}$/i.test(token || '')) return
    const prefix = token.slice(0, 8).toLowerCase()
    const proto = HTMLAnchorElement.prototype
    const original = proto.click
    const descriptor = Object.getOwnPropertyDescriptor(proto, 'click')
    function restore() {
      clearTimeout(timer)
      document.removeEventListener('nano-flow-cancel', cancel)
      if (proto.click === capture) {
        if (descriptor) Object.defineProperty(proto, 'click', descriptor)
        else delete proto.click
      }
      pending = false
    }
    function cancel(e) {
      if (e.detail === token) restore()
    }
    function capture(...args) {
      // Never consume other downloads, including other Flow images.
      const name = this.download || ''
      if (!name.toLowerCase().replace(/\.(?:jpe?g|png)$/, '').endsWith('_' + prefix) ||
          !this.href.startsWith('blob:' + location.origin + '/'))
        return original.apply(this, args)
      restore()
      // Start reading before Flow revokes the temporary object URL.
      const ready = file => document.dispatchEvent(new CustomEvent('nano-flow-file', { detail: { token, file } }))
      fetch(this.href).then(r => r.ok ? r.blob() : null).then(ready, () => ready(null))
    }
    pending = true
    const timer = setTimeout(restore, 20000)
    document.addEventListener('nano-flow-cancel', cancel)
    proto.click = capture
  }, true)
})()
