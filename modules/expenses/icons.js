export const icons = {
  bolt: { label: 'Electricity', color: '#97600b', path: 'M14 2 4 14h7l-1 8 10-13h-7z' },
  wifi: {
    label: 'Internet',
    color: '#3666ab',
    path: 'M2 8q10-9 20 0M5 12q7-6 14 0M9 16q3-3 6 0M12 20h.1',
  },
  shield: {
    label: 'Insurance',
    color: '#317465',
    path: 'M12 2 4 5v6q0 7 8 11 8-4 8-11V5zM9 12l2 2 4-5',
  },
  play: { label: 'Entertainment', color: '#844ab6', path: 'M6 3v18l14-9z' },
  software: { label: 'Software', color: '#3b688a', path: 'M4 4h16v16H4zM4 10h16M10 10v10' },
  fitness: { label: 'Fitness', color: '#a0475b', path: 'M3 8v8M6 6v12M6 12h12M18 6v12M21 8v8' },
  home: { label: 'Home', color: '#796349', path: 'M3 10l9-8 9 8v11H3zM9 21v-8h6v8' },
  other: { label: 'Other', color: '#555555', path: 'M3 12h18M12 3v18' },
  tag: { label: 'Tag', color: '#157F3D', path: 'M3 3h9l10 10-9 9L3 12zM8 8h.1' },
  car: {
    label: 'Car',
    color: '#286298',
    path: 'M3 17V11l3-7h12l3 7v6H3zM3 11h18M7 14h1m8 0h1M5 17v3m14-3v3',
  },
  phone: {
    label: 'Phone',
    color: '#4664a4',
    path: 'M7 2h10a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 18h2',
  },
  water: {
    label: 'Water',
    color: '#20729b',
    path: 'M12 2Q5 10 5 15a7 7 0 0 0 14 0Q19 10 12 2zM9 15q0 3 3 3',
  },
  heart: { label: 'Health', color: '#b23c58', path: 'M12 21 3 12C-2 5 7 0 12 7C17 0 26 5 21 12z' },
  music: {
    label: 'Music',
    color: '#88529f',
    path: 'M9 17V5l12-3v13M9 17a3 3 0 1 1-6 0 3 3 0 0 1 6 0M21 15a3 3 0 1 1-6 0 3 3 0 0 1 6 0',
  },
  pet: {
    label: 'Pets',
    color: '#926435',
    path: 'M6 17q6-12 12 0q2 5-6 3-8 2-6-3zM4 10a1.4 2 0 1 0 .1 0M9 4a1.4 2 0 1 0 .1 0M15 4a1.4 2 0 1 0 .1 0M20 10a1.4 2 0 1 0 .1 0',
  },
  food: { label: 'Food', color: '#ae551d', path: 'M4 3v6q3 5 6 0V3M7 3v18M19 21V3q-5 2-5 11h5' },
  education: {
    label: 'Education',
    color: '#267567',
    path: 'M2 9l10-5 10 5-10 5zM6 11v6q6 5 12 0v-6M22 9v7',
  },
  cloud: {
    label: 'Cloud',
    color: '#2b719c',
    path: 'M6 19a5 5 0 0 1-1-10 7 7 0 0 1 13 1 4.5 4.5 0 0 1 0 9z',
  },
  repair: {
    label: 'Maintenance',
    color: '#80502d',
    path: 'M21 6l-5 5-3-3 5-5a6 6 0 0 0-8 7L3 17a2.8 2.8 0 0 0 4 4l7-7a6 6 0 0 0 7-8z',
  },
  travel: { label: 'Travel', color: '#24736a', path: 'M3 7h18v13H3zM9 7V4h6v3M7 7v13M17 7v13' },
}
const defaults = {
  'category-utilities': 'bolt',
  'category-internet': 'wifi',
  'category-insurance': 'shield',
  'category-entertainment': 'play',
  'category-software': 'software',
  'category-fitness': 'fitness',
  'category-home': 'home',
  'category-other': 'other',
}
export function iconKey(cat) {
  return Object.hasOwn(icons, cat?.icon) ? cat.icon : defaults[cat?.id] || 'tag'
}
export function icon(key) {
  const { color, path: shape } = icons[key]
  const node = document.createElement('span')
  node.className = 'ico'
  node.setAttribute('aria-hidden', 'true')
  node.style.setProperty('--tint', color)
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  const path = document.createElementNS(svg.namespaceURI, 'path')
  path.setAttribute('d', shape)
  svg.append(path)
  node.append(svg)
  return node
}
