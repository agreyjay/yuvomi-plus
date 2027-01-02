const base = '/api/extensions/yuvomi-plus/'
const limit = 8 * 1024 * 1024
// Files from before v3 had fixed contents and no feature list.
const earlier = { 'yuvomi-plus/v1': ['zone-cleaning'], 'yuvomi-plus/v2': ['zone-cleaning', 'expenses'] }

// Feature IDs spell their names, so a new feature needs no change here.
const label = id => id.split('-').map(word => word[0].toUpperCase() + word.slice(1)).join(' ')
const list = ids => new Intl.ListFormat('en').format(ids.map(label))

function element(tag, className, text = '') {
  const node = document.createElement(tag)
  node.className = className
  node.textContent = text
  return node
}

function icon(path) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('width', 20)
  svg.setAttribute('height', 20)
  svg.setAttribute('aria-hidden', 'true')
  const line = document.createElementNS(svg.namespaceURI, 'path')
  line.setAttribute('d', path)
  svg.append(line)
  return svg
}

function sectionRow(title, description, symbol) {
  const row = element('div', 'yp-row')
  const mark = element('span', 'yp-icon')
  mark.append(icon(symbol))
  const text = element('div', 'yp-text')
  text.append(element('h3', '', title), element('p', '', description))
  row.append(mark, text)
  return row
}

