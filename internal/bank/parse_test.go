package bank

import (
	"testing"
)

// The tests build their input in memory, from invented values. No statement
// file, scrubbed or not, has any business in this repository: a real export's
// shape is still information about the owner's bank.

func volksbankFile() []byte {
	header := []string{
		"Bezeichnung Auftragskonto", "IBAN Auftragskonto", "Bankname Auftragskonto",
		"Buchungstag", "Valutadatum", "Name Zahlungsbeteiligter", "Verwendungszweck",
		"Betrag", "Waehrung", "Kategorie",
	}
	store := []string{"Example Girokonto", "ACCOUNT-REF-1", "Example Bank",
		"03.01.2026", "02.01.2026", "EXAMPLE STORE", "EXAMPLE STORE//Somewhere",
		"-1.254,00", "EUR", "Groceries"}

	duplicate := append([]string{}, store...)
	transit := []string{"Example Girokonto", "ACCOUNT-REF-1", "Example Bank",
		"05.01.2026", "05.01.2026", "EXAMPLE TRANSIT", "MONTHLY PASS",
		"-29,00", "EUR", "Transport"}
	salary := []string{"Example Girokonto", "ACCOUNT-REF-1", "Example Bank",
		"10.01.2026", "10.01.2026", "EXAMPLE EMPLOYER", "SALARY JANUARY",
		"3.350,00", "EUR", "Income"}

	return PackCSV([][]string{header, store, duplicate, transit, salary}, ';')
}

func n26File() []byte {
	header := []string{
		"Booking Date", "Value Date", "Partner Name", "Type", "Account Name", "Amount (EUR)",
	}
	store := []string{"2026-01-04", "2026-01-04", "EXAMPLE STORE", "Presentment", "Example", "-37.9"}
	streaming := []string{"2026-01-06", "2026-01-06", "EXAMPLE STREAMING", "Presentment", "Example", "-12.99"}
	salary := []string{"2026-02-01", "2026-02-01", "EXAMPLE EMPLOYER", "Credit Transfer", "Example", "3000.00"}

	return PackCSV([][]string{header, store, streaming, salary}, ',')
}

func TestVolksbankParses(t *testing.T) {
	parsed, err := DefaultRegistry().Parse(volksbankFile())
	if err != nil {
		t.Fatal(err)
	}

	if parsed.Source != SourceVolksbankCSV {
		t.Fatalf("source = %q", parsed.Source)
	}
	if parsed.Account.Name != "Example Girokonto" || parsed.Account.Institution != "Example Bank" {
		t.Fatalf("account = %+v", parsed.Account)
	}
	if len(parsed.Rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(parsed.Rows))
	}

	first := parsed.Rows[0]
	if first.BookedOn != "2026-01-03" || first.AmountCents != -125400 {
		t.Fatalf("first row = %+v", first)
	}
	if first.ValuedOn != "2026-01-02" {
		t.Fatalf("valuedOn = %q", first.ValuedOn)
	}
	if first.Extra["Kategorie"] != "Groceries" {
		t.Fatalf("extra = %+v", first.Extra)
	}

	// The two identical rows survive as occurrence 1 and 2.
	if parsed.Rows[0].Occurrence != 1 || parsed.Rows[1].Occurrence != 2 {
		t.Fatalf("occurrences = %d, %d", parsed.Rows[0].Occurrence, parsed.Rows[1].Occurrence)
	}

	from, to := parsed.Period()
	if from != "2026-01-03" || to != "2026-01-10" {
		t.Fatalf("period = %s..%s", from, to)
	}
}

func TestN26Parses(t *testing.T) {
	parsed, err := DefaultRegistry().Parse(n26File())
	if err != nil {
		t.Fatal(err)
	}

	if parsed.Source != SourceN26CSV || parsed.Account.Name != "Example" {
		t.Fatalf("result = %+v", parsed)
	}
	if len(parsed.Rows) != 3 {
		t.Fatalf("rows = %d", len(parsed.Rows))
	}
	if parsed.Rows[0].AmountCents != -3790 {
		t.Fatalf("-37.9 became %d", parsed.Rows[0].AmountCents)
	}
	if parsed.Rows[0].Description != "EXAMPLE STORE" {
		t.Fatalf("description = %q", parsed.Rows[0].Description)
	}
	if parsed.Rows[2].AmountCents != 300000 {
		t.Fatalf("3000.00 became %d", parsed.Rows[2].AmountCents)
	}
}

func TestDetectRefusesAnythingElse(t *testing.T) {
	if _, err := DefaultRegistry().Parse([]byte("date,amount\n2026-01-01,-1\n")); err == nil {
		t.Fatal("an unknown file was accepted")
	}
}

func TestCents(t *testing.T) {
	german := map[string]int64{
		"-1.254,00":    -125400,
		"29,00":        2900,
		"0,99":         99,
		"1.234.567,89": 123456789,
	}
	for input, want := range german {
		got, err := CentsFromGermanDecimal(input)
		if err != nil || got != want {
			t.Fatalf("%q = %d, %v; want %d", input, got, err, want)
		}
	}

	n26 := map[string]int64{"-37.9": -3790, "3000.00": 300000, "0.5": 50}
	for input, want := range n26 {
		got, err := CentsFromDecimal(input)
		if err != nil || got != want {
			t.Fatalf("%q = %d, %v; want %d", input, got, err, want)
		}
	}
}

func TestMaskIBAN(t *testing.T) {
	// A made-up reference: two letters, digits, and groups, but nobody's account.
	const reference = "XX00 1111 2222 3333 4444 55"

	masked := MaskIBAN(reference)
	if masked == reference || len(masked) != 22 {
		t.Fatalf("masked = %q", masked)
	}
	if MaskIBAN("ACCOUNT-REF-1") != "ACCOUNT-REF-1" {
		t.Fatal("a non-IBAN was altered")
	}
}

func TestOccurrencesAreStableAcrossShuffle(t *testing.T) {
	parsed, err := DefaultRegistry().Parse(volksbankFile())
	if err != nil {
		t.Fatal(err)
	}

	keys := func(rows []ParsedRow) map[string]bool {
		set := map[string]bool{}
		for _, row := range rows {
			set[DedupKey("account", row)] = true
		}
		return set
	}

	before := keys(parsed.Rows)
	shuffled := []ParsedRow{parsed.Rows[3], parsed.Rows[1], parsed.Rows[0], parsed.Rows[2]}
	AssignOccurrences(shuffled)
	after := keys(shuffled)

	if len(before) != len(after) {
		t.Fatalf("keys differ after shuffle: %d vs %d", len(before), len(after))
	}
	for key := range before {
		if !after[key] {
			t.Fatal("a key changed after a shuffle")
		}
	}
}
