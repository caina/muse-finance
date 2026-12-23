# Space build request

The text we hand to Muse to build the Space. It is a **functional spec**, not
a file bundle: the builder owns the stack, we own the data contract. Keep it
in sync with `docs/read-model.md`; if they disagree, the contract wins.

Version 1, 2026-12-13. Scope is one screen with two jobs: **is the month
positive or negative**, and **where did the money go**.

## What to build

A private fullstack Space called **Money**, a single dashboard page that
reads a monthly read model from the Space's own database and renders it.

- One page. No navigation, no routing.
- No external network requests of any kind: no CDNs, no fonts, no
  telemetry, no third-party APIs, no images fetched from the web.
- No sign-in, no user management, no chat.
- Capability manifest: **public web reading off; no connector access**.
- **Mobile-first.** Muse is primarily a mobile app; the Space will be opened
  on a phone almost every time. Design the narrow viewport first (360 px
  wide), not as a desktop page that shrinks. Consequences the builder must
  honour: nothing depends on hover, tap targets are at least 44 px, the hero
  number is readable without zooming, the page never scrolls sideways, and
  the layout respects the phone's safe-area insets.

## Data the Space receives

A read model, pushed by an action after each pipeline run. The full contract
is `docs/read-model.md`. The shape in short:

```json
{
  "schemaVersion": 1,
  "kind": "finance.read-model",
  "generatedAt": "2026-12-13T09:00:00Z",
  "source": { "generation": 7, "manifestSha256": "<64 hex>", "pipelineCommit": "<sha>" },
  "currency": "EUR",
  "months": [
    {
      "month": "2026-11",
      "inCents": 335000,
      "outCents": -230000,
      "netCents": 105000,
      "categories": [
        { "slug": "rent", "name": "Rent", "cents": -120000 }
      ],
      "expenses": [
        { "date": "2026-11-04", "merchant": "REWE", "category": "food", "amountCents": -5000 }
      ],
      "income": [
        { "date": "2026-11-01", "source": "Example Employer", "category": "salary", "amountCents": 335000 }
      ]
    }
  ]
}
```

Rules the renderer relies on:

- `month` is `YYYY-MM`, ascending, unique.
- All money is **integer cents**; negative is outflow. Never a float euro.
- `outCents` is negative and equals the sum of that month's `categories`.
- `netCents` is `inCents + outCents`; positive is a surplus.
- `categories` are already rolled up to the top level; `cents` is usually
  negative, but a refund-heavy category can net positive in a month. The
  donut and legend show negative categories only. Each category carries
  `children` (`slug`, `name`, `cents`), the child breakdown summing exactly
  to the parent, for the donut drilldown below. `children` is always
  present and may be empty.
- `expenses` is one row per split, oldest first; amounts are negative for
  spending and positive for discounts/refunds netting against spending; the
  month's list is what the left column shows.
- `income` is one row per inflow split, largest first, positive amounts,
  summing to `inCents`. Render it as a small list directly under the
  Income total: source left, amount right, smaller type than the total,
  so the owner can see who the money came from and check the figure.
- A month chunk is a few kilobytes, mostly the expense list; think in
  chunks, not in one whole-history payload.

## The actions to declare

### `push_read_model` (write)

Invoked by the agent, not by the page.

Input:

```json
{
  "generation": 7,
  "manifestSha256": "<64 hex>",
  "chunkIndex": 0,
  "chunkCount": 1,
  "months": [ /* as above, one or more */ ]
}
```

Behaviour:

- Upsert by `month`: a month present in the push replaces that month; months
  not in the push are left alone. Pushing the same chunk twice changes
  nothing (idempotent replay).
- Reject and write nothing if `schemaVersion` is not 1, if a month is not
  `YYYY-MM`, if any money value is not an integer, if
  `sum(categories.cents) != outCents`, if a category's non-empty `children`
  do not sum to its `cents`, or if `generation` is lower than the
  stored one for that month.
- Return `{ "accepted": <months>, "generation": <n>, "storedMonths": <n> }`.

The payload limit is **unknown**; treat `chunkCount > 1` as normal, never as
an error. One month per chunk must be a valid call. The pipeline produces
these files with `finance chunks`; `docs/import.md` is the import
procedure.

### `read_read_model` (read)

Optional if the page can query the database directly, required if it cannot.
Returns the same document for the months stored.

## Visual language — match the first money_app

The Space must read as the same product as the local app it replaces. Do
not invent a theme; use these values, which are the ones in
`prototype/style.css`.

