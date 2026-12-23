'use strict'

// Local prototype of the Space dashboard, over the synthetic read model.
// No dependencies, no build step, no network beyond the one data file. The real
// page is built by Muse from docs/space-build-request.md.

const DATA_URL = new URLSearchParams(window.location.search).get('data') ||
  '../fixtures/synthetic/read-model.json'

const SCHEMA_VERSION = 1
const KIND = 'finance.read-model'

// Matches --c0..--c6 in style.css. Keep the two lists in step.
const TONES = ['c0', 'c1', 'c2', 'c3', 'c4', 'c5', 'c6']

const MONTH_NAMES = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
]

const el = (id) => document.getElementById(id)

const fmtExact = new Intl.NumberFormat('de-DE', {
  style: 'currency', currency: 'EUR', minimumFractionDigits: 2, maximumFractionDigits: 2,
})
const fmtRound = new Intl.NumberFormat('de-DE', {
  style: 'currency', currency: 'EUR', maximumFractionDigits: 0,
})

let model = null
let index = 0
// The open category, root first, as an array of slugs. Null is the top level.
let drillPath = null
let rangeMonths = 6

// The categories the owner watches. A Space setting, not ledger data.
const WATCHED = ['fuel', 'groceries', 'shopping']

const money = (cents, exact) => (exact ? fmtExact : fmtRound).format(cents / 100)

function esc(value) {
  return String(value).replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[char]))
}

function monthLabel(key) {
  const [year, month] = key.split('-').map(Number)
  return MONTH_NAMES[month - 1] + ' ' + year
}

// Avg spending: mean |outCents| over the six complete months before the
// selected month (selected/partial month excluded). The label MUST name the
// actual window — it differs from the chart's last-six-including-current
// window, and an unnamed average over a window containing a one-off (car
// purchase) reads as impossible against the visible bars (owner bug
// 2026-12-23). Returns null when fewer than six prior months are held.
function avgSpending(months, selectedIndex) {
  const windowMonths = months.slice(selectedIndex - 6, selectedIndex)
  if (selectedIndex < 6 || windowMonths.length !== 6) return null
  const totals = windowMonths.map((m) => Math.abs(m.outCents))
  const avgCents = Math.round(totals.reduce((a, b) => a + b, 0) / 6)
  const short = (key) => {
    const [year, month] = key.split('-').map(Number)
    return MONTH_NAMES[month - 1].slice(0, 3) + ' ' + year
  }
  return {
    avgCents: avgCents,
    window: windowMonths.map((m) => m.month),
    label: 'Avg/month · ' + short(windowMonths[0].month) + '–' +
      short(windowMonths[5].month),
  }
}

function dayLabel(iso) {
  const [, month, day] = iso.split('-').map(Number)
  return String(day).padStart(2, '0') + ' ' + MONTH_NAMES[month - 1].slice(0, 3)
}

function byDateThenAmount(a, b) {
  if (a.date !== b.date) return a.date < b.date ? -1 : 1
  return a.amountCents - b.amountCents
}

function showError(message) {
  el('monthLabel').textContent = '—'
  el('headNote').textContent = ''
  el('summary').innerHTML = '<p class="empty">' + esc(message) + '</p>'
  el('categoryBody').innerHTML = ''
  el('bars').innerHTML = ''
  el('transactions').innerHTML = ''
  el('freshness').textContent = ''
}

// ---- category tree ---------------------------------------------------------

// The node at a slug path, or null when the month does not carry it.
function nodeAt(month, path) {
  let nodes = month.categories || []
  let node = null

  for (const slug of path) {
    node = nodes.find((child) => child.slug === slug) || null
    if (node === null) return null
    nodes = node.children || []
  }

  return node
}

// A category opens only when it has children and they are not just a copy of
// itself (the old app's self-child rule).
function canOpen(node) {
  const children = node.children || []
  if (children.length === 0) return false
  return !(children.length === 1 && children[0].slug === node.slug)
}

function openChild(child) {
  if (child === undefined || !canOpen(child)) return
  drillPath = (drillPath || []).concat([child.slug])
  render()
}

// ---- monthly summary -------------------------------------------------------

function renderSummary(month) {
  const net = month.netCents
  const savingsBps = month.inCents > 0 ? Math.round((net / month.inCents) * 10000) : null
  const tone = net >= 0 ? 'in' : 'out'
  const sign = net > 0 ? '+' : net < 0 ? '−' : ''
  const word = net > 0 ? 'surplus' : net < 0 ? 'deficit' : 'even'

  const origins = (month.income || []).map((line) =>
    '<li><span>' + esc(line.source) + '</span>' +
      '<span class="in">+' + esc(money(line.amountCents, false)) + '</span></li>'
  ).join('')

  let html =
    '<div class="summary-row"><span class="label">Income</span>' +
      '<span class="value in">' + esc(money(month.inCents, false)) + '</span></div>' +
    (origins === '' ? '' : '<ul class="income-origin">' + origins + '</ul>') +
    '<div class="summary-row"><span class="label">Expenses</span>' +
      '<span class="value out">' + esc(money(Math.abs(month.outCents), false)) + '</span></div>' +
    '<hr class="summary-rule">' +
    '<div class="summary-row summary-net"><span class="label">Net result</span>' +
      '<span class="value ' + tone + '">' + sign + esc(money(Math.abs(net), false)) +
        '<span class="summary-word">' + word + '</span></span></div>'

  if (savingsBps !== null) {
    const percent = Math.max(0, Math.min(100, savingsBps / 100))
    html +=
      '<div class="savings">' +
        '<div class="savings-head"><span>Savings rate</span>' +
          '<strong>' + (savingsBps / 100).toFixed(1) + '%</strong></div>' +
        '<progress class="savings-bar' + (savingsBps < 0 ? ' bad' : '') +
          '" max="100" value="' + percent.toFixed(1) + '"></progress>' +
        '<p class="savings-note">' +
          (savingsBps >= 0 ? 'Share of income kept' : 'Spending exceeded income') +
        '</p>' +
      '</div>'
  }

  el('summary').innerHTML = html
}

