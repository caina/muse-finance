-- The month's expense list, drawn beside the donut. One row per split, so a
-- receipt that was split three ways is three lines. Discount/refund lines
-- are positive and net against spending; the list sums to outCents.
-- Category is the root slug: the tree is deeper than two levels in places
-- (food-drink > groceries > sweets), so a recursive walk finds the
-- ancestor with no parent instead of assuming one parent hop.
WITH RECURSIVE tree AS (
    SELECT id, slug AS root_slug, slug AS path, name AS names, 0 AS depth
    FROM category
    WHERE parent_id IS NULL
    UNION ALL
    SELECT c.id, t.root_slug, t.path || chr(31) || c.slug, t.names || chr(31) || c.name, t.depth + 1
    FROM category c
    JOIN tree t ON c.parent_id = t.id
)
SELECT strftime(t.booked_on, '%Y-%m') AS month,
       CAST(t.id AS VARCHAR) AS "txnId",
       strftime(t.booked_on, '%Y-%m-%d') AS date,
       coalesce(m.canonical_name, m.name, t.raw_counterparty, t.raw_description) AS merchant,
       coalesce(tree.root_slug, 'uncategorized') AS category,
       coalesce(tree.path, 'uncategorized') AS "categoryPath",
       coalesce(tree.names, 'Uncategorized') AS "categoryNames",
       e.note AS note,
       CAST(e.quantity AS VARCHAR) AS quantity,
       e.unit AS unit,
       CAST(round(e.unit_price * 100) AS BIGINT) AS "unitPriceCents",
       e.origin AS origin,
       e.brand AS brand,
       e.amount_cents AS "amountCents"
FROM expense e
JOIN txn t ON t.id = e.txn_id
LEFT JOIN category c ON c.id = e.category_id
LEFT JOIN tree ON tree.id = c.id
LEFT JOIN merchant m ON m.id = e.merchant_id
WHERE coalesce(c.kind, '') <> 'transfer'
      AND NOT (coalesce(c.kind, '') = 'income' AND e.amount_cents > 0)
ORDER BY t.booked_on, e.amount_cents;
