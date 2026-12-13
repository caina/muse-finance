# Liabilities, recurring payments, and sinking funds

Status: proposal, not built. Synthetic examples only.

## Problem

The dashboard shows flows: what came in, what went out. It does not show
obligations: a financed car with a balloon payment at term end, annual
insurance renewals, a tax prepayment, a holiday being saved for. The
owner's questions are:

- How much of the car have I already paid, and how much is left?
- What recurring payments are coming, and when?
- How much must I set aside per month so the balloon payment (or any
  known future bill) is covered without touching the emergency fund?

A balloon payment is the sharp case: small monthly instalments hide a
five-figure obligation that lands in one month. Without tracking, the
emergency fund silently doubles as the balloon fund.

## Research: what established apps do

- **Monarch / Rocket Money (recurring detection).** Both scan linked
  accounts, auto-detect recurring charges, and present list + calendar
  views with next due date and amount; Monarch notifies ~3 days before
  a payment is due and lets the owner mark anything recurring or not.
  Rocket Money's edge is cancellation concierge, irrelevant here.
  Lesson: detection proposes, owner confirms; calendar of upcoming
  payments is the core view, annual charges are the ones that matter.
  Detection is imperfect — Monarch's rebuilt "Recurring 2.0" is beta
  and still misses some — which supports the confirm-first design.
- **YNAB targets (sinking funds).** The reference implementation:
  a category gets a target — save X monthly, or reach Y by date Z —
  and the app computes the required monthly assignment and whether
  this month is on track. "Snooze" pauses a target without deleting
  it. Rule 2, "Embrace Your True Expenses", is exactly the balloon
  problem: break the irregular five-figure bill into monthly amounts.
  Lesson: required-monthly-saving + on-track/behind state is the
  whole UI; snooze is a cheap, humane addition.
- **Actual Budget / Bridge Budget (schedules).** Targets with dates
  double as scheduled bills; the category saves toward the due date
  and incoming money is matched to it. Lesson: one object can be both
  a saving target and an upcoming obligation — do not build two
  systems that drift apart.
- **Loan trackers (CarExpenses, FinyxFin, debt-payoff tools).**
  Enter terms once, get payoff countdown: payments remaining,
  estimated remaining balance from the amortisation schedule,
  percentage complete, principal-vs-interest split, down payment
  tracked separately. Extra-payment scenarios show interest saved.
  Lesson: percentage-paid progress bar is the motivating figure;
  principal/interest split is nice-to-have; balance is an estimate
  from schedule, labelled as such, with manual adjust when the bank
  statement disagrees.
- **Gap in the market:** none of the above connects a balloon payment
  to a sinking fund automatically. Loan trackers show the balloon;
  budgeting apps save toward targets; the owner bridges them by hand.
  That bridge — liability generates its own sinking-fund line with
  required monthly saving — is this feature's differentiator.

## Concepts

Three related objects, one card family:

1. **Liability** — money owed on a schedule: car financing, loan,
   instalment plan. Fields: name, total price or principal, down
   payment, instalment amount, instalments total/paid, balloon amount
   and due date, interest rate, linked category/merchant so payments
   are recognised in the ledger.
2. **Recurring payment** — predictable outflows that are not debt:
   rent, insurance renewals, subscriptions, utilities. Detected from
   ledger history (same merchant, similar amount, regular interval) or
   declared by the owner.
3. **Sinking fund** — a savings target with a deadline: balloon
   payment, holiday, new bike. Fields: target amount, target date,
   saved so far (owner-declared balance or a linked account/category),
   required monthly saving = (target − saved) / months remaining.

## What the card shows

Per liability, one row/card:

- Progress bar: paid so far vs total price, percent owned.
  Synthetic shape: "41% paid — down payment plus 5 of 36 instalments".
- Remaining: instalments left × amount, balloon amount and due month.
- Sinking-fund line: "save €561/month for 30 months to cover the
  balloon" — recomputed as time passes; if saved-so-far is tracked,
  show on-track / behind by €X.
- Next payment date and amount.

A combined "Upcoming obligations" list merges liabilities, recurring
payments and sinking-fund targets into the next 12 months, so annual
renewals stop being surprises. Mobile: same cards stacked, progress
bar and monthly-saving figure first.

## Data requirements

The ledger alone cannot know contract terms: total price, balloon
amount and due date live in contracts (bank portal, PDF), not bank
statements. So liabilities are **owner-declared** once, in a private
config the pipeline reads (never the public repo), e.g. a
`liabilities.json` beside the ledger:

```json
{
  "liabilities": [{
    "id": "car",
    "name": "Car financing",
    "priceCents": 4000000,
    "downPaymentCents": 1500000,
    "instalmentCents": 34000,
    "instalmentsTotal": 36,
    "balloonCents": 1650000,
    "balloonDue": "2029-06",
    "merchantMatch": "Example Bank",
    "category": "transport"
  }],
  "sinkingFunds": [{
    "id": "holiday",
    "name": "Summer holiday",
    "targetCents": 300000,
    "targetDate": "2027-07",
    "savedCents": 120000
  }]
}
```

Pipeline responsibilities:

- Count paid instalments by matching ledger transactions to
  `merchantMatch` + amount (tolerance for bundled insurance), so
  progress is evidence-based, not date arithmetic alone.
- Emit a `liabilities[]` section in the read model: name, priceCents,
  paidCents, instalmentsPaid/Total, nextDue, balloonCents,
  balloonDue, requiredMonthlySavingCents. Validated like categories:
  integer cents, paid ≤ price, dates sane.
- Recurring-payment detection stays a Muse analysis task first
  (propose list from history, owner confirms), declared list second;
  no silent auto-detection in the Space.

Read-model addition, schema stays v1 if the section is optional;
older Spaces ignore unknown sections only if validation allows —
decide explicitly in `docs/read-model.md` before building.

## Pitfalls

- **Double-counting the emergency fund.** If saved-so-far is not
  tracked per fund, the card must say "required saving" without
  claiming the money exists.
- **Bundled payments.** Instalment + insurance in one debit breaks
  exact-amount matching; match by merchant and approximate amount,
  count payments, not cents.
- **Early repayment / refinancing** changes terms; owner edits the
  config, pipeline recomputes. No contract parsing in v1.
- **Privacy.** Liability terms are finance data: private config and
  private Space only, never the repo, same rule as the ledger.

## MVP order

1. Owner-declared liabilities config + pipeline counting + read-model
   `liabilities[]`.
2. Liability card with progress, remaining, balloon, required monthly
   saving.
3. Sinking funds with owner-declared saved amounts.
4. Recurring payments: Muse proposes from history, owner confirms,
   upcoming-obligations list.
