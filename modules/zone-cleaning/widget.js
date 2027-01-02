import { request } from './client.js'
import { schedule } from './schedule.js'

function part(parent, name, text = '') {
  const node = document.createElement('span')
  node.className = 'zcw-' + name
  node.textContent = text
  parent.append(node)
  return node
}

export async function renderWidget(container, { app, signal, size }) {
  const data = await request(signal)
  const rows = schedule(data, data.day)
  const complete = rows.filter(row => row.done).length
  const next = rows.find(row => !row.done)
  const pending = (data.routines || []).filter(r => {
    const status = data.routineStatus[r.id]
    return !status.offDay && !status.done
  }).length

  // The module page stylesheet isn't automatically loaded on the dashboard.
  const style = document.createElement('link')
  style.rel = 'stylesheet'
  style.href = new URL('./style.css', import.meta.url).href
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'zcw' + (size?.endsWith('x1') ? ' zcw-short' : '')
  button.onclick = () => app.navigate('/m/zone-cleaning')

  const header = part(button, 'header')
  const seal = part(header, 'seal')
  seal.setAttribute('aria-hidden', 'true')
  const home = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  home.setAttribute('viewBox', '0 0 24 24')
  const path = document.createElementNS(home.namespaceURI, 'path')
  path.setAttribute('d', 'M3 10L12 3L21 10V21H15V14H9V21H3Z')
  path.setAttribute('fill', 'none')
  path.setAttribute('stroke', 'currentColor')
  path.setAttribute('stroke-width', '2')
  path.setAttribute('stroke-linejoin', 'round')
  home.append(path)
  seal.append(home)
  part(header, 'title', 'Cleaning today')
  if (rows.length) {
    part(header, 'count', complete + ' / ' + rows.length)
    const track = part(button, 'track')
    track.setAttribute('aria-hidden', 'true')
    part(track, 'fill').style.width = (100 * complete / rows.length) + '%'
  }

  const body = part(button, 'body')
  if (next) {
    part(body, 'label', 'Up next')
    part(body, 'task', next.t.name)
    part(body, 'room', next.r.name)
  } else {
    part(body, 'task', rows.length ? 'Zone tasks complete' : 'No zone tasks today')
  }
  if (pending) {
    const footer = part(button, 'footer')
    part(footer, 'total', pending + ' ')
    part(footer, 'caption', pending === 1 ? 'routine remaining' : 'routines remaining')
  }
  container.replaceChildren(style, button)
}