| Token | Value |
|---|---|
| Canvas | `#0d0d0f` |
| Card surface | `#17171c` |
| Raised surface (hover/active) | `#1e1e25` |
| Hairline | `rgba(255,255,255,0.06)` |
| Strong hairline | `rgba(255,255,255,0.12)` |
| Ink / muted / faint | `#ffffff` / `#a1a1aa` / `#6f6f79` |
| Brand | `#8b5cf6` |
| Money in, as text | `#22c55e` |
| Money out, as text | `#ef4444` |
| Income series, in charts | `#8b5cf6` |
| Spending series, in charts | `#f43f5e` |

- Category palette, purple-forward, in order: `#8b5cf6`, `#c084fc`,
  `#6366f1`, `#a855f7`, `#818cf8`, `#d8b4fe`, `#7c3aed`.
- Type: Inter, then the system stack. Card titles 14 px semibold in white;
  card descriptions 12 px muted; KPI labels 12 px muted; KPI values 28 px
  semibold; captions 11 px faint.
- Cards: 1 rem radius, 1 px hairline border, soft shadow with an inset top
  highlight (never a hard drop shadow), header with a bottom hairline and
  16 by 20 px padding.
- Figures: tabular numerals, de-DE currency (`1.234,56 €`), a typographic
  minus rather than a hyphen.
- Donut: 3 px gaps between slices, no labels on the ring, the total in the
  middle.
- Bars: 3 px radius, dashed hairline grid, month labels beneath, violet for
  income and rose for spending — not the green/red text pair.
- No uppercase card titles, no blue or green donut palettes, no grey cards
  without the violet accent.

## The page

One screen, the old app's shape on desktop: **the expense list is a
full-height column on the left; to its right sit the monthly summary and
the two charts. There are no separate Income/Expenses/Net totals cards:
they duplicated the Monthly summary and were removed 2026-12-13.** Top right is the money, bottom right is
what it went on. Three chart cards, and no others: **Income vs spending**,
**Spending by category**, **Monthly summary**. The phone shows every
feature the desktop does, stacked in one scrolling column; nothing is
desktop-only. One breakpoint at 900 px decides the arrangement, never
the feature set.

### Top, both layouts

- **In** in green, **Out** in red, **Net** in green or red by its sign.
  The word "surplus" or "deficit" is a tag in the **top-right corner of
  the Monthly summary card header** (desktop and phone), not beside the
  Net result figure. Colour is never the only signal: the sign and the
  word are always rendered.
- **Month selector** in the header: arrows plus the month label, latest
  month selected by default. Selection is client-side, no request.
- No page title above the controls. The header is the line of context (for
  example "6 expenses in March 2026.") and the month selector, nothing else.

### Desktop, 900 px and wider

```
+----------------+-----------------------------------------------+
|                |  Income vs spending            |  Monthly     |
|   Expenses     |                                |  summary     |
|   (list)       |                                |              |
|                +--------------------------------+--------------+
|                |  Spending by category (both columns)          |
+----------------+-----------------------------------------------+
```

