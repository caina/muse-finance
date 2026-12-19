# Receipt import format, v1

The AI reads a receipt photo or PDF and emits one JSON document. Receipts
are **receipt-first**: the pipeline writes the receipt into the ledger
immediately, with its item-level split, whether or not the bank statement
has arrived. If the bank transaction already exists, the receipt splits it.
If it does not, the receipt creates a provisional transaction, and when the
statement later shows the same purchase the bank row is dropped as the
duplicate and the receipt transaction is confirmed. A receipt is never
parked waiting for the bank. This is the **receipt
document**, not the split: the pipeline does the splitting, so the money
invariants stay in code and not in a prompt.

It does **not** match what `money_app` parses internally — see the mapping
below. The differences are deliberate.

## The document

```json
{
  "schemaVersion": 1,
  "kind": "finance.receipt",
  "txnId": "6f1c2a4e-...",
  "origin": "penny",
  "store": "EXAMPLE MARKET",
  "date": "2026-03-04",
  "receiptNumber": "4711",
  "currency": "EUR",
  "totalCents": 3000,
  "items": [
    {
      "name": "MILCH 1,5%",
      "amountCents": 1250,
      "quantity": "1.5",
      "unit": "l",
      "unitPriceCents": 833,
      "category": "groceries"
    }
  ],
  "discounts": [
    { "name": "App-Preis-Rabatt", "amountCents": -11 }
  ],
  "deposits": [
    { "name": "Pfand", "amountCents": 15 }
  ]
}
```

| Field | Rule |
|---|---|
| `schemaVersion` | exactly `1` |
| `kind` | `finance.receipt` |
| `txnId` | optional: the bank transaction to merge into, when the AI knows it |
| `match` | optional `{ "date": "YYYY-MM-DD", "amountCents": -3000 }` identifying the bank transaction. With neither `txnId` nor `match`, the pipeline searches by the receipt's own date, total and store name |
| `origin` | which parser this came from: `penny`, `kaufland`, `amazon`, `other`. Stored on the split, because `money_app` never recorded it |
| `category` | optional document-level default slug for discount/deposit lines, which carry no category of their own (Pfand belongs with the groceries) |
| `store` | the shop name as printed |
| `date` | the receipt date, `YYYY-MM-DD` |
| `receiptNumber` | optional |
| `currency` | `EUR` for now |
| `totalCents` | the printed total, **positive** |
| `items[].name` | the line as printed |
| `items[].amountCents` | line total, **positive** |
| `items[].quantity` | optional exact decimal string: `"1.5"`, `"0.748"`. Never a float |
| `items[].unit` | optional: `piece`, `kg`, `g`, `l`, `ml` |
| `items[].unitPriceCents` | optional, positive; absent for weighted goods that print only a total |
| `items[].category` | optional proposal, one slug |
| `discounts[].amountCents` | **negative** |
| `deposits[].amountCents` | **positive** |

Signs are as printed on the paper, not the ledger's outflow-negative rule.
The pipeline negates when it writes expense rows, exactly as `money_app` does.

## How it maps to what money_app produced

`money_app`'s parsers emit a `Receipt` with `store`, `date`, `time`,
`receiptNumber`, `total`, `currency`, `items`, `discounts`, `deposits`,
`taxes`; items carry `name`, `quantity {value, unit}`, `unitPriceCents`,
`totalPriceCents`, `vat`. The AI document is that, minus VAT and time, plus
the merge target, origin and category proposals.

| Sketch sent 2026-12-13 | Here | Why |
|---|---|---|
| `expense` | `totalCents` | named like the other money fields |
| `origin` | `origin` | kept; `money_app` could not store it |
| `category: ["food","groceries"]` | optional `category` per item, one slug | a child slug already implies its parent; the tree is in the database |
| `detailed[]` | `items[]` | matches the parser and the schema |
| `item` | `name` | `"item": "milk"` reads badly; the parser calls it a name |
| `amount` | `amountCents` | unit is in the name |
| `value` | `unitPriceCents` | `value` was ambiguous beside `amount`; this is the printed unit price |
| `item.date` | dropped | the receipt has one date; per-line dates are noise |
| — | `txnId` / `match` | optional merge target; without one the receipt creates its own provisional transaction |
| — | `discounts`, `deposits` | real receipt lines, negative and positive respectively |
| — | `quantity`, `unit` | the whole point of itemised receipts |

## Merge and create rules

1. The same receipt again is recognised by its dedup key
   (`receipt:` + SHA-256 of store, date, total, receipt number) and writes
   nothing. `-replace` re-splits it.
2. Resolve the bank transaction: by `txnId` (must exist), else by `match`
   (amount equals `-totalCents`, date within two days), else by the
   receipt itself — amount equals `-totalCents`, bank booking within
   receipt date −1..+10 days, and the store name matches the counterparty
   or description (normalised token overlap, numbers and generic words
   ignored). Several candidates is an error, never a guess.
3. Bank transaction found: `totalCents` must equal `-txn.amount_cents` to
   the cent, and the receipt replaces its expense rows — one per line,
   items then discounts then deposits, amounts negated, `note` the printed
   name, `quantity`/`unit`/`unit_price` carried, `origin` stamped.
4. No bank transaction yet: create a **provisional receipt transaction**
   on the synthetic `Receipts (provisional)` account (kind `receipts`),
   with a statement row of source `receipt`, `booked_on` the receipt date,
   amount `-totalCents`, counterparty the store, the dedup key above, and
   `raw_extra` marking it `confirmed: false`. The expense split is written
   exactly as in a merge, so item categories (beer under groceries under
   food-drink) are visible immediately.
5. `sum(items) + sum(discounts) + sum(deposits)` must equal `totalCents`.
   Discount/deposit lines take the document `category` when given.
   Unknown category slugs refuse the whole receipt rather than writing
   uncategorised lines silently.
6. When a bank statement is imported later, a bank row that duplicates an
   unconfirmed provisional receipt — same amount, booking within receipt
   date −1..+10 days, same place — is **dropped**, and the receipt
   transaction is marked `confirmed: true` with the bank booking date and
   counterparty recorded in `raw_extra`. The item split survives; the bank
   row never enters. Ambiguous matches (two candidate receipts for one
   bank row, or two candidate bank rows for one receipt) drop nothing and
   are left for `finance dedupe` or manual review. Dry-run bank imports
   report these receipt duplicates without writing.

## Command

```sh
go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb           # dry run
go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb -apply    # merge
```

The dry run reports whether it would split an existing bank transaction,
create a provisional receipt transaction, or recognise an already-imported
receipt, printing no amounts. `-apply` writes it.

## Re-imports

Decided: a re-import **refuses** when the transaction already has categorised
expense rows, because the owner may have edited them — `money_app` overwrote
that silently. `-replace` overrides when the caller means it.

The merge adds an `origin` column to `expense` if the ledger predates it. It
is additive and nullable, so the old app keeps working against the same file.

## Fixture

`fixtures/synthetic/receipt-penny.json` is an invented receipt in this
format, used by the tests and as the example in the extraction prompt.


Item `brand` (2026-12-18): optional product brand, stored on the expense row so spend per brand can be reported. Fill it whenever the receipt/order names a brand; leave empty when unknown, never guess.
