# muse-finance plan

Status: **decided and in infrastructure build**, 2026-12-13. It replaces the
2026-12-12 draft, which assumed a Space that could be compiled on access and
a file bundle we ship. Neither is true; see `docs/muse-feasibility.md`.

The old app keeps running until cutover. Nothing here touches the ledger yet.

## Context

The existing app is a single-user finance ledger: Node and Express with
TypeScript, DuckDB embedded through a native module, React frontend,
roughly 52k lines, 931 tests, a 26 MB ledger, loopback only with no login.
It imports Volksbank and N26 exports, itemised receipt PDFs and saved
Amazon order pages, resolves charges into a two-level category, and
aggregates in SQL. Full description: `docs/current-app-brief.md`.

The goal is to live inside Muse: a private Space for rendering, Muse for
analysis, without porting the stateful server.

## What was settled on 2026-12-13

1. A Space **cannot** recompile itself when a page is opened. Muse is not in
   the request path. Rebuilds are agent-initiated and asynchronous.
2. A Space **can** render new data on every load, from the copy in its own
   database, pushed through an action declared at build time. Client-side
   computation over pushed rows is real.
3. The owner's Muse confirmed: no custom server code in a Space, no file
   bundle we ship, data survives a rebuild, the builder chooses the stack.
4. Therefore **reports are data, not pages**, and the Space is a generic
   renderer over a small monthly read model.

## Decision

Do not port the app. Split it into three layers.

1. **Canonical data in Google Drive** is the source of truth: immutable
   generations of table CSVs, one archive per generation, committed by
   flipping a `CURRENT` pointer. See `docs/data-contracts.md`.
2. **One pipeline, run by Muse on its machine**, converts statements,
   receipt PDFs and Amazon pages into canonical rows, validates invariants,
   deduplicates, and regenerates the read model. Go CLI plus SQL files over
   the DuckDB CLI. See `docs/stack-decision.md`.
3. **A disposable monthly JSON read model**, pushed into a private
   fullstack Space through one idempotent action. The Space is built by Muse
   from `docs/space-build-request.md`; we ship the request, not the code.
4. **Muse is the analysis layer**: questions, reports, categorisation
   proposals, anomalies, all over canonical data, writing changes back
   through the pipeline.

Rejected: hosting the Node server, a static published Space, a Space that
fetches from Drive or GitHub, a Space with our own server code, and porting
the 52k-line UI.

## v1 scope — deliberately one screen

Money health and where the money went. Nothing else.

Mobile-first: Muse is primarily a mobile app, so the Space is a phone screen
first — one column, thumb-sized controls, the month's verdict as the hero
number, and the donut below it. No hover, no sideways scroll.

| In v1 | Out of v1 |
|---|---|
| Positive or negative month (net = in + out) | balance, savings rate, trends |
| Money in (green), out (red), net for the month | transaction search, filtering, editing |
| Expense list of the month, donut beside it on desktop | pagination beyond a month |
| Donut of top-level categories with shares | budget, money sources, pocket money |
| Month selector | receipts, Amazon matching |
| Freshness footer (generation, build time) | category editing, import UI, diagnostics |
| Pipeline: export, validate, build, verify | parsers, dedupe, categorisation |

Features are added one at a time by extending the read model, never by
rebuilding the Space from scratch.

The parser and dedupe work is Phase 3, not v1. v1 proves the path from a
DuckDB file to a rendered page with synthetic data.

## Non-goals

- Rebuilding category CRUD, receipt split editing, Amazon matching UI,
  import upload UI, pocket-money editing or diagnostics as screens.
- Any finance data in this public repository, ever.
- Multi-user access. Sharing the Space is a later, explicit decision.
- A scheduled refresh for v1; a push after each pipeline run is enough.

## Invariants carried over

Integer cents with negative as outflow; raw transactions immutable and
append-only; expense splits summing to the transaction; owner
categorisation permanently beating model proposals. One open decision: an
uncategorised remainder expense row so splits always sum exactly. See
`docs/data-contracts.md` and `docs/review-questions.md`.

