// Month numbers are continuous across years. UTC is used only for civil
// arithmetic. The companion supplies today's date in the household time zone.
export function monthNumber(iso) {
  const [year, month] = iso.split('-').map(Number)
  return year * 12 + month - 1
}
export function date(month, day = 1) {
  return new Date(Date.UTC(Math.floor(month / 12), month % 12, day))
}
export function due(item, month) {
  return date(month, Math.min(item.day, date(month + 1, 0).getUTCDate()))
}
export function next(item, from) {
  const start = monthNumber(item.start)
  return start + Math.max(0, Math.ceil((from - start) / item.period)) * item.period
}
export function schedule(items, month) {
  return items.filter((item) => next(item, month) === month)
}
export const sum = (items) => items.reduce((total, item) => total + item.cents, 0)
