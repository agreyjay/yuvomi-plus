// The loader requires a page entry even for a module hidden from navigation.
// Keep all administration controls in Yuvomi's household settings sheet.
export function render(container) {
  const message = document.createElement('p')
  message.textContent = 'Administrators can manage backups in Settings → Modules → Yuvomi Plus.'
  container.replaceChildren(message)
}
