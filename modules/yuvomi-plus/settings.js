const base = '/api/extensions/yuvomi-plus/'

export function render(container, { section }) {
  if (section !== 'household') return
  const controller = new AbortController()
  const { signal } = controller
  const element = (tag, text) => {
    const node = document.createElement(tag)
    node.textContent = text
    return node
  }
  const download = element('button', 'Download backup')
  const restore = element('button', 'Restore backup')
  download.type = restore.type = 'button'
  const file = document.createElement('input')
  file.type = 'file'
  file.accept = '.json,application/json'
  file.style.maxWidth = '100%'
  file.setAttribute('aria-label', 'Yuvomi Plus backup file')
  const chooser = element('p', '')
  chooser.append(file)
  const status = element('p', '')
  status.setAttribute('role', 'status')
  container.replaceChildren(
    element('h3', 'Backup & restore'),
    element('p', 'Save the Zone Cleaning plan, assignments and full history. Both modules must be enabled. Keep the JSON file private.'),
    download,
    element('p', 'Restore a backup from this household. This replaces all current Yuvomi Plus data.'),
    chooser, restore, status
  )
  restore.disabled = true
  file.onchange = () => {
    restore.disabled = !file.files.length
    status.textContent = ''
  }

  async function send(action, options) {
    const response = await fetch(base + action, { signal, cache: 'no-store', redirect: 'error', ...options })
    if (!response.ok) throw response
    return response
  }

  async function run(operation) {
    file.disabled = restore.disabled = download.disabled = true
    status.textContent = 'Working…'
    try {
      status.textContent = await operation()
    } catch (error) {
      if (!signal.aborted) status.textContent = ({
        400: 'Invalid backup. Choose an unchanged Yuvomi Plus file from this household.',
        401: 'Sign in again.',
        403: 'Check that Yuvomi Plus and Zone Cleaning are enabled and you have administrator write access to both.',
        409: 'Cleaning data changed. Review the current plan and history before trying again.',
        413: 'The backup exceeds the size limit. Check the proxy limit and the 8 MiB module limit.'
      })[error.status] || 'Could not confirm the result. Check Zone Cleaning and the Plus service before retrying.'
    } finally {
      file.disabled = download.disabled = false
      restore.disabled = !file.files.length
    }
  }

  download.onclick = () => run(async () => {
    const response = await send('backup')
    const blob = await response.blob()
    if (!response.headers.has('X-Plus-Version') || !blob.type.includes('application/json')) throw Error()
    const link = document.createElement('a')
    link.download = 'yuvomi-plus-' + new Date().toISOString().slice(0, 10) + '.json'
    link.href = URL.createObjectURL(blob)
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    return 'Download started.'
  })

  restore.onclick = () => run(async () => {
    const selected = file.files[0]
    if (selected.size > 8 * 1024 * 1024) return 'Choose a file up to 8 MiB.'
    const current = await send('backup', { method: 'HEAD' })
    const token = current.headers.get('X-Plus-CSRF')
    const version = current.headers.get('X-Plus-Version')
    if (!token || !version) throw Error()
    if (!confirm('Replace the current plan and all cleaning history with ' + selected.name + '? This cannot be undone.')) return 'Restore cancelled.'
    const response = await send('restore', {
      method: 'POST', body: selected,
      headers: { 'Content-Type': 'application/json', 'X-Plus-CSRF': token, 'X-Plus-Version': version }
    })
    if (response.status !== 204) throw Error()
    file.value = ''
    return 'Backup restored. Reopen Zone Cleaning to see the restored data.'
  })
  return () => controller.abort()
}
