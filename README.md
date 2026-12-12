# muse-finance

A personal finance system built around pipelines, canonical CSV data in
Google Drive, a JSON read model rendered in a private Muse Space, and
Muse as the analysis and reporting layer.

This repository holds **code and plans only**. It is public. No finance
data, bank exports, receipt files, database files, generated JSON or
secrets ever belong here. See `.gitignore`.

## Status

Planning. The plan in `PLAN.md` is written for review by the owner and
his implementation AI before any code is written.

## Documents

- `PLAN.md` — the plan: decisions, architecture, phases, acceptance criteria.
- `docs/current-app-brief.md` — the existing local app as it is today,
  the source of the data model, invariants and parsers.
- `docs/architecture.md` — the pipeline architecture in detail.
- `docs/data-contracts.md` — canonical CSV rules, JSON read model and
  manifest contracts.
- `docs/space.md` — what a Muse Space can and cannot do, verified
  versus unverified, and the rendering scope.
- `docs/migration-validation.md` — migration from DuckDB and the checks
  that must pass before cutover.
- `docs/review-questions.md` — open questions for the reviewer.
- `docs/platform-restrictions.md` — Muse's machine power and every
  platform restriction the implementation must design around.
- `docs/capabilities.md` — everything Muse can do, mapped to how
  this project uses it.