// ---- spending by category --------------------------------------------------

function donut(items, total) {
  const radius = 80
  const circumference = 2 * Math.PI * radius
  const gap = 3
  let offset = 0

  const arcs = items.map((item, i) => {
    const length = (Math.abs(item.cents) / total) * circumference
    const dash = Math.max(length - gap, 1)
    const arc =
      '<circle class="arc ' + TONES[i % TONES.length] + '" cx="100" cy="100" r="' + radius + '"' +
      ' fill="none" stroke-width="30"' +
      ' stroke-dasharray="' + dash + ' ' + (circumference - dash) + '"' +
      ' stroke-dashoffset="' + (-offset) + '" data-index="' + i + '"></circle>'
    offset += length
    return arc
  }).join('')

  const label = items.map((item) =>
    item.name + ' ' + ((Math.abs(item.cents) / total) * 100).toFixed(0) + '%').join(', ')

  return '<div class="donut-wrap" data-donut>' +
      '<svg viewBox="0 0 200 200" role="img" aria-label="Spending by category: ' + esc(label) + '">' +
        '<g transform="rotate(-90 100 100)">' + arcs + '</g>' +
      '</svg>' +
      '<div class="donut-total"><span>spent</span><strong>' +
        esc(money(total, false)) + '</strong></div>' +
    '</div>'
}

function legend(items, total) {
  return '<ol class="legend" data-legend>' + items.map((item, i) => {
    const share = (Math.abs(item.cents) / total) * 100
    return '<li data-index="' + i + '" class="' + (canOpen(item) ? '' : 'leaf') + '">' +
      '<span class="sw ' + TONES[i % TONES.length] + '"></span>' +
      '<span class="name">' + esc(item.name) + '</span>' +
      '<span class="amt">' + esc(money(Math.abs(item.cents), true)) + '</span>' +
      '<span class="share">' + share.toFixed(1) + '%</span>' +
    '</li>'
  }).join('') + '</ol>'
}

function drillHead(month, path) {
  const trail = []
  let nodes = month.categories || []
  for (const slug of path) {
    const found = nodes.find((child) => child.slug === slug)
    if (found === undefined) break
    trail.push(found)
    nodes = found.children || []
  }
  const node = trail[trail.length - 1] || { cents: 0 }

  const openPath = path.join('/')
  const steps = trail.map((step, i) =>
    '<span class="sep">›</span>' + (i === trail.length - 1
      ? '<button type="button" class="current" data-category="' + esc(openPath) + '">' + esc(step.name) + '</button>'
      : '<button type="button" data-depth="' + i + '">' + esc(step.name) + '</button>')
  ).join('')

  return '<div class="drill-head">' +
      '<button class="drill-back" type="button" data-up aria-label="Back to the level above">‹</button>' +
      '<p class="drill-trail"><button type="button" data-all>All</button>' + steps + '</p>' +
      '<span class="drill-total">' + esc(money(Math.abs(node.cents), true)) + '</span>' +
    '</div>'
}

function expenseRow(expense) {
  const up = expense.amountCents > 0
  const name = expense.note || expense.merchant
  const category = (expense.categoryNames || [expense.category]).join(' › ')

  return '<li>' +
    '<span class="date">' + esc(dayLabel(expense.date)) + '</span>' +
    '<span class="what">' +
      '<span class="merchant">' + esc(name) + '</span>' +
      '<span class="cat">' + esc(category) + '</span>' +
    '</span>' +
    '<span class="amt' + (up ? ' up' : '') + '">' +
      (up ? '+' : '−') + esc(money(Math.abs(expense.amountCents), true)) + '</span>' +
  '</li>'
}

function renderCategory(month) {
  const body = el('categoryBody')
  const path = drillPath || []
  const node = path.length === 0 ? null : nodeAt(month, path)
  const siblings = node === null ? (month.categories || []) : (node.children || [])
  const items = siblings.filter((child) => child.cents < 0)
  const total = items.reduce((sum, child) => sum + Math.abs(child.cents), 0)

  body.classList.toggle('drilling', path.length > 0)

  let html = ''
  if (path.length > 0) html += drillHead(month, path)

  html += items.length === 0
    ? '<p class="empty">No spending recorded</p>'
    : donut(items, total) + legend(items, total)

  if (path.length > 0) {
    const lines = (month.expenses || [])
      .filter((expense) => {
        const expensePath = expense.categoryPath || [expense.category]
        return path.every((slug, i) => expensePath[i] === slug)
      })
      .sort(byDateThenAmount)

    html += lines.length === 0
      ? '<p class="empty">No transactions in this category</p>'
      : '<ol class="expenses drill-lines">' + lines.map(expenseRow).join('') + '</ol>'
  }

  body.innerHTML = html

  body.querySelectorAll('[data-donut] .arc').forEach((arc) => {
    arc.addEventListener('click', () => openChild(items[Number(arc.dataset.index)]))
  })
  body.querySelectorAll('[data-legend] li').forEach((row) => {
    row.addEventListener('click', () => openChild(items[Number(row.dataset.index)]))
  })

  const up = body.querySelector('[data-up]')
  if (up !== null) {
    up.addEventListener('click', () => {
      drillPath = drillPath.slice(0, -1)
      if (drillPath.length === 0) drillPath = null
      render()
    })
  }
  const all = body.querySelector('[data-all]')
  if (all !== null) {
    all.addEventListener('click', () => { drillPath = null; render() })
  }
  body.querySelectorAll('[data-depth]').forEach((button) => {
    button.addEventListener('click', () => {
      drillPath = (drillPath || []).slice(0, Number(button.dataset.depth) + 1)
      render()
    })
  })
  body.querySelectorAll('[data-category]').forEach((button) => {
    button.addEventListener('click', () => openSubject('category', button.dataset.category))
  })
}

// ---- watching: this month against last, per watched category ---------------

