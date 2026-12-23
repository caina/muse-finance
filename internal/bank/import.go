package bank

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/caina/muse-finance/internal/duckdb"
)

// Report is what one import did, or would do.
type Report struct {
	FileName        string
	FileHash        string
	Source          string
	AccountName     string
	NewAccount      bool
	Rows            int
	PeriodStart     string
	PeriodEnd       string
	AlreadyImported bool
	Imported        int
	Duplicates      int
	// ReceiptDuplicates counts bank rows dropped because a provisional
	// receipt transaction already holds the purchase. It is included in
	// Duplicates.
	ReceiptDuplicates int
}

// Import parses one statement file and, when apply is false, only reports what
// it would do.
func Import(dbPath string, content []byte, fileName string, apply bool) (Report, error) {
	return ImportAccount(dbPath, content, fileName, apply, "")
}

// ImportAccount is Import with an account-name override: the N26 PDF names
// the holder, the CSV names the account ("Account Name"), and the two need
// not agree. The override is how a PDF import lands on the CSV account, so
// dedup keys (which embed the account id) line up across both sources.
func ImportAccount(dbPath string, content []byte, fileName string, apply bool, accountOverride string) (Report, error) {
	parsed, err := DefaultRegistry().Parse(content)
	if err == nil && accountOverride != "" {
		parsed.Account.Name = accountOverride
	}
	if err != nil {
		return Report{}, err
	}

	sum := sha256.Sum256(content)
	from, to := parsed.Period()

	report := Report{
		FileName:    fileName,
		FileHash:    hex.EncodeToString(sum[:]),
		Source:      parsed.Source,
		AccountName: parsed.Account.Name,
		Rows:        len(parsed.Rows),
		PeriodStart: from,
		PeriodEnd:   to,
	}

	accountID, accountName, found, err := findAccount(dbPath, parsed.Account)
	if err != nil {
		return report, err
	}
	if found {
		report.AccountName = accountName
	} else {
		report.NewAccount = true
		accountID = newUUID()
	}

	imported, err := statementExists(dbPath, accountID, report.FileHash)
	if err != nil {
		return report, err
	}
	if imported && found {
		report.AlreadyImported = true
		return report, nil
	}

	// Receipt-first: a bank row that duplicates a provisional receipt
	// transaction (same amount, booking within receipt date -1..+10 days,
	// same place) is dropped and the receipt transaction is confirmed.
	// Ambiguous matches drop nothing. This runs in dry runs too, so the
	// report says what would happen without writing.
	receipts, err := loadProvisionalReceipts(dbPath)
	if err != nil {
		return report, err
	}
	var receiptMatches []receiptMatch
	parsed.Rows, receiptMatches = matchReceiptDuplicates(parsed.Rows, receipts)
	report.ReceiptDuplicates = len(receiptMatches)
	report.Duplicates += len(receiptMatches)

	// A booking whose SEPA end-to-end reference, date and amount already
	// exist on this account is a duplicate even when its description
	// changed between exports (masked ISINs, reworded purpose text) and
	// the dedup key therefore differs. Date and amount are part of the
	// match because some creditors reuse the reference every month.
	// Drop those rows before they can double-enter.
	if found {
		known, err := knownEREFs(dbPath, accountID)
		if err != nil {
			return report, err
		}
		kept := parsed.Rows[:0]
		for _, row := range parsed.Rows {
			if ref := erefOf(row.Description); ref != "" && known[erefKey(ref, row.BookedOn, row.AmountCents)] {
				report.Duplicates++
				continue
			}
			kept = append(kept, row)
		}
		parsed.Rows = kept
	}

	// PDF/CSV overlap guard: a booking already held on this account with
	// the same date, amount and normalised counterparty is a duplicate
	// even if its dedup key differs (counterparty wrapped or truncated
	// differently in the PDF). Multiset: each held row absorbs one
	// incoming row, so two identical purchases still both survive when
	// only one is held.
	if found && parsed.Source == SourceN26PDF {
		held, err := heldBookings(dbPath, accountID)
		if err != nil {
			return report, err
		}
		kept := parsed.Rows[:0]
		for _, row := range parsed.Rows {
			key := bookingKey(row)
			if held[key] > 0 {
				held[key]--
				report.Duplicates++
				continue
			}
			kept = append(kept, row)
		}
		parsed.Rows = kept
	}

	if !apply {
		return report, nil
	}

	if !found {
		script := fmt.Sprintf(
			"INSERT INTO account (id, name, kind, institution, external_ref) VALUES "+
				"('%s', %s, 'bank', %s, %s);\n",
			accountID, quote(parsed.Account.Name), quote(parsed.Account.Institution), quote(parsed.Account.Ref))
		if err := duckdb.Exec(dbPath, script); err != nil {
			return report, err
		}
		report.AccountName = parsed.Account.Name
	}

	statementID := newUUID()
	rows := make([]rowJSON, 0, len(parsed.Rows))
	for _, row := range parsed.Rows {
		rows = append(rows, rowJSON{
			BookedOn:     row.BookedOn,
			ValuedOn:     row.ValuedOn,
			AmountCents:  row.AmountCents,
			Currency:     row.Currency,
			Description:  row.Description,
			Counterparty: row.Counterparty,
			RawExtra:     encodeExtra(row.Extra),
			Occurrence:   row.Occurrence,
			DedupKey:     DedupKey(accountID, row),
		})
	}

	temp, err := writeRows(rows)
	if err != nil {
		return report, err
	}
	defer os.Remove(temp)

	script := importScript(dbPath, temp, parsed, accountID, statementID, fileName, report.FileHash, from, to)
	if err := duckdb.Exec(dbPath, script); err != nil {
		return report, err
	}
	if err := confirmReceipts(dbPath, receiptMatches); err != nil {
		return report, fmt.Errorf("bank rows imported but confirming receipt transactions failed: %w", err)
	}

	inserted, err := countStatement(dbPath, statementID)
	if err != nil {
		return report, err
	}
	report.Imported = inserted
	report.Duplicates += len(parsed.Rows) - inserted

	return report, nil
}

