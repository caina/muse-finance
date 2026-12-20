# muse-finance

> [!danger] Hard rule — this repository is public and must stay free of
> financial data.
> No bank exports, ledger or DuckDB files, receipts, canonical CSVs,
> generated read-model JSON, account identifiers, balances or secrets —
> not in the working tree, not in history, not in a test. Data lives in a
> private Google Drive folder and is pushed into a private Muse Space.
> This repository holds code, schemas, documentation and **synthetic**
> fixtures only. `scripts/privacy-scan.sh` runs on every push and in CI.
> Read [`AGENTS.md`](AGENTS.md) before changing anything.

A personal finance system built around a private DuckDB ledger, a Go
pipeline, a JSON read model rendered in a private Muse Space, and Muse
as the analysis and reporting layer.

## UI examples

Reference frames of the Space UI, rendered from the design spec in
`docs/space-build-request.md`. All figures are synthetic.

![Desktop dashboard](docs/images/desktop-dashboard.svg)

| Mobile dashboard | Category drilldown | Transaction detail |
|---|---|---|
| ![Mobile dashboard](docs/images/mobile-dashboard.svg) | ![Category drilldown](docs/images/mobile-drilldown.svg) | ![Transaction detail](docs/images/mobile-detail.svg) |

More frames: [desktop transaction detail](docs/images/desktop-detail.svg),
[category year view](docs/images/category-year.svg),
[category trends](docs/images/category-trends.svg),
[merchant page](docs/images/merchant-page.svg).

## Status

Live for personal use. The DuckDB ledger is canonical and private; bank
statements are imported manually, supermarket receipts sync automatically
and are itemised receipt-first, and each import rebuilds and pushes the
read model to the private Space. See `docs/ai-operator-guide.md` for the
end-to-end runbook.

## Layout

| Path | What it is |
|---|---|
| `PLAN.md` | the plan: decisions, architecture, phases, acceptance criteria |
| `docs/` | the detailed documents (see below) |
| `cmd/finance/` | the pipeline CLI: build the read model from DuckDB, verify it |
| `sql/` | the SQL that produces the read model |
| `prototype/` | local renderer that proves the read model and the UI; the real Space is built by Muse |
| `fixtures/synthetic/` | invented data used by tests and the Space demo |
| `receipts/` | PENNY and Kaufland receipt downloader (private data, mocked tests) |
| `Makefile` | the local runner: preview, check, and the pipeline targets |
| `scripts/` | privacy scan, hook installer |

## Documents

- `docs/muse-feasibility.md` — **can a Space build a report on access?**
  The answer, the evidence and the alternatives.
- `docs/stack-decision.md` — Node vs Go for the pipeline, and why the
  Space has no framework.
- `docs/read-model.md` — the v1 JSON contract for money health and the
  spending breakdown.
- `docs/import.md` — how the whole history reaches a Space: build, chunk,
  push, verify, and the workbook for Drive.
- `docs/receipt-import.md` — the receipt document the AI emits, and the
  merge rules into a bank transaction.
- `docs/current-app-brief.md` — the existing local app as it is today.
- `docs/architecture.md` — the pipeline architecture in detail.
- `docs/data-contracts.md` — canonical CSV rules, generations and the
  manifest.
- `docs/space-build-request.md` — the functional spec handed to Muse to
  build the Space.
- Design: the dashboard's reference frames live in Figma,
  [muse-finance](https://www.figma.com/design/gu2fYIGQHzeoOo84785t2R/muse-finance)
  (desktop, phone, and category drilldown states, synthetic figures only).
  Figma is where design changes are evaluated; the spec above is the
  buildable translation of the approved frame.
- `docs/space.md` — what a Muse Space can and cannot do, verified versus
  unverified.
- `docs/migration-validation.md` — migration from DuckDB and the checks
  that must pass before cutover.
- `docs/review-questions.md` — open questions for the reviewer.
- `docs/platform-restrictions.md` — Muse's machine and platform limits.
- `docs/capabilities.md` — what Muse can do, mapped to this project.

## Quick start

```sh
make hooks        # privacy + identity guards on push
make              # serve the prototype at http://127.0.0.1:8080/prototype/
make check        # privacy scan, vet, tests, JS syntax

# The real pipeline, against a private DuckDB file outside the repo.
make read-model DUCKDB=~/money.duckdb MANIFEST_SHA=<64 hex>
make export DUCKDB=~/money.duckdb      # expenses.xlsx + expenses.csv + manifest
make chunks

# Statements and receipts: dry run first, -apply to write.
go run ./cmd/finance bank -file statement.csv -db ~/money.duckdb
go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb
```

`make help` lists every target and its variables.

The read model is written to `dist/` (git-ignored) or outside the
checkout; `finance build` refuses any other path inside the repository.
