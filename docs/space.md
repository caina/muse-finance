# Muse Space: verified capabilities and rendering scope

Research basis: Muse product documentation for artifacts and Spaces, and
the artifact tool schemas, checked 2026-12-12. Anything not stated there
is listed as unverified, however plausible it sounds.

## Verified

- Two kinds of Space exist. Static Spaces run client-side JavaScript with
  content fixed at build, save nothing, and are the only kind that can be
  published at a public link. Fullstack Spaces are hosted web apps with a
  storage and server layer for saved state and refreshed data.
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
- Searchable, filterable, paginated transaction table, with detail
  pushed and queried in chunks by year or month, never as one
  whole-history payload.
- A reports view listing analyses Muse produced.
- A data-freshness indicator showing which canonical snapshot the Space
  copy came from, with checksums.

Out of scope for the Space, handled by Muse in chat: import upload UI,
category CRUD and merge, receipt split editing, Amazon matching,
pocket-money editing and diagnostics.

## Design consequences

- Specify a chunked, idempotent data-push action at build time, for
  example replace-one-period carrying a snapshot identifier, and prove
  payload sizes with synthetic data before migrating real history.
- There is no documented static file hosting inside a fullstack Space,
  so chunked detail means an action returning one chunk, or stored
  records queried by period. Test which the builder supports.
- Keep aggregates complete in the Space, but consider holding only
  recent transaction detail there, with older years pushed on request
  or answered by Muse from canonical CSVs, until storage limits are
  known.
- Every push carries the canonical snapshot identifier and checksums,
  the Space displays them, and Muse verifies them after each import,
  so drift between canonical CSVs and the Space copy is visible.
- Minimise sensitive fields in the read model: mask account identifiers
  and drop raw bank descriptors where the UI does not need them.
