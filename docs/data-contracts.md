# Data contracts

The weak point of "one CSV per table in Drive" is that Drive has no
multi-file transactions. Updating nineteen table files in place per
import risks a torn ledger if a run fails halfway. The contract below
fixes that by making the commit unit a single immutable generation.

## Canonical generations in Google Drive

- Never mutate a canonical file in place. Each pipeline run produces a
  new generation: the complete set of table CSVs plus `manifest.json`,
  bundled as one archive with a unique name (sequence plus hash).
- One small `CURRENT` pointer file, holding the generation identifier
  and manifest SHA-256, is updated last. That single update is the
  commit point; everything before it is staging that can be abandoned.
- A snapshot is a generation. Rollback is repointing `CURRENT` to the
  parent generation and regenerating the JSON read model.
- Retention: keep all generations for 90 days, then monthly. CSV
  archives compress well, so full-copy generations are cheap.
- Single-writer rule: only the pipeline writes. The owner and any other
  tool treat Drive as read-only. The pipeline reads `CURRENT` at run
  start, re-reads it immediately before the pointer flip, and aborts
  if it changed. Drive offers no documented conditional write, so
  optimistic locking is procedural.
- Checksums are verified on every read. A hand-edited CSV fails its
  checksum and the pipeline refuses rather than silently absorbing it.
  Changes go through the pipeline or not at all.
- Bundling matters for approvals as well as atomicity: each Drive
  upload asks the owner for approval, so one archive per import means
  roughly one approval, not nineteen. Whether updating the private
  `CURRENT` file also asks needs a spike test before the design
  depends on it.
- Original source files are archived hash-addressed in Drive, one extra
  upload per import, buying reparse-ability when parsers improve and
  an audit trail. These are the most sensitive files in the system;
  retention is an explicit owner decision.

## Manifest

Each generation manifest records: generation sequence, parent
generation, creation time in UTC, pipeline git commit, schema version,
source statement hashes added in this run, invariant check results,
control totals (transaction sum per account, expense sum per month),
and per file: SHA-256, byte size, row count and header hash.
Reconciliation against the local app is then a manifest comparison,
not a re-scan.

## CSV dialect

- UTF-8, LF line endings, RFC 4180 quoting, exact header names in
  exact order, deterministic sort by primary key so generation diffs
  are meaningful.
- Null is distinguishable from empty string, via a sentinel or a
  per-column rule in the schema registry.
- Money is integer cents as decimal text, parsed as integer or string,
  never float. Dates are ISO `YYYY-MM-DD`, timestamps UTC ISO 8601,
  booleans `true` and `false`.
- IDs are stable, never reused, preserved verbatim from DuckDB, and
  treated as strings where they could exceed JavaScript safe integers.
- Receipt quantity and unit price must be checked against the current
  schema: no float money enters the new contract; convert to integer
  cents or milli-units in the baseline schema if needed.
- Canonical CSVs must never be opened and resaved in a spreadsheet,
  which mangles leading zeros, dates and formula-like text. A separate
  sanitised export serves human browsing.
- Types live in a schema registry in this repository,
  `schemas/<table>.json` with column, type, nullable, primary key and
  foreign keys, since CSV carries none. The pipeline validates every
  row plus referential integrity on each run.

## Schema evolution

- Baseline schema version 1 is the post-migration-0017 state, recorded
  explicitly so nobody replays DuckDB migrations against CSVs.
- Future changes are numbered transform scripts that read one
  generation and write the next, never in-place edits. Additive by
  default; renames and drops require a transform plus a read-model
  version bump.
- The pipeline refuses to run when the manifest schema version does
  not match its expected version.

## Invariants

- Integer cents, negative is outflow. Raw transaction rows immutable
  and append-only across generations, asserted by diff. Deletions only
  through the duplicate-removal audit plus an explicit manifest
  exception, never silent.
- Owner categorisation is permanent. Model proposals do not write
  cache rows until the owner confirms them.
- Open decision: strengthen the split invariant so every transaction
  always has expense rows summing exactly to its amount, with an
  uncategorised remainder row absorbing the unsplit part. Aggregates
  are then always complete and the review queue is simply expenses in
  uncategorised. This changes semantics versus the current app and
  needs owner sign-off, with care for refunds and positive amounts.

## Idempotency and deduplication

- Statement file hash catches re-sending the identical file. It does
  not catch overlapping exports, re-exports with formatting changes,
  or bank-corrected statements.
- Use multiset reconciliation: for each dedup key, compare the count
  in the incoming file's coverage window against the count already
  canonical in that window, and add only the excess. Each import
  declares its coverage window, account and date range, in the
  statement row.
