package bank

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// SourceN26PDF is statement.source for the monthly balance-statement PDF.
const SourceN26PDF = "n26_pdf"

// N26PDF parses the monthly balance statement (Kontoauszug) PDF N26 offers
// in the app, as opposed to the web-only CSV activity report. Text comes
// from pdftotext -layout when the input is a PDF; pre-extracted text is
// accepted as-is, which is also how the tests feed it.
//
// Real layout (validated 2026-12-23 against a December statement):
//
//	Vorläufiger Kontoauszug
//	Nr. 12/2026
//	01.12.2026 bis 31.12.2026
//	Beschreibung        Verbuchungsdatum        Betrag
//	EXAMPLE STORE       01.12.2026              -28,19€
//	Mastercard • Lebensmittel
//	Wertstellung 01.12.2026
//
//	EXAMPLE PAYPAL      01.12.2026              -15,00€
//	Lastschriften
//	IBAN: LU00... • BIC: EXAMPLE
//	reference lines may wrap
//	Wertstellung 01.12.2026
//
// Internal transfers name the other account with a Von/An prefix
// ("Von Main Account", +300,00€, no type line). Every page repeats the
// header and a footer with holder, Kontotyp, IBAN and the bank imprint;
// a transaction block may split across a page boundary. Legal pages
// follow the transactions. Crucially the statement prints NO opening or
// closing balance, so reconciliation is structural instead: every
// transaction block must end in a Wertstellung line, the counts must
// agree, and every booking must fall inside the stated period. If a
// future statement does print balances, they are reconciled too.
//
// Dedup compatibility: Description and Counterparty are the counterparty
// alone (Von/An stripped, matching the CSV Partner Name), so DedupKey
// matches the CSV row for the same booking. Type is mapped to the CSV
// vocabulary (Presentment, Presentment Refund, Direct Debit, Credit
// Transfer, Debit Transfer); the N26 category after "•" and reference
// detail go to Extra, never into Description.
type N26PDF struct{}

func (N26PDF) Name() string   { return "n26-pdf" }
func (N26PDF) Source() string { return SourceN26PDF }

func (N26PDF) Detect(content []byte) bool {
	if bytes.HasPrefix(content, []byte("%PDF")) {
		text, err := pdfText(content)
		if err != nil {
			return false
		}
		return looksLikeN26Statement(text)
	}
	return looksLikeN26Statement(string(content))
}

func looksLikeN26Statement(text string) bool {
	upper := strings.ToUpper(text)
	if !strings.Contains(upper, "N26") {
		return false
	}
	return strings.Contains(upper, "KONTOAUSZUG") ||
		strings.Contains(upper, "BALANCE STATEMENT")
}

// pdfText shells out to poppler's pdftotext, the one external tool this
// parser needs; no Go PDF dependency is added for a monthly file.
func pdfText(content []byte) (string, error) {
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", errors.New("n26-pdf: pdftotext (poppler-utils) is not installed; install it or pass pre-extracted text")
	}
	cmd := exec.Command(path, "-layout", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(content)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("n26-pdf: pdftotext failed: %v: %s", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

var (
	// Counterparty, booking date, signed amount with € and no space.
	pdfTxnLine = regexp.MustCompile(`^(.+?)\s{2,}(\d{2}\.\d{2}\.\d{4})\s+([+-][\d.]+,\d{2})€\s*$`)
	pdfPeriod  = regexp.MustCompile(`(\d{2}\.\d{2}\.\d{4})\s+bis\s+(\d{2}\.\d{2}\.\d{4})`)
	pdfValue   = regexp.MustCompile(`^Wertstellung\s+(\d{2}\.\d{2}\.\d{4})\s*$`)
	pdfIBAN    = regexp.MustCompile(`\bDE\d{2}(?: ?\d{4}){4} ?\d{2}\b`)
	pdfAmount  = regexp.MustCompile(`([+-]?\d{1,3}(?:\.\d{3})*,\d{2})\s*(?:€|EUR)?\s*$`)
	pdfPageNum = regexp.MustCompile(`(?:^|\s)\d+/\d+\s*$`)
)

// Page header/footer and legal-page lines that must never become detail.
func isPDFNoise(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "vorläufiger kontoauszug"),
		strings.HasPrefix(lower, "kontoauszug"),
		strings.HasPrefix(lower, "nr. "),
		strings.HasPrefix(lower, "beschreibung"),
		pdfPeriod.MatchString(trimmed),
		strings.Contains(lower, "kontotyp:"),
		strings.Contains(lower, "erstellt am"),
		strings.HasPrefix(lower, "n26 bank se |"),
		strings.Contains(lower, "handelsregister"),
		strings.Contains(lower, "ust-id:"),
		strings.Contains(lower, "bundesanstalt"),
		strings.Contains(lower, "vierteljährlicher rechnungsabschluss"),
		pdfPageNum.MatchString(trimmed):
		return true
	}
	return false
}

