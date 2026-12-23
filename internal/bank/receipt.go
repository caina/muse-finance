package bank

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/caina/muse-finance/internal/duckdb"
)

// ProvisionalReceipt is a transaction created from a receipt before the
// bank statement arrived (dedup_key 'receipt:...', raw_extra confirmed
// false). When the statement later shows the same purchase, the bank row
// is the duplicate and is dropped; the receipt transaction, with its item
// split, stays and is marked confirmed.
type ProvisionalReceipt struct {
	ID          string
	BookedOn    string // receipt date, YYYY-MM-DD
	AmountCents int64
	Store       string
	RawExtra    string
	// Confirmed receipts already absorbed their bank booking once; they
	// stay in the match set so re-importing the same booking through a
	// second source (CSV then PDF) drops it again instead of
	// double-counting. They match only that exact recorded booking.
	Confirmed        bool
	BankBookedOn     string
	BankCounterparty string
}

// receiptMatch pairs one bank row with the provisional receipt it
// duplicates.
type receiptMatch struct {
	row     ParsedRow
	receipt ProvisionalReceipt
}

// matchReceiptDuplicates decides which bank rows duplicate a provisional
// receipt. A pair matches when the amount is equal, the bank booking date
// falls in receipt date -1..+10 days (card presentment lags the till; Kaufland via PAYONE took 3-5, once 10), and
// the place matches. Only unambiguous pairs drop: a bank row with two
// candidate receipts, or a receipt with two candidate bank rows, keeps
// everything and is left for dedupe/manual review.
func matchReceiptDuplicates(rows []ParsedRow, receipts []ProvisionalReceipt) (kept []ParsedRow, matches []receiptMatch) {
	candidatesOfRow := make([][]int, len(rows))
	candidatesOfReceipt := make([][]int, len(receipts))
	for i, row := range rows {
		for j, receipt := range receipts {
			if receiptMatchesRow(receipt, row) {
				candidatesOfRow[i] = append(candidatesOfRow[i], j)
				candidatesOfReceipt[j] = append(candidatesOfReceipt[j], i)
			}
		}
	}

	dropped := make([]bool, len(rows))
	for i, row := range rows {
		if len(candidatesOfRow[i]) != 1 {
			continue
		}
		j := candidatesOfRow[i][0]
		if len(candidatesOfReceipt[j]) != 1 {
			continue
		}
		dropped[i] = true
		matches = append(matches, receiptMatch{row: row, receipt: receipts[j]})
	}

	for i, row := range rows {
		if !dropped[i] {
			kept = append(kept, row)
		}
	}
	return kept, matches
}

func receiptMatchesRow(receipt ProvisionalReceipt, row ParsedRow) bool {
	if receipt.AmountCents != row.AmountCents {
		return false
	}
	if receipt.Confirmed {
		return receipt.BankBookedOn == row.BookedOn &&
			NormaliseText(receipt.BankCounterparty) == NormaliseText(row.Counterparty)
	}
	receiptDate, err := time.Parse("2006-01-02", receipt.BookedOn)
	if err != nil {
		return false
	}
	bankDate, err := time.Parse("2006-01-02", row.BookedOn)
	if err != nil {
		return false
	}
	days := int(bankDate.Sub(receiptDate).Hours() / 24)
	if days < -1 || days > 10 {
		return false
	}
	return PlaceMatches(receipt.Store, row.Counterparty+" "+row.Description)
}

// genericTokens say nothing about which shop it was.
var genericTokens = map[string]bool{
	"gmbh": true, "co": true, "kg": true, "ag": true, "kgaa": true,
	"markt": true, "market": true, "store": true, "shop": true,
	"online": true, "de": true, "com": true, "www": true,
	"filiale": true, "supermarkt": true, "lebensmittel": true,
	"payments": true, "payment": true, "europe": true, "eu": true,
	"lastschrift": true, "kartenzahlung": true, "visa": true,
	"mastercard": true, "maestro": true, "girocard": true,
}

