-- The month's income origin list, drawn under the Income total. One row per
-- inflow split in an income-kind category, so the lines sum to inCents and the
-- owner can see who the money came from. Category is the root slug, found
-- by recursive walk: the tree is deeper than two levels in places, so one
-- parent hop is not enough to reach the top.
WITH RECURSIVE tree AS (
    SELECT id, slug AS root_slug, 0 AS depth
    FROM category
    WHERE parent_id IS NULL
    UNION ALL
    SELECT c.id, t.root_slug, t.depth + 1
    FROM category c
    JOIN tree t ON c.parent_id = t.id
)
SELECT strftime(t.booked_on, '%Y-%m') AS month,
       strftime(t.booked_on, '%Y-%m-%d') AS date,
       coalesce(m.canonical_name, m.name, t.raw_counterparty, t.raw_description) AS source,
       coalesce(tree.root_slug, 'uncategorized') AS category,
       e.amount_cents AS "amountCents"
FROM expense e
JOIN txn t ON t.id = e.txn_id
LEFT JOIN category c ON c.id = e.category_id
LEFT JOIN tree ON tree.id = c.id
LEFT JOIN merchant m ON m.id = e.merchant_id
WHERE coalesce(c.kind, '') = 'income'
  AND e.amount_cents > 0
ORDER BY t.booked_on, e.amount_cents DESC;
