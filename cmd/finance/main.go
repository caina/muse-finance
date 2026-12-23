// Command finance builds and verifies the JSON read model the Space renders.
//
// Two verbs, deliberately:
//
//	finance build  -db ledger.duckdb -manifest-sha <64hex> -out dist/read-model.json
//	finance verify -file dist/read-model.json
//
// build never prints amounts, only counts and a hash, because the terminal is
// the easiest place for financial data to leak into a transcript.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/caina/muse-finance/internal/bank"
	"github.com/caina/muse-finance/internal/dedupe"
	"github.com/caina/muse-finance/internal/duckdb"
	"github.com/caina/muse-finance/internal/export"
	"github.com/caina/muse-finance/internal/purchases"
	"github.com/caina/muse-finance/internal/push"
	"github.com/caina/muse-finance/internal/readmodel"
	"github.com/caina/muse-finance/internal/receipt"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "build":
		err = build(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	case "export":
		err = runExport(os.Args[2:])
	case "chunks":
		err = runChunks(os.Args[2:])
	case "receipt":
		err = runReceipt(os.Args[2:])
	case "bank":
		err = runBank(os.Args[2:])
	case "dedupe":
		err = runDedupe(os.Args[2:])
	case "help", "-h", "--help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "finance:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `finance — build and verify the Space read model

  finance build  -db <duckdb file> -manifest-sha <64 hex> [-generation 1]
                 [-sql sql] [-out dist/read-model.json] [-commit <sha>]
  finance verify -file <read model.json>
  finance export -db <duckdb file> [-generation 1] [-sql sql] [-out dist/export]
  finance chunks [-file dist/read-model.json] [-out dist/push] [-months-per-chunk 6]
  finance receipt -file receipt.json -db <duckdb file> [-apply]
  finance bank -file statement.csv|statement.pdf -db <duckdb file> [-apply] [-account <name>]
  finance dedupe -db <duckdb file> [-apply]
`)
}

func build(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	db := fs.String("db", "", "DuckDB file to read (keep it outside the repository)")
	sqlDir := fs.String("sql", "sql", "directory holding months.sql and categories.sql")
	out := fs.String("out", "dist/read-model.json", "where to write the read model")
	generation := fs.Int64("generation", 1, "canonical generation number")
	manifest := fs.String("manifest-sha", "", "generation manifest sha256, 64 lowercase hex")
	commit := fs.String("commit", "", "pipeline git sha; defaults to git rev-parse --short HEAD")
	purchasesFile := fs.String("purchases", "", "owner-declared purchases JSON (private, beside the ledger)")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *db == "" {
		return errors.New("-db is required")
	}
	if *manifest == "" {
		return errors.New("-manifest-sha is required")
	}
	if *commit == "" {
		*commit = gitShort()
	}
	if err := guardOutputPath(*out); err != nil {
		return err
	}

	monthsSQL, err := os.ReadFile(filepath.Join(*sqlDir, "months.sql"))
	if err != nil {
		return err
	}
	categoriesSQL, err := os.ReadFile(filepath.Join(*sqlDir, "categories.sql"))
	if err != nil {
		return err
	}
	expensesSQL, err := os.ReadFile(filepath.Join(*sqlDir, "expenses.sql"))
	if err != nil {
		return err
	}
	incomeSQL, err := os.ReadFile(filepath.Join(*sqlDir, "income.sql"))
	if err != nil {
		return err
	}

	var months []readmodel.MonthRow
	if err := duckdb.Query(*db, string(monthsSQL), &months); err != nil {
		return fmt.Errorf("months: %w", err)
	}
	var categories []readmodel.CategoryRow
	if err := duckdb.Query(*db, string(categoriesSQL), &categories); err != nil {
		return fmt.Errorf("categories: %w", err)
	}
	var expenses []readmodel.ExpenseRow
	if err := duckdb.Query(*db, string(expensesSQL), &expenses); err != nil {
		return fmt.Errorf("expenses: %w", err)
	}
	var income []readmodel.IncomeRow
	if err := duckdb.Query(*db, string(incomeSQL), &income); err != nil {
		return fmt.Errorf("income: %w", err)
	}

	model := readmodel.Assemble(readmodel.Source{
		Generation:     *generation,
		ManifestSha256: *manifest,
		PipelineCommit: *commit,
	}, months, categories, expenses, income)

	if *purchasesFile != "" {
		config, err := purchases.Load(*purchasesFile)
		if err != nil {
			return err
		}
		model.Purchases = purchases.Compute(config, expenses)
		model.Subscriptions = purchases.ComputeSubscriptions(config, expenses, time.Now())
	}

	if err := readmodel.Validate(model); err != nil {
		return err
	}

	encoded, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, encoded, 0o600); err != nil {
		return err
	}

	sum := sha256.Sum256(encoded)
	digest := hex.EncodeToString(sum[:])
	if err := os.WriteFile(*out+".sha256", []byte(digest+"\n"), 0o600); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n  months: %d, category rows: %d\n  sha256: %s\n",
		*out, len(model.Months), len(categories), digest)

	return nil
}

