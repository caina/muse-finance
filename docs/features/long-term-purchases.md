# Long-term purchases — paying off a big thing over time

Status: implemented 2026-12-21 pipeline/prototype; Installments card in the
real Space 2026-12-23. Subscriptions section implemented 2026-12-23
(frames approved same day). Synthetic example only.

## Problem

The ledger shows flows — what went out this month. It cannot answer the
question behind a financed car, an instalment plan or any big purchase paid in
parts: **how much of the whole thing is paid already, and how close is it to
done?** The total lives in a contract, not in a bank statement, so the ledger
alone cannot know it.

## Design

One declared object per purchase: the full amount and the rule that finds its
payments. Everything else is computed.

- **Owner-declared total.** A small JSON beside the ledger (private, never in
  this repository): `id`, `name`, `totalCents`, and the matcher — a category
  slug and/or a merchant.
- **Optional balloon.** `balloonCents` declares the final lump sum due at the
  end of the instalments (a financed car's Schlussrate). It is **part of
  `totalCents`, not on top of it**: the instalments plus the balloon are the
  total. It changes no computed figure — `paidCents`, `remainingCents`
  (which includes the unpaid balloon) and `progressBps` (paid over the whole
  total, balloon included) are exactly as without one. It exists so the UI
  can show how much of the tail is one lump instead of instalments.
- **Payments are ledger rows.** Nothing is linked by id: an expense counts for a
  purchase when its category path contains the declared slug, and/or its
  merchant matches. That survives re-imports and receipt splits, which replace
  expense rows and their ids.
- **Progress.** `paidCents` is the sum of the matched rows (refunds net against
  it), `remainingCents = max(0, total - paid)`, `progressBps = round(paid /
  total × 10000)` capped at 100%. `payments` counts the matched rows,
  `lastPaidOn` is the latest of their dates.

## The declared file

```json
{
  "purchases": [
    {
      "id": "car",
      "name": "Example Car",
      "totalCents": 400000,
      "balloonCents": 100000,
      "category": "car-loan",
      "merchant": "Example Bank",
      "startedOn": "2025-10",
      "note": "Financed, one instalment a month"
    }
  ]
}
```

Rules: `totalCents` positive; `balloonCents` optional, and when present
`0 <= balloonCents < totalCents` (a balloon covering the whole total would
leave no instalments, and one over the total is a declaration error, not a
plan); at least one matcher; both matchers means both must match; ids
unique; unknown fields rejected (a misspelled matcher would silently count
nothing). The file is financial data: it lives beside the ledger, never in
the repository.

## Read model

A top-level `purchases[]`, optional so an older document still validates:

| Field | Rule |
|---|---|
| `id`, `name` | non-empty, unique id |
| `totalCents` | > 0 |
| `balloonCents` | optional, omitted when zero; `0 <= balloonCents < totalCents`; part of `totalCents`, carried through unchanged |
| `paidCents` | ≥ 0, sum of the matched ledger rows |
| `remainingCents` | exactly `max(0, totalCents - paidCents)` |
| `progressBps` | `round(paidCents / totalCents × 10000)`, capped at 10000 |
| `payments` | matched rows |
| `startedOn`, `lastPaidOn`, `note` | optional |

## What the Space shows

An **Installments** card (no subtitle): one row per purchase — the name, the
percent, a progress bar, and `paid of total · N payments · last <date>`. The
bar is the whole total: the paid fill grows from the left, and when
`balloonCents` is present the unpaid part of the balloon is a **yellow final
segment anchored at the right end**, `balloonCents / totalCents` wide (capped
at `remainingCents`, so it shrinks once payments reach into the balloon
instead of overlapping the paid fill), with `· balloon <amount>` in the muted
line. Percent and remaining stay over the whole total, balloon included.
See `docs/space-build-request.md` for the card spec.

## Code

- `internal/purchases` — `Load` (strict config) and `Compute` (match + progress).
- `internal/readmodel` — the `Purchase` type and its validation.
- `cmd/finance build -purchases <file>` — adds the section to the read model.
- `fixtures/synthetic/purchases.json` — the invented example used by the
  fixture and the tests.
- `prototype/` — the Installments card, yellow balloon segment included.

## Subscriptions — open-ended, total spent so far

A subscription is the opposite shape: no total, no remaining, no balloon,
no finish line. The question is simply **how much has this cost me so far?**
It belongs on the same card because it is the same kind of object — a
declared matcher over ledger rows — minus the progress.

- **Second declaration type.** Same private file, a `subscriptions[]` list:
  `id`, `name`, matcher (category slug and/or merchant, same rules as
  purchases), optional `startedOn` and `note`. The matcher also accepts
  `merchantPrefixes` (any-of, case-insensitive) for statement names that
  carry a varying per-charge suffix.
- **Item-level matcher (2026-12-23).** A subscription billed through an app
  store or payment rail hides inside the processor's statement name: the
  merchant is the store for every service, so merchant matching alone
  either misses the service or swallows the store's other charges. The
  matcher therefore also accepts `brand` (the expense split's brand,
  case-insensitive) and `noteContains` (substring of the split's receipt
  note, min 3 chars). All declared criteria must hold (AND) — typically
  `merchant` = the store plus `brand` = the service. The counted amount is
  the split's amount, never the whole aggregated transaction, and an
  unidentified split (no brand/note) never matches: it stays uncounted
  until a receipt identifies it, rather than being guessed into a total.
  No `totalCents` — declaring
  one is a validation error, not a cap. Unknown fields rejected, ids unique
  across both lists.
- **Computed, nothing declared.** `paidCents` (sum of matched rows, refunds
  net), `payments`, `firstPaidOn`, `lastPaidOn`. `currentRateCents` is the
  latest payment amount when the last two payments agree or the cadence is
  monthly — a price rise shows as the new rate, not an average.
  `active` is inferred: last payment within ~45 days for a monthly cadence
  (scaled by detected cadence); older reads as paused/ended, shown muted,
  never deleted — the accumulated total is the point.
- **No bar.** A bar needs a denominator; inventing one (a year of payments?)
  would lie. Rows are name, total spent, and a muted line:
  `<total> total · N payments · since <month> · last <date>`, plus
  `· <rate>/mo` when a current rate is detectable.

```json
{
  "subscriptions": [
    {
      "id": "streaming",
      "name": "Example Streaming",
      "merchant": "Example Streaming GmbH",
      "note": "Monthly plan"
    }
  ]
}
```

### Card layout with subscriptions

The **Installments** card gains a second section under the purchases:
a small `Subscriptions` section label, then one row per subscription —
name left, total spent right-aligned, muted detail line under. No progress
bars, no percent. Purchases keep their bars above. Either section may be
empty; the card hides only when both are. Order: purchases by remaining
descending, subscriptions active first by total descending, paused last.

Read model: top-level `subscriptions[]`, optional like `purchases[]`, fields
`id`, `name`, `paidCents` (≥ 0), `payments`, `firstPaidOn`, `lastPaidOn`,
optional `currentRateCents`, `active`, `startedOn`, `note`. Validation
rejects a `totalCents`/`remainingCents`/`progressBps` field outright — a
subscription with progress is a purchase declared in the wrong list.

## Limits, and the next step

- Interest is not split out: `paidCents` is what the bank moved, not a
  principal/interest breakdown.
- Instalments left are not tracked here — that is the
  liabilities-and-sinking-funds investigation, see
  `liabilities-and-sinking-funds.md`. (The balloon amount itself is tracked,
  above; saving up for it is that investigation.)
- Two purchases in the same category need a merchant matcher (or their own
  categories).
- The list is edited in the file, not in the Space.
