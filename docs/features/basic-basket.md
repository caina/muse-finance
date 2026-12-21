# Basic basket — cheapest supermarket for the default shop, every Friday

Status: proposal, 2026-12-21. Not built. Picnic parked by owner
2026-12-21 (app-only web; API route needs credential decision).
Synthetic examples only.

## Problem

The household buys roughly the same staples every week — bread, cheese,
milk, eggs and so on — the "basic order". Prices for those staples move
between supermarkets week to week with promotions, but nobody compares
the whole basket across Penny, Kaufland and Marktkauf before shopping.
The question: **this Saturday, where is the basic basket cheapest, and
by how much?**

## What we already have

- Itemised receipts sync automatically (Penny + Kaufland), so the ledger
  knows which products recur, how often, in what quantity, and what was
  actually paid per unit over time. Deriving a default basket from
  purchase frequency is a query, not new data collection.
- A weekly scheduled job can run unattended and message the owner
  (existing receipt sync and watches prove the mechanism).
- Supermarket offer prices are checkable online per chain (prospekt /
  offer pages, price-comparison aggregators), with two known traps:
  app-only prices and validity windows that start Monday, not Saturday.
  Any comparison must headline validity dates and conditions, and
  compare like-for-like (brand vs own-brand, pack size, €/kg).

## Design sketch

1. **Basket definition (owner-approved, private).** Derive candidate
   staples from itemised history (frequency × quantity), owner confirms
   the list and canonical quantities. The basket file lives beside the
   ledger, never in this repository — it is household data. Each entry
   maps to acceptable equivalents per chain (e.g. a named cheese at one
   chain, the closest own-brand at another), because exact products
   rarely exist everywhere.
2. **Weekly price check (Friday).** For each chain, price the basket
   from current offers valid for Saturday: offer price if on promotion,
   else regular shelf price where published, else last paid price from
   receipts flagged as estimate. Every line carries source, validity
   and conditions; unverifiable lines are marked, not guessed.
3. **Recommendation (Friday message).** Cheapest chain for the whole
   basket, total per chain, and the lines driving the difference
   ("cheese and coffee on offer at X save €4.10; the rest is noise").
   Split-basket advice only when the saving clearly beats a second trip.
4. **Feedback loop.** Saturday's actual receipt is compared against the
   prediction; misses (out of stock, price differed, app condition)
   tune the equivalents map and the estimate rules.

## Feasibility, honestly

- **Basket derivation: easy.** Itemised data already exists; frequency
  analysis was done once by hand and worked.
- **Picnic is the exception.** No official API, but maintained
  unofficial clients (MRVDH/picnic-api, python-picnic-api) talk to the
  app endpoints for DE accounts: full catalog search with real prices,
  cart, delivery history/invoices. That makes Picnic the one chain
  where the whole basket can be priced exactly, and past deliveries
  can be itemised into the ledger like receipts. Caveats: login is
  email+password (possible SMS 2FA on new device), Picnic rate-limits
  and blocks aggressive clients, endpoints can break without notice,
  and automating may sit awkwardly with their terms — low-volume
  weekly reads only, credential via secure vault, never in chat/repo.
- **Offer prices elsewhere: the hard part.** Chains publish promotions, not full
  shelf prices. A basket priced mostly from promotions + last-paid
  estimates is useful for spotting a good week at one chain, but it is
  not a precise total. Aggregator "from" prices are ranges, not product
  prices. Expect a directional answer with labelled confidence, not
  cent-exact truth.
- **Equivalents are judgement calls.** Own-brand vs brand substitution
  changes totals more than promotions do; the owner approves the map
  once, then it is mechanical.
- **Saturday validity matters.** Many offers run Monday–Saturday, some
  start Monday. A Friday check must only count prices valid Saturday.

## Open questions for the owner

- Which chains are in scope (Penny, Kaufland, Marktkauf, Picnic — others)?
- Basket size: top ~15 staples, or the full weekly shop?
- Saving threshold worth a message / a different supermarket / a split?
- Friday message only, or also a card in the Space showing basket cost
  history per chain?

## Next step

Approve scope, derive the candidate basket from receipts for owner
confirmation, then one manual Friday run to validate price sources
before automating.
