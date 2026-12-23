// Package bank parses the statement files the banks export and writes their
// rows into the ledger. It is a port of money_app's file_parser: the column
// names, the decimal and date conventions, the masked IBANs and the dedup key
// are the same, because the ledger they fill is the same one.
package bank

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Source values persisted in statement.source. They are part of the schema.
const (
	SourceVolksbankCSV = "volksbank_csv"
	SourceN26CSV       = "n26_csv"
)

// AccountIdentity is the order account a file belongs to, as the file says it.
type AccountIdentity struct {
	Name        string
	Institution string
	// Ref is the masked IBAN. Empty when the source exports none.
	Ref string
}

// ParsedRow is one normalised bank row. Every parser emits this and nothing
// downstream knows which bank it came from.
type ParsedRow struct {
	BookedOn     string // YYYY-MM-DD
	ValuedOn     string // YYYY-MM-DD or ""
	AmountCents  int64
	Currency     string
	Description  string
	Counterparty string
	Extra        map[string]string
	DedupKey     string
	Occurrence   int
}

// ParseResult is everything one file produced.
type ParseResult struct {
	Source  string
	Account AccountIdentity
	Rows    []ParsedRow
}

// Period is the span the rows cover, for statement.period_start/period_end.
func (r ParseResult) Period() (string, string) {
	from, to := "", ""
	for _, row := range r.Rows {
		if from == "" || row.BookedOn < from {
			from = row.BookedOn
		}
		if to == "" || row.BookedOn > to {
			to = row.BookedOn
		}
	}
	return from, to
}

// Parser knows what one source's fields mean. Format mechanics are shared.
type Parser interface {
	Name() string
	Source() string
	Detect(content []byte) bool
	Parse(content []byte) (ParseResult, error)
}

// Registry picks a parser by content, never by filename: the same export is
// routinely called export.csv, and a file that cannot be identified is refused
// rather than guessed at.
type Registry struct {
	parsers []Parser
}

func NewRegistry(parsers ...Parser) *Registry { return &Registry{parsers: parsers} }

// DefaultRegistry is the two CSV sources this pipeline knows.
func DefaultRegistry() *Registry {
	return NewRegistry(Volksbank{}, N26{}, N26PDF{})
}

func (r *Registry) Detect(content []byte) (Parser, error) {
	for _, parser := range r.parsers {
		if parser.Detect(content) {
			return parser, nil
		}
	}
	return nil, errors.New("bank: the file is not a Volksbank CSV, N26 CSV or N26 balance-statement PDF")
}

func (r *Registry) Parse(content []byte) (ParseResult, error) {
	parser, err := r.Detect(content)
	if err != nil {
		return ParseResult{}, err
	}
	return parser.Parse(content)
}

// CsvTable is the decoded file: a header and the rows beneath it.
type CsvTable struct {
	Header    []string
	Rows      [][]string
	Delimiter rune
}

var delimiters = []rune{';', ',', '\t', '|'}

