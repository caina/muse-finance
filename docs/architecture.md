> Refinement, 2026-12-12 research: canonical CSVs are committed as immutable generations, one archive per generation with a CURRENT pointer flip, not updated in place. See data-contracts.md, which governs where the two differ.

# muse-finance pipeline architecture

Proposed by Douglas on 2026-12-12, refined with Muse the same day.
This replaces the full-rewrite and host-the-server shapes as the main route.

## Principle

- Do not port the whole app. Split it into three layers, each doing what it is good at.
- Pipelines convert source files into canonical data.
- The Space renders that data with JavaScript.
- Muse analyses the data and produces reports, replacing the app features that are not worth rebuilding as screens.

## Layers

### 1. Canonical data, Google Drive, source of truth

- Store one CSV per table in a private Drive folder, mirroring the existing data model: account, statement, txn, expense, category, tag, expense_tag, context, context_rule, merchant, product, categorization_cache, money_source, money_source_part, txn_flag, duplicate_removal, amazon_purchase, amazon_purchase_item, amazon_match, budget_ratio.
- Keep dated snapshot copies of the whole canonical set, so any bad import can be rolled back to the previous snapshot.
- Keep a manifest with row counts, checksums and the last import per statement file hash.
- Treat these CSVs as the ledger. Everything else is derived and can be rebuilt from them.
- Never put canonical CSVs, source bank files or receipt PDFs in the public muse-finance repository.

### 2. Pipelines, code in muse-finance, run by Muse

- Port only the parsers and rules from the existing app: Volksbank CSV, N26 CSV and JSON, Penny and Kaufland receipt PDFs, Amazon order pages.
- Run pipelines on the Muse machine when Douglas sends a file over WhatsApp or chat, or drops it in a Drive inbox folder.
- Validate the four invariants on every run: integer cents, immutable txn rows, expense splits summing to the transaction, owner categorisation beating the model.
- Deduplicate on statement file hash plus dedup key with occurrence counter, and report added, skipped and rejected rows before committing the new canonical snapshot.
- Categorise through the existing chain: owner cache, bank label rule, item rules, then Muse proposing categories for the remainder, confirmed by Douglas and written back to categorization_cache.
- Regenerate the JSON read model after every confirmed import.

### 3. JSON read model, derived, disposable

- Generate one small document: per month, money in, money out, net, and the top-level category totals. v1 has no transaction detail.
- Keep it monthly, so a chunk is one month and a replayed push is a no-op. See `read-model.md`.
- Regenerate from canonical CSVs at any time. If the JSON is lost or the Space is deleted, nothing of value is lost.

### 4. Space, rendering only

- v1 renders two things: whether the month is positive or negative, and the donut of where the money went. Mobile first.
- The Space is built by Muse from `space-build-request.md`; we do not ship its files. Data reaches it only through a declared action.
- Use a fullstack Space so Muse can push refreshed JSON through that action after an import, instead of rebuilding. The Space holds a copy of the read model, never the only copy of anything.
- Keep it private, with no public link, and never publish it.

### 5. Muse, analysis and reports

- Answer finance questions and produce reports from the canonical CSVs directly: monthly review, category drilldown, unusual spending, vendor trends, budget drift, trip or project context totals, uncategorised review queue.
- Handle the features not rebuilt as screens through chat: category changes and merges, receipt split corrections, Amazon matching checks, pocket money and money source updates, diagnostics.
- Write any change back through the pipeline into canonical CSVs with a new snapshot, never by editing the Space copy.

## What is deliberately not rebuilt

- Category CRUD and merge screens, receipt split editor, Amazon matching UI, import upload UI, diagnostics page, pocket money editing.
- These become Muse tasks with confirmation, which is the trade Douglas accepted on 2026-12-12: less app, more analysis.

## Migration

- Export each DuckDB table to canonical CSV privately, never through the public repository.
- Reconcile row counts and monthly and category totals against the local app before trusting the CSVs.
- Generate the first JSON read model, build the Space over it, and run the local app in parallel until totals match across a few real imports.
- Test rebuilding the Space and JSON from canonical CSVs alone, and restoring a dated snapshot, before cutover.

## Open points

- Exact Drive folder name and layout, and whether source files are archived there or only canonical CSVs and snapshots.
- Whether the Space read model updates by action push after each import, or on a scheduled refresh.
- Which reports Douglas wants on a schedule, such as a monthly review, versus on demand only.