function findCategory(month, slug) {
  const walk = (nodes, path) => {
    for (const node of nodes || []) {
      const here = path.concat([node.slug])
      if (node.slug === slug) return { node: node, path: here }
      const found = walk(node.children, here)
      if (found !== null) return found
    }
    return null
  }
  return walk(month.categories || [], [])
}

function renderWatch() {
  const month = model.months[index]
  const previous = index > 0 ? model.months[index - 1] : null

  const boxes = WATCHED.map((slug) => {
    const now = findCategory(month, slug)
    const before = previous === null ? null : findCategory(previous, slug)
    if (now === null && before === null) return ''

    const nowCents = now === null ? 0 : Math.abs(now.node.cents)
    const beforeCents = before === null ? 0 : Math.abs(before.node.cents)
    const name = now === null ? before.node.name : now.node.name
    const categoryPath = (now === null ? before : now).path.join('/')

    let note = ''
    if (beforeCents > 0) {
      const diff = nowCents - beforeCents
      const percent = (diff / beforeCents) * 100
      const tone = diff > 0 ? 'up' : diff < 0 ? 'down' : ''
      const sign = diff > 0 ? '+' : diff < 0 ? '−' : ''
      note = '<span class="delta ' + tone + '">' + sign + Math.abs(percent).toFixed(1) + '%</span> · ' +
        esc(signedMoney(diff)) + ' vs ' + esc(monthLabel(previous.month).split(' ')[0].slice(0, 3))
    } else if (nowCents > 0) {
      note = 'new this month'
    }

    return '<button class="kpi watch-box" type="button" data-category="' + esc(categoryPath) + '">' +
      '<span class="kpi-label">' + esc(name) + '</span>' +
      '<span class="kpi-value">' + esc(money(nowCents, false)) + '</span>' +
      '<span class="kpi-note">' + note + '</span>' +
    '</button>'
  }).filter(Boolean).join('')

  el('watch').innerHTML = boxes === ''
    ? '<p class="empty">No watched categories this month</p>'
    : boxes

  el('watch').querySelectorAll('[data-category]').forEach((button) => {
    button.addEventListener('click', () => openSubject('category', button.dataset.category))
  })
}

// ---- installments: long-term purchases ---------------------------------------
//
// The bar is the whole total: the paid fill grows from the left, and when the
// purchase declares a balloonCents (the final lump sum, part of the total)
// the unpaid part of it sits as a yellow segment anchored at the right end,
// balloonCents / totalCents wide. It is capped at what is still remaining,
// so once payments reach into the balloon the yellow shrinks instead of
// overlapping the paid fill. Percent and remaining are over the whole total,
// balloon included.

function renderPurchases() {
  const items = model.purchases || []
  const subs = model.subscriptions || []

  if (items.length === 0 && subs.length === 0) {
    el('purchases').innerHTML = '<p class="empty">No installments tracked yet</p>'
    return
  }

  const purchaseRows = items.map((purchase) => {
    const percent = (purchase.progressBps / 100).toFixed(1)
    const payments = purchase.payments + (purchase.payments === 1 ? ' payment' : ' payments')
    const last = purchase.lastPaidOn ? ' · last ' + dayLabel(purchase.lastPaidOn) : ''
    const balloon = purchase.balloonCents || 0
    const balloonWidth = purchase.totalCents > 0
      ? (Math.min(balloon, purchase.remainingCents) / purchase.totalCents) * 100
      : 0
    const balloonMeta = balloon > 0
      ? ' · balloon ' + esc(money(balloon, false))
      : ''
    const label = purchase.name + ': ' + percent + '% paid' +
      (balloon > 0 ? ', balloon ' + money(balloon, false) + ' at the end' : '')

    return '<div class="purchase">' +
      '<div class="purchase-head">' +
        '<span class="name">' + esc(purchase.name) + '</span>' +
        '<span class="pct">' + percent + '%</span>' +
      '</div>' +
      '<div class="purchase-bar" role="progressbar" aria-label="' + esc(label) + '"' +
        ' aria-valuemin="0" aria-valuemax="100" aria-valuenow="' + percent + '">' +
        '<span class="purchase-paid" style="width:' + percent + '%"></span>' +
        (balloonWidth > 0
          ? '<span class="purchase-balloon" style="width:' + balloonWidth.toFixed(2) + '%"></span>'
          : '') +
      '</div>' +
      '<p class="purchase-meta">' +
        esc(money(purchase.paidCents, false)) + ' of ' + esc(money(purchase.totalCents, false)) +
        ' · ' + payments + balloonMeta + esc(last) +
      '</p>' +
    '</div>'
  }).join('')

  // Subscriptions: open-ended, no bar — a bar needs a denominator and
  // inventing one would lie. Name, total spent, muted detail; paused muted.
  const subRows = subs.length === 0 ? '' :
    '<p class="subs-label">Subscriptions</p>' + subs.map((sub) => {
      const payments = sub.payments + (sub.payments === 1 ? ' payment' : ' payments')
      const since = sub.firstPaidOn ? ' · since ' + monthLabel(sub.firstPaidOn.slice(0, 7)) : ''
      const last = sub.lastPaidOn ? ' · last ' + dayLabel(sub.lastPaidOn) : ''
      const rate = sub.currentRateCents ? ' · ' + money(sub.currentRateCents, false) + '/mo' : ''
      const paused = sub.active ? '' : ' · paused'
      return '<div class="purchase sub' + (sub.active ? '' : ' sub-paused') + '">' +
        '<div class="purchase-head">' +
          '<span class="name">' + esc(sub.name) + '</span>' +
          '<span class="pct">' + esc(money(sub.paidCents, false)) + '</span>' +
        '</div>' +
        '<p class="purchase-meta">' + payments + esc(since) + esc(last) + esc(rate) + paused + '</p>' +
      '</div>'
    }).join('')

  el('purchases').innerHTML = purchaseRows + subRows
}

// ---- transactions: grouped by day, one row per transaction -----------------

