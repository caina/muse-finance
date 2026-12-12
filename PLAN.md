# muse-finance plan

Status: for review by the owner and his implementation AI, 2026-12-12.
No code yet. Decisions marked open need owner sign-off before building.

## Context

The existing app is a single-user finance ledger: Node and Express with
TypeScript, DuckDB embedded through a native module, React frontend,
roughly 52k lines, 931 tests, a 26 MB ledger, loopback only with no
login. It imports Volksbank and N26 exports, itemised receipt PDFs and
saved Amazon order pages, resolves charges into a two-level category,
and aggregates in SQL. Full description: `docs/current-app-brief.md`.

The goal is to live inside Muse: a private Space for rendering, Muse
for analysis and reports, without porting the whole stateful server.

## Decision

Do not port the whole app. Split it into layers:

1. **Canonical data in Google Drive** is the source of truth: immutable
   generations of table CSVs, one archive per generation, committed by
   flipping a `CURRENT` pointer. See `docs/data-contracts.md`.
2. **Pipelines run by Muse** convert bank statements, receipt PDFs and
   Amazon pages into canonical rows, validating invariants and
   deduplicating, then regenerate the read model.
3. **A disposable JSON read model**: precomputed aggregates plus
   period-chunked transaction detail, stamped with its source
   generation.
4. **A private fullstack Muse Space** renders the read model:
   dashboard, spending, budget, searchable transactions, reports,
   data-freshness indicator. See `docs/space.md`.
5. **Muse is the analysis layer** over canonical data: reports,
   questions, and every feature not rebuilt as a screen, writing
   changes back through the pipeline.

Rejected: hosting the Node server as-is (process supervision, no-login
ledger exposure), a full Space rewrite swapping the store (large,
locks data into an undocumented database), and a static snapshot page
(no refresh path, publishable by construction).

## Non-goals

- Rebuilding category CRUD, receipt split editing, Amazon matching UI,
  import upload UI, pocket-money editing or diagnostics as screens.
- Any finance data in this public repository, ever.
- Multi-user access. Sharing the Space with a named person is a later,
  explicit decision.

## Invariants carried over

Integer cents with negative as outflow; raw transactions immutable and
append-only; expense splits summing to the transaction; owner
categorisation permanently beating model proposals. One strengthening
is proposed for owner decision: an uncategorised remainder expense row
so splits always sum exactly. See `docs/data-contracts.md`.

## Phases and acceptance criteria

- **Phase 0, guardrails.** Repository layout, `.gitignore`, pre-push
  scan, private Drive folder created with sharing verified. Accept: a
  test file with a fake account number or database name is blocked
  from push; Drive folder confirmed private.
- **Phase 1, schema and export.** Canonical CSV contract, schema
  registry and manifest frozen; local DuckDB export; generation one in
  Drive. Accept: full reconciliation in
  `docs/migration-validation.md` passes against the local app.
- **Phase 2, pipelines.** Parsers and categorisation chain ported,
  code only in this repo, synthetic golden-file tests from the
  relevant subset of the existing 931 tests. Accept: re-importing an
  imported statement adds zero rows, an overlapping statement adds
  only the excess, a synthetic statement imports and categorises
  correctly, and invariant violations abort the generation commit.
- **Phase 3, read model and Space.** JSON aggregates and chunks
  generated from canonical CSVs; private fullstack Space with a
  chunked, idempotent data-push action specified at build time.
  Accept: every figure in the Space equals canonical recomputation,
  payload sizes proven with synthetic data, and the Space is rebuilt
  from CSVs alone after deletion.
- **Phase 4, parallel run.** Dual import of all real files into local
  app and pipeline. Accept: at least one statement cycle per account
  and two imports per source type, roughly four to six weeks, with
  zero unexplained reconciliation differences.
- **Phase 5, cutover and operations.** Owner declares cutover;
  WhatsApp import flow, scheduled snapshot and checksum checks,
  monthly report, old model API key revoked. Accept: restore drill
  passed after cutover; local app retired only after one clean
  monthly cycle.

## Spikes before pipeline code

- Dummy-file test of Drive upload and pointer-update approval
  behaviour, plus a checksum round-trip at realistic archive size.
- Export one DuckDB table to CSV and diff row counts and control
  totals.
- Prototype multiset deduplication against two overlapping synthetic
  exports containing identical-amount rows.
- Synthetic-data Space prototype proving data-push payload size and
  chunk retrieval before real history moves.

## Platform restrictions

Machine power, persistence, hosting, Space, GitHub, Drive, approval,
channel and rate-limit restrictions are catalogued in
`docs/platform-restrictions.md`. The design choices above, canonical
Drive generations, one archive upload per import, chunked agent-push
into the Space, resumable idempotent pipelines, exist because of
those restrictions, not by preference. The capabilities the design
deliberately leans on, analysis, intake, automation, connected
services and the Space, are catalogued in `docs/capabilities.md`.

## Risks

Torn writes without immutable generations; approval fatigue if
per-table uploads survive into implementation; silent dedupe errors on
overlapping exports; CSV type erosion; partial-split aggregates
undercounting; ledger duplication into Space JSON and the source-file
archive growing the privacy surface; unknown scale until row counts
are measured. Mitigations are in the linked documents.

## Open questions

See `docs/review-questions.md`.
