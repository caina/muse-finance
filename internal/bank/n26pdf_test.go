package bank

import (
	"os/exec"
	"strings"
	"testing"
)

// Synthetic statement text replicating the real layout structure
// (validated 2026-12-23): counterparty/date/amount columns, type line,
// Wertstellung closing each block, page header/footer repeats, a block
// split across pages, no printed balances. Invented values only.
func n26PDFText() string {
	return strings.Join([]string{
		"Vorläufiger Kontoauszug",
		"Nr. 1/2026",
		"01.01.2026 bis 31.01.2026",
		"",
		"Beschreibung                                                                             Verbuchungsdatum                             Betrag",
		"EXAMPLE STORE                                                                             04.01.2026                                  -37,90€",
		"Mastercard • Lebensmittel",
		"Wertstellung 04.01.2026",
		"",
		"EXAMPLE PAYPAL                                                                            05.01.2026                                  -15,00€",
		"Lastschriften",
		"IBAN: LU00 0000 0000 0000 0000 • BIC: EXAMPLEBIC",
		"EXAMPLE-REF-1/PP.0000.PP/. Example purchase",
		"wrapped reference line",
		"Wertstellung 05.01.2026",
		"",
		"EXAMPLE STREAMING                                                                         06.01.2026                                  -12,99€",
		"Mastercard • Freizeit",
		"Ursprungsbetrag 14,00 USD | Wechselkurs 0,92071",
		"Wertstellung 05.01.2026",
		"",
		"EXAMPLE STORE                                                                             07.01.2026                                  +37,90€",
		"Mastercard • Shopping",
		"Wertstellung 06.01.2026",
		"",
		"Von Example Main Account                                                                  08.01.2026                                 +300,00€",
		"Wertstellung 08.01.2026",
		"",
		"An Example Space                                                                          09.01.2026                                 -200,00€",
		"Wertstellung 09.01.2026",
		"",
		// Block split across a page boundary: header, footer, next
		// page header, then the detail lines.
		"EXAMPLE SPLIT STORE                                                                       10.01.2026                                  -9,45€",
		"EXAMPLE HOLDER                                               Kontotyp: Gemeinschaftskonto                                  Erstellt am",
		"EXAMPLE HOLDER TWO                                           IBAN: DE00 1234 5678 9012 3456 78                                  23.01.2026",
		"Example Street 1, 12345 Exampletown                          BIC: EXAMPLEBIC                                               1/2026",
		"N26 Bank SE | Example Street 8, 10179 Berlin, Deutschland | Eingetragen im Handelsregister  1/2",
		"Vorläufiger Kontoauszug",
		"Nr. 1/2026",
		"01.01.2026 bis 31.01.2026",
		"Beschreibung                                                                             Verbuchungsdatum                             Betrag",
		"Mastercard • Lebensmittel",
		"Wertstellung 09.01.2026",
		"EXAMPLE HOLDER                                               Kontotyp: Gemeinschaftskonto                                  Erstellt am",
		"EXAMPLE HOLDER TWO                                           IBAN: DE00 1234 5678 9012 3456 78                                  23.01.2026",
		"N26 Bank SE | Example Street 8, 10179 Berlin, Deutschland",
		"2/2",
	}, "\n")
}

