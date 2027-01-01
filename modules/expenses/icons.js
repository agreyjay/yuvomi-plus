const paths = [
  'M14 2 4 14h7l-1 8 10-13h-7z',
  'M2 8q10-9 20 0M5 12q7-6 14 0M9 16q3-3 6 0M12 20h.1',
  'M12 2 4 5v6q0 7 8 11 8-4 8-11V5zM9 12l2 2 4-5',
  'M6 3v18l14-9z',
  'M4 4h16v16H4zM4 10h16M10 10v10',
  'M3 8v8M6 6v12M6 12h12M18 6v12M21 8v8',
  'M3 10l9-8 9 8v11H3zM9 21v-8h6v8',
  'M3 12h18M12 3v18',
]
const colors = ['#97600b', '#3666ab', '#317465', '#844ab6', '#3b688a', '#a0475b', '#796349', '#555555']

const ids = [
  'utilities',
  'internet',
  'insurance',
  'entertainment',
  'software',
  'fitness',
  'home',
  'other',
]
export function icon(id) {
  const index = ids.indexOf(id.slice(9))
  const node = document.createElement('span')
  node.className = 'ico'
  node.setAttribute('aria-hidden', 'true')
  node.style.setProperty('--tint', colors[index] || '#6945ac')
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  const path = document.createElementNS(svg.namespaceURI, 'path')
  path.setAttribute('d', paths[index] || 'M3 3h9l10 10-9 9L3 12zM8 8h.1')
  svg.append(path)
  node.append(svg)
  return node
}
