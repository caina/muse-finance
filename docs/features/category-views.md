# Category views — one home in the tree, many questions across it

Status: proposal, 2026-12-23. Not built. Owner flagged the semantics
as wrong ("something is wrong") and asked for the rule to be written
down for review before any implementation. Synthetic examples only.

## Problem

The category tree is single-parent: every category has exactly one
`category.parent_id`, and rollups walk that chain to the root. That
makes the donut safe — every cent counted once, children sum to the
parent — but it forces one "home" per category, and real questions
cross homes.

Concrete case (synthetic): pet insurance. By owner choice it lives at
**Pets › Insurance**, because that is where it belongs when asking
"what does the dog cost?". But then the Insurance view — root
Insurance plus its children (life, car, legal) — silently misses it,
because Pets › Insurance is not in that subtree. The owner intuition:
a category named Insurance, anywhere in the tree, should count when
asking "what do all our insurances cost?".

Both questions are legitimate. The tree can only answer one of them.
Same shape recurs elsewhere: car total cost (insurance + fuel +
maintenance + loan live in different subtrees), kid costs (school,
clothes, activities), house costs. **Something is wrong with view
semantics, not with the data**: categorisation is being asked to do
two jobs — partition spending once, and answer cross-cutting
questions — and it can only do the first.

## What we already have

- **Single-parent tree with recursive rollup.** Any depth, children
  sum exactly to parent, donut drilldown with breadcrumb. This is
  load-bearing: totals, MoM badges, avg spending all assume a
  partition. It must not break.
- **Tags in the schema.** `tag` / `expense_tag` tables exist;
  cross-cutting labels are representable today, but no view reads
  them and no import rule assigns them systematically.
- **Contexts.** `context` / `context_rule` exist for grouping
  transactions by situation (e.g. a trip) without touching
  categories.
- **Subject pages.** Merchant/brand/category pages aggregate one
  subject across periods — proof the read model can carry
  non-tree aggregations.
- **Owner categorisation cache.** Merchant → category rules are
  permanent and owner-controlled; any view mechanism needs the same
  property (owner-defined, never model-guessed).

## Options

### 1. Tags as the cross-cutting layer

Tag every insurance expense `insurance` wherever its category lives;
an Insurance view sums the tag.

- Pros: schema exists; no tree change; donut untouched; a row can
  carry several tags (pet insurance = `insurance` + `dog`).
- Cons: tagging is per-expense discipline — every import path
  (bank, receipt, provisional) must assign tags or the view silently
  undercounts, which is exactly the current bug in a new costume.
  Needs cache-style rules (merchant/category → tag) to be reliable.

### 2. Subject-page aggregation by name/slug pattern

The Insurance page additionally pulls any category whose name/slug
matches `*insurance*` anywhere in the tree.

- Pros: zero data entry; matches owner intuition literally; fixes
  the concrete case immediately.
- Cons: magic. Renaming a category changes totals; "Insurance"
  under Pets and root Insurance are different concepts sharing a
  word; car-total-cost has no shared word to match. Fragile as a
  general rule, fine as a one-off patch — and one-off patches are
  how view semantics got muddled.

### 3. Multi-parent categories (graph instead of tree)

Pets › Insurance also has parent Insurance; rollups follow all
parents.

- Pros: models reality directly; one mechanism for every
  cross-cutting question.
- Cons: breaks the partition. Donut slices double-count, children
  no longer sum to parents, MoM/avg maths needs a counting rule per
  surface, cycles must be prevented. Biggest change, highest risk,
  for a problem that is about *views*, not about where money belongs.

### 4. View definitions as saved category sets (virtual views)

A view is an explicit, owner-defined set of categories (subtrees
included), stored beside the ledger like the long-term purchases
declaration: e.g. `insurance = [insurance/*, pets/insurance]`,
`car = [transport/fuel, insurance/car-insurance, car/loan, ...]`.
The read model computes each view's total per month; the Space
renders views next to category pages.

- Pros: explicit, auditable, owner-controlled; donut stays a pure
  tree partition; a category can appear in many views; new question
  = new declaration line, no schema migration; overlap *between*
  views is fine because views are answers, not a partition.
- Cons: new read-model section + UI surface; owner must maintain
  the sets when categories change (mitigate: validation warns on
  unknown slug, and a category rename updates declarations or
  fails the build loudly).

## Proposed rule

> **Categories say where money belongs — exactly one home, tree-only,
> donut-safe. Views say what question is being asked — explicit sets
> of categories across the tree, defined by the owner, never
> double-counting within one view.**

Corollaries:

- Never move a category to satisfy a view. Pet insurance stays
  Pets › Insurance; the insurance *view* includes it.
- A view total is not a partition slice: views may overlap each
  other, and view totals must never be summed together or shown in
  the donut.
- Within one view, a category subtree is counted once even if
  listed twice or via two paths (dedupe by category id at build).
- View membership is declared, not inferred from names. Name
  matching (option 2) may *suggest* additions when a category is
  created, but the declaration is the truth.
- Tags remain for per-transaction situations (trip, project) via
  contexts/tags; views are for standing questions. If a question
  needs rows, not categories, it is a tag/context, not a view.

Option 4 is the recommendation; option 1 is the fallback if view
declarations feel like overhead. Option 3 is rejected. Option 2 is
rejected as a rule, kept only as a suggestion heuristic.

## Acceptance sketch

- Declaration file beside the ledger (private, like purchases):
  view id, name, category slugs. Build validates slugs exist,
  dedupes overlapping subtrees, fails loudly on unknown slug.
- Read model gains `views[]`: per month total + per-category
  breakdown lines summing to the total (same validation style as
  income lines).
- Space: view page mirrors category page (total, MoM, transactions
  behind click, breakdown by contributing category with its tree
  path shown, e.g. "Pets › Insurance").
- Synthetic test: Pets › Insurance counted in insurance view and in
  Pets donut slice, once each; overlapping view definitions do not
  double-count within a view; donut totals unchanged.
- Frames first in Design Viewer before Space implementation
  (UI change, owner workflow).

## Open questions for the owner

- View declarations in a private file (like purchases), or editable
  in the Space?
- Which standing views first: insurance, car total, kid, house?
- Should a view show in the monthly summary / legend, or only as
  its own page?
- When a new category is created, should the build warn "not in any
  view" or stay silent?
- Does the tag layer still earn its keep, or do views + contexts
  cover everything?

## Next step

Owner reviews the rule and options; on approval, frames for the
view page, then declaration format + pipeline, then Space.
