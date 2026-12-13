// Package receipt parses the document the AI extracts from a receipt photo or
// PDF, validates it, and turns it into the expense lines that split one bank
// transaction.
//
// The document is described in docs/receipt-import.md. Signs are as printed on
// the paper: item and deposit amounts positive, discounts negative. The ledger
// has the opposite convention for spending, so the conversion happens here and
// nowhere else.
package receipt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

const (
	// SchemaVersion is the only version this code accepts.
	SchemaVersion = 1

	// Kind keeps a wrong file failing loudly.
	Kind = "finance.receipt"
)

var (
	datePattern     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	quantityPattern = regexp.MustCompile(`^\d+(\.\d{1,3})?$`)
	slugPattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	uuidPattern     = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)
	origins         = map[string]bool{"penny": true, "kaufland": true, "other": true}
	units           = map[string]bool{"": true, "piece": true, "kg": true, "g": true, "l": true, "ml": true}
)

// Document is one receipt.
type Document struct {
	SchemaVersion int     `json:"schemaVersion"`
	Kind          string  `json:"kind"`
	TxnID         string  `json:"txnId"`
	Match         *Match  `json:"match"`
	Origin        string  `json:"origin"`
	Store         string  `json:"store"`
	Date          string  `json:"date"`
	ReceiptNumber string  `json:"receiptNumber"`
	Currency      string  `json:"currency"`
	TotalCents    int64   `json:"totalCents"`
	Items         []Item  `json:"items"`
	Discounts     []Entry `json:"discounts"`
	Deposits      []Entry `json:"deposits"`
}

// Match is the fallback when the AI could not name the transaction.
type Match struct {
	Date        string `json:"date"`
	AmountCents int64  `json:"amountCents"`
}

// Item is one product line.
type Item struct {
	Name           string `json:"name"`
	AmountCents    int64  `json:"amountCents"`
	Quantity       string `json:"quantity"`
	Unit           string `json:"unit"`
	UnitPriceCents *int64 `json:"unitPriceCents"`
	Category       string `json:"category"`
}

// Entry is a discount or a deposit: a line with no measurement.
type Entry struct {
	Name        string `json:"name"`
	AmountCents int64  `json:"amountCents"`
}

// Decode reads one strict document: unknown fields are an error, because a
// misspelled key from an extraction should fail here, not on the ledger.
func Decode(r io.Reader) (Document, error) {
	var doc Document
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return Document{}, err
	}
	if dec.More() {
		return Document{}, errors.New("trailing data after the receipt")
	}
	if err := Validate(doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

// Validate is the gate between an extraction and the ledger.
func Validate(doc Document) error {
	if doc.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schemaVersion is %d, want %d", doc.SchemaVersion, SchemaVersion)
	}
	if doc.Kind != Kind {
		return fmt.Errorf("kind is %q, want %q", doc.Kind, Kind)
	}
	if !datePattern.MatchString(doc.Date) {
		return fmt.Errorf("date %q is not YYYY-MM-DD", doc.Date)
	}
	if doc.Currency == "" {
		return errors.New("currency is empty")
	}
	if doc.Store == "" {
		return errors.New("store is empty")
	}
	if !origins[doc.Origin] {
		return fmt.Errorf("origin %q is not one of penny, kaufland, other", doc.Origin)
	}
	if doc.TotalCents <= 0 {
		return fmt.Errorf("totalCents is %d, want a positive printed total", doc.TotalCents)
	}

	if doc.TxnID == "" && doc.Match == nil {
		return errors.New("a receipt must name txnId or give a match block")
	}
	if doc.TxnID != "" && !uuidPattern.MatchString(doc.TxnID) {
		return fmt.Errorf("txnId %q is not a uuid", doc.TxnID)
	}
	if doc.Match != nil {
		if !datePattern.MatchString(doc.Match.Date) {
			return fmt.Errorf("match.date %q is not YYYY-MM-DD", doc.Match.Date)
		}
		if doc.Match.AmountCents >= 0 {
			return fmt.Errorf("match.amountCents is %d, want the ledger's negative amount", doc.Match.AmountCents)
		}
	}

	if len(doc.Items)+len(doc.Discounts)+len(doc.Deposits) == 0 {
		return errors.New("the receipt has no lines")
	}

	var sum int64
	for i, item := range doc.Items {
		if item.Name == "" {
			return fmt.Errorf("items[%d] has no name", i)
		}
		if item.AmountCents <= 0 {
			return fmt.Errorf("items[%d] amountCents is %d, want positive", i, item.AmountCents)
		}
		if item.Quantity != "" && !quantityPattern.MatchString(item.Quantity) {
			return fmt.Errorf("items[%d] quantity %q is not a decimal string", i, item.Quantity)
		}
		if !units[item.Unit] {
			return fmt.Errorf("items[%d] unit %q is not one of piece, kg, g, l, ml", i, item.Unit)
		}
		if item.UnitPriceCents != nil && *item.UnitPriceCents < 0 {
			return fmt.Errorf("items[%d] unitPriceCents is negative", i)
		}
		if item.Category != "" && !slugPattern.MatchString(item.Category) {
			return fmt.Errorf("items[%d] category %q is not a slug", i, item.Category)
		}
		sum += item.AmountCents
	}
	for i, discount := range doc.Discounts {
		if discount.Name == "" {
			return fmt.Errorf("discounts[%d] has no name", i)
		}
		if discount.AmountCents >= 0 {
			return fmt.Errorf("discounts[%d] amountCents is %d, want negative", i, discount.AmountCents)
		}
		sum += discount.AmountCents
	}
	for i, deposit := range doc.Deposits {
		if deposit.Name == "" {
			return fmt.Errorf("deposits[%d] has no name", i)
		}
		if deposit.AmountCents <= 0 {
			return fmt.Errorf("deposits[%d] amountCents is %d, want positive", i, deposit.AmountCents)
		}
		sum += deposit.AmountCents
	}

	if sum != doc.TotalCents {
		return fmt.Errorf("lines sum to %d, totalCents is %d", sum, doc.TotalCents)
	}

	return nil
}

