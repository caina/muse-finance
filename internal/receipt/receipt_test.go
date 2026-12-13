package receipt

import (
	"os"
	"strings"
	"testing"
)

func validDoc() Document {
	return Document{
		SchemaVersion: SchemaVersion,
		Kind:          Kind,
		TxnID:         "6f1c2a4e-0000-4000-8000-000000000001",
		Origin:        "penny",
		Store:         "PENNY MARKT",
		Date:          "2026-03-04",
		Currency:      "EUR",
		TotalCents:    1254,
		Items: []Item{
			{Name: "MILCH", AmountCents: 125, Quantity: "1", Unit: "l", Category: "groceries"},
			{Name: "BROT", AmountCents: 249},
			{Name: "KARTOFFELN", AmountCents: 880, Quantity: "2", Unit: "kg"},
		},
	}
}

func TestValidateAccepts(t *testing.T) {
	if err := Validate(validDoc()); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
}

func TestValidateAcceptsDiscountsAndDeposits(t *testing.T) {
	doc := validDoc()
	doc.Discounts = []Entry{{Name: "App-Preis", AmountCents: -11}}
	doc.Deposits = []Entry{{Name: "Pfand", AmountCents: 15}}
	doc.TotalCents = 1258

	if err := Validate(doc); err != nil {
		t.Fatalf("receipt with adjustments rejected: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Document)
	}{
		{"schema", func(d *Document) { d.SchemaVersion = 2 }},
		{"kind", func(d *Document) { d.Kind = "x" }},
		{"date", func(d *Document) { d.Date = "04.03.2026" }},
		{"currency", func(d *Document) { d.Currency = "" }},
		{"store", func(d *Document) { d.Store = "" }},
		{"origin", func(d *Document) { d.Origin = "rewe" }},
		{"negative total", func(d *Document) { d.TotalCents = -1254 }},
		{"no target", func(d *Document) { d.TxnID = ""; d.Match = nil }},
		{"bad uuid", func(d *Document) { d.TxnID = "not-a-uuid" }},
		{"bad match date", func(d *Document) { d.TxnID = ""; d.Match = &Match{Date: "x", AmountCents: -1254} }},
		{"match amount sign", func(d *Document) { d.TxnID = ""; d.Match = &Match{Date: "2026-03-04", AmountCents: 1254} }},
		{"no lines", func(d *Document) { d.Items = nil }},
		{"item name", func(d *Document) { d.Items[0].Name = "" }},
		{"item sign", func(d *Document) { d.Items[0].AmountCents = -125 }},
		{"quantity", func(d *Document) { d.Items[0].Quantity = "1,5" }},
		{"unit", func(d *Document) { d.Items[0].Unit = "litre" }},
		{"category", func(d *Document) { d.Items[0].Category = "Food/Groceries" }},
		{"discount sign", func(d *Document) { d.Discounts = []Entry{{Name: "x", AmountCents: 11}} }},
		{"deposit sign", func(d *Document) { d.Deposits = []Entry{{Name: "x", AmountCents: -15}} }},
		{"sum", func(d *Document) { d.TotalCents = 1300 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := validDoc()
			tc.mutate(&doc)
			if err := Validate(doc); err == nil {
				t.Fatal("invalid receipt accepted")
			}
		})
	}
}

func TestLinesFlipTheSignForTheLedger(t *testing.T) {
	doc := validDoc()
	doc.Discounts = []Entry{{Name: "Rabatt", AmountCents: -11}}
	doc.Deposits = []Entry{{Name: "Pfand", AmountCents: 15}}
	doc.TotalCents = 1258

	lines := Lines(doc)
	if len(lines) != 5 {
		t.Fatalf("lines = %d, want 5", len(lines))
	}

	var sum int64
	for _, line := range lines {
		sum += line.AmountCents
	}
	if sum != -doc.TotalCents {
		t.Fatalf("lines sum to %d, want %d", sum, -doc.TotalCents)
	}
	if lines[0].AmountCents != -125 {
		t.Fatalf("item line = %d, want -125", lines[0].AmountCents)
	}
	if lines[3].AmountCents != 11 {
		t.Fatalf("discount line = %d, want +11", lines[3].AmountCents)
	}
	if lines[4].AmountCents != -15 {
		t.Fatalf("deposit line = %d, want -15", lines[4].AmountCents)
	}
}

func TestMergeScriptEscapesAndCasts(t *testing.T) {
	price := int64(833)
	lines := []Line{
		{AmountCents: -125, Note: "O'Neil MILCH", Category: "groceries", Quantity: "1.5", Unit: "l", UnitPriceCents: &price},
		{AmountCents: -249, Note: "BROT\nline", Unit: "piece"},
	}

	script := MergeScript("6f1c2a4e-0000-4000-8000-000000000001", "penny", lines)

	for _, want := range []string{
		"BEGIN;",
		"DELETE FROM expense WHERE txn_id = '6f1c2a4e-0000-4000-8000-000000000001';",
		"(SELECT id FROM category WHERE slug = 'groceries')",
		"'O''Neil MILCH'",
		"'BROT line'",
		"8.33",
		"COMMIT;",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script is missing %q:\n%s", want, script)
		}
	}

	if strings.Contains(script, "BROT\nline") {
		t.Fatal("a newline survived inside a string literal")
	}
}

func TestFixtureIsValid(t *testing.T) {
	f, err := os.Open("../../fixtures/synthetic/receipt-penny.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	doc, err := Decode(f)
	if err != nil {
		t.Fatalf("synthetic receipt is invalid: %v", err)
	}
	if len(doc.Items) != 3 || doc.TotalCents != 1254 {
		t.Fatalf("fixture = %+v", doc)
	}
}
