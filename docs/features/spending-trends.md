# Spending trends

Status: investigation, nothing built. Written 2026-12-13.

## Problem

The dashboard answers "where did this month's money go" (donut, drilldown,
transactions). It does not answer "is this going up or down":

- Fuel is the main running cost of a car. Is monthly fuel spend rising —
  and if so, because fuel got more expensive, or because more was driven?
- Supermarket spend is the biggest flexible category. Is it creeping up?
  More trips, bigger baskets, or higher prices?

A single month's total cannot answer either. Both need a series, a
baseline to compare against, and — for fuel — a decomposition of total
into price × volume.

## What established apps do

**Monarch Money** — Reports has Trend Bars (grouped or stacked bars over
time, grouped by category, group, or merchant; click a bar to filter to
that period), plus donut/breakdown/treemap for composition
([help.monarch.com](https://help.monarch.com/hc/en-us/articles/21846787088916-Using-Reports)).
The community MM-Tweaks extension exists largely because users wanted
proper comparisons: last month vs this month, same month last year (the
preferred view), same quarter last year, year-to-date pacing, deviation
shading at >15/25/50/100%, and an explicit "compare to end of month"
toggle for partial months
([paresi.net](https://paresi.net/MonarchMoneyTweaks/documentation/trends/)).
Lesson: the comparison baseline matters more than the chart type, and
same-month-last-year beats last-month when seasonality exists.

**YNAB** — Reflect reports: Spending Breakdown (ranked categories),
Spending Trends (category totals over time), Income v Expense; each
category also shows its average spend over up to 12 months, which feeds
targets. No anomaly flags for the current month
([fedvest.app/compare](https://fedvest.app/compare)).

**Copilot Money** — category list ranked against budget or last month,
merchant-level breakdowns, and pushed insights of the form "dining is
40% more than last month"; recurring-charge detection flags price
increases on subscriptions. Insight-as-sentence, not just charts.

**Rocket Money / Simplifi** — watchlists: chosen categories/payees shown
this month beside a 12-month average; Simplifi compares this month with
last month and each week with the week before. The watchlist idea —
pin the few categories you care about — maps directly to fuel and
supermarket.

**Actual Budget / Firefly III** (self-hosted, closest cousins) — both do
category spending trends across months and multi-year reporting; Firefly
is the stronger reporter, Actual the envelope budgeter
([selfhostedguides.com](https://www.selfhostedguides.com/actual-budget-vs-firefly-iii/)).
Neither decomposes price vs volume; that is beyond bank-transaction data.

**Emma / Finanzguru / Outbank** — category analysis with period
comparison is standard, but public documentation of the exact trend
visualisations is thin; nothing found that the apps above don't do
better documented. Not a useful reference beyond "category + period
comparison is table stakes".

**Dashboard design practice** — line for trend, columns for discrete
period totals, sparklines for a trend inside a list row, small multiples
for many series at once, overlay-years or cycle plots for seasonality,
rolling averages to smooth noise while keeping raw points visible, and
never more than ~5 lines on one chart
([data-illustrator.com](https://www.data-illustrator.com/how-to-visualize-change-over-time/),
[mostly.unlikely.guide](https://mostly.unlikely.guide/design-principles.html)).
KPI tiles pair a value with delta vs prior period, delta vs same period
last year, and an optional sparkline
([cursa.app](https://cursa.app/en/page/dashboards-that-answer-questions-kpis-breakdowns-and-filters)).

## Design patterns, ranked for this app

1. **Delta against a trailing baseline** (this month vs average of prior
   6/12 complete months, in € and %). One number, answers "up or down"
   instantly, works on mobile, no chart needed. Every app above has
   some form of it; it is the highest-value, lowest-cost pattern.
2. **12-month series with rolling average** — monthly bars (discrete
   totals) plus a 3-month trailing average line (direction). Raw points
   stay visible; the average carries the trend. Partial current month
   rendered hatched/lighter and excluded from the average.
3. **Sparkline + delta chip in the category legend** — trend signal
   where the eye already is, for every category at once, no extra card.
4. **Same-month-last-year comparison** — the seasonality-proof delta.
   Needs ≥13 months of history; the ledger has years, so available.
5. **Small multiples** — one mini chart per pinned category (fuel,
   supermarket, …). Good desktop overview; on mobile it becomes a
   vertical stack, which is fine.
6. **Price × volume decomposition** — only fuel (and receipt products)
   can do this, and only with receipt data. Highest insight per chart,
   highest data cost.
7. **Anomaly flags** — "unusual for this category" when a month exceeds
   baseline by a threshold (e.g. >50% and >€50). Cheap once baselines
   exist; risk is noise, so thresholds must be conservative.

## Pitfalls

- **Partial current month.** Comparing 13 days against full months
  always looks like a saving. Either compare month-to-date against the
  same stretch of prior months, or exclude the current month from
  deltas and mark it visually. MM-Tweaks' end-of-month toggle exists
  because this bites everyone.
- **Irregular annual bills.** Insurance, car tax, subscriptions renew
  yearly and spike one month. Rolling averages and same-month-last-year
  handle them; month-over-month deltas scream falsely. Prefer baseline
  = trailing average, not last month.
- **Category reclassification.** Moving a merchant between categories
  rewrites history and fakes a trend. Trends are only as stable as the
  taxonomy; note reclassifications when they happen.
- **Month length and trip timing.** February is short; a fuel fill on
  the 31st vs the 1st shifts a month. Per-week normalisation
  (total × 7 / days-in-month) or rolling averages damp this.
- **Inflation / price level.** A rising supermarket line over years is
  partly prices, not behaviour. Per-trip and per-week views separate
  frequency from basket size; true price decomposition needs receipts.
- **Small bases.** +200% on a €5 category is noise. Always show € delta
  beside %, and suppress flags below an absolute floor.

## Proposals for muse-finance

Current read model (v1): per month, `categories[]` with `children[]`
(monthly totals per top-level and child category), `expenses[]` lines
(date, merchant, top-level category slug, amount), `income[]`. The Space
already holds every month, so any series over months is client-side
aggregation of data already pushed — unless noted, **no pipeline change**.

### P1. Category trend card (MVP)

Tap a category (or child, e.g. Transport › Fuel) → trend card: 12 monthly
bars, 3-month trailing average line, current partial month lighter,
headline delta vs trailing 6-month average of complete months
("€212, +18% vs your usual €180" — synthetic). Toggle: 6 / 12 / 24
months. Mobile: full-width card under the donut, bars ≥44px tap targets
showing the month value.

Data: already in the read model (`categories[].children` per month).
No pipeline change. Client-side only.

### P2. Sparkline + delta chip in the legend

Each donut legend row gains a 12-month sparkline and a small chip
(▲12% / ▼4% vs trailing average, muted when within ±10%). Scans all
categories for movement without opening anything.

Data: already present. No pipeline change. Mobile: sparkline may drop
below 360px, chip stays.

### P3. Year-over-year same-month

In the trend card, a second delta: vs same month last year, plus
optional overlay of last year's 12 months as a grey line. Answers
seasonal categories (heating, travel, gifts) honestly.

Data: already present (history is years deep). No pipeline change.

### P4. Supermarket merchant trend + per-trip average

Merchant-level series for the top supermarket merchants: monthly total,
trips count, average basket (total / trips), spend per week. Separates
"going more often" from "spending more per trip" from "prices".
Merchant grouping needs canonical merchant names — the read model's
`expenses[].merchant` is canonical-or-statement name, good enough for
the big chains; a small alias map in the pipeline would clean the rest.

Data: derivable client-side from `expenses[]` (merchant + date +
amount), but only for top-level category lines; receipt-split lines
carry the supermarket merchant too, so trip counting must count
distinct (date, merchant) transaction groups, not lines. Cleaner:
pipeline emits `merchants[]` per month {merchant, cents, trips} for the
top N merchants. Small read-model addition, validated like categories.

### P5. Fuel decomposition: total = litres × price/litre

Three aligned series: monthly fuel €, litres bought, average €/litre.
This is the only proposal that answers *why* fuel spend moved.
Bank transactions alone cannot do it — the statement shows €, not
litres. Needs fuel receipts (paper/photo or app export) extracted like
supermarket receipts: date, litres, price per litre, total; merged
against the card transaction by amount/date, same rule as
`docs/receipt-import.md`. Coverage will be partial at first, so the
card must show coverage ("based on 6 of 8 fills") and never silently
mix covered and uncovered months. Fallback until coverage is good:
€/fill and fills/month from bank data alone (P1 applied to Fuel), which
already separates frequency from fill size.

Data: new receipt type + pipeline aggregation `fuel[]` per month
{litresMilli, cents, fills, coveredFills}. Read-model addition.
Mobile: three stacked mini-charts sharing the month axis (small
multiples), not one dual-axis chart.

### P6. Anomaly / insight line

One sentence under the totals when something moved: "Fuel is 32% above
your usual month" / "Supermarket spend is the highest in 12 months".
Thresholds: >40% and >€75 vs trailing average, complete months only,
max one insight, none when nothing qualifies. Muse can also generate
this in chat from the ledger today; in-Space it is deterministic rules.

Data: already present. No pipeline change.

### P7. "Is that a lot?" context panel

The question behind the trend: a category total looks wrong ("did we
really spend that much on groceries?") and the answer is composition
plus context, not another chart. Tapping a category total opens a
panel that decomposes the month and benchmarks it:

- **Merchant composition**: top merchants with totals and trip counts
  ("5 big weekly shops at the main supermarket = 70% of the month,
  12 top-up trips elsewhere = 20%"). Synthetic example shape; the
  point is concentration, not the figures.
- **Largest transactions**: the month's biggest trips listed with
  dates, so duplicates are visibly absent and outliers stand out.
- **Range context**: this month against the trailing 6/12-month range
  ("highest in 6 months, ~25% above last month, usual range
  €510–665" shape), median as the baseline, not the mean.
- **Unit context**: per day, and optionally per household member, so
  a monthly total becomes a daily rate that can be judged.
- **Verdict sentence**: one line combining the above ("five weekly
  family shops plus top-ups; expensive month, not an error").

Data: merchant composition and largest transactions derive from
`expenses[]` client-side today (merchant, date, amount, root category);
range/median from `categories[]` history already in the Space.
Per-person needs a household-size setting, owner-supplied, never
inferred. Mobile: panel stacks under the trend card.

## Recommended MVP order

1. **P1 trend card** — the core ask, zero pipeline work, works for fuel
   and every other category on day one.
2. **P2 sparkline + chip** — makes trends ambient in the legend.
3. **P3 year-over-year** — small addition to P1 once it exists.
4. **P4 supermarket merchants** — first pipeline/read-model change;
   per-trip average is the insight, not the total.
5. **P6 insight line** — cheap once baselines exist in P1/P2.
6. **P5 fuel decomposition** — highest insight, gated on receipt
   coverage; start collecting fuel receipts now so history exists when
   the card is built.
7. **P7 context panel** — cheap once P1/P4 exist; it reuses their
   baselines and merchant grouping to answer "is that a lot?".

Each step is independently shippable; P1–P3 and P6 are Space-only
rebuilds against data already pushed.