function transactionsOf(month) {
  const byId = new Map()

  for (const expense of month.expenses || []) {
    const id = expense.txnId || [expense.date, expense.merchant, expense.amountCents].join('|')
    if (!byId.has(id)) {
      byId.set(id, {
        id: id,
        date: expense.date,
        merchant: expense.merchant,
        total: 0,
        lines: [],
      })
    }
    const txn = byId.get(id)
    txn.total += expense.amountCents
    txn.lines.push(expense)
  }

  return [...byId.values()]
}

function rootOf(txn) {
  const line = txn.lines[0]
  if (line === undefined) return ''
  return line.category || 'uncategorized'
}

function txnRow(month, txn) {
  const single = txn.lines.length === 1
  const line = txn.lines[0]
  const names = line === undefined ? [] : (line.categoryNames || [line.category])
  const title = single && line !== undefined ? (line.note || txn.merchant) : txn.merchant
  const sub = single ? names.join(' › ') : (names[0] || '')

  const root = rootOf(txn)
  const rootIndex = (month.categories || []).findIndex((category) => category.slug === root)
  const tone = txn.total > 0 ? 'in' : 'out'
  const sign = txn.total > 0 ? '+' : '−'
  const outline = root === 'uncategorized' ? ' uncategorized' : ''

  return '<button class="txn' + outline + '" type="button" data-id="' + esc(txn.id) + '">' +
    '<span class="txn-icon"><span class="sw ' + TONES[(rootIndex < 0 ? 6 : rootIndex) % TONES.length] + '"></span></span>' +
    '<span class="txn-what">' +
      '<span class="txn-title">' + esc(title) + '</span>' +
      '<span class="txn-sub">' + esc(sub) + '</span>' +
    '</span>' +
    '<span class="txn-amt ' + tone + '">' + sign + esc(money(Math.abs(txn.total), false)) + '</span>' +
  '</button>'
}

function renderTransactions(month) {
  const txns = transactionsOf(month)
  el('expenseCount').textContent = txns.length + (txns.length === 1 ? ' transaction' : ' transactions')

  if (txns.length === 0) {
    el('transactions').innerHTML = '<p class="empty">No expenses recorded</p>'
    return
  }

  const days = new Map()
  for (const txn of txns) {
    if (!days.has(txn.date)) days.set(txn.date, [])
    days.get(txn.date).push(txn)
  }

  const dates = [...days.keys()].sort()
  el('transactions').innerHTML = dates.map((date) => {
    const list = days.get(date).sort((a, b) => a.total - b.total)
    const dayTotal = list.reduce((sum, txn) => sum + txn.total, 0)
    return '<div class="day">' +
      '<div class="day-head">' +
        '<span class="day-date">' + esc(dayLabel(date)) + '</span>' +
        '<span class="day-total">' + esc(money(Math.abs(dayTotal), false)) + '</span>' +
      '</div>' +
      list.map((txn) => txnRow(month, txn)).join('') +
    '</div>'
  }).join('')

  const byId = new Map(txns.map((txn) => [txn.id, txn]))
  el('transactions').querySelectorAll('.txn').forEach((row) => {
    row.addEventListener('click', () => openDetail(byId.get(row.dataset.id)))
  })
}

// ---- transaction detail ----------------------------------------------------

function openDetail(txn) {
  if (txn === undefined) return

  const single = txn.lines.length === 1
  el('detail-title').innerHTML = txn.merchant === ''
    ? 'Transaction'
    : '<button class="brand-link" type="button" data-merchant="' + esc(txn.merchant) + '">' +
      esc(txn.merchant) + '</button>'
  el('detail-date').textContent =
    dayLabel(txn.date) + ' · ' + (single ? '1 line' : txn.lines.length + ' lines')

  const totalTone = txn.total > 0 ? 'in' : ''
  const totalSign = txn.total > 0 ? '+' : '−'

  const lines = txn.lines.map((line) => {
    const names = (line.categoryNames || [line.category]).join(' › ')
    const bits = []

    if (line.quantity) bits.push(line.quantity + (line.unit ? ' ' + line.unit : ''))
    if (line.unitPriceCents !== undefined && line.unitPriceCents !== null) {
      bits.push(money(line.unitPriceCents, true) + ' each')
    }
    bits.push(names)
    if (line.origin) bits.push(line.origin)

    const brand = line.brand === undefined || line.brand === ''
      ? ''
      : '<button class="brand-link" type="button" data-brand="' + esc(line.brand) + '">' +
        esc(line.brand) + '</button>'

    const up = line.amountCents > 0
    return '<div class="detail-line">' +
      '<div>' +
        '<p class="detail-note">' + esc(line.note || line.merchant) + '</p>' +
        '<p class="detail-meta">' + esc(bits.filter(Boolean).join(' · ')) +
          (brand === '' ? '' : ' · ' + brand) + '</p>' +
      '</div>' +
      '<span class="detail-amt' + (up ? ' in' : '') + '">' +
        (up ? '+' : '−') + esc(money(Math.abs(line.amountCents), true)) + '</span>' +
    '</div>'
  }).join('')

  el('detailBody').innerHTML =
    '<div class="detail-total"><span>Total</span>' +
      '<span class="' + totalTone + '">' + totalSign + esc(money(Math.abs(txn.total), true)) + '</span></div>' +
    lines

  el('detailBody').querySelectorAll('[data-brand]').forEach((button) => {
    button.addEventListener('click', () => openBrand(button.dataset.brand))
  })
  el('detail-title').querySelectorAll('[data-merchant]').forEach((button) => {
    button.addEventListener('click', () => openMerchant(button.dataset.merchant))
  })

  el('detail').hidden = false
  el('detailClose').focus()
}

function closeDetail() {
  el('detail').hidden = true
}

// ---- brand page ------------------------------------------------------------

// The subject page (brand or merchant) is a hash route, so the browser's back
// button returns to the dashboard and a subject can be linked directly.
function readSubjectHash() {
  if (window.location.hash === '#categories') return { kind: 'categories' }
  const match = /^#(brand|merchant|category)=(.+)$/.exec(window.location.hash)
  return match === null ? null : { kind: match[1], name: decodeURIComponent(match[2]) }
}

