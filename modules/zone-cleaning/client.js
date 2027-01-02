// Must match cleaningContract in the companion. Raise both when saved data changes.
const contract = 1

export async function request(signal, action = 'state', body, csrf) {
  const options = { credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal }
  if (body) Object.assign(options, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Plus-CSRF': csrf, 'X-Plus-Contract': contract },
    body: JSON.stringify(body)
  })
  const response = await fetch('/api/extensions/zone-cleaning/' + action, options)
  if (!response.ok) throw Object.assign(new Error('Plus unavailable'), { status: response.status })
  const result = await response.json()
  if (!result.actor || !Array.isArray(result.zones)) throw new Error('Unexpected response')
  // A mismatched pair could drop fields that one side doesn't know. Show the
  // plan without allowing changes until both are updated.
  if (result.contract !== contract) {
    result.outdated = result.contract > contract ? 'module' : 'companion'
    result.write = result.admin = false
  }
  return result
}
