# Review questions

For the owner and his implementation AI. Answers should land in
`PLAN.md` or the linked documents, with dates.

## For the implementation AI

1. The brief says twelve tables but lists roughly nineteen names.
   What is the exact table list at migration 0017, with row counts?
2. What are the exact dedup key definitions per source today, and do
   statement rows record a coverage window, account and date range?
3. Are receipt quantity and unit price stored as floats or decimal
   euros anywhere? What integer representation should the baseline
   schema use?
4. Which of the 931 tests cover parsers, dedupe, categorisation and
   invariants, and which can become synthetic golden-file tests
   without real data?
5. How does the categorisation chain behave on refunds and positive
   amounts, and would an uncategorised remainder expense row break
   any existing aggregate or report?
6. What is the cleanest way to copy parser code into this repository
   file by file, reviewed, without mirroring history that contains
   the committed ledger?
7. Are there fields in the current schema that must never appear in
   the Space read model, beyond account identifiers and raw bank
   descriptions?

## For the owner

1. Sign off the uncategorised remainder strengthening, or keep the
   current partial-split semantics?
2. Drive folder name and layout, and is the connected Google account
   the one intended for finance data?
3. Archive original source files in Drive, and for how long?
4. Generation retention: all for 90 days, then monthly, or different?
5. Which reports run on a schedule, such as a monthly review, versus
   on demand only?
6. Does anyone else get access to the Space, and if so, who and when?