function openSubject(kind, name) {
  closeDetail()
  window.location.hash = kind + '=' + encodeURIComponent(name)
}

function openBrand(name) {
  openSubject('brand', name)
}

function openMerchant(name) {
  openSubject('merchant', name)
}

function subjectLines(kind, name) {
  const lines = []
  for (const month of model.months) {
    for (const expense of month.expenses || []) {
      let match
      if (kind === 'brand') {
        match = expense.brand === name
      } else if (kind === 'merchant') {
        match = expense.merchant === name
      } else {
        const wanted = name.split('/')
        const path = expense.categoryPath || [expense.category]
        match = wanted.every((slug, i) => path[i] === slug)
      }
      if (match) lines.push(expense)
    }
  }
  return lines
}

function categoryTitle(name) {
  const path = name.split('/')
  let nodes = model.months[model.months.length - 1].categories || []
  let node = null
  for (const slug of path) {
    node = nodes.find((child) => child.slug === slug) || null
    if (node === null) break
    nodes = node.children || []
  }
  return node === null ? path[path.length - 1] : node.name
}

function monthOf(date) { return date.slice(0, 7) }

function pickMonths(lines, months) {
  const set = new Set(months)
  return lines.filter((line) => set.has(monthOf(line.date)))
}

function spendOf(lines) {
  return lines.reduce((sum, line) => sum - line.amountCents, 0)
}

function quantityOf(lines) {
  let quantity = 0
  const units = new Set()
  for (const line of lines) {
    if (!line.quantity) continue
    const value = Number(line.quantity)
    if (!Number.isFinite(value)) continue
    quantity += value
    units.add(line.unit || '')
  }
  return { quantity: quantity, unit: units.size === 1 ? [...units][0] : '' }
}

const UNIT_LABELS = { l: 'Litres', ml: 'Millilitres', kg: 'Kilograms', g: 'Grams', piece: 'Pieces' }

function unitLabel(unit) {
  return UNIT_LABELS[unit] || unit.toUpperCase()
}

function signedMoney(cents) {
  const sign = cents > 0 ? '+' : cents < 0 ? '−' : ''
  return sign + money(Math.abs(cents), false)
}

function deltaBadge(current, prior) {
  if (!prior) return ''
  const change = ((current - prior) / Math.abs(prior)) * 100
  const tone = change > 0 ? 'up' : change < 0 ? 'down' : ''
  const sign = change > 0 ? '+' : change < 0 ? '−' : ''
  return '<span class="delta ' + tone + '">' + sign + Math.abs(change).toFixed(1) + '%</span>'
}

function whatRow(label, cents, total) {
  return '<div class="what-row' + (total ? ' total' : '') + '">' +
    '<span class="name">' + esc(label) + '</span>' +
    '<span class="amt">' + esc(signedMoney(cents)) + '</span></div>'
}

function subjectChart(series) {
  const peak = Math.max(1, ...series.map((item) => item.cents))
  const width = 560
  const height = 190
  const padLeft = 10
  const padRight = 10
  const top = 16
  const base = 150
  const step = series.length > 1 ? (width - padLeft - padRight) / (series.length - 1) : 0

  const points = series.map((item, i) => ({
    x: padLeft + step * i,
    y: base - (item.cents / peak) * (base - top),
    label: MONTH_NAMES[Number(item.month.slice(5, 7)) - 1].slice(0, 3),
  }))

  const line = points.map((p, i) =>
    (i === 0 ? 'M' : 'L') + p.x.toFixed(1) + ' ' + p.y.toFixed(1)).join(' ')
  const last = points[points.length - 1]
  const first = points[0]
  const area = points.length > 1
    ? line + ' L ' + last.x.toFixed(1) + ' ' + base + ' L ' + first.x.toFixed(1) + ' ' + base + ' Z'
    : ''

  const dots = points.map((p) =>
    '<circle class="brand-dot" cx="' + p.x.toFixed(1) + '" cy="' + p.y.toFixed(1) + '" r="3"></circle>' +
    '<text class="bar-label" x="' + p.x.toFixed(1) + '" y="' + (base + 16) +
      '" text-anchor="middle">' + p.label + '</text>').join('')

  return '<div class="brand-bars">' +
    '<svg viewBox="0 0 ' + width + ' ' + height + '" role="img" aria-label="Monthly spending">' +
      '<line class="bar-axis" x1="' + padLeft + '" y1="' + base + '" x2="' + (width - padRight) + '" y2="' + base + '"></line>' +
      (area === '' ? '' : '<path class="brand-area" d="' + area + '"></path>') +
      '<path class="brand-line" d="' + line + '"></path>' +
      dots +
    '</svg></div>'
}

let categoriesYear = null

