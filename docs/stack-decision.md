# Stack decision: Node → Go

The old app is Node + Express + TypeScript with DuckDB through a native
module, and a React frontend: roughly 52k lines. The new system is a
pipeline that reads source files, aggregates in SQL, and emits a small JSON
document. The frontend is built by Muse, not shipped by us.

That rewrite is not a port; most of the old code is for screens that no
longer exist. The question is only what runs the pipeline.

## What each layer becomes

| Layer | Old | New | Why |
|---|---|---|---|
| HTTP API | Express, 16 route groups | none | The Space has no custom server code and cannot call one |
| Repository / services | 17 repositories, TS | SQL files + one Go CLI | Aggregation was always SQL; the TS layer only wrapped it |
| Database | DuckDB native in-process | DuckDB CLI, file on disk | The pipeline is a batch job, not a server holding a writer lock |
| Frontend | React 19 + Vite + ECharts, 17k lines | builder-owned Space | We cannot ship the stack; we specify behaviour |
| Jobs | inline in the server | `finance build` then push | A replaced VM must not need a live process |
| Tests | Vitest, 931 cases | Go tests + synthetic fixtures | Only parser and invariant logic survives |

## Go vs Node vs Python for the pipeline

| | Go | Node/TS | Python |
|---|---|---|---|
| Runs on the Muse VM | yes, 1.27 installed | yes | yes |
| Install cost after a VM replacement | one static binary | npm install, lockfile drift | none, preinstalled |
| Startup for a batch job | instant | ~200 ms + module load | fast |
| DuckDB access | shell out to the CLI | native module, cgo | `duckdb` wheel |
| Code the owner must review | small | small | small |
| Binary the owner can run anywhere | yes | no | no |

The tie-breaker is not language taste; it is **what the DuckDB access looks
like**. The old app needs a native module because it serves queries from a
live process. The new pipeline does not: it reads a file, runs SQL, writes
JSON, exits.

So the pipeline shells out to the `duckdb` CLI:

- no cgo, no native module, no per-platform wheel, no build step;
- the SQL stays in `sql/*.sql` where it can be reviewed and diffed;
- a toolchain failure is a missing binary with a clear error, not a
  segfault inside a Node process;
- `duckdb` is one file the setup script downloads, pinned to a version.

Go is then a thin, testable orchestrator: read SQL, run it, assemble,
validate, write, hash. That is the code that earns a binary.

**Decision: Go + DuckDB CLI + `.sql` files. No ORM, no driver, no cgo.**

## The frontend

We do not choose it. The builder does (`docs/muse-feasibility.md`). What we
write is:

- `docs/space-build-request.md`, the functional spec;
- `prototype/`, a plain HTML/CSS/JS renderer — no bundler, no dependencies,
  no CDN — used to prove the read model and the UX locally before Muse
  builds anything.

The prototype is a reference, not the deliverable. If the builder returns
something different, the acceptance criteria in the build request decide
whether it is right.

## Dependencies

One, deliberately: `github.com/xuri/excelize/v2`, for writing the Drive
workbook. An XLSX is a zip of XML nobody should hand-roll for a file the owner
opens in Sheets, and the library is the standard one. It is pinned to the
v2.10 line because v2.11 requires a newer Go than the toolchain we test with.

Everything else is the standard library plus the `duckdb` CLI.

## What we deliberately do not build

- A server that hosts the app.
- A component library, a router, a state manager, a chart library.
- A category CRUD screen, an import UI, a receipt editor, an Amazon matcher.
- A migration of 931 tests; only parser, dedupe and invariant cases get
  synthetic golden files.

## Risks

- **DuckDB version drift.** The CLI's CSV reader and date functions are what
  the SQL depends on. Pin one version in `scripts/setup.sh` and assert it in
  `finance build`.
- **SQL in strings vs files.** Keep every report in `sql/`; a query in a Go
  string is a review failure.
- **The VM is replaced.** Nothing may depend on an installed tool surviving:
  `scripts/setup.sh` reinstalls the Go toolchain and DuckDB into the
  workspace, and the binary is rebuilt from source.
- **Two definitions of a figure.** The contract in `docs/read-model.md` and
  the SQL must not drift. `finance verify` enforces the arithmetic between
  them; a change to one is a change to both.
