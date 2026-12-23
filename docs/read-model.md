# Read model contract, v1

The one JSON document the Space renders. It is derived, disposable and
rebuildable from the private DuckDB ledger at any time. It is **never** committed to
this repository; the only copy in the repo is
`fixtures/synthetic/read-model.json`, which is invented.

v1 answers two questions and nothing else: **did the month end positive or
negative**, and **where did the money go** — as totals, a donut, and the
month's expense list. Features are added later by extending this document,
not by rebuilding the app.

## Document

```json
{
  "schemaVersion": 1,
  "kind": "finance.read-model",
  "generatedAt": "2026-12-13T09:00:00Z",
  "source": {
    "generation": 7,
    "manifestSha256": "0000000000000000000000000000000000000000000000000000000000000000",
    "pipelineCommit": "abc1234"
  },
  "currency": "EUR",
  "months": [
    {
      "month": "2026-11",
      "inCents": 335000,
      "outCents": -230000,
      "netCents": 105000,
      "categories": [
        { "slug": "rent", "name": "Rent", "cents": -120000,
          "children": [ { "slug": "rent", "name": "Rent", "cents": -120000 } ] },
        { "slug": "transport", "name": "Transport", "cents": -30900,
          "children": [
            { "slug": "fuel", "name": "Fuel", "cents": -16800 },
            { "slug": "parking", "name": "Parking", "cents": -14100 }
          ] }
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

| Field | Rule |
|---|---|
| `schemaVersion` | integer, exactly `1`. The Space refuses anything else. |
| `kind` | the string `finance.read-model`, so a wrong file fails loudly. |
| `generatedAt` | RFC 3339 UTC. When the pipeline produced this document. |
| `source.generation` | canonical generation number, integer ≥ 1. |
| `source.manifestSha256` | 64 lowercase hex, the generation manifest hash. |
| `source.pipelineCommit` | short git sha of the code that produced it. |
| `currency` | ISO 4217. `EUR` for now; one currency per document. |
| `months` | ascending, unique, at least one. |
| `months[].month` | `YYYY-MM`. |
| `months[].inCents` | integer cents, ≥ 0. Income in the month. |
| `months[].outCents` | integer cents, ≤ 0. Spending in the month. |
| `months[].netCents` | exactly `inCents + outCents`. Positive is a good month. |
| `months[].categories` | top-level spending, rolled up; may be empty. |
| `months[].expenses` | the month's expense lines, oldest first; may be empty. |
| `months[].income` | the month's income origin lines, largest first; may be empty. Shown small under the Income total. |
| `income[].date` | `YYYY-MM-DD`, inside `month`. |
| `income[].source` | who the money came from. Never empty. |
| `income[].category` | top-level slug. Never empty. |
| `income[].amountCents` | integer cents, > 0. Lines sum to `inCents`. |
| `categories[].slug` | stable id, matches the category taxonomy. |
| `categories[].name` | display name, already the top-level name. |
| `categories[].cents` | integer cents, usually negative; a refund-heavy category can net positive. |
| `categories[].children` | child breakdown for the donut drilldown; always present, may be empty when no breakdown was supplied. |
| `children[].slug` / `children[].name` | child category id and display name. Never empty; unique within the parent. |
| `children[].cents` | integer cents; children sum exactly to the parent `cents`. |
| `children[].children` | optional, recursive: the same shape one level deeper (groceries inside food-drink breaking into beer, dairy, …). Omitted on a leaf. The sum rule holds at every level. |
| `expenses[].date` | `YYYY-MM-DD`, inside `month`. |
| `expenses[].merchant` | canonical merchant, else the statement name, else the counterparty. Never empty. |
| `expenses[].category` | top-level slug. Never empty. |
| `expenses[].amountCents` | integer cents, non-zero. Negative is spending; positive is a discount/refund netting against spending. |

## Purchases

A top-level `purchases[]`, optional. One entry per long-term purchase the
owner declared: the full amount, what has been paid against it, and how close
that is to done. Payments are matched from the ledger by category and/or
merchant, so a re-import does not break the link. Contract and code:
`docs/features/long-term-purchases.md`.

```json
"purchases": [
  { "id": "car", "name": "Example Car", "totalCents": 400000,
    "balloonCents": 100000,
    "paidCents": 204000, "remainingCents": 196000, "progressBps": 5100,
    "payments": 6, "startedOn": "2025-10", "lastPaidOn": "2026-03-25" }
]
```

| Field | Rule |
|---|---|
| `purchases[].id` / `purchases[].name` | non-empty; id unique |
| `purchases[].totalCents` | integer cents, > 0. The whole contract amount. |
| `purchases[].balloonCents` | optional, omitted when zero. The final lump sum due at the end of the instalments, **part of `totalCents`, not on top of it**; `0 <= balloonCents < totalCents`. Carried through from the declared file unchanged. |
| `purchases[].paidCents` | integer cents, ≥ 0. Sum of the matched ledger rows. |
| `purchases[].remainingCents` | exactly `max(0, totalCents - paidCents)` — includes the unpaid balloon. |
| `purchases[].progressBps` | `round(paidCents / totalCents × 10000)`, capped at 10000 — over the whole total, balloon included. |
| `purchases[].payments` | matched ledger rows. |
| `purchases[].startedOn` / `purchases[].lastPaidOn` / `purchases[].note` | optional. |

`validate` checks the remaining/progress identities and the balloon range.
The balloon changes no computed figure; it only tells the renderer how much
of the tail is one lump (the yellow final segment on the Installments bar,
`docs/space-build-request.md`).

## Subscriptions

A top-level `subscriptions[]`, optional. Open-ended recurring payments: no
total, no remaining, no progress — only what each has cost so far. Same
declared file and matcher as purchases (plus `merchantPrefixes`, any-of,
for statement names with a varying suffix, and item-level `brand` /
`noteContains` for services billed through an app store or payment rail —
the split's amount counts, never the whole aggregated charge, and
unidentified splits never match).

```json
"subscriptions": [
  { "id": "streaming", "name": "Example Streaming", "paidCents": 12345,
    "payments": 14, "firstPaidOn": "2025-02-15", "lastPaidOn": "2026-03-15",
    "currentRateCents": 899, "active": true }
]
```

| Field | Rule |
|---|---|
| `subscriptions[].id` / `name` | non-empty; id unique across both lists |
| `subscriptions[].paidCents` | integer cents, ≥ 0. Sum of matched rows, refunds net. |
| `subscriptions[].payments` | matched ledger rows |
| `subscriptions[].firstPaidOn` / `lastPaidOn` | optional `YYYY-MM-DD`, first ≤ last |
| `subscriptions[].currentRateCents` | optional; latest amount when cadence is monthly |
| `subscriptions[].active` | inferred from last-payment age vs detected cadence |
| `subscriptions[].startedOn` / `note` | optional |

Strict decoding rejects `totalCents`/`remainingCents`/`progressBps` on a
subscription outright — that is a purchase declared in the wrong list.
Order: active first by total descending, paused last.

## Definitions

These are the definitions the SQL implements; if the SQL changes, this
section changes first.

- **Spending** is an `expense` row with `amount_cents < 0` whose category is
  not a transfer. An uncategorised expense counts as spending, under the
  slug `uncategorized`.
- **Income** is an `expense` row with `amount_cents > 0` in an income-kind category. A positive row in a spending category is a discount or refund: it nets against that category and the month's spending, and is never income.
- **Transfers** are excluded from both, so moving money between the owner's
  accounts never shows as income or spending.
- **Net** is `inCents + outCents`. The view shows it as the month's verdict:
  positive is a surplus, negative is a deficit. It is stored, not derived in
  the browser, so the number on screen is the number the pipeline checked.
- **Categories** carry the whole tree. The top level is the roots; each
  node's `children` are the categories directly under it, recursively, so
  the drilldown can walk food-drink → groceries → beer and see what share
  each level takes of its parent. Every node's `cents` includes its whole
  subtree, and children sum exactly to the parent at every level: spending
  categorised directly at a node that also has children appears as a
  self-child carrying the node's slug and name. A root with no children
  still gets that self-child, so `children` is always present at the top
  level; a leaf subcategory omits `children`. The donut shows roots;
  clicking one drills into its children, and clicking a child with its
  own children drills further. `expenses[].category` and
  `income[].category` are root slugs.
- **Expenses** are one row per expense split, so a receipt split three ways
  is three lines. They are the list beside the donut, not a second
  aggregation: `sum(expenses[].amountCents)` equals `outCents` for the
  month, and both are checked.

Deferred until a feature needs them: account balance, savings rate,
budgets, contexts, tags, pagination beyond a month.

## Size and chunking

- The document is one object, but it is pushed in chunks of months.
- A chunk is `{ generation, manifestSha256, chunkIndex, chunkCount, months }`
  and the action upserts by `month`. One month per chunk is always valid.
- Aggregates are tiny; the expense list dominates. A month of 80 to 150
  lines is roughly 6 to 12 KB of JSON, so ten years is about 1 MB — which is
  a push concern, not a storage concern. The limit is undocumented, so the
  pipeline writes a chunk manifest and never assumes one call.

## Validation

`finance verify` enforces, and fails with a non-zero exit:

- `schemaVersion` is 1 and `kind` is exact;
- the document parses with **integer** money (a float fails to unmarshal);
- months are ascending, unique, and parse as `YYYY-MM`;
- `netCents == inCents + outCents` for every month;
- every category has a non-empty slug and name; recursively, every child
  has a non-empty slug and name, unique within its parent, and a non-empty
  `children` array sums exactly to the parent `cents` at every level;
- for every month, `sum(categories.cents) == outCents`;
- every expense has a `YYYY-MM-DD` date inside its month, a non-empty
  merchant and category, and a non-zero amount;
- `source.manifestSha256` is 64 lowercase hex;
- no field outside this contract (the decoder rejects unknown fields).

## Privacy

The document is aggregated plus a merchant-level list. It is still financial
data. It lives only in the private Drive generation, the Space database,
and the local `dist/` that is git-ignored. It is never written under the
repository tree, never logged with amounts, never attached to a message,
never published.


Expense detail fields (2026-12-17): `categoryNames` (display names matching
`categoryPath`), `note` (item name from receipt/order), `quantity`, `unit`,
`unitPriceCents`, `origin` — all optional, present when the ledger knows.

Expense `brand` (2026-12-18): optional, shown in transaction detail.
