package bank

import "testing"

func receiptRow(date string, cents int64, counterparty string) ParsedRow {
	return ParsedRow{BookedOn: date, AmountCents: cents, Counterparty: counterparty}
}

func TestMatchReceiptDuplicatesDropsUniqueMatch(t *testing.T) {
	receipts := []ProvisionalReceipt{
		{ID: "r1", BookedOn: "2026-03-04", AmountCents: -7142, Store: "EXAMPLE MARKET 7424 Exampletown"},
	}
	rows := []ParsedRow{
		receiptRow("2026-03-06", -7142, "EXAMPLE MARKET"),
		receiptRow("2026-03-06", -1200, "OTHER SHOP"),
	}
	kept, matches := matchReceiptDuplicates(rows, receipts)
	if len(matches) != 1 || len(kept) != 1 || kept[0].AmountCents != -1200 {
		t.Fatalf("kept %+v matches %+v", kept, matches)
	}
}

func TestMatchReceiptDuplicatesDateWindow(t *testing.T) {
	receipt := ProvisionalReceipt{ID: "r1", BookedOn: "2026-03-04", AmountCents: -1000, Store: "EXAMPLE MARKET"}
	cases := []struct {
		bankDate string
		match    bool
	}{
		{"2026-03-02", false}, // -2 days
		{"2026-03-03", true},  // -1 day
		{"2026-03-04", true},
		{"2026-03-09", true},  // +5 days
		{"2026-03-14", true},  // +10 days
		{"2026-03-15", false}, // +11 days
	}
	for _, tc := range cases {
		_, matches := matchReceiptDuplicates(
			[]ParsedRow{receiptRow(tc.bankDate, -1000, "EXAMPLE MARKET")},
			[]ProvisionalReceipt{receipt})
		if (len(matches) == 1) != tc.match {
			t.Fatalf("bank date %s: matches %d, want match=%v", tc.bankDate, len(matches), tc.match)
		}
	}
}

func TestMatchReceiptDuplicatesAmountAndPlaceMustAgree(t *testing.T) {
	receipts := []ProvisionalReceipt{
		{ID: "r1", BookedOn: "2026-03-04", AmountCents: -1000, Store: "EXAMPLE MARKET"},
	}
	for _, row := range []ParsedRow{
		receiptRow("2026-03-05", -1001, "EXAMPLE MARKET"), // amount differs
		receiptRow("2026-03-05", -1000, "DIFFERENT SHOP"), // place differs
	} {
		kept, matches := matchReceiptDuplicates([]ParsedRow{row}, receipts)
		if len(matches) != 0 || len(kept) != 1 {
			t.Fatalf("row %+v matched unexpectedly", row)
		}
	}
}

func TestMatchReceiptDuplicatesAmbiguityDropsNothing(t *testing.T) {
	// Two identical receipts, one bank row.
	receipts := []ProvisionalReceipt{
		{ID: "r1", BookedOn: "2026-03-04", AmountCents: -1000, Store: "EXAMPLE MARKET"},
		{ID: "r2", BookedOn: "2026-03-04", AmountCents: -1000, Store: "EXAMPLE MARKET"},
	}
	kept, matches := matchReceiptDuplicates(
		[]ParsedRow{receiptRow("2026-03-05", -1000, "EXAMPLE MARKET")}, receipts)
	if len(matches) != 0 || len(kept) != 1 {
		t.Fatalf("ambiguous receipts: kept %+v matches %+v", kept, matches)
	}

	// One receipt, two identical bank rows.
	kept, matches = matchReceiptDuplicates(
		[]ParsedRow{
			receiptRow("2026-03-05", -1000, "EXAMPLE MARKET"),
			receiptRow("2026-03-06", -1000, "EXAMPLE MARKET"),
		}, receipts[:1])
	if len(matches) != 0 || len(kept) != 2 {
		t.Fatalf("ambiguous bank rows: kept %+v matches %+v", kept, matches)
	}
}

func TestPlaceMatches(t *testing.T) {
	cases := []struct {
		store, bank string
		match       bool
	}{
		{"EXAMPLE MARKET 7424 EXAMPLETOWN", "EXAMPLE MARKET", true},
		{"EXAMPLE MARKET 7424 Exampletown", "Example Market GmbH", true},
		{"Amazon", "AMAZON PAYMENTS EUROPE", true},
		{"Bäckerei Beispiel", "BAECKEREI BEISPIEL", true},
		{"EXAMPLE MARKET", "DIFFERENT SHOP", false},
		{"Market", "SUPER MARKET GMBH", false}, // only generic tokens
		{"Penny", "PENNY MARKT 1234", true},
	}
	for _, tc := range cases {
		if got := PlaceMatches(tc.store, tc.bank); got != tc.match {
			t.Fatalf("PlaceMatches(%q, %q) = %v, want %v", tc.store, tc.bank, got, tc.match)
		}
	}
}

func TestConfirmedReceiptAbsorbsExactReimportOnly(t *testing.T) {
	receipts := []ProvisionalReceipt{{
		ID: "r1", BookedOn: "2026-03-04", AmountCents: -2599,
		Store: "Example Market Exampletown", Confirmed: true,
		BankBookedOn: "2026-03-06", BankCounterparty: "EXAMPLE MARKET 7424",
	}}
	// Same booking via a second source: dropped again.
	kept, matches := matchReceiptDuplicates(
		[]ParsedRow{receiptRow("2026-03-06", -2599, "Example Market 7424")}, receipts)
	if len(matches) != 1 || len(kept) != 0 {
		t.Fatalf("exact reimport: kept %+v matches %+v", kept, matches)
	}
	// A genuinely new identical purchase on another day: kept.
	kept, matches = matchReceiptDuplicates(
		[]ParsedRow{receiptRow("2026-03-20", -2599, "EXAMPLE MARKET 7424")}, receipts)
	if len(matches) != 0 || len(kept) != 1 {
		t.Fatalf("new purchase: kept %+v matches %+v", kept, matches)
	}
}
