package bank

import "fmt"

// N26's CSV columns. N26 has no purpose column: the partner name is the whole
// description for a card presentment.
const (
	n26BookedOn     = "Booking Date"
	n26ValuedOn     = "Value Date"
	n26PartnerName  = "Partner Name"
	n26PartnerIBAN  = "Partner Iban"
	n26Type         = "Type"
	n26Reference    = "Payment Reference"
	n26AccountName  = "Account Name"
	n26Amount       = "Amount (EUR)"
	n26OriginalAmt  = "Original Amount"
	n26OriginalCur  = "Original Currency"
	n26ExchangeRate = "Exchange Rate"
	n26Institution  = "N26"
)

var n26Required = []string{n26BookedOn, n26PartnerName, n26AccountName, n26Amount}

// Type is N26's own classification of the row, which a later rule may use the
// way the Volksbank rule reads its Kategorie.
var n26Extra = []string{
	n26PartnerIBAN, n26Type, n26Reference, n26AccountName,
	n26OriginalAmt, n26OriginalCur, n26ExchangeRate,
}

// N26 parses the statement CSV N26 exports.
type N26 struct{}

func (N26) Name() string   { return "n26" }
func (N26) Source() string { return SourceN26CSV }

func (N26) Detect(content []byte) bool {
	table, err := DecodeCSV(content)
	if err != nil {
		return false
	}
	return len(missingColumns(table, n26Required)) == 0
}

func (n N26) Parse(content []byte) (ParseResult, error) {
	table, err := DecodeCSV(content)
	if err != nil {
		return ParseResult{}, err
	}
	if missing := missingColumns(table, n26Required); len(missing) > 0 {
		return ParseResult{}, fmt.Errorf("missing column(s): %v", missing)
	}
	if len(table.Rows) == 0 {
		return ParseResult{}, fmt.Errorf("the file has a header but no data rows")
	}

	first := table.Rows[0]
	accountName := fieldAt(first, columnIndex(table, n26AccountName))
	if accountName == "" {
		return ParseResult{}, fmt.Errorf("the order account is not named on the rows")
	}

	// N26 exports no account number, so the account label is the identity: a
	// masked IBAN would be invented, and a second N26 account would fold into
	// the first.
	result := ParseResult{
		Source: SourceN26CSV,
		Account: AccountIdentity{
			Name:        accountName,
			Institution: n26Institution,
		},
	}

	for number, record := range table.Rows {
		row, err := n.parseRow(table, record)
		if err != nil {
			return ParseResult{}, fmt.Errorf("row %d: %w", number+2, err)
		}
		result.Rows = append(result.Rows, row)
	}

	AssignOccurrences(result.Rows)

	return result, nil
}

func (N26) parseRow(table CsvTable, record []string) (ParsedRow, error) {
	bookedOn, err := parseISODate(fieldAt(record, columnIndex(table, n26BookedOn)), n26BookedOn)
	if err != nil {
		return ParsedRow{}, err
	}

	amountCents, err := CentsFromDecimal(fieldAt(record, columnIndex(table, n26Amount)))
	if err != nil {
		return ParsedRow{}, fmt.Errorf("%s: %w", n26Amount, err)
	}

	valuedOn, err := parseISODate(fieldAt(record, columnIndex(table, n26ValuedOn)), n26ValuedOn)
	if err != nil {
		valuedOn = ""
	}

	partner := RedactIBAN(fieldAt(record, columnIndex(table, n26PartnerName)))

	return ParsedRow{
		BookedOn:     bookedOn,
		ValuedOn:     valuedOn,
		AmountCents:  amountCents,
		Currency:     "EUR",
		Description:  partner,
		Counterparty: partner,
		Extra:        collectExtra(table, record, n26Extra),
	}, nil
}