## Receipt downloads (current work, 2026-12-15)

A tool that downloads every PENNY and Kaufland digital receipt into a private
data directory, so the pipeline has the source files without the owner
collecting them one at a time.

- `receipts/` — bash CLI with a Python stdlib helper: OAuth2/PKCE login,
  SQLite index, dedupe on `(provider, external_receipt_id)`, atomic
  downloads, SHA-256, CSV export.
- Data stays in `receipts/data/` (git-ignored): PDFs for PENNY, structured
  JSON for Kaufland, tokens at mode 0600 under `receipts/data/credentials/`.
- Both are unofficial app-facing APIs and can change without notice.
  Kaufland exposes no PDF endpoint, so its payload JSON is stored; a German
  Kaufland account was unverified at build time, and the first sync is the
  verification.
- Acceptance: a sync downloads every receipt in the range; a second run
  downloads nothing; a corrupt file is re-downloaded; one provider failing
  does not block the other.

## Phases and acceptance criteria

- **Phase 0, guardrails. Done.** Repository layout, `.gitignore`, privacy
  scan in a pre-push hook and CI, identity guard, `AGENTS.md` with the
  no-data and no-work-account rules. Accept: both are enforced, not just
  written down.
- **Phase 1, contract and read model.** Read model contract, SQL, Go
  builder and verifier, synthetic fixture. Accept: `finance verify` rejects
  a float amount, a broken month sum and an unknown field; the synthetic
  fixture round-trips.
- **Phase 2, Space spike.** Build a throwaway fullstack Space from the
  build request over synthetic months. Accept: three months render; a
  fourth month pushes without a rebuild; a replayed push changes nothing;
  payload and quota limits are measured and recorded.
- **Phase 3, export and pipelines.** Canonical CSV contract and schema
  registry; local DuckDB export; generation one in Drive; parsers,
  dedupe and categorisation ported. The first slice exists: `finance
  export` writes the readable expense sheet plus its manifest to a
  private path, and `finance receipt` merges an AI-extracted receipt into
  the transaction it belongs to. The bank CSV parsers are the port left. Accept: full reconciliation in
  `docs/migration-validation.md` passes; re-importing adds zero rows; an
  overlapping statement adds only the excess; the full history imports in
  chunks whose checksums match `plan.json`.
- **Phase 4, parallel run.** Dual import of all real files into the local
  app and the pipeline. Accept: at least one statement cycle per account
  and two imports per source type, with zero unexplained differences.
- **Phase 5, cutover and operations.** Owner declares cutover; WhatsApp
  intake, scheduled checksum checks, monthly report, old model API key
  revoked. Accept: restore drill passed after cutover.

## Spikes before real data

Ordered by risk, all with synthetic data:

1. Push payload limit and storage quota at ten years of months.
2. What the builder actually produces from the build request, and whether
   it honours plain JS and the action shapes.
3. Action semantics: upsert, replay, transactionality, return value.
4. Drive upload and pointer-flip approval behaviour, plus a checksum
   round-trip at realistic archive size.
5. Multiset deduplication against two overlapping synthetic exports with
   identical-amount rows.

## Platform restrictions

Machine power, persistence, hosting, Space, GitHub, Drive, approval,
channel and rate-limit restrictions are catalogued in
`docs/platform-restrictions.md`. The capabilities the design leans on are
in `docs/capabilities.md`.

## Risks

Torn writes without immutable generations; approval fatigue if per-table
uploads survive; silent dedupe errors on overlapping exports; CSV type
erosion; partial-split aggregates undercounting; the Space copy drifting
from canonical data; undocumented action payload limits; the builder
producing something we did not specify. Mitigations are in the linked
documents; the payload and builder risks are the Phase 2 spike.

## Open questions

See `docs/review-questions.md`.
