// Package dedupe finds and removes duplicate transactions.
//
// Double entries are normal: overlapping exports, re-downloads, and imports
// from two generations of tooling that describe the same booking differently
// (one masks ISINs in the purpose text, the other does not). The dedup_key
// unique constraint cannot catch those, because the key is computed from the
// description that changed. Two rules can:
//
//   - eref: same account, date, amount and SEPA end-to-end reference. The
//     date is part of the rule because some creditors reuse the reference
//     every month (a customer number in the EREF field); same reference on
//     different dates is a recurring debit, not a double entry.
//   - masked-description: same account, date and amount, and descriptions
//     that agree once IBAN/ISIN-shaped tokens are masked and SEPA reference
//     values are dropped. This is the same normalisation the bank importer
//     applies, so a row imported before masking existed matches its masked
//     twin.
//
// The keeper is the row worth keeping: categorised splits first, then more
// splits (a receipt split beats an unsplit row), then the earlier import.
// Removal is recorded in duplicate_removal with the removed row as JSON, so
// a cleanup can be audited and undone by hand.
package dedupe

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/caina/muse-finance/internal/bank"
	"github.com/caina/muse-finance/internal/duckdb"
)

// Txn is the part of a transaction duplicate detection needs.
type Txn struct {
	ID           string `json:"id"`
	AccountID    string `json:"accountId"`
	StatementID  string `json:"statementId"`
	BookedOn     string `json:"bookedOn"`
	AmountCents  int64  `json:"amountCents"`
	Description  string `json:"description"`
	Counterparty string `json:"counterparty"`
	CreatedAt    string `json:"createdAt"`
	Splits       int    `json:"splits"`
	Categorised  int    `json:"categorised"`
}

// Group is one booking stored more than once.
type Group struct {
	Rule    string
	Keeper  Txn
	Removed []Txn
}

var erefPattern = regexp.MustCompile(`\bEREF:\s*([^\s]+)`)

// EREF extracts the SEPA end-to-end reference from a purpose text, or "".
func EREF(description string) string {
	match := erefPattern.FindStringSubmatch(description)
	if match == nil {
		return ""
	}
	return match[1]
}

// FindGroups groups transactions that are the same booking. A transaction
// appears in at most one group; the eref rule wins over masked-description.
func FindGroups(txns []Txn) []Group {
	claimed := map[string]bool{}
	var groups []Group

	byEREF := map[string][]Txn{}
	for _, txn := range txns {
		if ref := EREF(txn.Description); ref != "" {
			key := txn.AccountID + "\x1f" + ref + "\x1f" + txn.BookedOn + "\x1f" + fmt.Sprint(txn.AmountCents)
			byEREF[key] = append(byEREF[key], txn)
		}
	}
	for _, members := range byEREF {
		if len(members) < 2 {
			continue
		}
		group := makeGroup("eref", members)
		groups = append(groups, group)
		for _, member := range members {
			claimed[member.ID] = true
		}
	}

	byDescription := map[string][]Txn{}
	for _, txn := range txns {
		if claimed[txn.ID] {
			continue
		}
		key := txn.AccountID + "\x1f" + txn.BookedOn + "\x1f" +
			fmt.Sprint(txn.AmountCents) + "\x1f" +
			bank.NormaliseText(bank.RedactIBAN(txn.Description))
		byDescription[key] = append(byDescription[key], txn)
	}
	for _, members := range byDescription {
		// Identical rows from one statement are real (two identical
		// purchases); the occurrence counter exists for them. Only rows
		// arriving through different statements are double entries.
		statements := map[string]bool{}
		for _, member := range members {
			statements[member.StatementID] = true
		}
		if len(members) < 2 || len(statements) < 2 {
			continue
		}
		groups = append(groups, makeGroup("masked-description", members))
	}

	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Keeper.BookedOn != groups[j].Keeper.BookedOn {
			return groups[i].Keeper.BookedOn < groups[j].Keeper.BookedOn
		}
		return groups[i].Keeper.ID < groups[j].Keeper.ID
	})
	return groups
}

func makeGroup(rule string, members []Txn) Group {
	sorted := append([]Txn(nil), members...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return keeperScore(sorted[i]) > keeperScore(sorted[j])
	})
	return Group{Rule: rule, Keeper: sorted[0], Removed: sorted[1:]}
}