export function render(container, { section }) {
  if (section !== 'household') return
  const controller = new AbortController()
  const { signal } = controller
  // Yuvomi loads the page stylesheet only on module pages. Keep the
  // settings stylesheet inside this sheet so it leaves with the controls.
  const style = document.createElement('link')
  style.rel = 'stylesheet'
  style.href = new URL('./style.css', import.meta.url).href
  const panel = element('div', 'yp-backup')
  const saveRow = sectionRow('Create a backup',
    'Save data from every feature you have turned on and can change. Keep the JSON file private.',
    'M4 5a8 3 0 1 0 16 0 8 3 0 1 0-16 0M4 5v14a8 3 0 0 0 16 0V5M4 12a8 3 0 0 0 16 0')
  const download = element('button', 'yp-action', 'Download backup')
  download.prepend(icon('M12 3v12m-5-5 5 5 5-5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4'))
  saveRow.append(download)

  const restoreRow = sectionRow('Restore a backup',
    'Use a file from this household. Restoring replaces the features included in that backup.',
    'M3 11a9 9 0 1 1 2 7M3 4v7h7M12 7v5l3 2')
  const file = document.createElement('input')
  file.type = 'file'
  file.accept = '.json,application/json'
  file.setAttribute('aria-label', 'Choose a JSON backup file, up to 8 MiB')
  const chooser = element('label', 'yp-picker')
  const name = element('span', 'yp-name')
  const detail = element('span', 'yp-detail')
  chooser.append(icon('M2 7V5a2 2 0 0 1 2-2h5l3 3h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7ZM2 10h20'), name, detail, file)
  const restore = element('button', 'yp-action yp-restore', 'Restore backup')
  download.type = restore.type = 'button'
  const controls = element('div', 'yp-controls')
  controls.append(chooser, restore)
  restoreRow.append(controls)
  const status = element('p', 'yp-status')
  status.setAttribute('role', 'status')
  panel.append(saveRow, restoreRow, status)
  const updates = updatePanel(signal)
  container.replaceChildren(style, panel, updates)

  function selectionError(selected) {
    if (!selected.size) return 'This file is empty. Choose a backup from this household.'
    if (selected.size > limit) return 'Choose a backup no larger than 8 MiB.'
    if (!/\.json$/i.test(selected.name)) return 'Choose a JSON backup file.'
    return ''
  }

  function show(message, error = false) {
    status.classList.toggle('yp-error', error)
    status.textContent = message
  }

  function updateSelection() {
    const selected = file.files[0]
    const error = selected ? selectionError(selected) : ''
    name.textContent = selected?.name || 'Choose JSON file'
    detail.textContent = selected ? 'Change' : '8 MiB max'
    chooser.classList.toggle('yp-selected', !!selected)
    restore.disabled = !selected || !!error
    show(error, !!error)
  }
  file.onchange = updateSelection
  updateSelection()

  async function send(action, options) {
    const response = await fetch(base + action, { signal, cache: 'no-store', redirect: 'error', ...options })
    if (!response.ok) throw response
    return response
  }

  async function run(progress, operation) {
    file.disabled = restore.disabled = download.disabled = true
    show(progress)
    try {
      show(await operation())
    } catch (error) {
      if (!signal.aborted) show(error.notice || ({
        400: 'Invalid backup. Choose an unchanged Yuvomi Plus file from this household.',
        401: 'Sign in again.',
        403: 'Turn on Yuvomi Plus and the features to include, with administrator write access to each.',
        409: 'Household data changed. Review the current plan and history before trying again.',
        413: 'The backup exceeds the size limit. Check the proxy limit and the 8 MiB module limit.',
        422: 'This backup is from a different version of Yuvomi Plus. Update the companion and the Yuvomi Plus module, then try again.'
      })[error.status] || 'Could not confirm the result. Check the Plus service before retrying.', true)
    } finally {
      file.disabled = download.disabled = false
      restore.disabled = !file.files.length || !!selectionError(file.files[0])
    }
  }

  download.onclick = () => run('Preparing download…', async () => {
    const response = await send('backup')
    const blob = await response.blob()
    if (!response.headers.has('X-Plus-Version') || !blob.type.includes('application/json')) throw Error()
    const link = document.createElement('a')
    link.download = 'yuvomi-plus-' + new Date().toISOString().slice(0, 10) + '.json'
    link.href = URL.createObjectURL(blob)
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    const included = response.headers.get('X-Plus-Features')
    return 'Download started.' + (included ? ' It includes ' + list(included.split(',')) + '.' : '')
  })

  restore.onclick = () => run('Checking backup…', async () => {
    const selected = file.files[0]
    const current = await send('backup', { method: 'HEAD' })
    const token = current.headers.get('X-Plus-CSRF')
    const version = current.headers.get('X-Plus-Version')
    if (!token || !version) throw Error()
    let data
    try { data = JSON.parse(await selected.text()).data } catch { throw {status:400} }
    if (!/^yuvomi-plus\/v[1-9][0-9]*$/.test(data?.format) || typeof data.origin !== 'string') throw {status:400}
    const saved = earlier[data.format] || (data.format === 'yuvomi-plus/v3' && Object.keys(data.features || {}))
    if (!saved) throw {status:422}
    if (!saved.length) throw {status:400}
    // A companion from before this header needs every feature to be available.
    const available = current.headers.get('X-Plus-Features')?.split(',') || saved
    const replaced = saved.filter(id => available.includes(id))
    const skipped = saved.filter(id => !available.includes(id))
    const kept = available.filter(id => !saved.includes(id))
    if (!replaced.length) throw {notice: 'This backup contains ' + list(saved) + '. Turn that on with administrator write access, then try again.'}
    const question = ['Replace all ' + list(replaced) + ' data with ' + selected.name + '? This cannot be undone.']
    if (skipped.length) question.push('Skipped because it’s turned off or read-only for you: ' + list(skipped) + '.')
    if (kept.length) question.push('Left unchanged because it’s not in this file: ' + list(kept) + '.')
    if (data.origin !== location.origin) question.push('This backup was made at ' + data.origin + '. Continue only if that was this household’s earlier address.')
    if (!confirm(question.join('\n\n'))) return 'Restore cancelled.'
    show('Restoring backup…')
    const response = await send('restore', {
      method: 'POST', body: selected,
      headers: { 'Content-Type': 'application/json', 'X-Plus-CSRF': token, 'X-Plus-Version': version, 'X-Plus-Origin': data.origin }
    })
    if (response.status !== 204) throw Error()
    file.value = ''
    updateSelection()
    return 'Backup restored. Reopen your modules to see the restored data.'
  })
  return () => {
    controller.abort()
    style.remove()
    updates.remove()
    panel.remove()
  }
}