// The year view behind the Details button: every root category as a row, the
// way the Transactions list looks, each opening its own page.
function renderCategoriesPage() {
  const months = model.months
  const years = [...new Set(months.map((month) => month.month.slice(0, 4)))].sort()
  if (categoriesYear === null || !years.includes(categoriesYear)) {
    categoriesYear = years[years.length - 1]
  }

  el('yearSwitch').innerHTML = years.map((y) =>
    '<button class="range-btn' + (y === categoriesYear ? ' is-active' : '') +
      '" type="button" data-year="' + y + '">' + y + '</button>').join('')
  el('yearSwitch').querySelectorAll('[data-year]').forEach((button) => {
    button.addEventListener('click', () => { categoriesYear = button.dataset.year; render() })
  })

  const names = new Map()
  for (const month of months) {
    for (const category of month.categories || []) names.set(category.slug, category.name)
  }

  const totals = new Map()
  const counts = new Map()
  let yearTotal = 0
  let yearCount = 0

  for (const month of months) {
    if (!month.month.startsWith(categoriesYear)) continue
    for (const expense of month.expenses || []) {
      const key = expense.category || 'uncategorized'
      totals.set(key, (totals.get(key) || 0) - expense.amountCents)
      counts.set(key, (counts.get(key) || 0) + 1)
      yearTotal -= expense.amountCents
      yearCount += 1
    }
  }

  const rows = [...totals.entries()].filter(([, cents]) => cents > 0).sort((a, b) => b[1] - a[1])

  // The latest month against the one before it, per category, so the year list
  // says whether the category is running hotter or colder right now.
  const yearMonths = months.filter((month) => month.month.startsWith(categoriesYear))
  const latest = yearMonths[yearMonths.length - 1] || months[months.length - 1]
  const latestIndex = months.indexOf(latest)
  const previous = latestIndex > 0 ? months[latestIndex - 1] : null
  const totalsOf = (month) => {
    const map = new Map()
    for (const expense of (month && month.expenses) || []) {
      const key = expense.category || 'uncategorized'
      map.set(key, (map.get(key) || 0) - expense.amountCents)
    }
    return map
  }
  const thisMonth = totalsOf(latest)
  const lastMonth = totalsOf(previous)
  const previousLabel = previous === null ? '' : monthLabel(previous.month).split(' ')[0].slice(0, 3)

  const monthChange = (slug) => {
    const nowCents = thisMonth.get(slug) || 0
    const beforeCents = lastMonth.get(slug) || 0
    if (nowCents === 0 && beforeCents === 0) return ''
    if (beforeCents <= 0) return nowCents > 0 ? ' · new this month' : ''
    const percent = ((nowCents - beforeCents) / beforeCents) * 100
    const tone = percent > 0 ? 'up' : percent < 0 ? 'down' : ''
    const sign = percent > 0 ? '+' : percent < 0 ? '−' : ''
    return ' · <span class="delta ' + tone + '">' + sign + Math.abs(percent).toFixed(1) + '%</span> vs ' +
      esc(previousLabel)
  }

  el('categoriesHero').innerHTML =
    '<p class="brand-total-label">' + esc(categoriesYear) + ' spending</p>' +
    '<p class="brand-total">' + esc(money(yearTotal, true)) + '</p>' +
    '<p class="brand-meta">' + yearCount + (yearCount === 1 ? ' transaction' : ' transactions') +
      ' · ' + rows.length + (rows.length === 1 ? ' category' : ' categories') + '</p>'

  el('categoriesCount').textContent = rows.length + (rows.length === 1 ? ' category' : ' categories')
  el('categoriesList').innerHTML = rows.map(([slug, cents], i) =>
    '<button class="cat-row" type="button" data-category="' + esc(slug) + '">' +
      '<span class="sw ' + TONES[i % TONES.length] + '"></span>' +
      '<span>' +
        '<span class="name">' + esc(names.get(slug) || slug) + '</span>' +
        '<span class="sub">' + (counts.get(slug) || 0) + ' transactions · ' +
          ((cents / yearTotal) * 100).toFixed(1) + '%' + monthChange(slug) + '</span>' +
      '</span>' +
      '<span class="amt">' + esc(money(cents, true)) + '</span>' +
      '<span class="chev">›</span>' +
    '</button>').join('')

  el('categoriesList').querySelectorAll('[data-category]').forEach((button) => {
    button.addEventListener('click', () => openSubject('category', button.dataset.category))
  })
}

