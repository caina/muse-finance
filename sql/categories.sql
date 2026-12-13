-- Spending per top-level category per month, with the child breakdown the
-- donut drilldown renders. Definitions: docs/read-model.md.
--
-- The category tree is deeper than two levels in places (food-drink >
-- groceries > sweets), so a recursive walk maps every category to its
-- root (the ancestor with no parent) and its level-1 child (the ancestor
-- directly under the root, or the root itself). One row per
-- (month, root, level-1 child): deeper levels aggregate into their
-- level-1 ancestor, so groceries is a child of food-drink, never its own
-- slice. An expense categorised directly at the root (or uncategorised)
-- becomes a child row carrying the root slug/name, so children always
-- sum to the parent. Positive discount/refund rows in a spending
-- category net against that category instead of counting as income, so a
-- category can net positive in a refund-heavy month.
WITH RECURSIVE tree AS (
    SELECT id,
           slug AS root_slug,
           name AS root_name,
           slug AS child_slug,
           name AS child_name,
           0 AS depth
    FROM category
    WHERE parent_id IS NULL
    UNION ALL
    SELECT c.id,
           t.root_slug,
           t.root_name,
           CASE WHEN t.depth = 0 THEN c.slug ELSE t.child_slug END,
           CASE WHEN t.depth = 0 THEN c.name ELSE t.child_name END,
           t.depth + 1
    FROM category c
    JOIN tree t ON c.parent_id = t.id
),
spend AS (
    SELECT strftime(t.booked_on, '%Y-%m') AS month,
           coalesce(tree.root_slug, 'uncategorized') AS slug,
           coalesce(tree.root_name, 'Uncategorized') AS name,
           coalesce(tree.child_slug, 'uncategorized') AS "childSlug",
           coalesce(tree.child_name, 'Uncategorized') AS "childName",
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
       "childSlug",
       "childName",
       CAST(sum(cents) AS BIGINT) AS "cents"
FROM spend
GROUP BY month, slug, name, "childSlug", "childName"
ORDER BY month, slug, "cents";