function versionStatus(installed, latest) {
  if (!latest) return 'Check failed'
  if (installed === null) return 'Not installed'
  if (!/^[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$/.test(installed)) return 'Unknown version'
  const local = installed.split('.').map(Number)
  const remote = latest.split('.').map(Number)
  for (let i = 0; i < 3; i++) {
    if (local[i] < remote[i]) return 'Update available'
    if (local[i] > remote[i]) return 'Installed is newer'
  }
  return 'Current'
}

function updatePanel(signal) {
  const panel = element('div', 'yp-backup yp-updates')
  const header = sectionRow('Module updates',
    'Compare installed versions with the main branch on GitHub. Nothing is installed automatically.',
    'M20 11a8 8 0 0 0-14-4L4 9m0-5v5h5M4 13a8 8 0 0 0 14 4l2-2m0 5v-5h-5')
  const check = element('button', 'yp-action', 'Check for updates')
  check.type = 'button'
  header.append(check)
  const results = element('div', 'yp-results')
  const status = element('p', 'yp-status')
  status.setAttribute('role', 'status')
  panel.append(header, results, status)

  function row(id, { installed, latest }) {
    const item = element('div', 'yp-module')
    const text = element('div', '')
    const state = versionStatus(installed, latest)
    const badge = element('span', 'yp-state', state)
    if (state === 'Update available') badge.classList.add('yp-available')
    const version = installed === null ? '—' : installed || 'Unknown'
    text.append(element('strong', '', label(id)), badge,
      element('p', '', 'Installed '+version+'  ·  Latest '+(latest || 'Unavailable')))
    const url = 'https://github.com/agreyjay/yuvomi-plus/tree/main/modules/' + id
    const copy = element('button', 'yp-action yp-copy', 'Copy install URL')
    copy.type = 'button'
    copy.setAttribute('aria-label', 'Copy install URL for ' + label(id))
    copy.onclick = async () => {
      try {
        await navigator.clipboard.writeText(url)
        status.textContent = label(id) + ' URL copied. Paste it in Settings → Modules → Add custom module, review the version and re-enable after replacement.'
      } catch {
        const field = element('input', 'yp-url')
        field.readOnly = true
        field.value = url
        field.setAttribute('aria-label', label(id) + ' install URL')
        status.replaceChildren('Copy the selected URL manually.', field)
        field.focus()
        field.select()
      }
    }
    item.append(text, copy)
    return item
  }

  check.onclick = async () => {
    check.disabled = true
    results.replaceChildren()
    status.textContent = 'Checking GitHub…'
    try {
      const response = await fetch(base + 'updates', { signal, cache: 'no-store', redirect: 'error' })
      if (!response.ok) throw response
      const versions = await response.json()
      const ids = Object.keys(versions).sort((a, b) => (b === 'yuvomi-plus') - (a === 'yuvomi-plus') || a.localeCompare(b))
      results.replaceChildren(...ids.map(id => row(id, versions[id])))
      status.textContent = ids.some(id => !versions[id].latest)
        ? 'Some versions were unavailable. Check the companion’s connection to GitHub and retry.'
        : 'Check complete. To install, paste a copied URL in Settings → Modules → Add custom module. Review the version and re-enable after replacement.'
    } catch (error) {
      if (!signal.aborted) status.textContent = ({
        401: 'Sign in again to check for updates.',
        403: 'An administrator with Yuvomi Plus write access is required.',
        404: 'The update check was not found. Open Yuvomi at its HTTPS address, check the Yuvomi Plus proxy location, and make sure the companion is up to date.'
      })[error.status] || 'Could not check versions. Check the Plus service and retry.'
    } finally {
      check.disabled = false
    }
  }
  return panel
}
