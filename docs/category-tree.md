# Category tree — arbitrary depth (2026-12-17)

Owner requirement: categories nest as deep as life does —
`travel > food-drink > groceries > beer`, not category/subcategory.
The tree is elastic: grow and shrink branches freely.

## Alternatives considered

| Model | Verdict |
|---|---|
| Adjacency list (`category.parent_id` self-reference) + recursive CTE | **Chosen, already in place.** Insert/move/rename one row; depth unbounded; DuckDB recursive CTE computes root, full path and rollups. |
| Closure table (ancestor/descendant pairs) | Faster subtree queries at huge scale; extra table to maintain on every move. Unneeded at ~87 categories. |
| Materialised path (`travel/food/groceries` stored per row) | Fast prefix reads, but renaming/moving a branch rewrites every descendant; path can disagree with parent links. We derive the path instead of storing it. |
| Nested sets (left/right numbers) | Fast reads, painful writes; every insert renumbers. Wrong for a tree the owner edits. |
| Flat tags only | Loses rollup: beer must sum into groceries into food-drink. Tags stay as the orthogonal dimension (below). |

## How depth flows through the system

- Ledger: `category.parent_id` self-reference, no depth column, no limit.
  Current tree: 87 categories, deepest 3 (`food-drink>groceries>beer`).
- Pipeline SQL (`categories.sql`, `expenses.sql`, `income.sql`,
  `expenses_export.sql`): recursive CTE walks to the true root and builds
  the full root-first path; rollups sum children into parents at every level.
- Read model: `categories[].children[]` is recursive; `expenses[]` carry
  `categoryPath`/`categoryNames` arrays of any length. Validation checks
  children sum to parent at every level, however deep.
- Space: donut drilldown is a breadcrumb stack — tap down as many levels
  as exist, back steps up one. No level is special-cased.
- Excel export: `category` (root), `subcategory` (deepest node),
  `category_path` (full `a>b>c>d` path).

## Tree vs context — the vacation case

`travel > food-drink > groceries > beer` is allowed by the tree, but
duplicating the groceries subtree under every trip forks the taxonomy:
beer-on-vacation and beer-at-home stop summing together. The ledger
already has the orthogonal answer — `context`/`context_rule` and tags:
keep beer under `food-drink>groceries>beer`, tag the expense with the
trip context, and both questions answer cleanly ("all beer" and
"everything on the Mallorca trip"). Use tree depth for what a thing *is*,
context for *where/when* it happened. Owner can still nest under travel
when that is genuinely the meaning; nothing blocks it.
