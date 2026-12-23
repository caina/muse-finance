'use strict'

// Regression guard for Avg spending (owner bug 2026-12-23: card showed an
// average above every visible chart month because its window — previous six
// complete months, containing a one-off purchase — was not named and differs
// from the chart window). Synthetic data only. Asserts:
//   - window is exactly the six months before the selected month
//   - label names that window's first and last month
//   - average lies between min and max monthly total of the same window
//   - fewer than six prior months -> null (no partial-window average)
// Run: node prototype/avg-spending.test.js (also part of `make check`)

const fs = require('fs')
const path = require('path')
const vm = require('vm')

const source = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8')
const elements = {}
const sandbox = {
  console,
  Intl,
  URLSearchParams,
  window: { location: { search: '', hash: '' }, addEventListener() {} },
  document: {
    getElementById(id) {
      if (!elements[id]) {
        elements[id] = { innerHTML: '', textContent: '', hidden: false, addEventListener() {} }
      }
      return elements[id]
    },
    addEventListener() {},
  },
  fetch: () => new Promise(() => {}),
}
sandbox.globalThis = sandbox
vm.createContext(sandbox)

const driver = `
;const months = [
  { month: '2026-06', outCents: -4000000 },
  { month: '2026-07', outCents: -600000 },
  { month: '2026-08', outCents: -700000 },
  { month: '2026-09', outCents: -800000 },
  { month: '2026-10', outCents: -900000 },
  { month: '2026-11', outCents: -1000000 },
  { month: '2026-12', outCents: -500000 },
]
;globalThis.__result = {
  dec: avgSpending(months, 6),
  early: avgSpending(months, 3),
}
`
vm.runInContext(source + driver, sandbox)

const { dec, early } = sandbox.__result
const assert = (cond, msg) => { if (!cond) { console.error('FAIL: ' + msg); process.exit(1) } }

assert(dec !== null, 'average computed with six prior months')
assert(dec.window.join(',') === '2026-06,2026-07,2026-08,2026-09,2026-10,2026-11',
  'window is previous six complete months, selected excluded: ' + dec.window)
assert(dec.label === 'Avg/month · Jun 2026–Nov 2026',
  'label names actual window: ' + dec.label)
const totals = [4000000, 600000, 700000, 800000, 900000, 1000000]
assert(dec.avgCents === Math.round(totals.reduce((a, b) => a + b, 0) / 6),
  'average arithmetic: ' + dec.avgCents)
assert(dec.avgCents >= Math.min(...totals) && dec.avgCents <= Math.max(...totals),
  'average between min and max of same window')
assert(early === null, 'no average with fewer than six prior months')

console.log('avg-spending guard OK:', dec.label, dec.avgCents)
