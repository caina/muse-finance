package bank

import "fmt"

// Column names as the bank exports them. Columns are resolved by name, never by
// position: the bank may reorder or insert a column between two downloads.
const (
	vbAccountName  = "Bezeichnung Auftragskonto"
	vbAccountIBAN  = "IBAN Auftragskonto"
	vbAccountBIC   = "BIC Auftragskonto"
	vbBankName     = "Bankname Auftragskonto"
	vbBookedOn     = "Buchungstag"
	vbValuedOn     = "Valutadatum"
	vbCounterparty = "Name Zahlungsbeteiligter"
	vbCounterIBAN  = "IBAN Zahlungsbeteiligter"
	vbCounterBIC   = "BIC (SWIFT-Code) Zahlungsbeteiligter"
	vbBookingText  = "Buchungstext"
	vbPurpose      = "Verwendungszweck"
	vbAmount       = "Betrag"
	vbCurrency     = "Waehrung"
	vbBalance      = "Saldo nach Buchung"
	vbNote         = "Bemerkung"
	vbCategory     = "Kategorie"
	vbMarked       = "Gekennzeichneter Umsatz"
	vbCreditorID   = "Glaeubiger ID"
	vbMandate      = "Mandatsreferenz"
)

var volksbankRequired = []string{
	vbAccountName, vbAccountIBAN, vbBookedOn, vbCounterparty, vbPurpose, vbAmount, vbCurrency,
}

var volksbankExtra = []string{
	vbAccountBIC, vbBankName, vbCounterIBAN, vbCounterBIC, vbBookingText,
	vbBalance, vbNote, vbCategory, vbMarked, vbCreditorID, vbMandate,
}

// Volksbank parses the CSV Volksbank and the other German institutes on the
// same export produce.
type Volksbank struct{}

func (Volksbank) Name() string   { return "volksbank" }
func (Volksbank) Source() string { return SourceVolksbankCSV }

func (Volksbank) Detect(content []byte) bool {
	table, err := DecodeCSV(content)
	if err != nil {
		return false
	}
	return len(missingColumns(table, volksbankRequired)) == 0
}

func (v Volksbank) Parse(content []byte) (ParseResult, error) {
	table, err := DecodeCSV(content)
	if err != nil {
		return ParseResult{}, err
	}
	if missing := missingColumns(table, volksbankRequired); len(missing) > 0 {
		return ParseResult{}, fmt.Errorf("missing column(s): %v", missing)
	}
	if len(table.Rows) == 0 {
		return ParseResult{}, fmt.Errorf("the file has a header but no data rows")
	}

	first := table.Rows[0]
	name := fieldAt(first, columnIndex(table, vbAccountName))
	ref := MaskIBAN(fieldAt(first, columnIndex(table, vbAccountIBAN)))
	if name == "" || ref == "" {
		return ParseResult{}, fmt.Errorf("the order account is not named on the rows")
	}

	result := ParseResult{
		Source: SourceVolksbankCSV,
		Account: AccountIdentity{
			Name:        name,
			Institution: fieldAt(first, columnIndex(table, vbBankName)),
			Ref:         ref,
		},
	}

	for number, record := range table.Rows {
		row, err := v.parseRow(table, record)
		if err != nil {
			// +2: one for the header, one because humans count from 1.
			return ParseResult{}, fmt.Errorf("row %d: %w", number+2, err)
		}
		result.Rows = append(result.Rows, row)
	}

	AssignOccurrences(result.Rows)

	return result, nil
}

func (Volksbank) parseRow(table CsvTable, record []string) (ParsedRow, error) {
	bookedOn, err := parseGermanDate(fieldAt(record, columnIndex(table, vbBookedOn)), vbBookedOn)
	if err != nil {
		return ParsedRow{}, err
	}

	amountCents, err := CentsFromGermanDecimal(fieldAt(record, columnIndex(table, vbAmount)))
	if err != nil {
		return ParsedRow{}, fmt.Errorf("%s: %w", vbAmount, err)
	}

	currency := fieldAt(record, columnIndex(table, vbCurrency))
	if currency != "EUR" {
		return ParsedRow{}, fmt.Errorf("%s: unsupported currency %q", vbCurrency, currency)
	}

	// An unreadable value date is not fatal: only the booking date carries the
	// transaction.
	valuedOn, err := parseGermanDate(fieldAt(record, columnIndex(table, vbValuedOn)), vbValuedOn)
	if err != nil {
		valuedOn = ""
	}

	return ParsedRow{
		BookedOn:     bookedOn,
		ValuedOn:     valuedOn,
		AmountCents:  amountCents,
		Currency:     currency,
		Description:  RedactIBAN(fieldAt(record, columnIndex(table, vbPurpose))),
		Counterparty: RedactIBAN(fieldAt(record, columnIndex(table, vbCounterparty))),
		Extra:        collectExtra(table, record, volksbankExtra),
	}, nil
}

func collectExtra(table CsvTable, record []string, columns []string) map[string]string {
	extra := map[string]string{}
	for _, name := range columns {
		value := fieldAt(record, columnIndex(table, name))
		if value == "" {
			continue
		}
		extra[name] = RedactIBAN(value)
	}
	if len(extra) == 0 {
		return nil
	}
	return extra
}