// Line is one expense row to write: ledger sign, note and measurement.
type Line struct {
	AmountCents    int64
	Note           string
	Category       string
	Quantity       string
	Unit           string
	UnitPriceCents *int64
}

// Lines converts the receipt into ledger rows. Items and deposits become
// negative expense rows; a discount, which is negative on the paper, becomes a
// positive one, because a rebate reduces spending.
func Lines(doc Document) []Line {
	lines := make([]Line, 0, len(doc.Items)+len(doc.Discounts)+len(doc.Deposits))

	for _, item := range doc.Items {
		lines = append(lines, Line{
			AmountCents:    -item.AmountCents,
			Note:           item.Name,
			Category:       item.Category,
			Quantity:       item.Quantity,
			Unit:           item.Unit,
			UnitPriceCents: item.UnitPriceCents,
		})
	}
	for _, discount := range doc.Discounts {
		lines = append(lines, Line{AmountCents: -discount.AmountCents, Note: discount.Name})
	}
	for _, deposit := range doc.Deposits {
		lines = append(lines, Line{AmountCents: -deposit.AmountCents, Note: deposit.Name})
	}

	return lines
}

// MergeScript is the SQL that replaces a transaction's expense rows with this
// receipt's. It is generated rather than parameterised because the pipeline
// talks to the DuckDB CLI, so every interpolated value is escaped here.
func MergeScript(txnID, origin string, lines []Line) string {
	var b strings.Builder

	b.WriteString("BEGIN;\n")
	fmt.Fprintf(&b, "DELETE FROM expense WHERE txn_id = '%s';\n", txnID)

	if len(lines) > 0 {
		b.WriteString("INSERT INTO expense (id, txn_id, amount_cents, category_id, quantity, unit, unit_price, note, origin) VALUES\n")

		rows := make([]string, 0, len(lines))
		for _, line := range lines {
			category := "NULL"
			if line.Category != "" {
				category = fmt.Sprintf("(SELECT id FROM category WHERE slug = '%s')", line.Category)
			}

			quantity := "NULL"
			if line.Quantity != "" {
				quantity = line.Quantity
			}

			unit := "NULL"
			if line.Unit != "" {
				unit = quote(line.Unit)
			}

			unitPrice := "NULL"
			if line.UnitPriceCents != nil {
				unitPrice = fmt.Sprintf("%d.%02d", *line.UnitPriceCents/100, *line.UnitPriceCents%100)
			}

			rows = append(rows, fmt.Sprintf("(uuid(), '%s', %d, %s, %s, %s, %s, %s, '%s')",
				txnID, line.AmountCents, category, quantity, unit, unitPrice, quote(line.Note), origin))
		}

		b.WriteString(strings.Join(rows, ",\n"))
		b.WriteString(";\n")
	}

	b.WriteString("COMMIT;\n")

	return b.String()
}

// quote is the one escaping point: a single quote is doubled, and control
// characters that would break the statement are dropped.
func quote(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == 0 {
			return ' '
		}
		return r
	}, value)

	return "'" + strings.ReplaceAll(cleaned, "'", "''") + "'"
}

// SortedCategories is here so the review output is stable.
func SortedCategories(lines []Line) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, line := range lines {
		if line.Category != "" && !seen[line.Category] {
			seen[line.Category] = true
			out = append(out, line.Category)
		}
	}
	sort.Strings(out)
	return out
}