func verify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	file := fs.String("file", "", "read model to verify")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return errors.New("-file is required")
	}

	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()

	model, err := readmodel.Decode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}

	fmt.Printf("%s: ok — %d months, generation %d, built %s\n",
		*file, len(model.Months), model.Source.Generation, model.GeneratedAt)

	return nil
}

// runExport writes the spreadsheet the owner keeps in Drive: one row per
// expense split plus a manifest with the checksum and control total. It prints
// counts and hashes only — never an amount.
func runExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	db := fs.String("db", "", "DuckDB file to read (keep it outside the repository)")
	sqlDir := fs.String("sql", "sql", "directory holding expenses_export.sql")
	out := fs.String("out", "dist/export", "directory for expenses.csv and manifest.json")
	generation := fs.Int64("generation", 1, "canonical generation number")
	commit := fs.String("commit", "", "pipeline git sha; defaults to git rev-parse --short HEAD")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *db == "" {
		return errors.New("-db is required")
	}
	if *commit == "" {
		*commit = gitShort()
	}
	if err := guardOutputPath(*out); err != nil {
		return err
	}

	query, err := os.ReadFile(filepath.Join(*sqlDir, "expenses_export.sql"))
	if err != nil {
		return err
	}

	data, err := duckdb.CSV(*db, string(query))
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}

	manifest, err := export.Write(*out, data, export.Source{
		Generation:     *generation,
		PipelineCommit: *commit,
	})
	if err != nil {
		return err
	}

	fmt.Printf("wrote %s and %s\n  rows: %d, sha256: %s\n  manifest: %s\n",
		filepath.Join(*out, export.FileName),
		filepath.Join(*out, export.XLSXName),
		manifest.Files[0].Rows,
		manifest.Files[0].Sha256,
		filepath.Join(*out, export.ManifestName))

	return nil
}

// runChunks cuts the read model into the payloads the Space's push action
// takes, so a whole history can be imported one call at a time.
func runChunks(args []string) error {
	fs := flag.NewFlagSet("chunks", flag.ContinueOnError)
	file := fs.String("file", "dist/read-model.json", "read model to split")
	out := fs.String("out", "dist/push", "directory for chunk-*.json and plan.json")
	perChunk := fs.Int("months-per-chunk", 6, "months in each action call")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := guardOutputPath(*out); err != nil {
		return err
	}

	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()

	model, err := readmodel.Decode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}

	chunks, err := push.Split(model, *perChunk)
	if err != nil {
		return err
	}
	plan, err := push.Write(*out, chunks, model.Source, *perChunk)
	if err != nil {
		return err
	}

	fmt.Printf("wrote %d chunks of at most %d months into %s\n  months: %d, plan: %s\n",
		len(plan.Chunks), *perChunk, *out, plan.Months, filepath.Join(*out, "plan.json"))

	return nil
}

// runBank parses one statement and, with -apply, writes its rows. A dry run is
// the default: importing is the one operation that grows the ledger.
func runBank(args []string) error {
	fs := flag.NewFlagSet("bank", flag.ContinueOnError)
	file := fs.String("file", "", "statement file from the bank")
	db := fs.String("db", "", "DuckDB ledger to import into")
	apply := fs.Bool("apply", false, "write the rows (default is a dry run)")
	account := fs.String("account", "", "existing account name to import into (N26 PDF holder name may differ from the CSV account name)")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || *db == "" {
		return errors.New("-file and -db are required")
	}

	content, err := os.ReadFile(*file)
	if err != nil {
		return err
	}

	report, err := bank.ImportAccount(*db, content, filepath.Base(*file), *apply, *account)
	if err != nil {
		return err
	}

	fmt.Printf("%s · %s · %d rows · %s → %s\n",
		report.Source, report.AccountName, report.Rows, report.PeriodStart, report.PeriodEnd)

	switch {
	case report.AlreadyImported:
		fmt.Printf("  already imported (hash %s)\n", report.FileHash[:12])
	case !*apply:
		extra := ""
		if report.NewAccount {
			extra = ", would create the account"
		}
		fmt.Printf("  dry run: nothing written%s; %d duplicates (%d already held as receipt transactions); pass -apply to import\n",
			extra, report.Duplicates, report.ReceiptDuplicates)
	default:
		fmt.Printf("  imported %d, duplicates %d (%d already held as receipt transactions, now confirmed)\n",
			report.Imported, report.Duplicates, report.ReceiptDuplicates)
	}

	return nil
}

