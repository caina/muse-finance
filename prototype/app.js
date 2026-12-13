'use strict'

// Local prototype of the Space dashboard, over the synthetic read model.
// No dependencies, no build step, no network beyond the one data file — the
// same constraints the real Space has. The real page is built by Muse from
// docs/space-build-request.md.

const DATA_URL = new URLSearchParams(window.location.search).get('data') ||
  '../fixtures/synthetic/read-model.json'

const SCHEMA_VERSION = 1
const KIND = 'finance.read-model'
const MAX_SLICES = 6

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
// The category the expense list is drilled into, as a top-level slug.
let drill = null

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

function dayLabel(iso) {
  const [, month, day] = iso.split('-').map(Number)
  return String(day).padStart(2, '0') + ' ' + MONTH_NAMES[month - 1].slice(0, 3)
}

function showError(message) {
  el('monthLabel').textContent = '—'
  el('headNote').textContent = ''
  el('kpis').innerHTML = '<p class="empty">' + esc(message) + '</p>'
  el('expenses').innerHTML = ''
  el('categoryBody').innerHTML = ''
  el('bars').innerHTML = ''
  el('freshness').textContent = ''
}

// Totals: three cards, money in green and money out red, exactly the tone pair
// the first dashboard used.
function renderKpis(month) {
  const net = month.netCents
  const tone = net > 0 ? 'in' : net < 0 ? 'out' : 'neutral'
  const state = net > 0 ? 'surplus' : net < 0 ? 'deficit' : 'even'
  const sign = net > 0 ? '+' : net < 0 ? '−' : ''

  el('kpis').innerHTML =
    '<article class="card kpi"><div class="kpi-body">' +
      '<span class="kpi-label">Income</span>' +
      '<p class="kpi-value in">' + esc(money(month.inCents, false)) + '</p>' +
      incomeOrigin(month) +
    '</div></article>' +
    '<article class="card kpi"><div class="kpi-body">' +
      '<span class="kpi-label">Expenses</span>' +
      '<p class="kpi-value out">' + esc(money(Math.abs(month.outCents), false)) + '</p>' +
      '<span class="kpi-caption">this month</span>' +
    '</div></article>' +
    '<article class="card kpi net"><div class="kpi-body">' +
      '<span class="kpi-label">Net</span>' +
      '<p class="kpi-value ' + tone + '">' + sign + esc(money(Math.abs(net), false)) + '</p>' +
      '<span class="badge ' + tone + '">' + state + '</span>' +
    '</div></article>'
}

// Income origin: who the money came from, small under the Income total, so
// the figure can be checked at a glance. Lines arrive largest first.
function incomeOrigin(month) {
  const lines = month.income || []
  if (!lines.length) return '<span class="kpi-caption">this month</span>'
  return '<ul class="income-origin">' + lines.map((line) =>
    '<li><span>' + esc(line.source) + '</span>' +
    '<span class="in">+' + esc(money(line.amountCents, false)) + '</span></li>'
  ).join('') + '</ul>'
}

// The expense list: every split of the month, oldest first.
function renderExpenses(month) {
  const rows = month.expenses || []

  el('expenseCount').textContent =
    rows.length === 0 ? 'none' : rows.length + (rows.length === 1 ? ' line' : ' lines')

  if (rows.length === 0) {
    el('expenses').innerHTML = '<li class="empty">No expenses recorded</li>'
    return
  }

  el('expenses').innerHTML = rows.map((expense) =>
    '<li>' +
      '<span class="date">' + esc(dayLabel(expense.date)) + '</span>' +
      '<span class="what">' +
        '<span class="merchant">' + esc(expense.merchant) + '</span>' +
        '<span class="cat">' + esc(expense.category) + '</span>' +
      '</span>' +
      '<span class="amt">−' + esc(money(Math.abs(expense.amountCents), true)) + '</span>' +
    '</li>'
  ).join('')
}

// Top-level categories, magnitudes, largest first, with the tail rolled into
// "Other" so the phone shows six readable slices at most.
function slices(month) {
  const ranked = month.categories
    .slice()
    .sort((a, b) => a.cents - b.cents)
    .map((category) => ({
      slug: category.slug,
      name: category.name,
      cents: Math.abs(category.cents),
    }))

  if (ranked.length <= MAX_SLICES) return ranked

  const head = ranked.slice(0, MAX_SLICES)
  const tail = ranked.slice(MAX_SLICES).reduce((sum, category) => sum + category.cents, 0)
  return head.concat([{ slug: null, name: 'Other', cents: tail }])
}

function describe(items, total) {
  return 'Spending by category: ' + items.map((item) =>
    item.name + ' ' + ((item.cents / total) * 100).toFixed(0) + '%').join(', ')
}

function categoryOf(month, slug) {
  return month.categories.find((category) => category.slug === slug) ||
    { slug: slug, name: slug, cents: 0 }
}

// The drilldown, the way the first money_app did it: the card's surface is
// replaced by the branch that leads back, the category's total, and every
// transaction inside it.
function drilldown(month, slug) {
  const category = categoryOf(month, slug)
  const lines = (month.expenses || []).filter((expense) => expense.category === slug)

  const rows = lines.map((expense) =>
    '<li>' +
      '<span class="date">' + esc(dayLabel(expense.date)) + '</span>' +
      '<span class="what">' +
        '<span class="merchant">' + esc(expense.merchant) + '</span>' +
        '<span class="cat">' + esc(expense.category) + '</span>' +
      '</span>' +
      '<span class="amt">−' + esc(money(Math.abs(expense.amountCents), true)) + '</span>' +
    '</li>'
  ).join('')

  return '<div class="drill-head">' +
      '<button class="drill-back" type="button" data-back aria-label="Back to categories">‹</button>' +
      '<p class="drill-trail"><span>All</span><span class="sep">›</span>' +
        '<strong>' + esc(category.name) + '</strong></p>' +
      '<span class="drill-total">' + esc(money(Math.abs(category.cents), true)) + '</span>' +
    '</div>' +
    '<ol class="expenses drill-lines">' +
      (rows === '' ? '<li class="empty">No lines in this category</li>' : rows) +
    '</ol>'
}

