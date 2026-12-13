-- Spending per top-level category per month, with the child breakdown the
-- donut drilldown renders. Definitions: docs/read-model.md.
--
-- One row per (month, parent, child): the parent is the rolled-up slice,
-- the child is where the money actually sat. An expense categorised
-- directly at the top level (or uncategorised) becomes a child row carrying
-- the parent slug/name, so children always sum to the parent. Positive
-- discount/refund rows in a spending category net against that category
-- instead of counting as income, so a category can net positive in a
-- refund-heavy month.
WITH spend AS (
    SELECT strftime(t.booked_on, '%Y-%m') AS month,
           coalesce(parent.slug, c.slug, 'uncategorized') AS slug,
           coalesce(parent.name, c.name, 'Uncategorized') AS name,
           coalesce(c.slug, 'uncategorized') AS "childSlug",
           coalesce(c.name, 'Uncategorized') AS "childName",
           e.amount_cents AS cents
    FROM expense e
    JOIN txn t ON t.id = e.txn_id
    LEFT JOIN category c ON c.id = e.category_id
    LEFT JOIN category parent ON parent.id = c.parent_id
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