- **Left, 18 to 22 rem: the Transactions list, full height.** Card title
  "Transactions", subtitle with the movement count, no Add button. Rows
  grouped by day: bold date left, day total muted right. Each row has a
  circular dark icon chip, the category name in white semibold, the
  merchant muted underneath, and the amount right in red (green with a
  plus for discount/refund lines). Investments are grouped into one row
  per day in yellow/amber — "Investments", purchase count underneath,
  yellow total, chevron-down. Uncategorized rows are wrapped in a violet
  outline. The list scrolls inside its card; the page does not grow
  with it. **One row per transaction, never per item**: expense rows
  carry `txnId`; splits of one transaction (a receipt's products)
  collapse into a single row with the transaction total. A single-line
  transaction shows the item `note` and the deepest category path; a
  multi-line one shows the merchant and the root category. Tapping a row
  opens the transaction detail below.
- **Right, the main area:**
  - **Two columns, roughly 1.7 to 1:**
    - **Income vs spending** sits in row one of the wider column;
    - **Monthly summary** sits in row one of the narrower column, the same
      height as the bar chart beside it;
    - **Spending by category** spans both columns in row two, so it ends on
      the same right edge as the summary. Inside it the donut is on the
      left and the ranked legend on the right.
  - **Spending by category**: every category gets a slice, no "Other"
    roll-up, the month's spending in the centre, a ranked legend
    (swatch, name, month-over-month badge, amount, share). Beside each
    category name sits a small badge with its spend change against the
    previous month, one decimal: `+3.1%` in red when it spent more,
    `−12.5%` in green when it spent less, a neutral `0.0%` when
    unchanged, and `new` when the previous month had nothing in it
    (previous = 0); with no previous month held, no badge. The
    drilldown legend's child rows carry the same badge against the
    same child last month. No new field: the previous month is already
    in the read model. Legend alignment: category name left (flexible,
    truncates) with its badge, amount and share in fixed-width
    right-aligned tabular columns, chevron space reserved on every row
    so drillable and non-drillable rows line up — desktop and phone.
    Tapping a slice or its legend row **opens that category inside the
    card**: the donut re-slices into the category's children
    (`categories[].children`), a breadcrumb row appears — a back control,
    then "All › Transport" — with the category's total on the right, the
    legend ranks the children with amounts and shares of the parent, and
    every transaction of the month inside the category is listed beneath,
    oldest first, amount on the right. Back restores the top-level donut.
    Negative children only in donut and legend, same rule as the top
    level; every child is shown, no roll-up. Drilldown is recursive:
    children carry their own `children`, so food-drink opens into
    groceries, and groceries opens again into beer/dairy/meat, with a
    breadcrumb stack (All › Food & Drink › Groceries) and back stepping
    up one level. Transaction list under the donut shows the deepest
    open category's transactions. Changing month resets to the top
    level. The phone donut card behaves identically. A category with
    no children or a single child identical to itself does not open.
  - **Income vs spending: a vertical grouped bar chart.** One group per
    month, the last six ending at the selected month. Two vertical bars per
    group: income in violet `#8b5cf6`, spending in rose `#f43f5e`, about
    20 px wide, 3 px radius, 3 px apart. Month labels beneath, three or
    four dashed hairlines with euro labels down the left, a small
    in/spending legend above. Hovering a bar (desktop) shows a tooltip
    with month, series and exact value; tapping a bar shows the same on
    touch. The tooltip is a convenience only — no essential information
    is hover-only (axis, legend and Monthly summary carry the totals).
    It is a bar chart: vertical bars growing from a shared baseline. Not a
    line, area, stacked or cumulative chart, not a sparkline, and not a
    list of numbers. Each month's bar pair is centred on its month label
    and groups never overlap (regression guard:
    `prototype/bars-geometry.test.js`).
  - **Monthly summary** (the single home of the month's totals; no
    separate totals cards anywhere): Income in green with its origin list
    beneath it (source left, green +amount right, largest first),
    Expenses in red, a hairline, then Net result signed and coloured by
    its sign. The surplus/deficit tag sits in the top-right corner of
    this card's header, not beside the Net result. Below it the savings rate
    (`net / income`, one decimal) with a progress bar and the caption
    "Share of income kept" or "Spending exceeded income".

### Phone

Every desktop feature, one column, page scrolls vertically. Order: header
context line and month selector; **Monthly summary** first (Income with
origin list, Expenses, Net, savings rate); **Spending by category** donut
with legend beneath it and the same tap-to-drill behaviour; **Income vs
spending** bars; then the **Transactions** list grouped by day
with day totals, icon chips, category over merchant, grouped yellow
Investments rows and violet-outlined Uncategorized rows, no Add button.
Thumb-sized controls (tap targets at least 44 px), no hover, no sideways
scroll, safe-area insets respected.

### Empty states

- No months stored: "Nothing pushed yet" and the footer.
- A month with no expenses: the list says "No expenses recorded".
- A month with no categories: the donut says "No spending recorded".

### Accessibility

The donut has a text alternative (the legend is the data); the month
selector is a labelled control; the surplus/deficit state is text, not
colour alone; the expense list is a real list of readable rows.

## What not to build in v1

Transaction search, filtering, editing or pagination (the list is read-only),
receipts, import screens, category editing, budgets, money sources, pocket
money, reports library, sharing, export, savings rate, account balance.

## Acceptance

- A synthetic read model with three months renders correctly.
- Pushing a fourth month updates the page without a rebuild.
- Replaying the same push leaves the rendered figures unchanged.
- Reloading with no network still renders (everything is stored).
- Every figure on screen equals the value in the pushed JSON; no figure is
  computed that the JSON does not support.
- The expense list shows every split of the month, and its sum equals the
  month's Out.
- Desktop shows the expense list and Monthly summary left, and Spending by
  category with Income vs spending on the right.
- A 360 px phone shows every desktop feature stacked in one column:
  monthly summary with income origin first, donut with drilldown, bars
  and the transactions list, with no horizontal scroll. No separate
  Income/Expenses/Net totals cards on either layout.


## Transaction detail (2026-12-17)

Tapping a transaction row opens its detail: merchant, date, total, and
every split line with what was bought (`note`), quantity/unit/unit price
when known, full category name path (e.g. Shopping › Household), origin
(receipt/amazon/bank) and line amount. Overview rows for a single-item
transaction show the item note and deepest category name instead of only
the root category, so "Amazon / Shopping" becomes the product and
"Shopping › Household". Detail is insight: show everything the read model
carries, hide nothing behind hover.

## Brand and merchant page (2026-12-18)

A brand or a merchant opens a page of its own: all-time spending for that
subject, across every month the Space holds. One page, two entries.

- **Entry**: in the transaction detail, the merchant (the title) and every
  brand on a line (dotted underline, brand violet) are links. Tapping the
  merchant opens the merchant page; tapping a brand opens the brand page. A
  back control and the browser's back button return to the dashboard. The
  kicker reads "Merchant" or "Brand" accordingly.
- **Back must work**: the merchant page's Back control is never a dead
  button. However the page was reached — transaction detail, a category
  page's By merchant list, or the "what moved" movers — Back (and the
  browser's back) returns to that previous view with its state intact
  (selected month, range, drilldown level), not merely to the dashboard
  and never nowhere. The same holds for the brand and category pages.
- **Header**: back control, a small "Brand" kicker, the brand name.
- **Hero**: the all-time total, then one line: transaction count, first →
  last month, and the average per month over the months the subject appears.
- **Spending by month**: one violet bar per month, the last twelve the Space
  holds, month labels beneath — same chart language as the dashboard.
- **By category**: the root categories the subject's lines sit in, ordered
  by spend, with amount and share.
- **Transactions**: every line of that subject, newest first, with date,
  note, merchant (or the category path when there is no note) and amount; a
  refund keeps its `+` and green.
- **Data**: no new field. `expenses[].brand` and `expenses[].categoryNames`
  are already in the read model, so the page aggregates the months the Space
  holds client-side. All-time is bounded by what has been pushed; the
  freshness footer travels to the brand page unchanged.
- **Empty**: a subject with no lines shows "No expenses for this <subject> yet".

## Category page and trends (2026-12-18)

A category opens the same subject page as a merchant or a brand, with the
trends block added. Entry: in the Spending by category drilldown, the current
category in the breadcrumb is a link; tapping it opens the page for that
category, nested ones included (Transport, or Transport › Fuel).

Above the category split, the page shows:

- **Range**: a 6 months / 12 months toggle. It drives the monthly chart only;
  the KPI cards and "what moved" always compare the last three months with
  the three before.
- **KPI cards**: Spend (last 3 months, delta against the prior 3 and the
  prior figure beside it); then, when the lines carry one unit and a
  quantity, Average price and units purchased; otherwise Per month and
  Transactions. Every card carries its delta badge.
- **Monthly spend**: a line with an area fill, one point per month in the
  range, month labels beneath, the same violet as the bars.
- **What moved the spend**: the change of the last 3 months against the 3
  before, split by price effect and volume effect when the subject has
  quantity data (price × quantity), otherwise the top three category
  movers, then the total change. Movers are aggregated by **category
  path**: lines sharing the same full category path sum into one mover row,
  so a category never appears twice in the list (duplicated rows for one
  category are a bug, however the lines were split or categorised). The
  mover rows are shown grouped together inside a single frame (one boxed
  group), with the total change as its closing row.
- **By merchant** on a category page, **By category** on a merchant or brand
  page. Merchant names are dotted-underline links to the merchant page
  (also in the "what moved" movers list). The category page has no
  transactions list (removed 2026-12-21 to simplify it); merchant and brand
  pages keep theirs, newest first, all time.
- **By merchant is scoped to the selected period, never all-time**: on a
  category page the merchant totals and shares cover only the period the
  page's range toggle selects (the same 6 / 12 months as the monthly
  chart), the share denominator is the category's spend in that same
  period, merchants with no spend in the period are omitted, and changing
  the range re-scopes the list. The card names its period so the scope is
  visible. (This amends the range bullet above: the toggle drives the
  monthly chart and By merchant; the KPI cards and "what moved" still
  always compare the last three months with the three before.)

