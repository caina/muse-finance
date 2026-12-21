# Long-term purchases — paying off a big thing over time

Status: implemented 2026-12-21. The pipeline emits it, the read model carries
it, the prototype renders it. Synthetic example only.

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
      "category": "car-loan",
      "merchant": "Example Bank",
      "startedOn": "2025-10",
      "note": "Financed, one instalment a month"
    }
  ]
}
```

Rules: `totalCents` positive; at least one matcher; both matchers means both
must match; ids unique; unknown fields rejected (a misspelled matcher would
silently count nothing). The file is financial data: it lives beside the ledger,
never in the repository.

## Read model

A top-level `purchases[]`, optional so an older document still validates:

| Field | Rule |
|---|---|
| `id`, `name` | non-empty, unique id |
| `totalCents` | > 0 |
| `paidCents` | ≥ 0, sum of the matched ledger rows |
| `remainingCents` | exactly `max(0, totalCents - paidCents)` |
| `progressBps` | `round(paidCents / totalCents × 10000)`, capped at 10000 |
| `payments` | matched rows |
| `startedOn`, `lastPaidOn`, `note` | optional |

## What the Space shows

A **Paying off** card: one row per purchase — the name, the percent, a progress
bar, and `paid of total · N payments · last <date>`. See
`docs/space-build-request.md`.

## Code

- `internal/purchases` — `Load` (strict config) and `Compute` (match + progress).
- `internal/readmodel` — the `Purchase` type and its validation.
- `cmd/finance build -purchases <file>` — adds the section to the read model.
- `fixtures/synthetic/purchases.json` — the invented example used by the
  fixture and the tests.
- `prototype/` — the Paying off card.

## Limits, and the next step

- Interest is not split out: `paidCents` is what the bank moved, not a
  principal/interest breakdown.
- Instalments left and a balloon payment are not tracked here — that is the
  liable-and-sinking-funds investigation, see `liabilities-and-sinking-funds.md`.
- Two purchases in the same category need a merchant matcher (or their own
  categories).
- The list is edited in the file, not in the Space.
