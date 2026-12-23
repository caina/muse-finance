# AI operator guide — running muse-finance end to end

Written for the next Muse (or any AI agent) operating this project for its
owner. Read `AGENTS.md` first: public repo, no financial data ever, privacy
scan before every commit/push, personal git identity only. Then this file.
Contracts live in `docs/read-model.md`, `docs/receipt-import.md`,
`docs/import.md`; this guide is the runbook that ties them together.

## Architecture in one paragraph

A private DuckDB ledger is canonical. A Go CLI (`cmd/finance`) imports bank
CSVs and itemised receipts into it, builds a disposable JSON read model, and
chunks it for pushing into a private fullstack Muse Space ("Money spike",
slug `money-spike`) via its `push_read_model` action. The Space only renders;
all logic is in the pipeline. Backups: ledger + Excel export + statements in
a private Drive folder, **once per month** (not after every import).

Private data lives OUTSIDE the repo (owner's machine / agent workspace,
e.g. `~/workspace/finance-private/`): ledger `.duckdb`, dated pre-change
backups, `dist/` read model + push chunks, receipt JSONs, downloader data
dir with tokens (0600). Never copy any of it into the repo tree.

## Toolchain

Go + DuckDB CLI may need installing into the workspace (not system paths;
VMs get replaced). `finance` CLI needs `duckdb` on PATH.
Build/test: `go test ./...` — **never pipe test output through `tail`/`head`
before a push; it swallows the failure exit code** (bit us 2026-12-17).

## The standing flows

### 1. Receipt/order arrives (email, photo, paste) — receipt-first
Immediately make it a transaction; do not park it until the bank books it.
Write a `finance.receipt` JSON (see `docs/receipt-import.md`): itemised,
categorised per product (owner history first, then keywords, never guess a
brand — fill `brand` only when the receipt names it). Discount/deposit line
objects must NOT carry a `category` field (strict JSON rejects it); the
document-level `category` is their default.
`go run ./cmd/finance receipt -file r.json -db <ledger> -apply`
creates a provisional transaction if no bank charge matches yet. When the
statement later imports, the bank row is dropped as a duplicate and the
provisional confirmed. Matching: amount equal, bank date in receipt
date −1..+10 days, place match (card processors PAYONE/SumUp/Adyen count —
Kaufland charges arrive as "PAYONE GmbH", 3–10 days late).
Then rebuild + push the read model (flow 4) in the same turn.

### 2. Bank statement arrives (owner provides CSV; never bank login)
No bank-account access, no aggregator consent, ever — owner hands over CSV.
Dry-run first: `go run ./cmd/finance bank -file stmt.csv -db <ledger>`
then `-apply`. Back up the ledger file first (dated copy). Categorise new
rows from owner history; merchant is the real shop, never the payment rail
(PayPal is a rail; Steinehelden sells, LEGO is the brand). Cash withdrawals
are `pocket-money`, never fees (markers in `docs/import.md`).
`go run ./cmd/finance dedupe -db <ledger>` dry-run must report 0 groups.
Then flow 4. Drive backup only if that month's is not done yet.

### 3. PENNY + Kaufland receipt sync (weekly)
Downloader in `receipts/` (see its README). Tokens live in the private data
dir (`RECEIPTS_DATA_DIR`), refresh themselves; passwords never in chat —
re-login is via the owner's Secure Vault in a browser, capturing the OAuth
redirect code and exchanging it immediately (codes expire in ~a minute).
Known traps, all hit live 2026-12-19:
- PENNY: `correlation-id` must be a UUID (hex → Cloudflare 403); transport
  is curl (urllib dies on chunked responses). No web account exists; eBons
  are app-only, the OAuth redirect `https://www.penny.de/app/login` lands on
  a 404 with `?code=` in the URL — that is the capture point.
