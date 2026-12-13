-- The month's expense list, drawn beside the donut. One row per split, so a
-- receipt that was split three ways is three lines. Discount/refund lines
-- are positive and net against spending; the list sums to outCents.
SELECT strftime(t.booked_on, '%Y-%m') AS month,
       strftime(t.booked_on, '%Y-%m-%d') AS date,
       coalesce(m.canonical_name, m.name, t.raw_counterparty, t.raw_description) AS merchant,
       coalesce(parent.slug, c.slug, 'uncategorized') AS category,
       e.amount_cents AS "amountCents"
FROM expense e
JOIN txn t ON t.id = e.txn_id
LEFT JOIN category c ON c.id = e.category_id
LEFT JOIN category parent ON parent.id = c.parent_id
LEFT JOIN merchant m ON m.id = e.merchant_id
WHERE coalesce(c.kind, '') <> 'transfer'
      AND NOT (coalesce(c.kind, '') = 'income' AND e.amount_cents > 0)
ORDER BY t.booked_on, e.amount_cents;