function renderBreakdown(month) {
  const body = el('categoryBody')

  // The donut and its legend share the card's two columns; the drilldown owns
  // the whole surface, so the grid is switched off while it is open.
  body.classList.toggle('drilling', drill !== null)

  if (drill !== null) {
    body.innerHTML = drilldown(month, drill)
    body.querySelector('[data-back]').addEventListener('click', () => {
      drill = null
      render()
    })
    return
  }

  const items = slices(month)
  const total = items.reduce((sum, item) => sum + item.cents, 0)

  if (items.length === 0 || total === 0) {
    body.innerHTML = '<p class="empty">No spending recorded</p>'
    return
  }

  const radius = 80
  const circumference = 2 * Math.PI * radius
  const gap = 3
  let offset = 0

  const arcs = items.map((item, i) => {
    const length = (item.cents / total) * circumference
    const dash = Math.max(length - gap, 1)
    const arc =
      '<circle class="arc ' + TONES[i % TONES.length] + '" cx="100" cy="100" r="' + radius + '"' +
      ' fill="none" stroke-width="30"' +
      ' stroke-dasharray="' + dash + ' ' + (circumference - dash) + '"' +
      ' stroke-dashoffset="' + (-offset) + '" data-index="' + i + '"></circle>'
    offset += length
    return arc
  }).join('')

  const legend = items.map((item, i) => {
    const share = (item.cents / total) * 100
    return '<li data-index="' + i + '">' +
      '<span class="sw ' + TONES[i % TONES.length] + '"></span>' +
      '<span class="name">' + esc(item.name) + '</span>' +
      '<span class="amt">' + esc(money(item.cents, true)) + '</span>' +
      '<span class="share">' + share.toFixed(1) + '%</span>' +
    '</li>'
  }).join('')

  body.innerHTML =
    '<div class="donut-wrap" data-donut>' +
      '<svg viewBox="0 0 200 200" role="img" aria-label="' + esc(describe(items, total)) + '">' +
        '<g transform="rotate(-90 100 100)">' + arcs + '</g>' +
      '</svg>' +
      '<div class="donut-total"><span>spent</span><strong>' +
        esc(money(total, false)) + '</strong></div>' +
    '</div>' +
    '<ol class="legend" data-legend>' + legend + '</ol>'

  bindDrill(items)
}

// Tapping a slice or its legend row drills the expense list into that
// category; tapping it again, or "show all", clears it. "Other" is a roll-up of
// several categories, so it has nothing to drill into.
// Hover is not part of the interaction: this is a phone-first page.
function bindDrill(items) {
  function select(index) {
    const item = items[index]
    if (!item || item.slug === null) return
    drill = item.slug
    render()
  }

  const body = el('categoryBody')
  body.querySelectorAll('.arc').forEach((arc) => {
    arc.addEventListener('click', () => select(Number(arc.dataset.index)))
  })
  body.querySelectorAll('.legend li').forEach((row) => {
    row.addEventListener('click', () => select(Number(row.dataset.index)))
  })
}

// The old MonthlySummary: income, expenses, net, and the savings rate bar.
// The rate is one division, derived here rather than stored.
function renderSummary(month) {
  const net = month.netCents
  const savingsBps = month.inCents > 0 ? Math.round((net / month.inCents) * 10000) : null
  const tone = net >= 0 ? 'in' : 'out'
  const sign = net > 0 ? '+' : net < 0 ? '−' : ''

  let html =
    '<div class="summary-row"><span class="label">Income</span>' +
      '<span class="value in">' + esc(money(month.inCents, false)) + '</span></div>' +
    '<div class="summary-row"><span class="label">Expenses</span>' +
      '<span class="value out">' + esc(money(Math.abs(month.outCents), false)) + '</span></div>' +
    '<hr class="summary-rule">' +
    '<div class="summary-row summary-net"><span class="label">Net result</span>' +
      '<span class="value ' + tone + '">' + sign + esc(money(Math.abs(net), false)) + '</span></div>'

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

// Income against spending, six months ending at the selected one. The series
// colours are the old dashboard's violet and rose, not the green/red text pair.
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
  const month = model.months[index]

  // A drill that the selected month does not have is dropped, not carried.
  if (drill !== null && !month.categories.some((category) => category.slug === drill)) {
    drill = null
  }

  const count = (month.expenses || []).length

  el('monthLabel').textContent = monthLabel(month.month)
  el('headNote').textContent = count === 0
    ? 'No expenses in ' + monthLabel(month.month) + '.'
    : count + (count === 1 ? ' expense' : ' expenses') + ' in ' + monthLabel(month.month) + '.'
  el('prev').disabled = index === 0
  el('next').disabled = index === model.months.length - 1

  renderKpis(month)
  renderExpenses(month)
  renderSummary(month)
  renderBreakdown(month)
  renderBars()
}

el('prev').addEventListener('click', () => {
  if (index > 0) { index -= 1; render() }
})
el('next').addEventListener('click', () => {
  if (index < model.months.length - 1) { index += 1; render() }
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
