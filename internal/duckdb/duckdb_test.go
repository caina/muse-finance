package duckdb

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeCLI puts a shell script named `duckdb` first on PATH, so the runner is
// tested without the real binary being installed on the machine.
func fakeCLI(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "duckdb"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestQueryDecodesJSONRows(t *testing.T) {
	fakeCLI(t, "#!/bin/sh\nprintf '[{\"month\":\"2026-01\",\"inCents\":1}]'\n")

	var rows []struct {
		Month   string `json:"month"`
		InCents int64  `json:"inCents"`
	}
	if err := Query("ledger.duckdb", "select 1", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Month != "2026-01" || rows[0].InCents != 1 {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestQueryTreatsEmptyOutputAsNoRows(t *testing.T) {
	fakeCLI(t, "#!/bin/sh\nexit 0\n")

	var rows []map[string]any
	if err := Query("ledger.duckdb", "select 1 where false", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("want no rows, got %+v", rows)
	}
}

func TestQueryReportsStderr(t *testing.T) {
	fakeCLI(t, "#!/bin/sh\necho 'table txn does not exist' >&2\nexit 1\n")

	err := Query("ledger.duckdb", "select 1", &[]map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "txn does not exist") {
		t.Fatalf("want stderr in the error, got %v", err)
	}
}

func TestCSVReturnsHeadedRows(t *testing.T) {
	fakeCLI(t, "#!/bin/sh\nprintf 'date,amount_cents\\n2026-03-04,-2000\\n'\n")

	out, err := CSV("ledger.duckdb", "select 1")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "date,amount_cents\n2026-03-04,-2000\n" {
		t.Fatalf("unexpected csv: %q", out)
	}
}

func TestCSVRejectsEmptyOutput(t *testing.T) {
	fakeCLI(t, "#!/bin/sh\nexit 0\n")

	if _, err := CSV("ledger.duckdb", "select 1"); err == nil {
		t.Fatal("empty output accepted")
	}
}
