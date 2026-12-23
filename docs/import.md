# Importing all data

How the whole ledger reaches a Space, and how to re-run it safely. The Space
cannot be handed a file and cannot fetch one; the only channel is the
`push_read_model` action Muse invokes. This is the procedure around that
action.

## Moving the existing ledger to the other machine

The migration source is the DuckDB file the local app writes. It travels as
the file itself, not as a CSV or Parquet export:

1. Stop the local app, so the writer lock is released and the WAL is clean.
2. Copy `var/money.duckdb` to a private path under the home directory. It is
   one file, about 26 MB.
3. Upload it to the private Drive folder from that absolute path.
4. On the Muse machine, download it into a workspace directory outside any
   git checkout, and point every command at it with `-db`.

Why not `EXPORT DATABASE`: DuckDB refuses it here, because `category` has a
self-referencing foreign key. A table-by-table Parquet dump would work around
that, but it drops the unique constraints the import depends on —
`statement(account_id, file_hash)` and `txn(account_id, dedup_key)`. A restored
ledger without them is no longer idempotent, which is worse than a 26 MB
upload.

The DuckDB file is the canonical ledger. It never enters
this repository, and `scripts/privacy-scan.sh` enforces that.

## Receipts arrive before statements

Receipts and orders (supermarket, Amazon, anything itemised) are imported
the moment they arrive, not parked until the bank statement shows the
charge: `finance receipt` splits the bank transaction when it exists and
otherwise creates a provisional receipt transaction with the item split.
When the statement is imported later, `finance bank` drops the bank row
that duplicates a provisional receipt — same amount, booking within
receipt date −1..+10 days, same place — and confirms the receipt
transaction instead. Ambiguous matches drop nothing. The full rule is in
`docs/receipt-import.md`.

## 1. Build the read model

```sh
go run ./cmd/finance build -db ~/money.duckdb \
  -manifest-sha <64 hex> -out dist/read-model.json
```

One document, every month, validated on the way out. Nothing is pushed from
the build.

## 2. Cut it into action payloads

```sh
go run ./cmd/finance chunks -file dist/read-model.json -out dist/push -months-per-chunk 6
```

Writes `chunk-000.json`, `chunk-001.json`, … and `plan.json`. Each chunk is
exactly the argument the action takes: `generation`, `manifestSha256`,
`chunkIndex`, `chunkCount`, `months`. The plan records each chunk's months,
byte size and SHA-256, so a push can be checked afterwards.

## 3. Send every chunk

Ask Muse to invoke `push_read_model` once per file, for example:

> Push `dist/push/chunk-000.json` through `push_read_model`, then
> `chunk-001.json`, and so on. Report each call's `accepted` and
> `storedMonths`.

Order does not matter and replay is safe: the action upserts by month and
ignores a chunk it has already stored.

## 4. Check the result

- The read action returns every month listed in `plan.json`, with the same
  generation.
- `storedMonths` equals `months` in `plan.json`.
- The Space's freshness footer shows the generation and build time.

If a chunk is rejected for payload size, re-cut with `-months-per-chunk 1`.
One month is always a valid call, and the generation does not change, so the
import simply continues.

## First import and refresh are the same command

- **First import**: every month, six per chunk to start.
- **Refresh**: the months that changed — in practice the current month plus
  any corrected month. Re-sending everything is safe, just slower.
- **A month pushed again replaces the stored one.** Nothing merges, so a
  correction is a re-push of that month, not a new document.

## 5. Put the workbook in Drive

Every import ends with the spreadsheet, not just the push:

```sh
go run ./cmd/finance export -db ~/money.duckdb -out dist/export
```

`dist/export/expenses.xlsx` uploads to the private Drive folder from an
absolute path under the home directory; `manifest.json` beside it carries the
checksum to compare. The push to the Space and this upload are separate
steps, and neither replaces the other.

## If the action does not exist

Actions are part of the build. A Space built without `push_read_model` needs
a rebuild to gain it; its stored data survives that. So specify the action
in the build request, not after the fact.

## What is deliberately not here

- **No import screen in the Space.** It has no server code of its own, and
  its actions are agent-invoked, not reachable from the page.
- **No Space fetching from Drive or GitHub.** Egress is blocked, and it
  would put Drive credentials inside the Space.
- **No file upload of the ledger.** The pipeline runs on the machine; only
  the JSON crosses.

Categorisation rule (owner, 2026-12-18): Volksbank cash withdrawals are
`pocket-money`, never fees. Markers: Buchungstext `Auszahlung girocard`,
bank category `Bargeldauszahlungen`, description containing `girocard GA`,
or counterparty `VOLKSBANK BRAWO EG` on the N26 statement (owner cache rule).

## N26 monthly PDF statement

The app offers a monthly balance statement as PDF; CSV is web-only. The
PDF imports through the same command (source `n26_pdf`, text via
`pdftotext -layout`, poppler-utils required):

```sh
go run ./cmd/finance bank -file statement.pdf -db ~/money.duckdb -account "<CSV account name>"
```

`-account` names the existing account exactly as the CSV "Account Name"
does, because the PDF names the holders instead and dedup keys embed the
account id. Description is the counterparty alone (the CSV Partner Name,
Von/An prefix stripped on internal transfers), so the same booking
dedupes across PDF and CSV; a date+amount+counterparty multiset guard
additionally drops PDF rows already held. The statement prints no
opening/closing balance, so the parser reconciles structurally: every
transaction block must end in a Wertstellung line, counts must agree,
and bookings must fall inside the stated period (printed balances, if
they ever appear, must reconcile too). Layout validated against a real
December 2026 statement on 2026-12-23; details in
`internal/bank/n26pdf.go`.
