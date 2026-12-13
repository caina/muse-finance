# Receipt import format, v1

The AI reads a receipt photo or PDF and emits one JSON document; the pipeline
merges it into a bank transaction it already has. This is the **receipt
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
| `txnId` | the transaction to merge into. Required unless `match` is given |
| `match` | optional `{ "date": "YYYY-MM-DD", "amountCents": -3000 }`, used only when the AI could not identify the transaction |
| `origin` | which parser this came from: `penny`, `kaufland`, `other`. Stored on the split, because `money_app` never recorded it |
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
| — | `txnId` / `match` | without a target the merge cannot happen |
| — | `discounts`, `deposits` | real receipt lines, negative and positive respectively |
| — | `quantity`, `unit` | the whole point of itemised receipts |

## Merge rules

1. Resolve the transaction: by `txnId`, else by `match` (amount equals
   `-totalCents`, date within a day or two). Zero or several candidates is an
   error, never a guess.
2. `totalCents` must equal `-txn.amount_cents`. A one-cent mismatch rejects
   the whole receipt.
3. `sum(items) + sum(discounts) + sum(deposits)` must equal `totalCents`.
4. In one transaction: delete the transaction's existing expense rows and
   insert one per line — items, then discounts, then deposits.
5. Amounts written are `-amountCents` for every line. A `-11` discount thus
   becomes a `+11` expense, which is what a rebate is.
6. `note` carries the printed name, `quantity`/`unit`/`unit_price` carry the
   measured values, and `origin` is stamped on every line.
7. A receipt never creates a transaction. It only splits one that exists.

## Command

```sh
go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb           # dry run
go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb -apply    # merge
```

The dry run resolves the transaction and reports how many lines it would
write, printing no amounts. `-apply` writes the split.

## Re-imports

Decided: a re-import **refuses** when the transaction already has categorised
expense rows, because the owner may have edited them — `money_app` overwrote
that silently. `-replace` overrides when the caller means it.

The merge adds an `origin` column to `expense` if the ledger predates it. It
is additive and nullable, so the old app keeps working against the same file.

## Fixture

`fixtures/synthetic/receipt-penny.json` is an invented receipt in this
format, used by the tests and as the example in the extraction prompt.
