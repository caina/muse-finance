<!-- Provenance: pasted by the owner in chat on 2026-12-12 21:12 CET, verbatim below.
     This is the authoritative description of the existing app. It supersedes all
     earlier notes describing the app as Go/Tailwind/vanilla JS. -->

# Money App — port brief (muse.ai)

> [!note] Purpose
> Describe the app as it is today, so a platform can say if it would run there.
> Source of truth: `money_app/` in this repo. Spec: [[Money app]].

## What it is

A single-user personal finance ledger. It imports bank exports (Volksbank CSV, N26 CSV/JSON), itemised receipt PDFs (Penny, Kaufland) and saved Amazon order pages. It resolves every charge into a two-level category and aggregates the ledger in SQL. Runs on one machine, on loopback, with no login.

## Stack

| Layer | Choice |
|---|---|
| API | Node 22+, Express 5, TypeScript 5.9 |
| Database | **DuckDB 1.5.5** through `@duckdb/node-api` (native module), embedded in the server process |
| Frontend | React 19, React Router 7, TanStack Query 5, shadcn/ui (vendored Radix), Tailwind 4, ECharts 6, Vite 8 |
| Parsing | `csv-parse` (bank files), `pdfjs-dist` (receipt PDFs), hand-written HTML reader (Amazon page) |
| Enrichment | DeepSeek chat API, optional, key in env only (`MONEY_APP_AI_API_KEY`) |
| Tests | Vitest, 92 files / 931 cases, a real in-memory DuckDB per test |
| Size | ~35k lines server, ~17k lines web |

## How it runs

- One Node process. It serves `/api/*` and the built SPA on `127.0.0.1:4321`.
- Development runs two processes: Express on 4321, Vite on 5173 with a proxy.
- The ledger is a file: `var/money.duckdb` (26 MB). The server holds it open.
- **DuckDB is single-writer.** A second process cannot open the file, not even to read. The CLI detects the running server and uses HTTP instead.
- No authentication. Binding to a public interface would publish the ledger.

```
web feature → lib/api → route (facade) → service → repository → DuckDB
```

All SQL sits in `server/src/repositories/`. Services return DTOs. Routes only translate and never decide. A CLI (`money import | categorise | dedupe | reset | query | version`) is a second client that calls the same services.

## Data model

Twelve tables, four invariants.

| Table | Holds |
|---|---|
| `account` | bank, cash or card account |
| `statement` | one imported file, unique on file hash |
| `txn` | the raw bank row. **Immutable** |
| `expense` | one categorised amount per line, split by receipts |
| `category` | fixed two-level seed taxonomy, parent/slug |
| `tag`, `expense_tag` | free tags on a split |
| `context`, `context_rule` | trip or project overlay with include/exclude |
| `merchant`, `product` | vendor and unit-priced product |
| `categorization_cache` | one answer per normalised description |
| `money_source`, `money_source_part` | cash, pocket money, funded sources |
| `txn_flag` | review flag |
| `duplicate_removal` | audit of removed duplicates |
| `amazon_purchase`, `amazon_purchase_item`, `amazon_match` | order and its link to a charge |
| `budget_ratio` | ratio budget lines |

| Invariant | Rule |
|---|---|
| Money | integer cents (`BIGINT`), negative = outflow. Never a float euro |
| Immutability | nothing updates `txn`. Enrichment goes on `expense` or the cache |
| Splits | `SUM(expense.amount_cents) = txn.amount_cents` once fully split |
| Owner wins | a `categorization_cache` row with `source = 'user'` is permanent; AI fills nulls only |

Migrations are numbered SQL files, 0001–0017, applied at boot.

## Features that exist

- **Import**: bank files from `inbox/` or an upload (raw bytes, 20 MB cap), then categorise. Duplicates are rejected on a dedup key plus an occurrence counter, so two identical coffees on one day both survive.
- **Categories**: fixed seed, CRUD for owner-added ones, merge, delete, icons.
- **Categorisation chain**: owner's cache → the bank's own label rule → item rules → the model → `uncategorized`. On a real ledger 308 of 405 expenses resolve with no model call.
- **Receipts**: PDF text extraction, then line-level splits with quantity and unit price.
- **Amazon**: a saved order-history page becomes purchases, items and matches. Matching uses the order total, the card descriptor and a 7-day dispatch window. A matched charge is titled by what it bought.
- **Dashboard**: KPIs, period selector, category chart and drilldown, income chart, sparkline, transaction sidebar. Every figure is a SQL aggregate on the server.
- **Other pages**: spending by vendor and by category, review queue, budget, money sources, pocket money, diagnostics.

## HTTP surface

16 route groups under `/api`: health, dashboard, budget, spending, transactions, import, categorisation, categories, accounts, receipts, pocket-money, money-sources, dedupe, amazon, reset, review. Six web routes: `/`, `/categories`, `/import`, `/review`, `/diagnostics`, `/spending/:kind/:key`.

## What the port hinges on

These are the parts a hosted platform must provide. Everything else is ordinary web work.

| Need | Why it is hard to move |
|---|---|
| **Native DuckDB** | There is no pure-JS DuckDB. The driver is a compiled native module, and the database lives inside the server process. No wire protocol, no connection string, no managed offering in most app hosts |
| **A writable filesystem** | The ledger file, `data/`, `inbox/`, logs and the WAL checkpoint before every commit. Serverless runtimes hand you no durable disk |
| **Single long-running process** | The server holds the writer lock for its whole life. Cold starts, multiple replicas and concurrent instances break it |
| **File uploads as raw bytes** | 20 MB octet-stream body per import. Watch platform body limits |
| **Embedded PDF engine** | `pdfjs-dist` runs in Node, not in a browser sandbox |
| **Outbound calls to the model** | DeepSeek API from the server. Optional: without a key the app still runs, rows stay `Uncategorized` |
| **Background work** | Categorisation runs inline after import, not as a queued job |
| **Git-versioned data** | The `.duckdb` file is committed on purpose. That decision does not travel to a hosted platform |

## Verdict

Three shapes, cheapest first.

| Option | Change | Works if |
|---|---|---|
| Keep DuckDB, host the process | Package the Node server as a container or VM. Point the UI at it | The platform runs a long-lived container with a disk. No rewrite |
| Swap the store | Replace the repository layer with Postgres or SQLite-on-hosted-disk. 17 repositories, all SQL, so the blast radius is real but bounded | The platform offers a managed database and forbids native modules |
| Rebuild as an artefact | Dashboard read-only over an imported snapshot | A single-page tool suffices. Loses import, receipts, Amazon and the CLI |

The app is not a static page. It is a stateful server around a native embedded database.

## Questions to send with this brief

1. Does the runtime allow a long-running Node server, or only functions?
2. Is a persistent writable disk available, and what size?
3. Is the DuckDB native module installable? If not, what database is offered?
4. What is the request body limit, and does it accept `application/octet-stream`?
5. Can outbound HTTPS to `api.deepseek.com` be allowlisted?
6. Where do uploaded bank files and the ledger live, and who can read them?
7. Does the platform add authentication, or must the app bring it?