// keeperScore prefers categorised, split, earlier-imported rows.
func keeperScore(txn Txn) string {
	// Earlier CreatedAt wins, so invert by sorting on the negated string
	// length trick: compare fields in order with a reversed date suffix.
	return fmt.Sprintf("%06d\x1f%06d\x1f%s", txn.Categorised, txn.Splits, invertDate(txn.CreatedAt))
}

func invertDate(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune('9' - (r - '0'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Load reads every transaction with its split counts.
func Load(dbPath string) ([]Txn, error) {
	var txns []Txn
	query := `SELECT t.id, t.account_id AS "accountId", t.statement_id AS "statementId",
		strftime(t.booked_on, '%Y-%m-%d') AS "bookedOn", t.amount_cents AS "amountCents",
		t.raw_description AS description, coalesce(t.raw_counterparty, '') AS counterparty,
		strftime(t.created_at, '%Y-%m-%d %H:%M:%S') AS "createdAt",
		count(e.id) AS splits,
		sum(CASE WHEN e.category_id IS NOT NULL THEN 1 ELSE 0 END) AS categorised
	FROM txn t LEFT JOIN expense e ON e.txn_id = t.id
	GROUP BY t.id, t.account_id, t.statement_id, t.booked_on, t.amount_cents,
		t.raw_description, t.raw_counterparty, t.created_at`
	if err := duckdb.Query(dbPath, query, &txns); err != nil {
		return nil, err
	}
	return txns, nil
}

// Apply removes every group's non-keeper rows in one transaction, recording
// each removal in duplicate_removal first. When the keeper is a single
// uncategorised row and a removed twin was categorised, the category moves
// to the keeper instead of being lost.
func Apply(dbPath string, groups []Group) (int, error) {
	if len(groups) == 0 {
		return 0, nil
	}

	// Two scripts: DuckDB refuses deleting a parent row in the same
	// transaction that deleted its foreign-key children.
	var b strings.Builder
	var parents strings.Builder
	b.WriteString("BEGIN;\n")
	parents.WriteString("BEGIN;\n")
	removed := 0
	for _, group := range groups {
		for _, txn := range group.Removed {
			snapshot, err := json.Marshal(txn)
			if err != nil {
				return 0, err
			}
			fmt.Fprintf(&b, `INSERT INTO duplicate_removal
				(id, rule, account_id, keeper_txn_id, removed_txn_id, amount_cents,
				 keeper_on, removed_on, day_gap, removed_txn)
				VALUES (uuid(), %s, '%s', '%s', '%s', %d, CAST('%s' AS DATE),
					CAST('%s' AS DATE), 0, CAST(%s AS JSON));`+"\n",
				quote(group.Rule), txn.AccountID, group.Keeper.ID, txn.ID,
				txn.AmountCents, group.Keeper.BookedOn, txn.BookedOn, quote(string(snapshot)))

			if group.Keeper.Splits == 1 && group.Keeper.Categorised == 0 && txn.Categorised > 0 {
				fmt.Fprintf(&b, `UPDATE expense SET
					category_id = (SELECT category_id FROM expense
						WHERE txn_id = '%s' AND category_id IS NOT NULL LIMIT 1),
					merchant_id = (SELECT merchant_id FROM expense
						WHERE txn_id = '%s' AND merchant_id IS NOT NULL LIMIT 1)
					WHERE txn_id = '%s';`+"\n", txn.ID, txn.ID, group.Keeper.ID)
			}

			fmt.Fprintf(&b, "DELETE FROM expense WHERE txn_id = '%s';\n", txn.ID)
			fmt.Fprintf(&b, "DELETE FROM txn_flag WHERE txn_id = '%s';\n", txn.ID)
			fmt.Fprintf(&b, "DELETE FROM amazon_match WHERE txn_id = '%s';\n", txn.ID)
			fmt.Fprintf(&b, "DELETE FROM context_rule WHERE txn_id = '%s';\n", txn.ID)
			fmt.Fprintf(&parents, "DELETE FROM txn WHERE id = '%s';\n", txn.ID)
			removed++
		}
	}
	b.WriteString("COMMIT;\n")
	parents.WriteString("COMMIT;\n")

	if err := duckdb.Exec(dbPath, b.String()); err != nil {
		return 0, err
	}
	if err := duckdb.Exec(dbPath, parents.String()); err != nil {
		return 0, err
	}
	return removed, nil
}

func quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
