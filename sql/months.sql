-- Monthly money in, money out and net. Definitions: docs/read-model.md.
--
-- Transfers are excluded, so moving money between the owner's own accounts is
-- never income or spending. Income is positive rows in income-kind
-- categories only; a positive row in a spending category is a discount or
-- refund and nets against that month's spending, never income. An uncategorised expense still counts as spending:
-- coalesce stops `c.kind <> 'transfer'` from being NULL and silently dropping
-- the row.
WITH non_transfer AS (
    SELECT strftime(t.booked_on, '%Y-%m') AS month,
           e.amount_cents AS cents,
           coalesce(c.kind, '') AS kind
    FROM expense e
    JOIN txn t ON t.id = e.txn_id
    LEFT JOIN category c ON c.id = e.category_id
    WHERE coalesce(c.kind, '') <> 'transfer'
)
SELECT month,
       CAST(sum(CASE WHEN cents > 0 AND kind = 'income' THEN cents ELSE 0 END) AS BIGINT) AS "inCents",
       CAST(sum(CASE WHEN kind = 'income' AND cents > 0 THEN 0 ELSE cents END) AS BIGINT) AS "outCents",
       CAST(sum(cents) AS BIGINT) AS "netCents"
FROM non_transfer
GROUP BY month
ORDER BY month;
