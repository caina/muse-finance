'use strict'

// Regression guard for the Income vs spending chart (owner bug 2026-12-23:
// bar groups rendered one month left of their x labels and overlapped
// neighbouring groups). Geometry assertions on the rendered SVG, synthetic
// data only:
//   - one income+spending group per month label (6 groups, 6 labels)
//   - each group's centre x equals its label centre x (tolerance 0.5 units)
//   - groups do not overlap each other
// Run: node prototype/bars-geometry.test.js   (also part of `make check`)
// APP_JS=<path> overrides the file under test (used to prove the guard
// fails against offset positioning logic).

const fs = require('fs')
const path = require('path')
const vm = require('vm')

const appPath = process.env.APP_JS || path.join(__dirname, 'app.js')
const source = fs.readFileSync(appPath, 'utf8')

// Minimal DOM/window stubs: app.js only needs these at load time; the fetch
// never resolves, so no render happens until we drive renderBars ourselves.
const elements = {}
const sandbox = {
  console,
  Intl,
  URLSearchParams,
  window: {
    location: { search: '', hash: '' },
    addEventListener() {},
  },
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

// Append a driver in the same scope so it can set the module-level
// model/index and call renderBars directly.
const driver = `
;model = { months: [
  { month: '2026-01', inCents: 500000, outCents: -420000 },
  { month: '2026-02', inCents: 510000, outCents: -430000 },
  { month: '2026-03', inCents: 520000, outCents: -440000 },
  { month: '2026-04', inCents: 530000, outCents: -450000 },
  { month: '2026-05', inCents: 900000, outCents: -460000 },
  { month: '2026-06', inCents: 10000, outCents: -470000 },
] }
index = 5
renderBars()
`
vm.runInContext(source + driver, sandbox)

const svg = elements.bars.innerHTML
if (!svg) throw new Error('renderBars produced no SVG')

const rects = [...svg.matchAll(/<rect class="(bar-in|bar-out)" x="([\d.-]+)" y="[\d.-]+" width="([\d.-]+)"/g)]
  .map((m) => ({ cls: m[1], x: Number(m[2]), width: Number(m[3]) }))
const labels = [...svg.matchAll(/<text class="bar-label" x="([\d.-]+)"[^>]*>([^<]+)<\/text>/g)]
  .map((m) => ({ x: Number(m[1]), text: m[2] }))

const failures = []
const check = (ok, message) => { if (!ok) failures.push(message) }

check(labels.length === 6, `expected 6 month labels, got ${labels.length}`)
check(rects.length === 12, `expected 12 bars (6 groups x 2), got ${rects.length}`)

const groups = []
for (let i = 0; i < labels.length; i++) {
  const pair = rects.slice(i * 2, i * 2 + 2)
  if (pair.length < 2) break
  check(pair[0].cls === 'bar-in' && pair[1].cls === 'bar-out',
    `group ${labels[i].text}: expected income then spending bar`)
  const left = Math.min(pair[0].x, pair[1].x)
  const right = Math.max(pair[0].x + pair[0].width, pair[1].x + pair[1].width)
  const centre = (left + right) / 2
  groups.push({ label: labels[i].text, left, right, centre })
  check(Math.abs(centre - labels[i].x) <= 0.5,
    `group ${labels[i].text}: centre ${centre.toFixed(2)} != label centre ${labels[i].x.toFixed(2)}`)
  if (i > 0) {
    check(left >= groups[i - 1].right,
      `group ${labels[i].text} overlaps ${groups[i - 1].label}: left ${left.toFixed(2)} < prev right ${groups[i - 1].right.toFixed(2)}`)
  }
}

if (failures.length) {
  console.error('bars geometry FAILED:\n  ' + failures.join('\n  '))
  process.exit(1)
}
console.log('bars geometry OK: 6 groups centred on labels, no overlap')
