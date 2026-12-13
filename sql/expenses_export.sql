-- The readable expense export: one row per expense split, ready for a
-- spreadsheet. Not canonical data; the canonical tables are exported
-- separately. Columns are documented in docs/data-contracts.md.
--
-- Transfers are excluded, because this is a spending export. The split is
-- already rolled up to its top-level category, and the child stays visible in
-- `subcategory`, so the two-level taxonomy survives a spreadsheet.
SELECT strftime(t.booked_on, '%Y-%m-%d') AS date,
       strftime(t.booked_on, '%Y-%m') AS month,
       a.name AS account,
       s.source AS origin,
       coalesce(m.canonical_name, m.name, t.raw_counterparty, '') AS merchant,
       t.raw_description AS description,
       coalesce(parent.slug, c.slug, 'uncategorized') AS category,
       CASE WHEN parent.slug IS NULL THEN '' ELSE c.slug END AS subcategory,
       coalesce(pd.name, e.note, '') AS item,
       CASE WHEN e.quantity IS NULL THEN ''
            ELSE trim(trailing '.' from trim(trailing '0' from printf('%.3f', e.quantity))) END AS quantity,
       coalesce(e.unit, '') AS unit,
       CAST(round(e.unit_price * 100) AS BIGINT) AS unit_price_cents,
       e.amount_cents AS amount_cents,
       t.amount_cents AS purchase_total_cents,
       t.currency AS currency,
       t.id AS txn_id,
       e.id AS expense_id
FROM expense e
JOIN txn t ON t.id = e.txn_id
JOIN statement s ON s.id = t.statement_id
JOIN account a ON a.id = t.account_id
LEFT JOIN category c ON c.id = e.category_id
LEFT JOIN category parent ON parent.id = c.parent_id
LEFT JOIN merchant m ON m.id = e.merchant_id
LEFT JOIN product pd ON pd.id = e.product_id
WHERE coalesce(c.kind, '') <> 'transfer'
ORDER BY t.booked_on, t.id, e.id;