type rowJSON struct {
	BookedOn     string `json:"booked_on"`
	ValuedOn     string `json:"valued_on"`
	AmountCents  int64  `json:"amount_cents"`
	Currency     string `json:"currency"`
	Description  string `json:"description"`
	Counterparty string `json:"counterparty"`
	RawExtra     string `json:"raw_extra"`
	Occurrence   int    `json:"occurrence"`
	DedupKey     string `json:"dedup_key"`
}

func encodeExtra(extra map[string]string) string {
	if len(extra) == 0 {
		return ""
	}
	encoded, err := json.Marshal(extra)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// writeRows hands the rows to DuckDB as JSON, so no value is ever interpolated
// into a statement and no escaping can be got wrong.
func writeRows(rows []rowJSON) (string, error) {
	encoded, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}

	file, err := os.CreateTemp("", "bank-rows-*.json")
	if err != nil {
		return "", err
	}
	defer file.Close()

	if _, err := file.Write(encoded); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	if err := file.Chmod(0o600); err != nil {
		os.Remove(file.Name())
		return "", err
	}

	return file.Name(), nil
}

func importScript(dbPath, tempPath string, parsed ParseResult, accountID, statementID, fileName, fileHash, from, to string) string {
	var b strings.Builder

	b.WriteString("BEGIN;\n")
	fmt.Fprintf(&b, `INSERT INTO statement (id, account_id, source, period_start, period_end, file_name, file_hash)
VALUES ('%s', '%s', %s, CAST(NULLIF(%s, '') AS DATE), CAST(NULLIF(%s, '') AS DATE), %s, %s);`+"\n",
		statementID, accountID, quote(parsed.Source), quote(from), quote(to), quote(fileName), quote(fileHash))

	b.WriteString(`INSERT INTO txn (id, account_id, statement_id, booked_on, valued_on, amount_cents,
    currency, raw_description, raw_counterparty, raw_extra, occurrence, dedup_key)
SELECT uuid(), ` + quote(accountID) + `, ` + quote(statementID) + `,
    CAST(booked_on AS DATE), TRY_CAST(NULLIF(valued_on, '') AS DATE), amount_cents,
    currency, description, NULLIF(counterparty, ''),
    TRY_CAST(NULLIF(raw_extra, '') AS JSON), occurrence, dedup_key
FROM read_json(` + quote(tempPath) + `, columns = {
    booked_on: 'VARCHAR', valued_on: 'VARCHAR', amount_cents: 'BIGINT',
    currency: 'VARCHAR', description: 'VARCHAR', counterparty: 'VARCHAR',
    raw_extra: 'VARCHAR', occurrence: 'INTEGER', dedup_key: 'VARCHAR'
}) ON CONFLICT DO NOTHING;` + "\n")

	// Every new transaction starts with one expense row, the unsplit amount.
	fmt.Fprintf(&b, `INSERT INTO expense (id, txn_id, amount_cents)
SELECT uuid(), id, amount_cents FROM txn WHERE statement_id = '%s';`+"\n", statementID)
	b.WriteString("COMMIT;\n")

	return b.String()
}

