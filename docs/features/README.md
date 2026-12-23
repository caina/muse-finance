# Feature investigations

Research and proposals for features not yet built. Each document states the
problem, what established apps do, and concrete proposals with data
requirements against the current read model (`docs/read-model.md`), so a
decision can be made before any spec or pipeline work starts. Synthetic
examples only — the privacy rules in `AGENTS.md` apply here as everywhere.

- [Spending trends](spending-trends.md) — is fuel / supermarket spending
  going up or down, and why: category trend cards, rolling averages,
  deltas against a baseline, fuel price/volume decomposition, supermarket
  per-trip averages, sparklines, year-over-year comparison.
- [Liabilities and sinking funds](liabilities-and-sinking-funds.md) —
  how much of the financed car is already paid, what recurring payments
  are coming, and how much to set aside monthly so a balloon payment is
  covered without touching the emergency fund.
- [Category views](category-views.md) — categories are one home in a
  single-parent tree (donut-safe partition), but questions like "all
  insurances" cross homes: explicit owner-defined views as saved
  category sets, tags, name matching and multi-parent compared.
- [Basic basket](basic-basket.md) — derive the default weekly staples
  from itemised receipts, price that basket across supermarkets every
  Friday, and recommend where Saturday's shop is cheapest.