No new field: `quantity`, `unit` and `unitPriceCents` already sit on the
lines, and a subject without quantities falls back to the non-quantity cards.

## Category year view behind Details (2026-12-18)

The Spending by category card gets a **Details ›** button in its header's
right corner (beside the description). It opens a year view of every category,
in the Transactions list's style:

- Header: back control, "Categories" kicker, "Spending by category", and a
  year switch (the years the Space holds, latest selected).
- Hero: the year's spending, its transaction count and category count.
- **All categories**: one row per root category for the year — round colour
  dot, category name in white semibold, "N transactions · share" muted
  beneath, the year's amount on the right, a chevron. Ordered by spend.
- **Month over month**: each row also says whether that category spends more
  or less than the month before (the latest month of the selected year
  against the one before it): `+9.4% vs Feb` in red when it rose, `−4.1% vs
  Feb` in green when it fell, `new this month` when the earlier month had
  nothing in it.
- Tapping a row opens that category's page (trends and transactions, the
  section above). Back returns here, back again to the dashboard.

No new field: the rows are the months the Space holds, grouped by
`expenses[].category` and year.

## Avg spending (definition pinned 2026-12-23)

The **Avg spending** card shows the mean monthly `|outCents|` over the
**six complete months before the selected month** — the selected (possibly
partial) month is excluded, so its window differs from the Income vs
spending chart's last-six-including-selected window. Because a one-off
purchase in that earlier window can push the average above every visible
chart month, the card label **must name the actual window**, e.g.
`Avg/month · Jun 2026–Nov 2026` when December 2026 is selected — never a
bare "last 6 months". The label is derived from the months actually
averaged and moves with the month selector. Fewer than six prior months
held: no average (never a partial-window mean labelled as six months).
Regression guard: `prototype/avg-spending.test.js` (window, label, and
average-between-min-and-max assertions), run by `make check`.