- Kaufland: app redirect `com.kaufland.kaufland://` is unfollowable, but
  any `https://account.kaufland.com/...` redirect_uri is accepted — use
  `https://account.kaufland.com/oauth/callback`, code lands in the URL.
  Token endpoint hangs without a browser User-Agent. Receipt API host
  `p.crm-dynamics.schwarz` intermittently hangs on TLS — retry before
  giving up. Payloads are JSON with base64 `receiptText`; no PDF endpoint.
Parse with `receipts/lib/parse.py penny|kaufland <file>` (sums verified to
the cent; `--note-cats` for owner item→category map), import each with
flow 1 (`-apply -replace` for re-splits), dedupe 0, flow 4, archive new
receipts as a zip to the private Drive folder. Report only if something
new imported or something failed; silent otherwise.

### 4. Rebuild + push the dashboard (after ANY ledger change)
```
SHA=$(sha256sum <ledger> | cut -d' ' -f1)
go run ./cmd/finance build -db <ledger> -manifest-sha $SHA -generation N+1 -purchases <private purchases.json> -out dist/read-model.json
go run ./cmd/finance verify -file dist/read-model.json
go run ./cmd/finance chunks -file dist/read-model.json -out dist/pushN -months-per-chunk 6
go run ./cmd/finance export -db <ledger> -out dist/export
```
The `-purchases` declaration lives beside the ledger (private); include its
computed `purchases[]`/`subscriptions[]` in one chunk's push args so the Installments card
stays fresh (a push without it keeps the stored section, stale).
Subscriptions billed through an app store/payment rail match at item level
(`brand` and/or `noteContains` on the split, ANDed with the store merchant);
an unidentified processor split is never guessed into a subscription total —
identify it from its receipt first, then set brand/note on the split.
Push each chunk via the Space `push_read_model` action
`{generation, manifestSha256, chunkIndex, chunkCount, monthsFileBase64:{$file: months-NNN.json}}`
where months-NNN.json is the `months` array extracted fresh from that
generation's chunk files (stale helper files silently push old data — bit
us 2026-12-13). Only changed months need pushing; history-changing edits
push all affected chunks. Verify `storedMonths` and generation.
Dashboard code changes are Space rebuilds (spec: `docs/space-build-request.md`);
data pushes never need a rebuild. The Space schema is strict — a new
read-model field is rejected until the Space is rebuilt to accept it.

## Data rules that are easy to get wrong

- Money is integer cents, negative = outflow. Discounts/refunds net against
  spending; they are never income. Income = positive rows in income-kind
  categories only.
- Categories nest arbitrarily deep (`category.parent_id` self-reference);
  rollups walk to the true root. Tree = what a thing is; trip/vacation
  context belongs in context/tags, not a forked subtree.
- Overview lists show one row per transaction; item detail lives behind
  the click. Donut shows ALL categories, no top-N + "Other".
- Uncategorised cleanup: goal zero, but never compromise quality — research
  each vendor, update all its rows only on reliable identification, report
  what was skipped and why.
- Match rows by txn id or date+counterparty, never by amount alone.
- Verify claims by an independent check, not the mechanism that produced
  them. Label live vs estimate vs unverified. Correct mistakes plainly.
- Approval before booking/buying/sending/pushing/sharing; parked decisions
  stay parked. No image/video generation unless explicitly asked (costly).

## Chart geometry guard

Income vs spending bar groups must centre on their month labels (owner bug
2026-12-23: groups rendered one month left, overlapping neighbours).
`node prototype/bars-geometry.test.js` asserts group centre == label centre,
no overlap, 6 groups / 6 labels on synthetic data; it runs in `make check`.
The Space chart must keep the same invariant — verify alignment in the
rendered Space (mobile + desktop) after any chart change.

## Push route

`gh` may not be logged in on the agent machine; pushes go through the
GitHub connector snapshot push (UTF-8 files only, no deletions/history),
each write approval-carded. Local commit SHAs then differ from GitHub SHAs —
verify divergence before pushing, content should match.
