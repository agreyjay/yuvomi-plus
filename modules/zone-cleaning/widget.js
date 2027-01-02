import { request } from './client.js'
import { schedule } from './schedule.js'

export async function renderWidget(container, { app, signal }) {
  const data = await request(signal)
  const rows = schedule(data, data.day)
  const button = document.createElement('button')
  button.type = 'button'
  const complete = rows.filter(row => row.done).length
  const next = rows.find(row => !row.done)
  const title = document.createElement('strong')
  title.textContent = 'Zone Cleaning · ' + complete + ' / ' + rows.length
  const detail = document.createElement('div')
  detail.textContent = next ? next.r.name + ' · ' + next.t.name :
    rows.length ? 'All caught up' : 'No tasks today'
  const pending = (data.routines || []).filter(r => !data.routineStatus[r.id].offDay && !data.routineStatus[r.id].done).length
  if (pending) {
    const count = pending + (pending === 1 ? ' routine remaining' : ' routines remaining')
    detail.textContent = next ? detail.textContent + ' · ' + count : count
  }
  button.append(title, detail)
  button.onclick = () => app.navigate('/m/zone-cleaning')
  container.replaceChildren(button)
}