function renderSubjectPage(kind, name) {
  el('subjectKicker').textContent = kind === 'brand' ? 'Brand' : kind === 'merchant' ? 'Merchant' : 'Category'
  el('brandName').textContent = kind === 'category' ? categoryTitle(name) : name
  el('range6').classList.toggle('is-active', rangeMonths === 6)
  el('range12').classList.toggle('is-active', rangeMonths === 12)

  const lines = subjectLines(kind, name)

  if (lines.length === 0) {
    el('brandHero').innerHTML = '<p class="empty">No expenses for this ' + esc(kind) + ' yet</p>'
    el('subjectKpis').innerHTML = ''
    el('brandBars').innerHTML = ''
    el('whatMoved').innerHTML = ''
    el('whatMovedDelta').textContent = ''
    el('brandCategories').innerHTML = ''
    el('brandTxns').innerHTML = ''
    el('brandCount').textContent = ''
    return
  }

  const total = lines.reduce((sum, line) => sum - line.amountCents, 0)
  const months = [...new Set(lines.map((line) => monthOf(line.date)))].sort()
  const average = Math.round(total / months.length)

  el('brandHero').innerHTML =
    '<p class="brand-total-label">All-time spend</p>' +
    '<p class="brand-total">' + esc(money(Math.abs(total), true)) + '</p>' +
    '<p class="brand-meta">' + lines.length + (lines.length === 1 ? ' transaction' : ' transactions') +
      ' · ' + esc(monthLabel(months[0])) + ' → ' + esc(monthLabel(months[months.length - 1])) +
      ' · ' + esc(money(Math.abs(average), false)) + ' per month</p>'

  const allMonths = model.months.map((month) => month.month)
  const currentMonths = allMonths.slice(-rangeMonths)

  // The KPI comparison is always the last three months against the three
  // before, whatever the chart range shows.
  const kpiMonths = allMonths.slice(-3)
  const kpiPriorMonths = allMonths.slice(-6, -3)
  const current = pickMonths(lines, kpiMonths)
  const prior = pickMonths(lines, kpiPriorMonths)
  const currentSpend = spendOf(current)
  const priorSpend = spendOf(prior)
  const currentQuantity = quantityOf(current)
  const priorQuantity = quantityOf(prior)

  const spendKpi =
    '<div class="kpi"><span class="kpi-label">Spend</span>' +
      '<span class="kpi-value">' + esc(money(currentSpend, false)) + '</span>' +
      '<span class="kpi-note">' + deltaBadge(currentSpend, priorSpend) +
        (priorSpend ? ' vs ' + esc(money(priorSpend, false)) + ' prior' : '') + '</span></div>'

  if (currentQuantity.quantity > 0 && currentQuantity.unit !== '') {
    const unit = currentQuantity.unit
    const priceNow = currentSpend / currentQuantity.quantity
    const priceBefore = priorQuantity.quantity > 0 ? priorSpend / priorQuantity.quantity : 0
    el('subjectKpis').innerHTML = spendKpi +
      '<div class="kpi"><span class="kpi-label">Average price</span>' +
        '<span class="kpi-value">' + esc(money(Math.round(priceNow), true)) + ' / ' + esc(unit) + '</span>' +
        '<span class="kpi-note">' + deltaBadge(priceNow, priceBefore) + '</span></div>' +
      '<div class="kpi"><span class="kpi-label">' + esc(unitLabel(unit)) + ' purchased</span>' +
        '<span class="kpi-value">' + currentQuantity.quantity.toFixed(1).replace('.', ',') + '</span>' +
        '<span class="kpi-note">' + deltaBadge(currentQuantity.quantity, priorQuantity.quantity) + '</span></div>'
  } else {
    const perMonthNow = currentSpend / Math.max(1, kpiMonths.length)
    const perMonthBefore = kpiPriorMonths.length ? priorSpend / kpiPriorMonths.length : 0
    el('subjectKpis').innerHTML = spendKpi +
      '<div class="kpi"><span class="kpi-label">Per month</span>' +
        '<span class="kpi-value">' + esc(money(Math.round(perMonthNow), false)) + '</span>' +
        '<span class="kpi-note">' + deltaBadge(perMonthNow, perMonthBefore) + '</span></div>' +
      '<div class="kpi"><span class="kpi-label">Transactions</span>' +
        '<span class="kpi-value">' + current.length + '</span>' +
        '<span class="kpi-note">' + (prior.length ? prior.length + ' prior' : '') + '</span></div>'
  }

  const series = currentMonths.map((month) => ({
    month: month,
    cents: spendOf(pickMonths(lines, [month])),
  }))
  el('brandBars').innerHTML = subjectChart(series)
  el('rangeLabel').textContent = 'Last ' + rangeMonths + ' months'

  // What moved: the last three months against the three before them.
  const recentMonths = currentMonths.slice(-3)
  const earlierMonths = currentMonths.slice(-6, -3)
  const recent = pickMonths(lines, recentMonths)
  const earlier = pickMonths(lines, earlierMonths)
  const recentSpend = spendOf(recent)
  const earlierSpend = spendOf(earlier)
  const change = recentSpend - earlierSpend
  const recentQuantity = quantityOf(recent)
  const earlierQuantity = quantityOf(earlier)

  el('whatMovedDelta').textContent = signedMoney(change) + ' vs the 3 months before'

  if (recentQuantity.quantity > 0 && recentQuantity.unit !== '' && earlierQuantity.quantity > 0) {
    const priceNow = recentSpend / recentQuantity.quantity
    const priceBefore = earlierSpend / earlierQuantity.quantity
    el('whatMoved').innerHTML =
      whatRow('Price per ' + recentQuantity.unit, (priceNow - priceBefore) * recentQuantity.quantity) +
      whatRow('Quantity purchased', (recentQuantity.quantity - earlierQuantity.quantity) * priceBefore) +
      whatRow('Change in spend', change, true) +
      '<p class="what-note">Price × quantity, the last 3 months against the 3 before.</p>'
  } else {
    const byCategory = (list) => {
      const map = new Map()
      for (const line of list) {
        const key = (line.categoryNames && line.categoryNames[0]) || line.category
        map.set(key, (map.get(key) || 0) - line.amountCents)
      }
      return map
    }
    const before = byCategory(earlier)
    const now = byCategory(recent)
    const names = new Set([...before.keys(), ...now.keys()])
    const moves = [...names]
      .map((key) => ({ name: key, delta: (now.get(key) || 0) - (before.get(key) || 0) }))
      .filter((move) => move.delta !== 0)
      .sort((a, b) => Math.abs(b.delta) - Math.abs(a.delta))
      .slice(0, 3)

    el('whatMoved').innerHTML =
      (moves.length === 0 ? '' : moves.map((move) => whatRow(move.name, move.delta)).join('')) +
      whatRow('Change in spend', change, true)
  }

  el('brand-cat-title').textContent = kind === 'category' ? 'By merchant' : 'By category'

  const byCategory = new Map()
  for (const line of lines) {
    const key = kind === 'category'
      ? (line.merchant || 'Unknown')
      : ((line.categoryNames && line.categoryNames[0]) || line.category || 'Uncategorized')
    byCategory.set(key, (byCategory.get(key) || 0) + Math.abs(line.amountCents))
  }
  el('brandCategories').innerHTML = [...byCategory.entries()]
    .sort((a, b) => b[1] - a[1])
    .map(([category, cents]) =>
      '<div class="brand-cat">' +
        '<span class="name">' + esc(category) + '</span>' +
        '<span class="amt">' + esc(money(cents, true)) + '</span>' +
        '<span class="share">' + ((cents / Math.abs(total)) * 100).toFixed(1) + '%</span>' +
      '</div>'
    ).join('')

  const sorted = lines.slice().sort((a, b) => a.date < b.date ? 1 : a.date > b.date ? -1 : 0)
  el('brandCount').textContent = sorted.length + (sorted.length === 1 ? ' line' : ' lines')
  el('brandTxns').innerHTML = '<ol class="expenses">' + sorted.map((line) =>
    '<li>' +
      '<span class="date">' + esc(dayLabel(line.date)) + '</span>' +
      '<span class="what">' +
        '<span class="merchant">' + esc(line.note || line.merchant) + '</span>' +
        '<span class="cat">' + esc(line.note
          ? line.merchant
          : (line.categoryNames || [line.category]).join(' › ')) + '</span>' +
      '</span>' +
      '<span class="amt' + (line.amountCents > 0 ? ' up' : '') + '">' +
        (line.amountCents > 0 ? '+' : '−') + esc(money(Math.abs(line.amountCents), true)) + '</span>' +
    '</li>'
  ).join('') + '</ol>'
}

// ---- income vs spending ----------------------------------------------------

function barLabel(months) {
  return 'Income and spending: ' + months.map((month) =>
    monthLabel(month.month) + ', in ' + money(month.inCents, false) +
    ', out ' + money(Math.abs(month.outCents), false)).join('; ')
}