## Watched categories (2026-12-18)

Under Spending by category the dashboard carries a **Watching** card: three
boxes for the categories the owner watches — initially **Fuel**, **Groceries**
and **Shopping** — each comparing this month with the last.

- Box: the category name in the small uppercase label, this month's spend as
  the value, then the change — `+14.3% · +8 €` in red when it rose,
  green when it fell, `new this month` when the earlier month had nothing.
  No `vs <month>` suffix on the change line; the card already names the
  comparison month.
- Tapping a box opens that category's page (trends and transactions).
- The watched list is a Space setting, not ledger data; initial value
  `fuel`, `groceries`, `shopping`. A watched slug with no line in the month
  is left out.
- The month selector moves the comparison.

## Installments (2026-12-21)

Status: **implemented in the real Space 2026-12-23** (owner approved the
frames 2026-12-21 and asked to implement 2026-12-23). The pipeline, read
model, prototype and Space all carry this.

An **Installments** card lists the long-term purchases from `purchases[]`,
one row each, on both layouts. The card title is exactly "Installments"
and it has **no subtitle** — in particular no "Long-term purchases"
subtitle under the title:

- the purchase name on the left, the percent on the right (one decimal).
  The percent is `progressBps` as-is: paid over the whole `totalCents`,
  balloon included;
- a progress bar under it, the same bar style as the savings rate. The bar
  spans the whole total: the paid fill grows from the left
  (`paidCents / totalCents` wide), and when the purchase carries a
  `balloonCents` the unpaid part of the balloon is a **yellow final
  segment anchored at the right end**, `balloonCents / totalCents` wide —
  capped at `remainingCents / totalCents`, so once payments reach into the
  balloon the yellow segment shrinks from the left instead of overlapping
  the paid fill, and it is gone when the purchase is fully paid. No
  balloon, no yellow segment: the bar is paid fill over the empty track.
  Colour is never the only signal — the muted line names the balloon
  amount (next bullet) and the bar's text alternative states it;
- a muted line: `2.040 € of 4.000 € · 6 payments · balloon 1.000 € · last
  25 Mar` (the balloon part only when `balloonCents` is present, the date
  omitted when the purchase has no payment yet). `remainingCents` is
  `totalCents - paidCents` and includes the unpaid balloon: the balloon is
  part of the total, not an extra amount owed on top of it, so nothing in
  the row adds it twice;
- an empty state "No installments tracked yet" when both sections are
  missing or empty.

Subscriptions (2026-12-23, frames approved, implemented): under the
purchases, a small `Subscriptions` section label, then one row per
`subscriptions[]` entry — name left, total spent (`paidCents`)
right-aligned, muted line `N payments · since <month> · last <date>` plus
`· <rate>/mo` when `currentRateCents` is present and `· paused` when
`active` is false. **No progress bar, no percent** — a subscription has no
denominator. Paused rows are muted and sort last (the pipeline orders
them). Either section may be empty; the card hides only when both are.
