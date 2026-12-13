package export

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

const header = "date,month,amount_cents,currency\n"

func TestWriteProducesCSVAndManifest(t *testing.T) {
	data := []byte(header +
		"2026-03-04,2026-03,-2000,EUR\n" +
		"2026-03-06,2026-03,-1250,EUR\n")

	dir := t.TempDir()
	manifest, err := Write(dir, data, Source{Generation: 3, PipelineCommit: "abc"})
	if err != nil {
		t.Fatal(err)
	}

	if manifest.Files[0].Rows != 2 {
		t.Fatalf("rows = %d, want 2", manifest.Files[0].Rows)
	}
	if manifest.TotalCents != -3250 {
		t.Fatalf("total = %d, want -3250", manifest.TotalCents)
	}
	if manifest.Currency != "EUR" {
		t.Fatalf("currency = %q", manifest.Currency)
	}
	if manifest.Source.Generation != 3 {
		t.Fatalf("generation = %d", manifest.Source.Generation)
	}

	sum := sha256.Sum256(data)
	if manifest.Files[0].Sha256 != hex.EncodeToString(sum[:]) {
		t.Fatal("sha256 does not match the bytes written")
	}

	written, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != string(data) {
		t.Fatal("csv bytes were altered")
	}

	if len(manifest.Files) != 2 || manifest.Files[1].Name != XLSXName {
		t.Fatalf("manifest does not record the workbook: %+v", manifest.Files)
	}

	book, err := excelize.OpenFile(filepath.Join(dir, XLSXName))
	if err != nil {
		t.Fatalf("workbook does not open: %v", err)
	}
	defer book.Close()

	header, err := book.GetCellValue("Expenses", "A1")
	if err != nil {
		t.Fatal(err)
	}
	if header != "date" {
		t.Fatalf("A1 = %q, want the first header", header)
	}
	amount, err := book.GetCellValue("Expenses", "C2", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	if amount != "-2000" {
		t.Fatalf("C2 = %q, want the numeric amount", amount)
	}

	raw, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var reread Manifest
	if err := json.Unmarshal(raw, &reread); err != nil {
		t.Fatalf("manifest is not valid json: %v", err)
	}
	if reread.Files[0].Sha256 != manifest.Files[0].Sha256 {
		t.Fatal("manifest round-trip lost the checksum")
	}
}

func TestWriteRejects(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"no amount column", "date,currency\n2026-03-04,EUR\n"},
		{"no currency column", "date,amount_cents\n2026-03-04,-1\n"},
		{"float amount", header + "2026-03-04,2026-03,-12.5,EUR\n"},
		{"empty export", header},
		{"empty currency", header + "2026-03-04,2026-03,-1,\n"},
		{"mixed currency", header + "2026-03-04,2026-03,-1,EUR\n2026-03-05,2026-03,-1,USD\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := Write(dir, []byte(tc.data), Source{Generation: 1}); err == nil {
				t.Fatal("invalid export accepted")
			}
			for _, name := range []string{FileName, XLSXName} {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Fatalf("a rejected export still wrote %s", name)
				}
			}
		})
	}
}
