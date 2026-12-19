# receipts — PENNY + Kaufland digital receipt downloader

Downloads your own digital receipts into `data/` (git-ignored, never commit):
PDFs for PENNY, structured JSON for Kaufland (no PDF endpoint is known),
SQLite index, CSV export. Bash CLI (`receipts.sh`), Python stdlib helper for
OAuth2/PKCE + SQLite. macOS/Linux, no Docker.

## Install
Needs `python3` (3.9+). `curl`/`jq`/`sqlite3` optional. Nothing to install.

## Use
```sh
./receipts.sh sync                              # all providers, first run logs in
./receipts.sh sync --provider penny
./receipts.sh sync --from 2026-01-01 --to 2026-06-30
./receipts.sh sync --incremental
./receipts.sh list [--provider kaufland]
./receipts.sh status
./receipts.sh download --provider penny --id RECEIPT_ID
./receipts.sh export --format csv [--provider kaufland] [--out receipts.csv]
```
Data dir override: `RECEIPTS_DATA_DIR`. Layout: `data/receipts/<provider>/<yyyy>/<mm>/`,
`data/database/receipts.sqlite`, `data/credentials/` (tokens, mode 0600, no passwords stored).

## Research findings (2026-12-15)
- **PENNY DE** (ref: FaserF/ha-penny): Keycloak OIDC at `account.penny.de`,
  client `pennyandroid`, PKCE; login in browser, paste redirect URL/code.
  `api.penny.de/api/tenants/penny/customers/<reweId>/ebons` (paginated,
  `objectsPerPage`/`page`) and `.../ebons/<id>/pdf`. German accounts: yes,
  this is the German app API. eBon must be enabled in the app and the
  Vorteilscode scanned at the till; kept ~3 years.
- **Kaufland** (ref: shinzo13/kaufland-cli; andrecedik/receipt-radar parses
  app-exported PDFs only and never talks to Kaufland): cidaas OAuth2 PKCE at
  `account.kaufland.com`, mobile client; the `com.kaufland.kaufland://`
  redirect cannot be followed by a browser, so credentials are posted to the
  cidaas login route (password sent only there, never stored; OTP supported).
  Receipts: `p.crm-dynamics.schwarz/api/v2/customers/<sub>/transactions`
  (`start`/`limit`/`country`/`version=2`), structured JSON with positions,
  amounts in minor units. **No PDF endpoint is known** — the payload JSON is
  stored instead; do not claim PDF parity. Reference defaults to Poland
  (`country=PL`); this tool defaults `country=DE`. German-account
  compatibility follows the same API shape but was **not verified against a
  live DE account at build time** — first sync is the verification, and a
  failure is reported, never faked.
- Both are unofficial app-facing APIs; they can change without notice.
  Only receipts where the loyalty code/card was scanned exist.

## Reliability
Atomic downloads + SHA256, dedupe on `(provider, external_receipt_id)`,
corrupt/missing files re-downloaded, checkpoint only advances on a clean
full sync (backfills don't move it), one provider failing doesn't block the
other, HTTP timeouts + exponential backoff + Retry-After, lock file against
concurrent runs.

## Tests
`python3 -m unittest discover tests` — mocked providers, no real credentials.

## Parsing to finance.receipt JSON
`lib/parse.py penny <pdf>` / `lib/parse.py kaufland <json>` prints a
`finance.receipt` document (see docs/receipt-import.md); sums are verified
against the receipt total and it exits non-zero on mismatch. Optional
`--note-cats cats.json` maps owner item names to category slugs before
keyword rules. PENNY parsing needs `pdftotext` (poppler).
