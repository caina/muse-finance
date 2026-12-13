// Package export writes the readable expense export and the manifest that
// makes a Drive copy checkable.
//
// This is financial data by definition: it is written to a git-ignored or
// outside-the-checkout path, never committed, never logged with amounts.
package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	// FileName is the spreadsheet the owner opens.
	FileName = "expenses.csv"

	// ManifestName records how to check the copy in Drive.
	ManifestName = "manifest.json"

	amountColumn   = "amount_cents"
	currencyColumn = "currency"
)

// Source stamps the export with the generation it came from.
type Source struct {
	Generation     int64  `json:"generation"`
	PipelineCommit string `json:"pipelineCommit"`
}

// File is one exported file, checkable without opening it.
type File struct {
	Name   string `json:"name"`
	Rows   int    `json:"rows"`
	Bytes  int    `json:"bytes"`
	Sha256 string `json:"sha256"`
}

// Manifest is written beside the CSV. Its control total is the reconciliation
// check after upload: the file in Drive must sum to the same integer.
type Manifest struct {
	GeneratedAt string `json:"generatedAt"`
	Source      Source `json:"source"`
	Files       []File `json:"files"`
	Currency    string `json:"currency"`
	TotalCents  int64  `json:"totalAmountCents"`
}

// Write validates the CSV, writes it and its manifest into dir, and returns
// the manifest. An empty export is an error: an empty ledger is a wrong -db,
// not an export worth storing.
func Write(dir string, data []byte, meta Source) (Manifest, error) {
	rows, currency, total, err := summarise(data)
	if err != nil {
		return Manifest{}, err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Manifest{}, err
	}

	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return Manifest{}, err
	}

	workbook, err := XLSX(data)
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, XLSXName), workbook, 0o600); err != nil {
		return Manifest{}, err
	}

	csvSum := sha256.Sum256(data)
	xlsxSum := sha256.Sum256(workbook)
	manifest := Manifest{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      meta,
		Files: []File{
			{Name: FileName, Rows: rows, Bytes: len(data), Sha256: hex.EncodeToString(csvSum[:])},
			{Name: XLSXName, Rows: rows, Bytes: len(workbook), Sha256: hex.EncodeToString(xlsxSum[:])},
		},
		Currency:   currency,
		TotalCents: total,
	}

	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	encoded = append(encoded, '\n')

	if err := os.WriteFile(filepath.Join(dir, ManifestName), encoded, 0o600); err != nil {
		return Manifest{}, err
	}

	return manifest, nil
}

// summarise parses rather than counts lines: a quoted field may contain a
// newline, and a count of newlines would then be wrong.
func summarise(data []byte) (rows int, currency string, total int64, err error) {
	reader := csv.NewReader(bytes.NewReader(data))

	header, err := reader.Read()
	if err != nil {
		return 0, "", 0, fmt.Errorf("export: read header: %w", err)
	}
	amountAt := indexOf(header, amountColumn)
	currencyAt := indexOf(header, currencyColumn)
	if amountAt < 0 {
		return 0, "", 0, fmt.Errorf("export: the CSV has no %q column", amountColumn)
	}
	if currencyAt < 0 {
		return 0, "", 0, fmt.Errorf("export: the CSV has no %q column", currencyColumn)
	}

	for {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return 0, "", 0, fmt.Errorf("export: row %d: %w", rows+2, readErr)
		}

		amount, parseErr := strconv.ParseInt(record[amountAt], 10, 64)
		if parseErr != nil {
			return 0, "", 0, fmt.Errorf("export: row %d: amount %q is not integer cents",
				rows+2, record[amountAt])
		}

		rowCurrency := record[currencyAt]
		if rowCurrency == "" {
			return 0, "", 0, fmt.Errorf("export: row %d: currency is empty", rows+2)
		}
		if currency == "" {
			currency = rowCurrency
		} else if rowCurrency != currency {
			return 0, "", 0, fmt.Errorf("export: mixed currencies %q and %q", currency, rowCurrency)
		}

		total += amount
		rows++
	}

	if rows == 0 {
		return 0, "", 0, errors.New("export: no expense rows; is -db the right ledger?")
	}

	return rows, currency, total, nil
}

func indexOf(header []string, name string) int {
	for i, column := range header {
		if column == name {
			return i
		}
	}
	return -1
}