func TestN26PDFParses(t *testing.T) {
	parsed, err := DefaultRegistry().Parse([]byte(n26PDFText()))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != SourceN26PDF {
		t.Fatalf("source = %q", parsed.Source)
	}
	if parsed.Account.Institution != "N26" || !strings.Contains(parsed.Account.Ref, "*") {
		t.Fatalf("account = %+v", parsed.Account)
	}
	if len(parsed.Rows) != 7 {
		t.Fatalf("rows = %d, want 7: %+v", len(parsed.Rows), parsed.Rows)
	}

	store := parsed.Rows[0]
	if store.BookedOn != "2026-01-04" || store.ValuedOn != "2026-01-04" ||
		store.AmountCents != -3790 || store.Extra[n26Type] != "Presentment" ||
		store.Extra["Category"] != "Lebensmittel" {
		t.Fatalf("store row = %+v", store)
	}
	paypal := parsed.Rows[1]
	if paypal.Extra[n26Type] != "Direct Debit" ||
		!strings.Contains(paypal.Extra[n26Reference], "wrapped reference") ||
		strings.Contains(paypal.Extra[n26PartnerIBAN], "0000 0000") {
		t.Fatalf("paypal row = %+v", paypal)
	}
	streaming := parsed.Rows[2]
	if streaming.ValuedOn != "2026-01-05" ||
		!strings.Contains(streaming.Extra["Original Amount"], "14,00 USD") {
		t.Fatalf("streaming row = %+v", streaming)
	}
	refund := parsed.Rows[3]
	if refund.AmountCents != 3790 || refund.Extra[n26Type] != "Presentment Refund" {
		t.Fatalf("refund row = %+v", refund)
	}
	// Von/An prefix stripped so the partner matches the CSV name.
	in := parsed.Rows[4]
	if in.Counterparty != "Example Main Account" || in.Extra[n26Type] != "Credit Transfer" {
		t.Fatalf("internal in row = %+v", in)
	}
	out := parsed.Rows[5]
	if out.Counterparty != "Example Space" || out.Extra[n26Type] != "Debit Transfer" {
		t.Fatalf("internal out row = %+v", out)
	}
	split := parsed.Rows[6]
	if split.Counterparty != "EXAMPLE SPLIT STORE" || split.ValuedOn != "2026-01-09" ||
		split.Extra[n26Type] != "Presentment" || split.Extra[n26Reference] != "" {
		t.Fatalf("split row = %+v", split)
	}
}

func TestN26PDFDedupKeyMatchesCSV(t *testing.T) {
	pdf, err := DefaultRegistry().Parse([]byte(n26PDFText()))
	if err != nil {
		t.Fatal(err)
	}
	csvParsed, err := DefaultRegistry().Parse(n26File())
	if err != nil {
		t.Fatal(err)
	}
	// Same booking (2026-01-04, -37.90, EXAMPLE STORE) in both sources
	// must produce the same dedup key on the same account.
	if DedupKey("acct-1", pdf.Rows[0]) != DedupKey("acct-1", csvParsed.Rows[0]) {
		t.Fatal("PDF and CSV dedup keys differ for the same booking")
	}
}

func TestN26PDFMissingWertstellungRefused(t *testing.T) {
	broken := strings.Replace(n26PDFText(), "Wertstellung 04.01.2026\n", "", 1)
	if _, err := DefaultRegistry().Parse([]byte(broken)); err == nil ||
		!strings.Contains(err.Error(), "Wertstellung") {
		t.Fatalf("err = %v, want Wertstellung refusal", err)
	}
}

func TestN26PDFOutsidePeriodRefused(t *testing.T) {
	broken := strings.Replace(n26PDFText(), "04.01.2026                                  -37,90€",
		"04.02.2026                                  -37,90€", 1)
	if _, err := DefaultRegistry().Parse([]byte(broken)); err == nil ||
		!strings.Contains(err.Error(), "outside statement period") {
		t.Fatalf("err = %v, want period refusal", err)
	}
}

// A minimal hand-built PDF proves the pdftotext path end to end. Skipped
// where poppler is absent (CI installs it or this test no-ops).
func TestN26PDFBinaryViaPdftotext(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	lines := []string{
		"Vorl\344ufiger Kontoauszug N26",
		"01.01.2026 bis 31.01.2026",
		"EXAMPLE STORE          04.01.2026          -37,90\200",
		"Mastercard - Lebensmittel",
		"Wertstellung 04.01.2026",
	}
	var content strings.Builder
	content.WriteString("BT /F1 10 Tf 40 800 Td 14 TL\n")
	for _, line := range lines {
		content.WriteString("(" + line + ") Tj T*\n")
	}
	content.WriteString("ET")
	stream := content.String()
	pdf := "%PDF-1.4\n" +
		"1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n" +
		"2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]" +
		"/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj\n" +
		"4 0 obj<</Length " + itoa(len(stream)) + ">>stream\n" + stream + "\nendstream endobj\n" +
		"5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>endobj\n" +
		"trailer<</Root 1 0 R>>\n%%EOF\n"

	parsed, err := DefaultRegistry().Parse([]byte(pdf))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Rows) != 1 || parsed.Rows[0].AmountCents != -3790 {
		t.Fatalf("rows = %+v", parsed.Rows)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
