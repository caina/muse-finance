# Muse Space: verified capabilities and rendering scope

Research basis: Muse product documentation for artifacts and Spaces, and
the artifact tool schemas, checked 2026-12-12; the on-access rebuild
question was settled with the owner's Muse on 2026-12-13 and is written
up in `muse-feasibility.md`. Anything not stated there is listed as
unverified, however plausible it sounds.

> [!important] That document governs
> A Space cannot recompile itself when a page is opened. Reports are
> **data** pushed through a declared action, rendered by builder-owned
> code. The Space is not a file bundle we ship.

## Verified

- Two kinds of Space exist. Static Spaces run client-side JavaScript with
  content fixed at build, save nothing, and are the only kind that can be
  published at a public link. Fullstack Spaces are hosted web apps with
  their own records database, build-time declared actions and scheduled
  refresh triggers — but **no server code the owner authors**.
  muse-finance needs the fullstack kind.
- A fullstack Space keeps its records in its own database inside the
  owner's Muse environment, persisting across restarts and updates.
  Nothing is hosted elsewhere, and an interactive app's stored data is
  never published.
- A fullstack Space has no public link and cannot be made public. It
  stays private unless the owner explicitly shares it with a named
  connection through a dedicated approval flow.
- A fullstack Space can declare actions. The agent discovers them, reads
  an action's request schema, and invokes it with JSON arguments. An
  action that takes a file as base64 can receive a local file reference.
  Actions are part of the build: a data-push action exists only if the
  Space was built with one, so it is a build requirement, not a default.
- The agent can update a Space by invoking a declared action, for
  example after an import, without rebuilding it. Code and layout
  changes rebuild the Space while its stored data persists.
- Scheduled refresh triggers can be declared, but a refresh that reads
  Google Drive would require granting the Space Drive connector access.
  Agent-push after each import is simpler and keeps Drive credentials
  out of the Space entirely.
- A Space declares its external capabilities at build time. A Space that
  only receives pushed JSON needs no connector access and no public web
  reading: the smallest possible capability surface for finance data.
- Deleting a Space is permanent and removes its data. Changing a
  Space's kind means a new Space, and saved data does not carry over.
  The architecture must therefore treat the Space copy as disposable and
  rebuildable from canonical CSVs.

## Unverified, do not assume

- Database technology behind a fullstack Space, SQL availability,
  indexing and query performance.
- Storage quota and maximum record count, including whether roughly
  20 years of transaction detail fits comfortably.
- Action payload limits, including maximum JSON argument size and
  maximum base64 file size. No limit is documented.
- Arbitrary server code, native modules such as DuckDB, or a
  long-running process inside a Space. Assume not.
- Outbound HTTPS to arbitrary hosts beyond declared public-web-read and
  connector capabilities.
- The exact frontend stack the builder uses. Specify charts and
  interactions functionally, not by library.
- Concurrent-write behaviour, transactions and locking in the Space
  database.
- Any export or backup mechanism for the Space database itself.
- Offline behaviour.

## Rendering scope that fits

Over a JSON read model pushed by the agent, a read-mostly dashboard:

- Dashboard KPIs and period selector over precomputed monthly aggregates.
- Income and spending charts, category totals with drilldown, vendor
  totals and budget ratios from small aggregate datasets.
- v1 is only the month's verdict and the spending donut. A transaction
  table is a later feature and will need its own chunking; it is not in
  the document today.
- A reports view listing analyses Muse produced.
- A data-freshness indicator showing which canonical snapshot the Space
  copy came from, with checksums.

Out of scope for the Space, handled by Muse in chat: import upload UI,
category CRUD and merge, receipt split editing, Amazon matching,
pocket-money editing and diagnostics.

## Design consequences

Confirmed 2026-12-13:

- Specify a chunked, idempotent data-push action at build time, for
  example replace-one-month carrying a generation identifier, and prove
  payload sizes with synthetic data before migrating real history.
- The Space cannot host our files. Data reaches it only through a
  declared action, as JSON or as a base64 file reference. There is no
  `read-model.json` sitting beside the app.
- The builder owns the frontend stack. Specify charts and interactions
  functionally; the request is `space-build-request.md`.
- Rebuilds are for code, layout and action changes only, are
  agent-initiated and asynchronous, and stored data survives them.
  Changing a Space's kind or deleting it destroys the data.
- Client-side computation over pushed rows is real, so monthly rows can
  carry their category totals and the browser derives any window.

Still to prove:

- Payload limit, storage quota and record count.
- Whether a scheduled trigger can invoke an internal action or only
  rebuild.
- Every push carries the canonical snapshot identifier and checksums,
  the Space displays them, and Muse verifies them after each import,
  so drift between canonical CSVs and the Space copy is visible.
- Minimise sensitive fields in the read model: mask account identifiers
  and drop raw bank descriptors where the UI does not need them.

## Fixed JSON per graphic, compiled lazily

Proposed by the owner on 2026-12-13. Each graphic has a fixed JSON
contract, and its data is compiled only when needed, then cached.

- A graphic registry defines each graphic: identifier, parameters
  such as period and category, JSON schema version, and where it
  compiles. Examples: monthly category totals, vendor totals,
  supermarket product breakdown for a month.
- The cache key is graphic plus parameters plus canonical generation.
  A new generation invalidates cached graphics, or marks them stale
  with their generation shown, never silently mixes generations.
- Tier 1, precompiled at import: standard dashboard graphics are
  compiled by the pipeline after every import and pushed to the
  Space, so the common pages are instant.
- Tier 2, compiled in the browser on page access: where the Space
  already holds the period detail chunk, client-side JavaScript
  aggregates it into the graphic JSON on access and can cache the
  result in Space storage through a declared action. This is
  documented capability: client-side JavaScript plus fullstack
  storage. A supermarket breakdown for the current month, beer versus
  coffee versus the rest, is exactly this tier, provided product-level
  receipt lines for that month are in the Space.
- Tier 3, compiled by a Space server action from stored records:
  plausible given the documented storage and server layer, but
  arbitrary server code, database querying and compute limits are
  undocumented. Specify it at build time and spike-test it; do not
  depend on it until proven.
- Tier 4, compiled by Muse on request: the owner asks in chat or
  WhatsApp, Muse compiles the graphic JSON from canonical CSVs and
  pushes it through the data-push action, and the Space renders it.
  Page access alone is not documented to wake Muse, so a cache miss
  in the Space cannot silently trigger Muse compilation. The Space
  shows the graphic as not yet compiled, or stale, and the owner asks
  Muse, or anticipated graphics are precompiled at import.
- Product-level graphics depend on receipt line items with product,
  quantity and unit price. Category-level data alone cannot answer
  beer versus coffee; that breakdown exists only where receipts were
  split, and the graphic must say what share of supermarket spend has
  product detail behind it.