// PlaceMatches reports whether a receipt store name and a bank
// counterparty/description plausibly name the same place: after
// normalising case, umlauts and punctuation, and dropping numbers and
// generic tokens, at least one meaningful token overlaps (equality, or
// one containing the other, so MARKTKAUF7424 still matches Marktkauf).
func PlaceMatches(store, bankText string) bool {
	bankTokens := placeTokens(bankText)
	// Card processors hide the shop entirely (Kaufland charges arrive as
	// PAYONE GmbH); amount + date window + uniqueness still guard the match.
	for _, t := range bankTokens {
		if t == "payone" || t == "sumup" || t == "adyen" {
			return true
		}
	}
	for _, token := range placeTokens(store) {
		for _, bankToken := range bankTokens {
			if token == bankToken {
				return true
			}
			if len(token) >= 4 && len(bankToken) >= 4 &&
				(strings.Contains(token, bankToken) || strings.Contains(bankToken, token)) {
				return true
			}
		}
	}
	return false
}

func placeTokens(text string) []string {
	var folded strings.Builder
	for _, r := range strings.ToLower(text) {
		switch r {
		case 'ä':
			folded.WriteString("ae")
		case 'ö':
			folded.WriteString("oe")
		case 'ü':
			folded.WriteString("ue")
		case 'ß':
			folded.WriteString("ss")
		default:
			folded.WriteRune(r)
		}
	}

	fields := strings.FieldsFunc(folded.String(), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	var tokens []string
	for _, field := range fields {
		// Strip trailing digits (branch numbers glued to the name) and
		// drop pure numbers entirely.
		token := strings.TrimRight(field, "0123456789")
		if len(token) < 3 || genericTokens[token] {
			continue
		}
		tokens = append(tokens, token)
	}
	return tokens
}

// loadProvisionalReceipts reads all receipt transactions, confirmed or
// not (see ProvisionalReceipt.Confirmed).
func loadProvisionalReceipts(dbPath string) ([]ProvisionalReceipt, error) {
	var rows []struct {
		ID          string `json:"id"`
		BookedOn    string `json:"bookedOn"`
		AmountCents int64  `json:"amountCents"`
		Store       string `json:"store"`
		RawExtra    string `json:"rawExtra"`
	}
	query := `SELECT id, strftime(booked_on, '%Y-%m-%d') AS "bookedOn",
		amount_cents AS "amountCents",
		coalesce(raw_counterparty, '') AS store,
		coalesce(CAST(raw_extra AS VARCHAR), '') AS "rawExtra"
		FROM txn WHERE dedup_key LIKE 'receipt:%'`
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return nil, err
	}

	var receipts []ProvisionalReceipt
	for _, row := range rows {
		receipt := ProvisionalReceipt{
			ID: row.ID, BookedOn: row.BookedOn, AmountCents: row.AmountCents,
			Store: row.Store, RawExtra: row.RawExtra,
		}
		var extra map[string]any
		if err := json.Unmarshal([]byte(row.RawExtra), &extra); err == nil {
			receipt.Confirmed, _ = extra["confirmed"].(bool)
			receipt.BankBookedOn, _ = extra["bankBookedOn"].(string)
			receipt.BankCounterparty, _ = extra["bankCounterparty"].(string)
		}
		receipts = append(receipts, receipt)
	}
	return receipts, nil
}

// confirmReceipts marks matched provisional receipts confirmed, recording
// the bank booking that proved them. The existing raw_extra keys are
// preserved; only confirmed/bankBookedOn/bankCounterparty are set.
func confirmReceipts(dbPath string, matches []receiptMatch) error {
	if len(matches) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("BEGIN;\n")
	for _, match := range matches {
		extra := map[string]any{}
		_ = json.Unmarshal([]byte(match.receipt.RawExtra), &extra)
		extra["confirmed"] = true
		extra["bankBookedOn"] = match.row.BookedOn
		extra["bankCounterparty"] = match.row.Counterparty
		encoded, err := json.Marshal(extra)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "UPDATE txn SET raw_extra = CAST(%s AS JSON) WHERE id = '%s';\n",
			quote(string(encoded)), match.receipt.ID)
	}
	b.WriteString("COMMIT;\n")
	return duckdb.Exec(dbPath, b.String())
}