// DecodeCSV handles the mechanics every bank export shares: a byte order mark,
// a delimiter sniffed from the header only (German data is full of decimal
// commas), CRLF, and ragged rows.
func DecodeCSV(content []byte) (CsvTable, error) {
	text := strings.TrimPrefix(string(content), "\ufeff")
	if strings.TrimSpace(text) == "" {
		return CsvTable{}, errors.New("csv: the file is empty")
	}

	delimiter, err := sniffDelimiter(text)
	if err != nil {
		return CsvTable{}, err
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	records, err := reader.ReadAll()
	if err != nil {
		return CsvTable{}, fmt.Errorf("csv: %w", err)
	}
	if len(records) == 0 {
		return CsvTable{}, errors.New("csv: the file is empty")
	}

	header := make([]string, len(records[0]))
	for i, name := range records[0] {
		header[i] = strings.TrimSpace(name)
	}

	return CsvTable{Header: header, Rows: records[1:], Delimiter: delimiter}, nil
}

func sniffDelimiter(text string) (rune, error) {
	line := text
	if end := strings.IndexAny(text, "\r\n"); end >= 0 {
		line = text[:end]
	}

	best, bestCount := rune(0), 0
	for _, candidate := range delimiters {
		count := strings.Count(line, string(candidate))
		if count > bestCount {
			best, bestCount = candidate, count
		}
	}
	if bestCount == 0 {
		return 0, errors.New("csv: no delimiter found in the header line")
	}

	return best, nil
}

func columnIndex(table CsvTable, name string) int {
	for i, column := range table.Header {
		if column == name {
			return i
		}
	}
	return -1
}

func missingColumns(table CsvTable, wanted []string) []string {
	var missing []string
	for _, name := range wanted {
		if columnIndex(table, name) < 0 {
			missing = append(missing, name)
		}
	}
	return missing
}

func fieldAt(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

var (
	germanDate  = regexp.MustCompile(`^(\d{2})\.(\d{2})\.(\d{4})$`)
	isoDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	germanMoney = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	decimal     = regexp.MustCompile(`^(-?)(\d+)(?:\.(\d+))?$`)
)

func parseGermanDate(value, column string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("%s: empty date", column)
	}
	match := germanDate.FindStringSubmatch(value)
	if match == nil {
		return "", fmt.Errorf("%s: invalid date %q, want DD.MM.YYYY", column, value)
	}
	iso := match[3] + "-" + match[2] + "-" + match[1]
	if !isoDate.MatchString(iso) {
		return "", fmt.Errorf("%s: invalid date %q", column, value)
	}
	return iso, nil
}

func parseISODate(value, column string) (string, error) {
	if !isoDate.MatchString(value) {
		return "", fmt.Errorf("%s: invalid date %q, want YYYY-MM-DD", column, value)
	}
	return value, nil
}

// CentsFromGermanDecimal reads "1.234,56" and "-37,90". The conversion is done
// on the digits, not through a float, so a cent cannot drift.
func CentsFromGermanDecimal(input string) (int64, error) {
	cleaned := strings.TrimSpace(input)
	cleaned = regexp.MustCompile(`(?i)\s*EUR\s*$`).ReplaceAllString(cleaned, "")
	cleaned = strings.ReplaceAll(cleaned, "\u00a0", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	cleaned = strings.ReplaceAll(cleaned, ",", ".")

	if cleaned == "" || cleaned == "-" || cleaned == "." {
		return 0, fmt.Errorf("invalid German amount %q", input)
	}
	if !germanMoney.MatchString(cleaned) {
		return 0, fmt.Errorf("invalid German amount %q", input)
	}

	negative := strings.HasPrefix(cleaned, "-")
	cleaned = strings.TrimPrefix(cleaned, "-")

	whole, fraction := cleaned, ""
	if dot := strings.Index(cleaned, "."); dot >= 0 {
		whole, fraction = cleaned[:dot], cleaned[dot+1:]
	}

	cents, err := decimalToCents(whole, fraction)
	if err != nil {
		return 0, err
	}
	if negative {
		cents = -cents
	}

	return cents, nil
}

// CentsFromDecimal reads "-37.9" and "150.00": N26 writes a dot decimal and
// drops a trailing zero on whole euros.
func CentsFromDecimal(value string) (int64, error) {
	match := decimal.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0, fmt.Errorf("invalid amount %q", value)
	}

	cents, err := decimalToCents(match[2], match[3])
	if err != nil {
		return 0, err
	}
	if match[1] == "-" {
		cents = -cents
	}

	return cents, nil
}

// decimalToCents keeps two fraction digits and rounds the third half up.
func decimalToCents(whole, fraction string) (int64, error) {
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q is too large", whole)
	}
	if units > math.MaxInt64/100 {
		return 0, fmt.Errorf("amount %q is too large", whole)
	}

	padded := fraction + "000"
	tens, _ := strconv.ParseInt(padded[:2], 10, 64)
	cents := units*100 + tens
	if padded[2] >= '5' {
		cents++
	}

	return cents, nil
}

var (
	ibanShape = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b`)
	anyIBAN   = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b`)
	reference = regexp.MustCompile(`\b(EREF|MREF|CRED|KREF|IBAN|BIC)(\s*:\s*)[^\s]+`)
)

// MaskIBAN keeps enough of an account number to tell two accounts apart.
func MaskIBAN(value string) string {
	if strings.TrimSpace(value) == "" || !ibanShape.MatchString(value) {
		return value
	}

	compact := strings.Join(strings.Fields(value), "")
	if len(compact) < 12 {
		return value
	}

	return compact[:4] + strings.Repeat("*", len(compact)-8) + compact[len(compact)-4:]
}

// RedactIBAN masks every IBAN-shaped run inside free text. A statement's
// purpose text routinely carries the counterparty's account number.
func RedactIBAN(text string) string {
	return anyIBAN.ReplaceAllStringFunc(text, MaskIBAN)
}

// NormaliseText reduces a description to the part that identifies one
// transaction: upper case, SEPA reference values dropped, IBAN/ISIN-shaped
// tokens masked (so a description stored before masking existed normalises
// to the same text as its masked twin), whitespace collapsed.
func NormaliseText(text string) string {
	normalised := reference.ReplaceAllString(RedactIBAN(text), "$1")
	return strings.Join(strings.Fields(strings.ToUpper(normalised)), " ")
}

// PackCSV exists so the tests can build a file without argument juggling.
func PackCSV(rows [][]string, delimiter rune) []byte {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.Comma = delimiter
	_ = writer.WriteAll(rows)
	return buffer.Bytes()
}
