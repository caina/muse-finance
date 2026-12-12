# Platform restrictions and machine power

Everything the implementation must design around: what Muse's machine
can do, and every restriction that shapes this project. Measured or
verified on 2026-12-12 unless marked unverified. If a limit is not
documented, this file says so instead of guessing.

## Machine power

- Linux x86_64 virtual machine. The cell allocation is about 1.5
  shared CPUs and 6 GB of memory; the machine reports 4 cores and
  7.8 GB total, shared. Treat compute as modest and bursty, not as a
  dedicated server. Parsing bank files, receipt PDFs, generating JSON
  and running reconciliation over tens of thousands of rows is trivial
  for it. Heavy builds and large test suites run, but slowly.
- Disk: about 150 GB volume for the home directory, mostly empty at
  time of writing. No documented quota, so do not treat the full
  volume as guaranteed storage for finance archives. Canonical data
  belongs in Drive, not only here.
- Runtimes present: Node 24.22.1 with npm 10.9.4, Python 3.12.3, git
  2.43, sqlite3, jq, curl. Go 1.27.1 was installed into the workspace
  earlier. DuckDB is not preinstalled, but can be installed into the
  workspace, for example the Python package or the CLI binary, to
  inspect or export a DuckDB file.
- Internet access is available for package installs and public web
  reading, subject to the rate-limit rules below.
- Parallel sub-agents can research and review in the background, and
  scheduled jobs and event hooks can run checks and reports while the
  owner is away. Neither is real-time, and both can stall on the
  approval rules below.

## Persistence and lifecycle

- The home directory persists across restarts and machine
  replacements. Workspace files, Spaces, scheduled jobs and memories
  survive.
- The virtual machine itself is replaced frequently, sometimes hourly
  during deployments. Running processes stop. System-wide installs
  outside the home directory, and anything in temporary directories,
  are ephemeral and can vanish without notice.
- Consequence: tools the pipeline needs must be installed under the
  workspace with explicit paths, or reinstalled by a setup step.
  Nothing may depend on a process staying alive, a port staying open,
  or state held only in memory or temporary files.
- A long-running service can be configured with supervision, but
  recovery after machine replacement must be proven, not assumed.
  This project deliberately avoids needing one.

## Hosting and network exposure

- There is no documented way to expose a server running on this
  machine at a public address, and no inbound port should be treated
  as reachable. A no-login ledger server must never be bound to a
  public interface in any case.
- The Space is the only user-facing surface. It cannot call a backend
  on the owner's Mac or on this machine as a documented capability.
  Data reaches it by agent push through declared actions.
- Outbound calls from a Space to arbitrary hosts are undocumented
  beyond declared public-web-read and connector capabilities. Assume
  the Space talks to nothing.

## Space restrictions

Full detail in `space.md`. The binding ones:

- Fullstack Spaces are private with no public link and cannot be made
  public. Static Spaces can be published, which is exactly why finance
  rendering must not be static.
- A data-push action exists only if specified when the Space is built.
  Action payload limits, storage quota, database technology, SQL
  availability, indexing, concurrency and offline behaviour are all
  undocumented and must be spike-tested with synthetic data.
- Deleting a Space is permanent and removes its data. Changing its
  kind loses stored data. The Space copy must stay disposable and
  rebuildable from canonical CSVs.
- The exact frontend stack the builder uses is not guaranteed.
  Specify charts and interactions functionally, not by library.
- Sharing with a named person is possible through an explicit
  approval flow, never a default. It stays off unless the owner
  decides otherwise.

## GitHub restrictions

- Access is through a GitHub App installation: the owner selects
  which repositories Muse can reach. Connected account is `caina`.
  This repository is public.
- Every write asks the owner for fresh approval. There is no standing
  push approval, so unattended pushes will stall.
- Snapshot pushes are limited to at most 2,000 files and 16 MiB of
  UTF-8 text, with no binary files, deletions, symlinks, file modes,
  tags or local git history. Large code drops must be chunked and
  text-only, or pushed by the owner.
- Muse cannot create repositories on the owner's account; that was
  tried and refused. The owner creates repos and grants access.
- No tokens, passwords or SSH keys in chat, ever. Credentials go
  through secure entry flows only, and Muse never sees their values.
- Because the repo is public, finance data, generated JSON, source
  files and secrets are banned from it permanently, including in
  history. The old app's repository, whose history contains the
  committed ledger, must never be mirrored here.

## Google Drive restrictions

- One Google account is connected to Drive. If finance data belongs in
  a different account, that is a setup decision, not a parameter.
- Every upload asks the owner for approval. Creating or copying
  without a verified private destination asks. Moves and permission
  changes ask. Unattended imports will stall on approvals, which is
  why generations are bundled into one archive per import.
- Uploads must come from absolute paths inside the home directory;
  temporary paths fail. Pipeline staging therefore lives in the
  workspace.
- Uploading into a Google Sheet replaces the whole file and discards
  other tabs. Canonical data stays as plain CSV files, never Sheets.
- Duplicate file names are allowed in Drive. Generation archives need
  unique names, and resolving by name must verify exactly one match.
- A new folder does not become private just by being created:
  default-visibility opt-out does not override sharing inherited from
  a parent. Create the finance folder at the top level and verify its
  sharing list explicitly.
- Upload size limits, resumable uploads, rate limits and revision
  history access are undocumented. Spike-test at realistic archive
  size before migration.

## Approvals and human-in-the-loop

- Sending messages or email, sharing files or Spaces, publishing,
  spending money, and connector writes need the owner's approval of
  the exact item, recipient and wording. A draft is not permission.
- Scheduled and background work inherits these rules. A nightly job
  cannot silently upload to Drive, push to GitHub or share anything
  if that step needs a fresh approval.
- Categorisation proposals from the model are not written to the
  owner cache until the owner confirms them. The model can be wrong,
  and a wrong confirmed category becomes permanent by design.
- OCR and PDF extraction can misread amounts. Extracted rows are
  shown for confirmation, and invariant checks must pass before a
  generation commits.

## Channels

- WhatsApp with Muse is one-to-one only. Muse cannot join a group
  with the owner and his wife, and cannot read the owner's other
  WhatsApp groups.
- File size limits for chat and WhatsApp attachments are unverified.
  Large archives move through Drive, not chat.
- Conversation context is compacted over time. Decisions must live in
  files, the skill and this repository, not only in chat history.
  Memory notes are for durable facts, never for finance data.

## External services and rate limits

- Provider rate limits and account locks are hard stops: after a
  rate-limit response, requests to that scope stop rather than
  retrying around it. Pipelines must be idempotent and resumable so a
  stopped run is safe to repeat later.
- Websites may block automated access. The design must not depend on
  scraping a bank or retailer; source files come from the owner.
- Removing DeepSeek enrichment ends transaction descriptions leaving
  the owner's environment. Its API key should be revoked once Muse
  categorisation is live. No other model API key should be introduced
  into the Space or the repository.

## What this means for the design

- Canonical data in Drive generations, because the machine is
  replaceable and the Space database is undocumented.
- One archive upload per import, because approvals are per upload.
- Agent-push into the Space in chunks, because payload limits are
  unknown and the Space cannot fetch from elsewhere.
- Pipelines as resumable, idempotent commands with workspace-local
  tools, because processes die and rate limits stop runs.
- Synthetic-data spikes before real data moves, because the binding
  limits are the undocumented ones.
- Nothing public, nothing shared, nothing sent without the owner's
  explicit approval of the exact thing.
