-- Spending per top-level category per month. Definitions: docs/read-model.md.
--
-- Rolled up to the parent: the donut shows one slice per main category, never
-- one per child. An expense with no category lands in `uncategorized` so the
-- slices always sum to the month's outCents.
WITH spend AS (
    SELECT strftime(t.booked_on, '%Y-%m') AS month,
           coalesce(parent.slug, c.slug, 'uncategorized') AS slug,
           coalesce(parent.name, c.name, 'Uncategorized') AS name,
           e.amount_cents AS cents
    FROM expense e
    JOIN txn t ON t.id = e.txn_id
    LEFT JOIN category c ON c.id = e.category_id
    LEFT JOIN category parent ON parent.id = c.parent_id
    WHERE coalesce(c.kind, '') <> 'transfer'
      AND e.amount_cents < 0
)
SELECT month,
       slug,
       name,
       CAST(sum(cents) AS BIGINT) AS "cents"
FROM spend
GROUP BY month, slug, name
ORDER BY month, "cents";
