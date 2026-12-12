# Muse capabilities, and how muse-finance uses them

Companion to `platform-restrictions.md`: that file is the walls, this
one is the toolbox. Every capability is mapped to a concrete use in
this project. Approval-gated capabilities are marked, because the
design must know where a human tap is required. Verified 2026-12-12.

## Analysis and reasoning

- Natural-language questions over canonical data: "how much did we
  spend on groceries in October versus last October", answered from
  the CSVs with the query shown, not from memory.
- Categorisation proposals for uncategorised expenses, replacing the
  DeepSeek enrichment, with owner confirmation before anything enters
  the permanent cache.
- Anomaly and pattern detection: duplicate charges, subscription
  price rises, forgotten subscriptions, unusual vendor or amount,
  spending drift against budget ratios, income irregularities.
- Forecasting and scenario work: projected month-end, annualised
  category spend, trip or project context totals, savings-rate
  trends. Estimates labelled as estimates.
- Cross-referencing life context the owner has shared, such as trips
  and calendar events, to explain spending spikes and to build trip
  or project contexts, only where the connection is obvious and
  relevant.
- Languages: English with the owner, German for German documents and
  contacts, Portuguese for family summaries. Bank descriptors,
  receipt text and official letters can be translated in place.

## Building and running code

- A real Linux machine with shell, Node 24, Python 3.12, git, sqlite
  and package installs into the workspace. DuckDB can be installed
  to inspect or export the existing ledger.
- Write, run and test the pipelines, schema registry validation,
  reconciliation checks, read-model generator and report scripts.
  Port relevant existing tests as synthetic golden-file tests.
- Parallel sub-agents for research, design review and independent
  checking, as used for this plan. A coordinator can fan out review
  work while the main conversation stays responsive.
- Custom skills: reusable, on-demand playbooks. This project already
  has one holding every decision, so future chats start from the
  recorded architecture instead of re-deriving it.
- Memory across chats for durable facts and preferences, and goal
  tracking for the project itself, so deadlines and open decisions
  surface without the owner holding them. Finance data itself never
  goes into memory.

## Intake: getting source files in

- Chat and WhatsApp one-to-one: the owner sends a bank export,
  receipt PDF, receipt photo or Amazon page, and Muse runs the
  pipeline, shows what will be imported, and commits a new canonical
  generation after confirmation. File size limits are unverified, so
  large archives move through Drive.
- Image and document understanding: receipt photos, screenshots and
  PDFs can be read for merchant, date, total and line items, then
  validated against the matching transaction amount before any split
  is written. Extraction can misread, so confirmation is mandatory.
- Voice notes: the owner can dictate context, corrections or
  categorisation decisions, and Muse can reply with voice notes.
- Gmail, connected: search and read mail for invoices, order
  confirmations, statements and subscription notices that explain a
  charge, and draft or send mail only with approval of the exact
  text. Useful for Amazon matching and for finding a missing receipt.
- Google Drive, connected: canonical generations, source-file
  archive, snapshots and backups, with the approval and privacy
  rules in `platform-restrictions.md`.
- Paired iPhone: reminders and calendar access. Reminders can carry
  import nudges and shared household lists; calendar context can
  explain or pre-tag trip and event spending. Adding to existing
  reminder lists works; creating new lists does not.

## The Space and other surfaces

- Fullstack Space: private dashboard over the JSON read model, with
  declared actions Muse invokes to push refreshed data after each
  import, plus a reports view and data-freshness indicator.
- Documents: generate PDF, spreadsheet, presentation or markdown
  reports, for example a monthly review pack or a year summary, as
  files the owner keeps. Spreadsheets are derived exports only,
  never canonical data.
- In-chat widgets and cards: compact charts, comparisons and
  one-tap choices in conversation, for example confirming a batch of
  categorisation proposals.
- Generated images and audio are available but have no finance use
  beyond report covers or a narrated monthly summary, if wanted.

## Automation and proactivity

- Scheduled jobs: monthly report generation, checksum verification
  of the current canonical generation, backup and restore drills,
  import reminders when a statement cycle is due, budget-drift
  checks. Anything needing approval waits for the owner.
- Event hooks: lightweight watchers that wake Muse when something
  changes, for example a new file landing in a Drive inbox folder.
- Proactive follow-through: surface expiring subscriptions, unusual
  charges, uncategorised backlogs and approaching deadlines when
  they matter, and stay silent when there is nothing to report.
- Goal and commitment tracking: parallel-run milestones, cutover
  criteria and review questions stay visible until closed.

## Connected services available

Connected and verified in use: GitHub, Google Drive, Gmail, Google
Calendar, WhatsApp one-to-one, paired iPhone, Facebook, Instagram,
Threads and Spotify. Of these, finance-relevant are GitHub for code,
Drive for canonical data, Gmail for invoices and confirmations,
Calendar for context, WhatsApp for intake, and the iPhone for
reminders. The rest are listed for completeness and should not be
wired into finance data flows.

A browser is available for public web research and for sites the
owner asks Muse to use, with sign-in through secure flows. The
design must not depend on scraping a bank or retailer; source files
come from the owner.

## Approval-gated, by design

- Every GitHub write, Drive upload, share, publish, email send,
  message to another person, purchase or booking needs the owner's
  approval of the exact item. Standing approval does not exist for
  these.
- Secrets never travel in chat. Credentials use secure entry, and
  Muse never sees their values.
- Sharing the finance Space with a named person is possible only as
  an explicit owner decision.

## Capability-to-feature map

| Project need | Capability used |
|---|---|
| Import a statement or receipt | WhatsApp or chat intake, pipeline on the machine, confirmation card |
| Categorise new expenses | Rules and cache first, Muse proposals, owner confirmation |
| Dashboard | Fullstack Space over pushed JSON read model |
| Monthly review | Scheduled job, analysis over canonical CSVs, report in chat, Space and optionally PDF |
| "Why was March expensive?" | Natural-language analysis with calendar and trip context |
| Subscription audit | Pattern detection over canonical data, Gmail confirmations |
| Backup integrity | Scheduled checksum verification and restore drills |
| Code and plan changes | GitHub pushes with approval, sub-agent review |
| Remember decisions | Custom skill, memory, goal tracking |
| Nudge to import | Scheduled check plus iPhone reminder or WhatsApp message |
