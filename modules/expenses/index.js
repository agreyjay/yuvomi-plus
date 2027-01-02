import { date, monthNumber, due, next, schedule, sum } from './schedule.js'
import { icon, icons, iconKey } from './icons.js'

const byName = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true }).compare
const tabs = ['Overview', 'Bills', 'Subscriptions', 'Categories']
const periods = { 1: 'Monthly', 2: 'Every 2 months', 3: 'Quarterly', 12: 'Annual' }
const currency = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' })
const money = (cents) => currency.format(cents / 100)
const format = (options) => new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', ...options }).format
const monthName = format({ month: 'long', year: 'numeric' })
const shortMonth = format({ month: 'short' })
const shortDue = format({ month: 'short', day: 'numeric' })
const fullDue = format({ month: 'short', day: 'numeric', year: 'numeric' })
const kindName = (k) => (k === 'bill' ? 'Bill' : 'Subscription')
function el(parent, tag, cls = '', text = '') {
  const node = document.createElement(tag)
  node.className = cls
  node.textContent = text
  parent.append(node)
  return node
}
const box = (p, c) => el(p, 'div', c)
function button(p, label, fn, cls = '', aria) {
  const b = el(p, 'button', cls, label)
  b.type = 'button'
  b.onclick = fn
  if (aria) b.setAttribute('aria-label', aria)
  return b
}
// Must match expenseContract in the companion. Raise both when saved data changes.
const contract = 1
export async function render(container, context = {}) {
  const body = document.createElement('div')
  body.className = 'app-page__body'
  const root = el(body, 'section', 'yp-exp page-section page-measure')
  container.replaceChildren(body)
  const life = new AbortController()
  let state,
    month,
    tab = 0,
    active,
    busy = false,
    categoryMap
  const error = el(root, 'div', 'notice')
  error.setAttribute('role', 'alert')
  const page = box(root, 'content')
  const findCategory = (id) => categoryMap.get(id).name
  const current = () => monthNumber(state.today)
  const lastMonth = 9999 * 12 + 11
  const firstMonth = 1000 * 12

  async function sync(change) {
    if (busy || life.signal.aborted) return false
    if (active && !change) return false
    active?.abort()
    busy = !!change
    const controller = new AbortController()
    active = controller
    const abort = () => controller.abort()
    life.signal.addEventListener('abort', abort, { once: true })
    const timer = setTimeout(abort, 20000)
    const modal = root.querySelector('dialog[open]:last-of-type')
    const alert = modal?.querySelector('[role=alert]') || error
    alert.replaceChildren()
    root.setAttribute('aria-busy', 'true')
    page.inert = !!change
    if (modal) modal.inert = true
    try {
      const options = { signal: controller.signal, cache: 'no-store', redirect: 'error' }
      if (change)
        Object.assign(options, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Plus-CSRF': state.csrf,
            'X-Plus-Contract': contract,
          },
          body: JSON.stringify({ ...change, revision: state.revision }),
        })
      const response = await fetch('/api/extensions/expenses/' + (change ? 'change' : 'state'), options)
      if (!response.ok) throw response
      const result = await response.json()
      if (!result.revision || !result.categories?.length || !Array.isArray(result.items)) throw Error()
      // A mismatched pair could drop fields that one side doesn't know. Show
      // expenses without allowing changes until both are updated.
      if (result.contract !== contract) {
        result.outdated = result.contract > contract ? 'module' : 'companion'
        result.admin = false
      }
      if (active !== controller || life.signal.aborted || (!change && root.querySelector('dialog')))
        return false
      if (state && !change && month === current()) month = monthNumber(result.today)
      const redraw =
        change ||
        !state ||
        state.revision !== result.revision ||
        state.today !== result.today ||
        state.admin !== result.admin ||
        state.outdated !== result.outdated
      state = result
      state.categories.sort((a, b) => byName(a.name, b.name))
      categoryMap = new Map(state.categories.map((c) => [c.id, c]))
      month ??= current()
      if (redraw) draw()
      return true
    } catch (e) {
      if (active !== controller || life.signal.aborted) return false
      const denied = [401, 403].includes(e.status)
      if (denied) {
        for (const dialog of root.querySelectorAll('dialog')) dialog.remove()
        state = null
        page.replaceChildren()
      }
      const target = denied ? error : alert
      target.textContent =
        {
          400: 'Check the fields and category names. Nothing was saved.',
          401: 'Sign in again.',
          403: 'Check your Expenses permissions and module access.',
          409: 'Expenses changed elsewhere. Reload before editing again.',
          412: 'Expenses and the Plus companion are different versions. Nothing was saved. Update both, then reload this page.',
        }[e.status] ||
        (change
          ? 'Could not confirm the save. Reload to check your changes.'
          : 'Could not refresh Expenses. Check the connection and try again.')
      button(
        target,
        'Reload',
        () => {
          for (const dialog of root.querySelectorAll('dialog')) dialog.remove()
          sync()
        },
        'link',
      )
      return false
    } finally {
      clearTimeout(timer)
      life.signal.removeEventListener('abort', abort)
      if (active === controller) {
        active = null
        page.inert = false
        if (modal) modal.inert = false
        root.removeAttribute('aria-busy')
        busy = false
      }
    }
  }
  function draw() {
    page.replaceChildren()
    const header = box(page, 'line')
    el(header, 'h1', '', 'Expenses')
    if (!state.admin) el(header, 'small', '', 'Read only')
    if (state.outdated)
      el(
        page,
        'p',
        'muted',
        state.outdated === 'companion'
          ? 'Changes are paused. Update the Yuvomi Plus companion to match this version of Expenses, then reload.'
          : 'Changes are paused. Update the Expenses module in Settings → Modules to match the companion, then reload.',
      ).setAttribute('role', 'status')
    const nav = el(page, 'nav')
    nav.setAttribute('aria-label', 'Expenses')
    tabs.forEach((title, i) => {
      button(
        nav,
        title,
        () => {
          tab = i
          draw()
          page.querySelector('.active').focus()
        },
        i === tab ? 'active' : '',
      ).setAttribute('aria-pressed', String(tab === i))
    })
    if (tab === 3) categories()
    else if (tab === 0) overview()
    else catalog(tab === 1 ? 'bill' : 'subscription')
    const foot = box(page, 'line foot')
    el(foot, 'small', '', 'Scheduled amounts in USD')
    button(foot, 'Refresh', () => sync(), 'link')
  }
  function selectMonth(value) {
    month = value
    draw()
  }
  function overview() {
    const top = box(page, 'line toolbar')
    const picker = box(top, 'month')
    button(picker, '‹', () => selectMonth(month - 1), '', 'Previous month').disabled =
      month <= firstMonth
    el(picker, 'h2', '', monthName(date(month)))
    button(picker, '›', () => selectMonth(month + 1), '', 'Next month').disabled = month >= lastMonth
    if (state.admin) button(top, '+ Expense', () => edit(), 'primary')
    if (month !== current()) button(page, 'Back to this month', () => selectMonth(current()), 'link')
    const series = Array.from({ length: 6 }, (_, i) => schedule(state.items, month + i))
    const lastDay = date(month + 1, 0).getUTCDate()
    const rows = series[0].sort(
      (a, b) =>
        Math.min(a.day, lastDay) - Math.min(b.day, lastDay) || a.company.localeCompare(b.company),
    )
    const hero = box(page, 'hero card'),
      total = box(hero, 'total')
    el(total, 'b', '', 'Scheduled this month')
    el(total, 'div', 'money', money(sum(rows)))
    el(total, 'small', '', rows.length + ' scheduled payment' + (rows.length === 1 ? '' : 's'))
    const breakdown = box(total, 'breakdown')
    for (const kind of ['bill', 'subscription']) {
      const col = box(breakdown, '')
      const label = el(col, 'small')
      el(label, 'i', kind === 'bill' ? 'dot' : 'dot mint')
      label.append(kindName(kind) + 's')
      el(col, 'b', '', money(sum(rows.filter((r) => r.kind === kind))))
    }
    const plot = box(hero, 'plot'),
      head = box(plot, 'line')
    el(head, 'h3', '', 'Six-month outlook')
    const totals = series.map(sum)
    el(head, 'small', '', 'Avg. ' + money(totals.reduce((a, b) => a + b, 0) / 6))
    const bars = box(plot, 'bars'),
      max = Math.max(1, ...totals)
    series.forEach((list, i) => {
      const value = totals[i],
        when = date(month + i)
      const label = monthName(when) + ' · ' + money(value)
      const b = button(bars, '', () => selectMonth(month + i), i === 0 ? 'sel' : '', label)
      b.title = label
      b.disabled = month + i > lastMonth
      el(
        b,
        'span',
        '',
        value >= 100000
          ? new Intl.NumberFormat('en-US', {
              style: 'currency',
              currency: 'USD',
              notation: 'compact',
              maximumFractionDigits: 1,
            }).format(value / 100)
          : '$' + Math.round(value / 100),
      )
      const bar = box(b, 'bar')
      bar.style.height = Math.round((value / max) * 94) + 'px'
      box(bar, '').style.height =
        (sum(list.filter((r) => r.kind === 'subscription')) * 100) / (value || 1) + '%'
      el(b, 'span', '', shortMonth(when))
    })
    const heading = box(page, 'line')
    el(heading, 'h2', '', 'Payment schedule')
    el(heading, 'small', '', 'By due date')
    table(rows)
  }
  function catalog(kind) {
    const rows = state.items.filter((r) => r.kind === kind)
    const top = box(page, 'line toolbar'),
      summary = box(top, '')
    el(summary, 'h2', '', tabs[tab])
    el(
      summary,
      'small',
      '',
      rows.length +
        ' recurring · ' +
        money(rows.reduce((v, r) => v + r.cents / r.period, 0)) +
        ' monthly average',
    )
    if (state.admin) button(top, '+ ' + kindName(kind), () => edit(null, kind), 'primary')
    table(rows.sort((a, b) => byName(a.company, b.company)))
  }
  function nextDue(item) {
    const m = current(),
      when = due(item, next(item, m))
    return when.toISOString().slice(0, 10) < state.today ? due(item, next(item, m + 1)) : when
  }
  function table(items) {
    const table = box(page, 'card table')
    if (!items.length) {
      el(
        table,
        'p',
        'empty',
        tab ? 'No ' + tabs[tab].toLowerCase() + ' yet.' : 'No payments scheduled for this month.',
      )
      return
    }
    const labels = box(table, 'labels' + (tab ? ' catalog' : ''))
    for (const title of tab
      ? ['Company', 'Period', 'Next due', 'Amount']
      : ['Due', 'Company', 'Type', 'Amount'])
      el(labels, 'span', title === 'Amount' ? 'right' : '', title)
    for (const item of items) {
      const cls = 'entry' + (tab ? ' catalog' : '')
      const row = state.admin ? button(table, '', () => edit(item), cls) : box(table, cls)
      const when = tab ? nextDue(item) : due(item, month)
      if (!tab) el(row, 'span', '', shortDue(when))
      const pair = box(row, 'pair')
      pair.append(icon(iconKey(categoryMap.get(item.category))))
      const name = box(pair, 'name')
      el(name, 'b', '', item.company)
      el(name, 'small', '', findCategory(item.category) + (tab ? '' : ' · ' + periods[item.period]))
      el(name, 'small', 'compact', tab ? periods[item.period] : kindName(item.kind))
      if (tab) {
        el(row, 'span', '', periods[item.period])
        el(
          row,
          'span',
          '',
          when.getUTCFullYear() === date(current()).getUTCFullYear() ? shortDue(when) : fullDue(when),
        )
      } else el(row, 'span', 'tag' + (item.kind === 'bill' ? '' : ' sub'), kindName(item.kind))
      el(row, 'b', 'right', money(item.cents))
      if (state.admin) el(row, 'span', 'arrow', '›').setAttribute('aria-hidden', 'true')
    }
  }
  function categories() {
    const top = box(page, 'line cathead')
    const heading = box(top, '')
    el(heading, 'h2', '', 'Categories')
    el(heading, 'p', 'muted', 'Shared across bills and subscriptions.')
    if (state.admin) button(top, '+ Add category', () => categoryDialog(), 'primary')
    const card = box(page, 'card table')
    const counts = new Map()
    for (const item of state.items) counts.set(item.category, (counts.get(item.category) || 0) + 1)
    for (const cat of state.categories) {
      const row = box(card, 'catrow'),
        pair = box(row, 'pair')
      pair.append(icon(iconKey(cat)))
      el(pair, 'strong', '', cat.name)
      const count = counts.get(cat.id) || 0
      el(row, 'small', '', count ? count + ' expense' + (count === 1 ? '' : 's') : 'Unused')
      if (state.admin) {
        const actions = box(row, 'cat-actions')
        button(actions, 'Edit', () => categoryDialog(cat), 'link', 'Edit ' + cat.name)
        button(actions, 'Remove', () => removeCategory(cat, count), '', 'Remove ' + cat.name).disabled =
          state.categories.length === 1
      }
    }
    if (state.admin && state.categories.length === 1)
      el(card, 'p', 'empty', 'Add another category before removing the last one.')
  }
  function dialog(title, submit) {
    const modal = el(root, 'dialog')
    modal.setAttribute('aria-label', title)
    const form = el(modal, 'form'),
      header = box(form, 'line')
    const close = () => {
      modal.close()
      modal.remove()
    }
    el(header, 'h2', '', title)
    button(header, '×', close, '', 'Close')
    modal.oncancel = (e) => {
      e.preventDefault()
      if (!busy) close()
    }
    function open(save) {
      el(form, 'div', 'notice').setAttribute('role', 'alert')
      const actions = box(form, 'actions')
      button(actions, 'Cancel', close)
      el(actions, 'button', 'primary', submit).type = 'submit'
      form.onsubmit = async (e) => {
        e.preventDefault()
        if (!busy && (await save())) close()
      }
      modal.showModal()
      return actions
    }
    return { form, open, close }
  }
  function field(parent, label, options) {
    const node = el(el(parent, 'label', '', label), options ? 'select' : 'input')
    if (options) for (const [v, title] of options) node.add(new Option(title, v))
    node.required = true
    return node
  }
  const choices = () => state.categories.map((c) => [c.id, c.name])
  function removeCategory(cat, count) {
    const { form, open } = dialog(
      'Remove ' + cat.name + '?',
      count ? 'Move and remove' : 'Remove category',
    )
    el(
      form,
      'p',
      'muted',
      count
        ? 'Choose another category for ' +
            count +
            ' expense' +
            (count === 1 ? '' : 's') +
            '. Amounts and dates will stay the same.'
        : 'No expenses use this category.',
    )
    const target = count
      ? field(form, 'Move expenses to', [
          ['', 'Select a category…'],
          ...choices().filter(([id]) => id !== cat.id),
        ])
      : null
    open(() => sync({ action: 'removeCategory', id: cat.id, target: target?.value || '' }))
  }
  function categoryDialog(cat, select) {
    const { form, open } = dialog(cat ? 'Edit category' : 'Add category', cat ? 'Save' : 'Add category')
    el(form, 'p', 'muted', 'Use this category for both bills and subscriptions.')
    const name = field(form, 'Category name')
    name.value = cat?.name || ''
    let selected = iconKey(cat)
    const picker = el(form, 'fieldset', 'icon-list')
    const caption = el(picker, 'legend')
    function choose(key) {
      selected = key
      caption.textContent = 'Icon · ' + icons[key].label
      for (const b of picker.querySelectorAll('button'))
        b.setAttribute('aria-pressed', String(b.value === key))
    }
    for (const [key, { label }] of Object.entries(icons)) {
      const b = button(picker, '', () => choose(key), '', label)
      b.value = key
      b.title = label
      b.append(icon(key))
    }
    choose(selected)
    name.maxLength = 40
    name.oninput = () => name.setCustomValidity('')
    open(async () => {
      const value = name.value.trim().replace(/\s+/g, ' ')
      if (
        !value ||
        state.categories.some((c) => c.id !== cat?.id && c.name.toLowerCase() === value.toLowerCase())
      ) {
        name.setCustomValidity(value ? 'That category already exists.' : 'Enter a category name.')
        name.reportValidity()
        return false
      }
      if (
        !(await sync({
          action: cat ? 'editCategory' : 'addCategory',
          id: cat?.id,
          name: value,
          icon: selected,
        }))
      )
        return false
      if (select) {
        const added = state.categories.find((c) => c.name === value)
        select.replaceChildren(...choices().map(([id, label]) => new Option(label, id)))
        select.value = added.id
      }
      return true
    })
    name.focus()
  }
  function edit(item, kind = 'bill') {
    const { form, open, close } = dialog(item ? 'Edit expense' : 'Add expense', 'Save')
    const type = field(form, 'Type', [
      ['bill', 'Bill'],
      ['subscription', 'Subscription'],
    ])
    type.value = item?.kind || kind
    const company = field(form, 'Company')
    company.maxLength = 120
    company.value = item?.company || ''
    company.pattern = '.*\\S.*'
    const pair = box(form, 'pair')
    const amount = field(pair, 'Amount ($)')
    Object.assign(amount, {
      type: 'number',
      step: '0.01',
      min: '0.01',
      max: '999999.99',
      placeholder: '0.00',
      value: item ? (item.cents / 100).toFixed(2) : '',
    })
    const category = field(pair, 'Category', choices())
    category.value =
      item?.category ||
      state.categories.find((c) => c.id === 'category-other')?.id ||
      state.categories[0].id
    button(form, '+ Add category', () => categoryDialog(null, category), 'link')
    const period = field(form, 'Period', Object.entries(periods))
    period.value = item?.period || 1
    const dates = box(form, 'pair')
    const start = field(dates, 'First due month')
    Object.assign(start, {
      type: 'month',
      min: '1000-01',
      max: '9999-12',
      placeholder: 'YYYY-MM',
      pattern: '[1-9][0-9]{3}-(0[1-9]|1[0-2])',
      value:
        item?.start ||
        date(tab ? current() : month)
          .toISOString()
          .slice(0, 7),
    })
    const day = field(
      dates,
      'Day due',
      Array.from({ length: 31 }, (_, i) => [i + 1, i + 1]),
    )
    day.value = item?.day || 1
    const hint = el(form, 'small', 'hint')
    form.oninput = () => {
      if (!start.validity.valid) {
        hint.textContent = 'Choose a first month (YYYY-MM).'
        return
      }
      const dates = [0, 1, 2].map((i) =>
        fullDue(due({ day: +day.value }, monthNumber(start.value) + i * Number(period.value))),
      )
      hint.textContent =
        'First three dates · ' +
        dates.join(' / ') +
        (day.value > 28 ? ' · Short months use the last day.' : '')
    }
    form.oninput()
    if (item)
      el(
        form,
        'small',
        'hint',
        'Changes apply to the whole recurring schedule, including earlier months.',
      )
    const actions = open(async () => {
      const value = {
        id: item?.id || '',
        kind: type.value,
        company: company.value.trim(),
        cents: Math.round(Number(amount.value) * 100),
        category: category.value,
        period: Number(period.value),
        start: start.value,
        day: Number(day.value),
      }
      if (!(await sync({ action: 'save', item: value }))) return false
      if (tab) {
        tab = value.kind === 'bill' ? 1 : 2
        draw()
      }
      return true
    })
    if (item)
      actions.prepend(
        button(
          actions,
          'Delete',
          async () => {
            if (
              confirm('Delete ' + item.company + ' from all scheduled months?') &&
              (await sync({ action: 'delete', id: item.id }))
            )
              close()
          },
          'danger',
        ),
      )
    company.focus()
  }
  function refresh() {
    if (!document.hidden && !root.querySelector('dialog') && state) sync()
  }
  const poll = setInterval(refresh, 30000)
  function cleanup() {
    life.abort()
    clearInterval(poll)
    window.removeEventListener('focus', refresh)
    document.removeEventListener('visibilitychange', refresh)
    context.signal?.removeEventListener('abort', cleanup)
    body.remove()
  }
  window.addEventListener('focus', refresh)
  document.addEventListener('visibilitychange', refresh)
  context.signal?.addEventListener('abort', cleanup, { once: true })
  el(page, 'p', '', 'Loading expenses…')
  if (!(await sync())) page.replaceChildren()
  return cleanup
}
