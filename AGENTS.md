# AGENTS.md — rules for every agent working in this repository

Read this before you read anything else. These are not style preferences.
A violation is not a bug to fix later; it is a leak that cannot be undone.

## Hard rule 1 — no financial data, ever, in this repository

This repository is **public** (`github.com/caina/muse-finance`). It holds
code, schemas, documentation and **synthetic** fixtures only.

Never commit, paste, generate, embed, log or PR any of:

- bank exports: Volksbank, N26, CSV, JSON, PDF, screenshots
- the ledger: `*.duckdb`, `*.duckdb.wal`, `*.sqlite`, `*.db`
- canonical CSVs, generations, manifests, read-model JSON
- receipt PDFs or photos, Amazon order exports
- IBANs, card numbers, account numbers, balances, transaction rows,
  vendor totals from the real ledger, even one real row in a test
- secrets: API keys, tokens, cookies, `.env` files

The real ledger lives only in two private places: a private Google Drive
folder (canonical generations) and the owner's machine. It reaches a Muse
Space by a deliberate push, never through Git.

If you need data, build it. `fixtures/synthetic/` is the only home for
test data and it must be invented, not derived from a real statement.
Scrubbing real rows is not enough — the shape leaks.

**A statement file never enters this repository, cloned or "synthetic".**
Parser tests build their CSV input in memory from invented values, and a
value that looks like the owner's bank is a bug even in a test.

**Before every commit and push run `scripts/privacy-scan.sh`.** It is also
installed as a pre-push hook and runs in CI. If it fails, stop; do not
bypass it with `--no-verify`.

## Hard rule 2 — commit and push as `819598+caina@users.noreply.github.com`, never the day-job account

The owner's personal GitHub identity is:

- name: `Caina`
- email: `819598+caina@users.noreply.github.com`
- GitHub account: `caina`

Never author, commit, push or open a PR as
`owner@company.example` or any `@cariad.technology`
address. The local repo must be configured per-item:

```sh
git config user.name  "Caina"
git config user.email "819598+caina@users.noreply.github.com"
```

The push must be authenticated as `caina` too. This checkout uses a
dedicated SSH key for the personal account, behind the `github-caina` host
alias; the machine's default `gh` login and `~/.ssh/id_ed25519` are the
day-job accounts.

```sh
ssh -T github-caina   # must greet "Hi caina!" or "Hi caina/muse-finance!"
git remote -v         # must be git@github-caina:caina/muse-finance.git
```

If the personal credential is missing, stop: the owner adds the public half
of the key configured for that alias (`ssh -G github-caina`) to GitHub, as a
repository deploy key with write access or as an account SSH key. Do not
"just push anyway" because it happens to work — a push through the wrong
account is exactly what this rule forbids.

Push with `scripts/push.sh`, never a bare `git push`: it runs the privacy
scan and refuses when the credential is not the personal one.

## Hard rule 3 — never import the old app's history

`money_app/` and the old repository history contain a committed ledger.
Never mirror, subtree-merge, `git subtree`, copy `.git`, or re-push any of
it. Parser and rule code is ported **file by file**, reviewed, rewritten
for the new schema. History is not a source.

## What this repository is

The plan and the code for a personal finance pipeline plus a Muse Space:

- **pipeline** (Go + SQL over DuckDB) turns source files into canonical data
  and a small JSON read model;
- **prototype** (plain HTML/JS, no build step) proves the read model and the
  UI locally; the real Space is built by Muse from `docs/space-build-request.md`;
- **Muse** answers questions and writes reports over the same data.

The authoritative documents are in `docs/`; `PLAN.md` is the entry point.
When a decision changes, update the document, not only the code.

## Importing data

Two entry points, both run by Muse on its machine against the private ledger.

- **Bank files** (Volksbank and N26 CSV) — parsed by `internal/bank`, a port
  of `money_app`'s parsers: columns by name, German decimals as digits,
  SEPA references dropped from the dedup key, masked IBANs.

  ```sh
  go run ./cmd/finance bank -file statement.csv -db ~/money.duckdb          # dry run
  go run ./cmd/finance bank -file statement.csv -db ~/money.duckdb -apply   # import
  ```

  A file already imported is recognised by its hash. An overlapping export
  adds only the rows it brings that are new.
- **Receipts** — the AI extracts one receipt into the document defined in
  `docs/receipt-import.md`, then:

  ```sh
  go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb          # dry run
  go run ./cmd/finance receipt -file receipt.json -db ~/money.duckdb -apply   # merge
  ```

  A receipt never creates a transaction: it splits one that exists, and the
  printed total must equal the transaction amount to the cent. It refuses a
  re-import when the transaction is already categorised (`-replace` overrides)
  and adds the `origin` column when the ledger predates it.

The ledger itself moves between machines as the `.duckdb` file — stop the app,
copy it, upload it to the private Drive folder. It is never exported to CSV or
Parquet for transfer, because that loses the unique constraints the import
relies on. See `docs/import.md`.

The import is the only thing that writes to the ledger. The read model,
exports and pushes are all derived, and rebuilding them is always safe.

Double entries are normal — overlapping exports, and imports from tooling
that described the same booking differently (masked ISINs). The bank
importer drops rows whose EREF, date and amount already exist, and
`finance dedupe -db ~/money.duckdb` finds what slipped through (same EREF,
date and amount; or descriptions that agree once IBAN/ISIN-shaped tokens
are masked). Dry run by default; `-apply` removes the twins and records
each removal in `duplicate_removal`. Run it after any overlapping import
and check the dry run reports zero before trusting monthly totals.

## Exporting to Google Drive

Every import ends by putting the ledger in the owner's private Drive folder as
an Excel workbook. This is a standing requirement, not an option:

```sh
go run ./cmd/finance export -db ~/money.duckdb -out dist/export
```

- `expenses.xlsx` — **the workbook that goes to Drive**: one sheet, frozen
  bold header, money and quantities as numbers.
- `expenses.csv` — the same rows, machine readable.
- `manifest.json` — row count, control total and a SHA-256 per file, so the
  copy in Drive can be checked against the ledger.

Upload with the Drive connector, from an absolute path under the home
directory. Uploads need the owner's approval, and uploading into a Google
Sheet replaces the whole file, so these stay plain files. `dist/` is
git-ignored; none of them ever enters this repository.

## Before you say you finished

1. `scripts/privacy-scan.sh` passes.
2. `go test ./...` passes and `prototype/` renders the synthetic fixture.
3. No new dependency was added without a reason a reader can see.
4. The plan and docs match what the code now does.