func findAccount(dbPath string, identity AccountIdentity) (id, name string, found bool, err error) {
	var rows []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	query := fmt.Sprintf(
		`SELECT id, name FROM account WHERE institution = %s AND name = %s`,
		quote(identity.Institution), quote(identity.Name))
	if identity.Ref != "" {
		query = fmt.Sprintf(
			`SELECT id, name FROM account WHERE institution = %s AND external_ref = %s`,
			quote(identity.Institution), quote(identity.Ref))
	}

	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return "", "", false, err
	}
	if len(rows) == 0 && identity.Ref != "" {
		// The CSV account carries no IBAN ref, so a PDF (which does) must
		// fall back to institution+name before creating a second account.
		query = fmt.Sprintf(
			`SELECT id, name FROM account WHERE institution = %s AND name = %s`,
			quote(identity.Institution), quote(identity.Name))
		if err := duckdb.Query(dbPath, query, &rows); err != nil {
			return "", "", false, err
		}
	}
	switch len(rows) {
	case 0:
		return "", "", false, nil
	case 1:
		return rows[0].ID, rows[0].Name, true, nil
	default:
		return "", "", false, fmt.Errorf("%d accounts match %q at %q; name one is not enough",
			len(rows), identity.Name, identity.Institution)
	}
}

func statementExists(dbPath, accountID, fileHash string) (bool, error) {
	var rows []struct {
		N int `json:"n"`
	}
	query := fmt.Sprintf(`SELECT count(*) AS n FROM statement WHERE account_id = '%s' AND file_hash = '%s'`,
		accountID, fileHash)
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return false, err
	}
	return len(rows) > 0 && rows[0].N > 0, nil
}

func countStatement(dbPath, statementID string) (int, error) {
	var rows []struct {
		N int `json:"n"`
	}
	query := fmt.Sprintf(`SELECT count(*) AS n FROM txn WHERE statement_id = '%s'`, statementID)
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, errors.New("import: could not count the inserted rows")
	}
	return rows[0].N, nil
}

var erefPattern = regexp.MustCompile(`\bEREF:\s*([^\s]+)`)

func erefOf(description string) string {
	match := erefPattern.FindStringSubmatch(description)
	if match == nil {
		return ""
	}
	return match[1]
}

func erefKey(ref, bookedOn string, amountCents int64) string {
	return ref + "\x1f" + bookedOn + "\x1f" + fmt.Sprint(amountCents)
}

// knownEREFs returns every SEPA end-to-end reference already stored for the
// account, keyed with its date and amount.
func knownEREFs(dbPath, accountID string) (map[string]bool, error) {
	var rows []struct {
		Description string `json:"description"`
		BookedOn    string `json:"bookedOn"`
		AmountCents int64  `json:"amountCents"`
	}
	query := fmt.Sprintf(
		`SELECT raw_description AS description,
			strftime(booked_on, '%%Y-%%m-%%d') AS "bookedOn",
			amount_cents AS "amountCents" FROM txn
		 WHERE account_id = '%s' AND raw_description LIKE '%%EREF:%%'`, accountID)
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, row := range rows {
		if ref := erefOf(row.Description); ref != "" {
			known[erefKey(ref, row.BookedOn, row.AmountCents)] = true
		}
	}
	return known, nil
}

func quote(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == 0 {
			return ' '
		}
		return r
	}, value)
	return "'" + strings.ReplaceAll(cleaned, "'", "''") + "'"
}

func newUUID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

func bookingKey(row ParsedRow) string {
	return row.BookedOn + "\x1f" + fmt.Sprint(row.AmountCents) + "\x1f" +
		NormaliseText(row.Counterparty)
}

// heldBookings counts existing bookings per date+amount+counterparty.
func heldBookings(dbPath, accountID string) (map[string]int, error) {
	var rows []struct {
		Counterparty string `json:"counterparty"`
		BookedOn     string `json:"bookedOn"`
		AmountCents  int64  `json:"amountCents"`
	}
	query := fmt.Sprintf(
		`SELECT coalesce(raw_counterparty, '') AS counterparty,
			strftime(booked_on, '%%Y-%%m-%%d') AS "bookedOn",
			amount_cents AS "amountCents" FROM txn
		 WHERE account_id = '%s'`, accountID)
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return nil, err
	}
	held := map[string]int{}
	for _, row := range rows {
		held[bookingKey(ParsedRow{
			BookedOn: row.BookedOn, AmountCents: row.AmountCents,
			Counterparty: row.Counterparty,
		})]++
	}
	return held, nil
}