function renderBars() {
  const months = model.months.slice(Math.max(0, index - 5), index + 1)
  const peak = Math.max(1, ...months.map((month) =>
    Math.max(month.inCents, Math.abs(month.outCents))))

  const width = 440
  const height = 200
  const padLeft = 56
  const padRight = 6
  const top = 10
  const base = 168
  const slot = (width - padLeft - padRight) / months.length
  const barWidth = Math.min(20, slot * 0.26)
  const barGap = 3

  // Round the axis to a readable step, so the labels are not fractions of a
  // peak like 2.513 EUR.
  const rough = peak / 4
  const magnitude = Math.pow(10, Math.floor(Math.log10(rough)))
  const normalized = rough / magnitude
  const step = (normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 2.5 ? 2.5 : normalized <= 5 ? 5 : 10) * magnitude
  const ceiling = Math.ceil(peak / step) * step

  const grid = []
  for (let value = step; value <= ceiling; value += step) {
    const y = base - (value / ceiling) * (base - top)
    grid.push(
      '<line class="bar-grid" x1="' + padLeft + '" y1="' + y +
        '" x2="' + (width - padRight) + '" y2="' + y + '"></line>' +
      '<text class="bar-axis-label" x="' + (padLeft - 8) + '" y="' + y +
        '" text-anchor="end" dominant-baseline="middle">' +
        esc(money(value, false)) + '</text>')
  }

  const bars = months.map((month, i) => {
    const centre = padLeft + slot * i + slot / 2
    const inHeight = (month.inCents / ceiling) * (base - top)
    const outHeight = (Math.abs(month.outCents) / ceiling) * (base - top)
    const left = centre - barWidth - barGap / 2
    const label = MONTH_NAMES[Number(month.month.slice(5, 7)) - 1].slice(0, 3)

    return '<rect class="bar-in" x="' + left + '" y="' + (base - inHeight) +
        '" width="' + barWidth + '" height="' + inHeight + '" rx="3"></rect>' +
      '<rect class="bar-out" x="' + (centre + barGap / 2) + '" y="' + (base - outHeight) +
        '" width="' + barWidth + '" height="' + outHeight + '" rx="3"></rect>' +
      '<text class="bar-label" x="' + centre + '" y="' + (base + 16) +
        '" text-anchor="middle">' + label + '</text>'
  }).join('')

  el('bars').innerHTML =
    '<svg viewBox="0 0 ' + width + ' ' + height + '" role="img" aria-label="' +
      esc(barLabel(months)) + '">' +
      grid.join('') +
      '<line class="bar-axis" x1="' + padLeft + '" y1="' + base +
        '" x2="' + (width - padRight) + '" y2="' + base + '"></line>' +
      bars +
    '</svg>'
}

// ---- render ----------------------------------------------------------------

function renderFreshness(doc) {
  const first = doc.months[0].month
  const last = doc.months[doc.months.length - 1].month
  const built = new Date(doc.generatedAt)
  const builtText = isNaN(built.getTime())
    ? doc.generatedAt
    : built.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })

  const now = new Date()
  const current = now.getFullYear() + '-' + String(now.getMonth() + 1).padStart(2, '0')
  const stale = last < current ? ' · no data for this month yet' : ''

  el('freshness').textContent =
    'from generation ' + doc.source.generation + ' · built ' + builtText +
    ' · ' + first + ' → ' + last + stale
}

function render() {
  const subject = readSubjectHash()
  const onYearView = subject !== null && subject.kind === 'categories'

  el('dashboard').hidden = subject !== null
  el('categoriesPage').hidden = !onYearView
  el('brandPage').hidden = subject === null || onYearView

  if (onYearView) {
    renderCategoriesPage()
    return
  }
  if (subject !== null) {
    renderSubjectPage(subject.kind, subject.name)
    return
  }

  const month = model.months[index]
  const count = transactionsOf(month).length

  el('monthLabel').textContent = monthLabel(month.month)
  el('headNote').textContent = count === 0
    ? 'No expenses in ' + monthLabel(month.month) + '.'
    : count + (count === 1 ? ' transaction' : ' transactions') + ' in ' + monthLabel(month.month) + '.'
  el('prev').disabled = index === 0
  el('next').disabled = index === model.months.length - 1

  renderSummary(month)
  renderWatch()
  renderPurchases()
  renderCategory(month)
  renderBars()
  renderTransactions(month)
}

el('prev').addEventListener('click', () => {
  if (index > 0) { index -= 1; drillPath = null; render() }
})
el('next').addEventListener('click', () => {
  if (index < model.months.length - 1) { index += 1; drillPath = null; render() }
})
el('brandBack').addEventListener('click', () => { window.location.hash = '' })
el('categoriesBack').addEventListener('click', () => { window.location.hash = '' })
el('categoryDetails').addEventListener('click', () => { window.location.hash = 'categories' })
el('range6').addEventListener('click', () => { rangeMonths = 6; render() })
el('range12').addEventListener('click', () => { rangeMonths = 12; render() })
window.addEventListener('hashchange', render)
el('detailClose').addEventListener('click', closeDetail)
el('detail').addEventListener('click', (event) => {
  if (event.target === el('detail')) closeDetail()
})
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && !el('detail').hidden) closeDetail()
})

fetch(DATA_URL, { cache: 'no-store' })
  .then((response) => {
    if (!response.ok) throw new Error('HTTP ' + response.status)
    return response.json()
  })
  .then((doc) => {
    if (doc.schemaVersion !== SCHEMA_VERSION || doc.kind !== KIND) {
      throw new Error('not a v1 finance read model')
    }
    if (!Array.isArray(doc.months) || doc.months.length === 0) {
      throw new Error('no months in the read model')
    }

    model = doc
    model.months.sort((a, b) => a.month.localeCompare(b.month))
    index = model.months.length - 1

    renderFreshness(model)
    render()
  })
  .catch((error) => showError('Could not load the read model: ' + error.message))
