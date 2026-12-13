# Can a Muse Space build a report when it is opened?

**Short answer: no for code, yes for data.** A Space page cannot ask Muse to
recompile itself. What it can do is render *new data* on every load, from
the copy stored in its own database. So the report must be **data**, and the
page must be a **generic renderer**. Rebuilds are for code, layout and
action changes only, and they are agent-initiated and asynchronous.

Settled 2026-12-13 with the owner's Muse, after the prior research of
2026-12-12. Evidence and confidence are marked per claim; the parts still
unproven are listed at the end as spikes.

## The request path

```
browser → deployed Space (client code + its own records) ── renders
                    ▲
                    │ agent pushes JSON through a declared action
              Muse (agent, in the VM) ← pipeline, DuckDB, git
```

Muse is **not** in the request path of a Space. Nothing a page does can
reach back into the agent. That single fact decides the whole question:

| What | When it is produced | Can a page load change it? |
|---|---|---|
| Page code, layout, chart types | at build by Muse | **No.** A rebuild is a separate, agent-initiated task |
| Actions (the data API) | at build, fixed | **No.** An action exists only if it was specified at build |
| Stored records | anytime, by an action push | **Yes.** Read at load; pages render the new data |
| Derived figures (totals, shares) | at page load, in the browser | **Yes.** Client-side computation over pushed data is real |

## Confirmed by the owner's Muse (2026-12-13)

1. **No custom server-side code in a Space.** No Express-style routes, no
   server functions we author, no native modules, no long-running process.
   A fullstack Space is client-side code + a built-in database + actions
   declared at build time + scheduled refresh triggers. Actions are
   server-side in effect but builder-defined and agent-invoked — not an
   HTTP API our own frontend can call.
2. **Data push without a rebuild works** and is the mechanism the design
   rests on. The push action must exist from build time; it takes JSON
   (chunked, with generation id and checksums); pages then render the new
   data. Payload limits are undocumented, so pushes are chunked and
   idempotent. An action can also take a file as base64 via a local file
   reference.
3. **Stored data survives a rebuild.** Stored records persist across
   restarts and updates; an edit rebuilds code and layout only. The two
   exceptions: changing a Space's kind (static ↔ fullstack) creates a new
   Space and loses data, and deleting a Space is permanent.
4. **We do not ship a file bundle.** The builder decides the stack. We
   specify the request functionally — views, interactions, data shapes,
   the push action, graphic contracts — and the builder implements it.
   Plain HTML/JS with no framework can be *asked for*, not contracted.
   There is no reliable static file hosting inside a fullstack Space, so
   `read-model.json` does not sit beside the app; it travels through an
   action into the database.

Implication 4 is the one that breaks the old draft: `space/` is not a
deployment unit. What ships is the **build request** plus the **data
contract**.

## The alternatives, ranked

### 1. Generic renderer + data — recommended

One Space page that renders whatever the read model says: the months it
contains, the categories it contains. A new report or a new month is a
**data push**, not a rebuild. Derived figures are computed in the browser
from compact rows, which the owner's Muse confirmed is real ("compiling in
the browser from a detail chunk").

Cost: the renderer must be genuinely generic, and the data contract must
carry everything the views need. That contract is `docs/read-model.md`.

### 2. One page per report, precompiled

Each report is code built at deploy time. Simple, and exactly what the
owner first described. Cost: every new report needs a rebuild, and the
Space is stale until the rebuild lands. Works only if report schemas are
stable. Kept as a fallback for one-off, hand-crafted views.

### 3. Reports in chat, not in the Space

Muse answers a question and produces a document or an in-chat card. Zero
Space work, zero rebuild. Cost: it is not a dashboard, it is not there
when you open the Space, and it cannot be browsed by month. Good for
ad-hoc analysis; not a replacement for the health view.

### 4. Static Space with embedded data

Fixed at build, publishable at a public link. **Rejected outright**:
finance data must never sit in something that can be published.

### 5. External backend (a server on the Mac or the VM)

The Space cannot reach a backend on the owner's machine, and there is no
inbound address for the VM. **Rejected** — not a capability.

### 6. The Space fetches JSON from Drive/GitHub at load

Network egress from a Space is blocked or at least reviewable: the
publish check names "sending data to an external service" and tells the
builder to use the internal database instead. **Rejected** — and it would
put Drive credentials in the Space, the exact surface we are avoiding.

## What this means for the build

- **Reports are data, not pages.** The unit of change is a push.
- **The read model is small and monthly.** Months carry their category
  totals, so the browser can compute any window without another round
  trip. v1 is under 2,000 rows even for ten years of history.
- **Chunk by month, idempotent per month.** Replace-one-month, stamped
  with generation and checksum, so a retried push is safe.
- **Ship a freshness footer.** Generation, generatedAt and schema version
  are rendered, so a page that is showing yesterday's push says so.
- **Request the stack functionally.** "Donut chart, month selector, four
  KPI tiles" — not "React + ECharts".
- **Only code changes need Muse.** A new chart type, a new view, a fixed
  bug: ask Muse to update the Space, data survives. A new month of data:
  push, no Muse involved.

## Unverified — the spikes, in order

1. **Push payload limit and storage quota.** Push a realistic synthetic
   read model (ten years, every category, every month) and measure. The
   owner's Muse offered a throwaway fullstack Space for exactly this.
2. **What the builder actually produces.** Build one small Space from the
   request in `docs/space-build-request.md` and inspect: does it honour
   plain JS, does it render the action data, how does it handle an empty
   month.
3. **Action semantics.** Does replace-one-month behave as an upsert? Is
   the call transactional? What does it return on a replayed chunk?
4. **Scheduled refresh.** Whether a cron can call an internal action, or
   only trigger a rebuild. Do not depend on it for v1.
5. **Quota for the number of actions/records.** Keep the number of
   actions at one push action plus one read.

None of these blocks starting: the contract and the pipeline are the same
either way. They block moving real history.

## Decision

Adopt alternative 1. The Space is a generic renderer over the monthly read
model, pushed through one declared action. The repository ships the build
request, the data contract, the pipeline that produces the JSON, and a
local prototype that proves the contract and the UI before the builder
touches it. The `space/` directory is the prototype, not a deployable
bundle.