// runDedupe finds double entries — overlapping exports and imports from
// tooling that described the same booking differently — and, with -apply,
// removes them, recording each removal in duplicate_removal. A dry run is
// the default and prints counts, rules and counterparties, never amounts.
func runDedupe(args []string) error {
	fs := flag.NewFlagSet("dedupe", flag.ContinueOnError)
	db := fs.String("db", "", "DuckDB ledger to clean")
	apply := fs.Bool("apply", false, "remove the duplicates (default is a dry run)")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *db == "" {
		return errors.New("-db is required")
	}

	txns, err := dedupe.Load(*db)
	if err != nil {
		return err
	}
	groups := dedupe.FindGroups(txns)

	removable := 0
	byRule := map[string]int{}
	byCounterparty := map[string]int{}
	for _, group := range groups {
		removable += len(group.Removed)
		byRule[group.Rule] += len(group.Removed)
		byCounterparty[group.Keeper.Counterparty] += len(group.Removed)
	}

	fmt.Printf("%d transactions, %d duplicate groups, %d rows removable\n",
		len(txns), len(groups), removable)
	for rule, n := range byRule {
		fmt.Printf("  %s: %d\n", rule, n)
	}
	for counterparty, n := range byCounterparty {
		fmt.Printf("  %s: %d\n", counterparty, n)
	}

	if !*apply {
		if removable > 0 {
			fmt.Println("  dry run: nothing removed; pass -apply to clean up")
		}
		return nil
	}

	removed, err := dedupe.Apply(*db, groups)
	if err != nil {
		return err
	}
	fmt.Printf("  removed %d duplicate rows, recorded in duplicate_removal\n", removed)
	return nil
}

// runReceipt validates an extracted receipt and, with -apply, writes it.
// Receipt-first: if the bank transaction already exists the receipt splits
// it; if it does not, the receipt creates a provisional transaction with
// the item split, and the later bank import drops its duplicate row and
// confirms this one. Without -apply it is a dry run.
func runReceipt(args []string) error {
	fs := flag.NewFlagSet("receipt", flag.ContinueOnError)
	file := fs.String("file", "", "receipt document from the extraction")
	db := fs.String("db", "", "DuckDB ledger to split into")
	apply := fs.Bool("apply", false, "write the split (default is a dry run)")
	replace := fs.Bool("replace", false, "overwrite a transaction that is already categorised")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || *db == "" {
		return errors.New("-file and -db are required")
	}

	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()

	doc, err := receipt.Decode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}
	lines := receipt.Lines(doc)

	// The same receipt again: recognised by its dedup key, never doubled.
	if doc.TxnID == "" {
		existing, err := findReceiptTxn(*db, receipt.DedupKey(doc))
		if err != nil {
			return err
		}
		if existing != nil && !*replace {
			fmt.Printf("receipt %s %s, %d lines\n  already exists as transaction %s on %s; nothing written\n",
				doc.Origin, doc.Store, len(lines), existing.ID, existing.BookedOn)
			return nil
		}
		if existing != nil {
			return applyMerge(*db, doc, lines, *existing, *apply, true)
		}
	}

	txn, found, err := resolveTransaction(*db, doc)
	if err != nil {
		return err
	}
	if found {
		if txn.AmountCents != -doc.TotalCents {
			return fmt.Errorf("receipt total %d does not match transaction %s amount %d",
				doc.TotalCents, txn.ID, txn.AmountCents)
		}
		return applyMerge(*db, doc, lines, txn, *apply, *replace)
	}

	// No bank transaction yet: create the provisional receipt transaction.
	fmt.Printf("receipt %s %s, %d lines\n  no bank transaction yet\n", doc.Origin, doc.Store, len(lines))
	if !*apply {
		fmt.Println("  dry run: would create a provisional receipt transaction; pass -apply to write it")
		return nil
	}
	if err := checkCategories(*db, lines); err != nil {
		return err
	}
	if err := ensureOriginColumn(*db); err != nil {
		return err
	}
	accountID, err := receiptsAccountID(*db)
	if err != nil {
		return err
	}
	txnID := newUUID()
	script := receipt.CreateScript(doc, accountID, newUUID(), txnID, lines)
	if err := duckdb.Exec(*db, script); err != nil {
		return err
	}
	fmt.Printf("  applied: provisional transaction %s created; the bank import will confirm it\n", txnID)
	return nil
}

