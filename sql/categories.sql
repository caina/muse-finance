-- Spending per category path per month, for the recursive donut drilldown.
-- Definitions: docs/read-model.md.
--
-- The category tree is deeper than two levels in places (food-drink >
-- groceries > beer), and the drilldown walks all of it, so a recursive
-- walk records every category's full path from its root. One row per
-- (month, path): the category the money sat in, with its direct total.
-- Assemble rolls each node up into its ancestors and applies the
-- self-child rule at every level, so children sum to the parent
-- everywhere. Uncategorised spending is its own root. Positive
-- discount/refund rows in a spending category net against that category
-- instead of counting as income, so a category can net positive in a
-- refund-heavy month.
WITH RECURSIVE tree AS (
    SELECT id,
           slug AS root_slug,
           name AS root_name,
           slug AS path_slugs,
           name AS path_names
    FROM category
    WHERE parent_id IS NULL
    UNION ALL
    SELECT c.id,
           t.root_slug,
           t.root_name,
           t.path_slugs || chr(31) || c.slug,
           t.path_names || chr(31) || c.name
    FROM category c
    JOIN tree t ON c.parent_id = t.id
),
spend AS (
    SELECT strftime(t.booked_on, '%Y-%m') AS month,
           coalesce(tree.root_slug, 'uncategorized') AS slug,
           coalesce(tree.root_name, 'Uncategorized') AS name,
           coalesce(tree.path_slugs, 'uncategorized') AS "pathSlugs",
           coalesce(tree.path_names, 'Uncategorized') AS "pathNames",
           e.amount_cents AS cents
    FROM expense e
    JOIN txn t ON t.id = e.txn_id
    LEFT JOIN category c ON c.id = e.category_id
    LEFT JOIN tree ON tree.id = c.id
    WHERE coalesce(c.kind, '') <> 'transfer'
      AND NOT (coalesce(c.kind, '') = 'income' AND e.amount_cents > 0)
)
SELECT month,
       slug,
       name,
       "pathSlugs",
       "pathNames",
       CAST(sum(cents) AS BIGINT) AS "cents"
FROM spend
GROUP BY month, slug, name, "pathSlugs", "pathNames"
ORDER BY month, slug, "pathSlugs";