func balanceAfter(text string, labels ...string) (int64, bool) {
	for _, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		for _, label := range labels {
			if strings.Contains(lower, label) {
				if m := pdfAmount.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
					if cents, err := CentsFromGermanDecimal(m[1]); err == nil {
						return cents, true
					}
				}
			}
		}
	}
	return 0, false
}

func (N26PDF) Parse(content []byte) (ParseResult, error) {
	text := string(content)
	if bytes.HasPrefix(content, []byte("%PDF")) {
		extracted, err := pdfText(content)
		if err != nil {
			return ParseResult{}, err
		}
		text = extracted
	}
	if !looksLikeN26Statement(text) {
		return ParseResult{}, errors.New("n26-pdf: not an N26 balance statement")
	}

	periodStart, periodEnd := "", ""
	if m := pdfPeriod.FindStringSubmatch(text); m != nil {
		var err error
		if periodStart, err = parseGermanDate(m[1], "period start"); err != nil {
			return ParseResult{}, err
		}
		if periodEnd, err = parseGermanDate(m[2], "period end"); err != nil {
			return ParseResult{}, err
		}
	}

	// Account identity: the footer IBAN (masked) is the ref; the holder
	// name only names a NEW account, -account overrides it to match the
	// CSV account name.
	ref := ""
	if m := pdfIBAN.FindString(text); m != "" {
		ref = MaskIBAN(m)
	}
	result := ParseResult{
		Source: SourceN26PDF,
		Account: AccountIdentity{
			Name:        "N26",
			Institution: n26Institution,
			Ref:         ref,
		},
	}

	var current *ParsedRow
	var detail []string
	valueDates := 0
	inFooter := false
	flush := func() {
		if current == nil {
			return
		}
		classifyPDFDetail(current, detail)
		result.Rows = append(result.Rows, *current)
		current = nil
		detail = nil
	}

	for _, line := range strings.Split(text, "\n") {
		// Footer block (holder, Kontotyp, IBAN, imprint, page number)
		// can land inside a transaction split across pages.
		if strings.Contains(strings.ToLower(line), "kontotyp:") {
			inFooter = true
			continue
		}
		if inFooter {
			if pdfPageNum.MatchString(strings.TrimSpace(line)) {
				inFooter = false
			}
			continue
		}
		if m := pdfTxnLine.FindStringSubmatch(line); m != nil {
			flush()
			bookedOn, err := parseGermanDate(m[2], "booking date")
			if err != nil {
				return ParseResult{}, err
			}
			cents, err := CentsFromGermanDecimal(strings.TrimPrefix(m[3], "+"))
			if err != nil {
				return ParseResult{}, fmt.Errorf("n26-pdf: amount on %s: %w", bookedOn, err)
			}
			partner := strings.Join(strings.Fields(m[1]), " ")
			// Internal transfers: "Von Main Account" / "An Urlaubs
			// Space" — the CSV Partner Name drops the prefix.
			internal := false
			for _, prefix := range []string{"Von ", "An "} {
				if strings.HasPrefix(partner, prefix) {
					partner = strings.TrimPrefix(partner, prefix)
					internal = true
				}
			}
			partner = RedactIBAN(partner)
			current = &ParsedRow{
				BookedOn:     bookedOn,
				AmountCents:  cents,
				Currency:     "EUR",
				Description:  partner,
				Counterparty: partner,
				Extra:        map[string]string{},
			}
			if internal {
				if cents >= 0 {
					current.Extra[n26Type] = "Credit Transfer"
				} else {
					current.Extra[n26Type] = "Debit Transfer"
				}
			}
			continue
		}
		if current == nil {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if m := pdfValue.FindStringSubmatch(trimmed); m != nil {
			valuedOn, err := parseGermanDate(m[1], "value date")
			if err != nil {
				return ParseResult{}, err
			}
			current.ValuedOn = valuedOn
			valueDates++
			flush()
			continue
		}
		if isPDFNoise(line) {
			continue
		}
		detail = append(detail, trimmed)
	}
	flush()

	if len(result.Rows) == 0 {
		return ParseResult{}, errors.New("n26-pdf: no transaction lines recognised; layout may differ")
	}
	// Structural reconciliation: no balances are printed, so every block
	// must have closed with a Wertstellung and every booking must lie
	// inside the statement period. A missed or double-read line breaks
	// one of these instead of importing silently.
	if valueDates != len(result.Rows) {
		return ParseResult{}, fmt.Errorf(
			"n26-pdf: %d transactions but %d Wertstellung lines; refusing to import unreconciled",
			len(result.Rows), valueDates)
	}
	if periodStart != "" {
		for _, row := range result.Rows {
			if row.BookedOn < periodStart || row.BookedOn > periodEnd {
				return ParseResult{}, fmt.Errorf(
					"n26-pdf: booking %s outside statement period %s..%s; refusing to import",
					row.BookedOn, periodStart, periodEnd)
			}
		}
	}
	// If balances ever are printed, they must reconcile too.
	opening, okOpen := balanceAfter(text, "anfangssaldo", "opening balance")
	closing, okClose := balanceAfter(text, "endsaldo", "closing balance", "neuer saldo")
	if okOpen && okClose {
		var sum int64
		for _, row := range result.Rows {
			sum += row.AmountCents
		}
		if opening+sum != closing {
			return ParseResult{}, fmt.Errorf(
				"n26-pdf: reconciliation failed: opening %d + transactions %d != closing %d (cents); refusing to import",
				opening, sum, closing)
		}
	}

	AssignOccurrences(result.Rows)
	return result, nil
}

// classifyPDFDetail maps the detail lines under a transaction to the CSV
// Type vocabulary and keeps reference text in Extra.
func classifyPDFDetail(row *ParsedRow, detail []string) {
	var reference []string
	for _, line := range detail {
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "mastercard"):
			if row.AmountCents >= 0 {
				row.Extra[n26Type] = "Presentment Refund"
			} else {
				row.Extra[n26Type] = "Presentment"
			}
			if _, category, ok := strings.Cut(line, "•"); ok {
				row.Extra["Category"] = strings.TrimSpace(category)
			}
		case strings.HasPrefix(lower, "lastschriften"):
			row.Extra[n26Type] = "Direct Debit"
		case strings.HasPrefix(lower, "ursprungsbetrag"):
			row.Extra["Original Amount"] = strings.TrimSpace(strings.TrimPrefix(line, "Ursprungsbetrag"))
		case strings.HasPrefix(lower, "iban:"):
			// Partner IBAN/BIC detail; masked like the CSV parser.
			row.Extra[n26PartnerIBAN] = RedactIBAN(line)
		default:
			reference = append(reference, line)
		}
	}
	if len(reference) > 0 {
		row.Extra[n26Reference] = RedactIBAN(strings.Join(reference, " "))
	}
}