// applyMerge splits an existing transaction with the receipt's lines.
func applyMerge(dbPath string, doc receipt.Document, lines []receipt.Line, txn resolvedTxn, apply, replace bool) error {
	fmt.Printf("receipt %s %s, %d lines\n  transaction %s on %s\n",
		doc.Origin, doc.Store, len(lines), txn.ID, txn.BookedOn)

	if !apply {
		fmt.Println("  dry run: nothing written; pass -apply to split")
		return nil
	}

	if !replace {
		var rows []struct {
			N int `json:"n"`
		}
		query := fmt.Sprintf(`SELECT count(*) AS n FROM expense
			WHERE txn_id = '%s' AND category_id IS NOT NULL`, txn.ID)
		if err := duckdb.Query(dbPath, query, &rows); err != nil {
			return err
		}
		if len(rows) > 0 && rows[0].N > 0 {
			return fmt.Errorf("transaction %s is already categorised; pass -replace to overwrite it", txn.ID)
		}
	}

	if err := checkCategories(dbPath, lines); err != nil {
		return err
	}
	if err := ensureOriginColumn(dbPath); err != nil {
		return err
	}
	if err := duckdb.Exec(dbPath, receipt.MergeScript(txn.ID, doc.Origin, lines)); err != nil {
		return err
	}

	fmt.Printf("  applied: %d expense rows now split %s\n", len(lines), txn.ID)
	return nil
}

// checkCategories refuses category slugs the ledger does not know, instead
// of silently writing uncategorised lines.
func checkCategories(dbPath string, lines []receipt.Line) error {
	slugs := receipt.SortedCategories(lines)
	if len(slugs) == 0 {
		return nil
	}
	quoted := make([]string, len(slugs))
	for i, slug := range slugs {
		quoted[i] = "'" + slug + "'"
	}
	var rows []struct {
		Slug string `json:"slug"`
	}
	query := fmt.Sprintf(`SELECT slug FROM category WHERE slug IN (%s)`, strings.Join(quoted, ", "))
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, row := range rows {
		known[row.Slug] = true
	}
	var missing []string
	for _, slug := range slugs {
		if !known[slug] {
			missing = append(missing, slug)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("unknown category slugs: %s", strings.Join(missing, ", "))
	}
	return nil
}

func findReceiptTxn(dbPath, dedupKey string) (*resolvedTxn, error) {
	var txns []resolvedTxn
	query := fmt.Sprintf(`SELECT id, strftime(booked_on, '%%Y-%%m-%%d') AS "bookedOn",
		amount_cents AS "amountCents" FROM txn WHERE dedup_key = '%s'`, dedupKey)
	if err := duckdb.Query(dbPath, query, &txns); err != nil {
		return nil, err
	}
	if len(txns) == 0 {
		return nil, nil
	}
	return &txns[0], nil
}

// receiptsAccountID finds the provisional receipts account, or returns a
// fresh id the create script inserts.
func receiptsAccountID(dbPath string) (string, error) {
	var rows []struct {
		ID string `json:"id"`
	}
	query := fmt.Sprintf(`SELECT id FROM account WHERE kind = 'receipts' AND name = '%s'`,
		receipt.ProvisionalAccountName)
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return "", err
	}
	if len(rows) > 0 {
		return rows[0].ID, nil
	}
	return newUUID(), nil
}

type resolvedTxn struct {
	ID          string `json:"id"`
	BookedOn    string `json:"bookedOn"`
	AmountCents int64  `json:"amountCents"`
}

