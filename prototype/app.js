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
  el('kpis').innerHTML = '<p class="empty">' + esc(message) + '</p>'
  el('expenses').innerHTML = ''
  el('donut').innerHTML = ''
  el('legend').innerHTML = ''
  el('freshness').textContent = ''
}

// The month's totals. Money in is green, money out is red, and the net keeps
// its sign and a word, so colour is never the only signal.
function renderKpis(month) {
  const net = month.netCents
  const tone = net === 0 ? 'neutral' : net > 0 ? 'good' : 'bad'
  const state = net === 0 ? 'even' : net > 0 ? 'surplus' : 'deficit'
  const sign = net > 0 ? '+' : net < 0 ? '−' : ''

  el('kpis').innerHTML =
    '<div class="kpi good"><span class="label">in</span>' +
      '<strong class="value">' + esc(money(month.inCents, false)) + '</strong></div>' +
    '<div class="kpi bad"><span class="label">out</span>' +
      '<strong class="value">' + esc(money(Math.abs(month.outCents), false)) + '</strong></div>' +
    '<div class="kpi net ' + tone + '"><span class="label">net</span>' +
      '<strong class="value">' + sign + esc(money(Math.abs(net), false)) + '</strong>' +
      '<span class="state ' + tone + '">' + state + '</span></div>'
}

// The expense list: one line per split, oldest first.
function renderExpenses(month) {
  const rows = month.expenses || []

  el('expenseCount').textContent = rows.length === 0 ? '' : '(' + rows.length + ')'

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
    .map((category) => ({ name: category.name, cents: Math.abs(category.cents) }))

  if (ranked.length <= MAX_SLICES) return ranked

  const head = ranked.slice(0, MAX_SLICES)
  const tail = ranked.slice(MAX_SLICES).reduce((sum, category) => sum + category.cents, 0)
  return head.concat([{ name: 'Other', cents: tail }])
}

function describe(items, total) {
  return 'Spending by category: ' + items.map((item) =>
    item.name + ' ' + ((item.cents / total) * 100).toFixed(0) + '%').join(', ')
}

function renderBreakdown(month) {
  const items = slices(month)
  const total = items.reduce((sum, item) => sum + item.cents, 0)

  if (items.length === 0 || total === 0) {
    el('donut').innerHTML = '<p class="empty">No spending recorded</p>'
    el('legend').innerHTML = ''
    return
  }

  const radius = 80
  const circumference = 2 * Math.PI * radius
  let offset = 0

  const arcs = items.map((item, i) => {
    const dash = (item.cents / total) * circumference
    const arc =
      '<circle class="arc ' + TONES[i % TONES.length] + '" cx="100" cy="100" r="' + radius + '"' +
      ' fill="none" stroke-width="30"' +
      ' stroke-dasharray="' + dash + ' ' + (circumference - dash) + '"' +
      ' stroke-dashoffset="' + (-offset) + '" data-index="' + i + '"></circle>'
    offset += dash
    return arc
  }).join('')

  el('donut').innerHTML =
    '<svg viewBox="0 0 200 200" role="img" aria-label="' + esc(describe(items, total)) + '">' +
      '<g transform="rotate(-90 100 100)">' + arcs + '</g>' +
    '</svg>' +
    '<div class="donut-total"><span>spent</span><strong>' + esc(money(total, false)) + '</strong></div>'

  el('legend').innerHTML = items.map((item, i) => {
    const share = (item.cents / total) * 100
    return '<li data-index="' + i + '">' +
      '<span class="sw ' + TONES[i % TONES.length] + '"></span>' +
      '<span class="name">' + esc(item.name) + '</span>' +
      '<span class="amt">' + esc(money(item.cents, true)) + '</span>' +
      '<span class="share">' + share.toFixed(1) + '%</span>' +
    '</li>'
  }).join('')

  bindHighlight()
}

// Tapping a slice or its legend row highlights both; tapping again clears.
// Hover is not part of the interaction: this is a phone-first page.
function bindHighlight() {
  const donut = el('donut')
  const legend = el('legend')
  let active = null

  function select(selected) {
    active = active === selected ? null : selected
    donut.classList.toggle('dimmed', active !== null)
    donut.querySelectorAll('.arc').forEach((arc) => {
      arc.classList.toggle('is-active', Number(arc.dataset.index) === active)
    })
    legend.querySelectorAll('li').forEach((row) => {
      row.classList.toggle('is-active', Number(row.dataset.index) === active)
    })
  }

  donut.querySelectorAll('.arc').forEach((arc) => {
    arc.addEventListener('click', () => select(Number(arc.dataset.index)))
  })
  legend.querySelectorAll('li').forEach((row) => {
    row.addEventListener('click', () => select(Number(row.dataset.index)))
  })
}

// Income against spending for the last six months ending at the selected one.
// Desktop only: the CSS hides this card on a narrow viewport.
function barLabel(window) {
  return 'Income and spending: ' + window.map((month) =>
    monthLabel(month.month) + ', in ' + money(month.inCents, false) +
    ', out ' + money(Math.abs(month.outCents), false)).join('; ')
}

function renderBars() {
  const end = index
  const window = model.months.slice(Math.max(0, end - 5), end + 1)
  const peak = Math.max(1, ...window.map((month) =>
    Math.max(month.inCents, Math.abs(month.outCents))))

  const width = 360
  const height = 170
  const base = height - 26
  const top = 8
  const slot = width / window.length
  const barWidth = Math.min(26, slot * 0.3)
  const gap = 4

  const bars = window.map((month, i) => {
    const centre = slot * i + slot / 2
    const inHeight = (month.inCents / peak) * (base - top)
    const outHeight = (Math.abs(month.outCents) / peak) * (base - top)
    const left = centre - barWidth - gap / 2
    const label = MONTH_NAMES[Number(month.month.slice(5, 7)) - 1].slice(0, 3)

    return '<rect class="bar-in" x="' + left + '" y="' + (base - inHeight) +
        '" width="' + barWidth + '" height="' + inHeight + '" rx="3"></rect>' +
      '<rect class="bar-out" x="' + (centre + gap / 2) + '" y="' + (base - outHeight) +
        '" width="' + barWidth + '" height="' + outHeight + '" rx="3"></rect>' +
      '<text class="bar-label" x="' + centre + '" y="' + (base + 16) +
        '" text-anchor="middle">' + label + '</text>'
  }).join('')

  el('bars').innerHTML =
    '<svg viewBox="0 0 ' + width + ' ' + height + '" role="img" aria-label="' +
      esc(barLabel(window)) + '">' +
      '<line class="bar-axis" x1="0" y1="' + base + '" x2="' + width + '" y2="' + base + '"></line>' +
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

  el('monthLabel').textContent = monthLabel(month.month)
  el('prev').disabled = index === 0
  el('next').disabled = index === model.months.length - 1

  renderKpis(month)
  renderExpenses(month)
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
