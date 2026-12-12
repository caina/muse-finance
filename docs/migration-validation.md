# Migration, validation, privacy

## Hard rules

- The old repository is never mirrored. Its history contains the
  committed DuckDB ledger. `caina/muse-finance` starts fresh and only
  ever receives code, docs, schemas and synthetic fixtures.
- Finance data never enters this public repository, in any form:
  no database files, canonical CSVs, generated JSON, bank exports,
  receipt files, or fixtures copied from real rows.
- Data moves only through private channels: the owner's machine to a
  private Google Drive folder, and from there to Muse. Never via
  GitHub, never pasted in chat.

## Migration path

1. The owner stops the local server, since DuckDB is single-writer and
   export must not race the write-ahead log, checkpoints, and exports
   each table to CSV at migration level 0017, locally.
2. The CSVs upload directly from his machine to the private Drive
   folder. The local DuckDB file stays untouched as the rollback
   position until cutover is declared.
3. Muse pulls the set from Drive into a workspace directory outside
   any git checkout, validates it, and only then treats it as canonical
   snapshot number one.
4. Snapshots are never edited in place. Each import writes a new dated
   snapshot, verifies it, then flips the manifest pointer. A partial
   upload cannot corrupt the ledger, and rollback is pointing back.

## Reconciliation checks, all must pass

- Row count per table equals DuckDB, statement hashes are unique, and
  minimum and maximum transaction dates match.
- Money totals to the cent: overall, per account, per month and per
  year, income and outflow separately, expense sums per category
  parent and child per month, and dashboard KPIs recomputed from CSVs
  equal to the local app's SQL aggregates.
- Invariants: every amount is integer cents, fully split transactions
  satisfy expense sum equals transaction amount, partially split
  transactions are enumerated and match, dedup key plus occurrence
  counter is unique, the category tree is two-level and acyclic, and
  every foreign key resolves.
- State counts: uncategorised expenses, categorisation cache rows by
  source with owner rows spot-checked, review flags, duplicate
  removals, Amazon matched versus unmatched, budget lines, and
  money-source part sums.
- Immutability across snapshots: existing raw transaction rows are
  byte-identical from one snapshot to the next, append-only, and owner
  categorisation rows never change or disappear.

## Parallel run and cutover

- Every real source file is imported into both the local app and the
  pipeline, with reconciliation re-run after each import.
- Duration floor: at least one full statement cycle per bank account
  and at least two imports of each source type, in practice roughly
  four to six weeks.
- Cutover requires all of: zero unexplained reconciliation differences
  across the parallel run, Space totals equal to canonical CSVs, one
  successful restore drill, a clean Drive sharing audit, and the owner
  explicitly declaring cutover. Until then the local app is
  authoritative and is not decommissioned.

## Backup and restore

- Canonical snapshots in Drive, retained per import for 90 days, then
  monthly, plus the untouched local DuckDB until well after cutover.
  Drive version history alone is not a backup.
- Restore drill before cutover, then quarterly: take a dated snapshot
  into a clean folder, verify manifest checksums, regenerate the JSON
  read model from CSVs alone, rebuild or refresh the Space, and
  reconcile totals against the manifest. Drill snapshot rollback too.
- Scheduled checksum verification of the current snapshot, alerting on
  mismatch rather than silently regenerating.

## Privacy and security risks

- Data pushed to the public repo: `.gitignore` for database, data and
  secret files, an allowlist push manifest reviewed before every push,
  a pre-push scan for account-number patterns, and synthetic fixtures
  only.
- Drive folder shared by default or inheritance: create it private,
  verify the sharing list after creation and periodically, no
  link-sharing, and access for anyone else only by explicit decision.
- Space exposure: fullstack, private, never published, connection
  sharing off unless explicitly granted to a named person. Minimise
  sensitive fields in the read model.
- Model enrichment: replacing DeepSeek with Muse ends transaction
  descriptions leaving the owner's environment. Revoke the old API key
  once Muse categorisation is live.
- Untrusted inputs: parse bank files, receipt PDFs and saved Amazon
  pages in the pipeline with size caps, no script execution from saved
  HTML, and path-traversal checks on any archive extraction.
- Concurrent writers: single writer, the Muse pipeline, with a manifest
  version check before committing a snapshot.
- Encoding fidelity: Volksbank files may be latin-1 with semicolon
  delimiters and decimal commas, and money is 64-bit integer cents.
  Parser tests use synthetic golden files per source, and cents stay
  integer strings end to end, never floats.
- Spreadsheet formula injection: escape leading `=`, `+`, `-`, `@` in
  text fields only in derived copies meant for spreadsheets, keeping
  canonical files raw.