// resolveTransaction finds the bank transaction a receipt belongs to.
// found=false means none exists yet and the receipt creates a provisional
// transaction. Several candidates is an error: a receipt never guesses.
// An explicit txnId that does not exist is also an error. With an explicit
// match block the old rule applies (amount, date within two days); without
// one, the receipt's own date/total plus a place match against the
// counterparty/description identifies the bank row, booking within
// receipt date -1..+10 days — the same rule the bank importer uses.
func resolveTransaction(dbPath string, doc receipt.Document) (resolvedTxn, bool, error) {
	type candidate struct {
		resolvedTxn
		Counterparty string `json:"counterparty"`
		Description  string `json:"description"`
	}
	var txns []candidate
	columns := `id, strftime(booked_on, '%Y-%m-%d') AS "bookedOn",
		amount_cents AS "amountCents",
		coalesce(raw_counterparty, '') AS counterparty,
		coalesce(raw_description, '') AS description`

	switch {
	case doc.TxnID != "":
		query := fmt.Sprintf(`SELECT %s FROM txn WHERE id = '%s'`, columns, doc.TxnID)
		if err := duckdb.Query(dbPath, query, &txns); err != nil {
			return resolvedTxn{}, false, err
		}
		if len(txns) == 0 {
			return resolvedTxn{}, false, fmt.Errorf("transaction %s does not exist", doc.TxnID)
		}
		return txns[0].resolvedTxn, true, nil

	case doc.Match != nil:
		query := fmt.Sprintf(`SELECT %s FROM txn
			WHERE amount_cents = %d
			  AND booked_on BETWEEN CAST('%s' AS DATE) - INTERVAL 2 DAY
			                    AND CAST('%s' AS DATE) + INTERVAL 2 DAY
			  AND dedup_key NOT LIKE 'receipt:%%'
			ORDER BY booked_on`, columns, doc.Match.AmountCents, doc.Match.Date, doc.Match.Date)
		if err := duckdb.Query(dbPath, query, &txns); err != nil {
			return resolvedTxn{}, false, err
		}

	default:
		query := fmt.Sprintf(`SELECT %s FROM txn
			WHERE amount_cents = %d
			  AND booked_on BETWEEN CAST('%s' AS DATE) - INTERVAL 1 DAY
			                    AND CAST('%s' AS DATE) + INTERVAL 5 DAY
			  AND dedup_key NOT LIKE 'receipt:%%'
			ORDER BY booked_on`, columns, -doc.TotalCents, doc.Date, doc.Date)
		if err := duckdb.Query(dbPath, query, &txns); err != nil {
			return resolvedTxn{}, false, err
		}
		var placed []candidate
		for _, txn := range txns {
			if bank.PlaceMatches(doc.Store, txn.Counterparty+" "+txn.Description) {
				placed = append(placed, txn)
			}
		}
		txns = placed
	}

	switch len(txns) {
	case 0:
		return resolvedTxn{}, false, nil
	case 1:
		return txns[0].resolvedTxn, true, nil
	default:
		ids := make([]string, len(txns))
		for i, txn := range txns {
			ids[i] = txn.ID
		}
		return resolvedTxn{}, false, fmt.Errorf("%d transactions match this receipt, name one with txnId: %s",
			len(txns), strings.Join(ids, ", "))
	}
}

// ensureOriginColumn adds the column the old ledger never had. It is additive
// and nullable, so the old app keeps working against the same file.
func ensureOriginColumn(dbPath string) error {
	var rows []struct {
		N int `json:"n"`
	}
	query := `SELECT count(*) AS n FROM information_schema.columns
		WHERE table_name = 'expense' AND column_name = 'origin'`
	if err := duckdb.Query(dbPath, query, &rows); err != nil {
		return err
	}
	if len(rows) > 0 && rows[0].N > 0 {
		return nil
	}

	return duckdb.Exec(dbPath, "ALTER TABLE expense ADD COLUMN origin TEXT;\n")
}

// guardOutputPath keeps the read model out of the work tree. This is the code
// half of the repository's hard rule: aggregated figures are still financial
// data, and the only safe place for them inside a checkout is a git-ignored
// directory.
func guardOutputPath(path string) error {
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil // not a checkout; the caller chose the path
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(root)), abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil // outside the checkout
	}

	rel = filepath.ToSlash(rel)
	if rel == "dist" || strings.HasPrefix(rel, "dist/") {
		return nil
	}

	return fmt.Errorf("refusing to write %s inside the repository: "+
		"financial data never enters git; use dist/ or a path outside the checkout", rel)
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

func gitShort() string {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