- The dedup key is specified per source in the contract: account,
  booking or value date, amount, normalised description, counterparty,
  and reference where present. "A dedup key" alone is not a contract.
- New row IDs are deterministic, content hash plus canonical
  occurrence ordinal assigned at insert, so re-running after a crash
  produces the identical generation and the pointer flip is safely
  retryable.
- Acceptance test: import the same file twice and an overlapping file
  third; added rows after the repeats must be zero. Same for receipt
  PDFs by hash plus matched transaction, and Amazon pages by order
  identifier as natural key.

## JSON read model

- Every JSON file is stamped with schema version, source generation
  and manifest hash. The Space refuses to render a mixed-generation
  set.
- v1 has exactly two dimensions: month, and month by top-level
  category. New dimensions arrive with the feature that needs them, in
  the contract, not as spare files. Anything outside the contract is a
  Muse report answer, not a precomputed file.
- Detail is chunked by month rather than year if payload limits
  require it, with columnar encoding and dictionaries for category,
  vendor and account as the next lever. Cross-period search is then
  either a lightweight index or a Muse query over canonical data.
- Cents as JSON numbers are safe within JavaScript safe integers;
  state it in the contract rather than assuming.
- Minimise fields: no account numbers, and decide explicitly whether
  raw bank descriptions are needed for search, since they duplicate
  the most sensitive text into the Space.

## Readable expense export

A second, human-facing artefact, separate from the canonical CSVs: one
spreadsheet of every expense split, kept in the private Drive folder and
opened in Sheets. `finance export` writes it to a git-ignored path or
outside the checkout, and never prints an amount.

`expenses.csv`, one row per expense split:

| Column | Meaning |
|---|---|
| `date`, `month` | booking date, and its `YYYY-MM` for pivots |
| `account` | account name |
| `origin` | the source file that produced the transaction: `volksbank_csv`, `n26_csv`, `n26_json` |
| `merchant` | canonical merchant, else the name on the statement, else the counterparty |
| `description` | the raw bank text |
| `category`, `subcategory` | top-level slug, and the child slug when the split is a child |
| `item` | product name, else the receipt line's note |
| `quantity`, `unit`, `unit_price_cents` | from a receipt line; empty when the row is not a receipt split |
| `amount_cents` | the split's amount, integer cents, negative is spending. Authoritative |
| `purchase_total_cents` | the whole transaction, repeated on every split of it |
| `currency`, `txn_id`, `expense_id` | currency and identifiers |

`manifest.json` beside it carries the row count, byte size, SHA-256,
generation and the control total, so the copy in Drive can be checked
without opening it.

Mapping the shape the owner sketched on 2026-12-13:

```json
{ "expense": 3000, "origin": "penny", "category": ["food", "groceries"],
  "detailed": [{ "item": "milk", "amount": 3000, "category": "food",
                 "date": "2026-03-04", "value": 3000 }] }
```

- `expense` is the transaction (`purchase_total_cents`); each `detailed`
  entry is an expense split row.
- the `category` array is `category` + `subcategory`, the same two levels.
- `amount` is `amount_cents`.
- `value` is ambiguous beside `amount` and is not exported as a third
  number: a split carries `quantity` and `unit_price_cents`, and
  `amount_cents` is always the authoritative total.
- `origin` **cannot be `penny` today**. The app records the bank file as
  `statement.source`; a receipt split writes only the line note. Receipt
  provenance needs one `origin` column on the canonical expense table,
  added with the receipt feature. Until then `origin` is the bank source.
- the item-level `category` is a single level in the sketch; the export
  keeps both, because a split can sit on a child category.

Two files from one command. `expenses.xlsx` is the workbook that goes to
Google Drive: one sheet, a frozen bold header, money and quantities as real
numbers so they sum and pivot, and column widths that fit the content.
`expenses.csv` carries the same rows for machines and diffs.

This sheet contains raw bank descriptions, so it is the most sensitive
derived file in the system: private Drive only, never in this repository,
never pasted into chat.

## Scale unknowns

The brief says twelve tables but lists roughly nineteen names, and row
counts per table are unknown. Measure real counts during migration
planning before fixing chunk sizes and retention. All sizing in this
plan is parametric until then.

## Graphic JSON contracts

- Each graphic has a fixed, versioned JSON schema in the registry:
  identifier, parameters, series shape, units in integer cents, and
  the canonical generation it was compiled from.
- Cache key is graphic plus parameters plus generation. Compiled
  graphic JSON is derived and disposable, like the rest of the read
  model, and is never edited by hand.
- Compilation tiers, in order of preference: pipeline at import for
  standard graphics, browser aggregation over the period detail chunk
  on page access, Space server action if spike tests prove it, and
  Muse compilation on request for ad hoc graphics. See `space.md`.
