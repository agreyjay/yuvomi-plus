export async function request(signal, action = 'state', body, csrf) {
  const options = { credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal }
  if (body) Object.assign(options, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Plus-CSRF': csrf },
    body: JSON.stringify(body)
  })
  const response = await fetch('/api/extensions/zone-cleaning/' + action, options)
  if (!response.ok) throw Object.assign(new Error('Plus unavailable'), { status: response.status })
  const result = await response.json()
  if (!result.actor || !Array.isArray(result.zones)) throw new Error('Unexpected response')
  return result
}
