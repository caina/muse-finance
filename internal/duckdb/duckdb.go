// Package duckdb runs SQL against a DuckDB file through the duckdb CLI.
//
// The pipeline is a batch job, not a server: shelling out keeps the build free
// of cgo and keeps the SQL in reviewable files. A Go driver would need a native
// library installed on every machine that runs a build, and the VM is replaced.
package duckdb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Query runs one statement and decodes its JSON rows into dst.
//
// The CLI is invoked as `duckdb -json -c <query> <file>`; the file argument is
// positional. A query that returns no rows decodes as an empty slice, and the
// caller's validation decides whether empty is acceptable.
func Query(dbPath, query string, dst any) error {
	cmd := exec.Command("duckdb", "-json", "-c", query, dbPath)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("duckdb: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if len(bytes.TrimSpace(out)) == 0 {
		out = []byte("[]")
	}
	if err := json.Unmarshal(out, dst); err != nil {
		return fmt.Errorf("duckdb: decode result: %w", err)
	}

	return nil
}

// CSV runs one statement and returns headed CSV bytes, ready to write as a
// spreadsheet. The CLI does the formatting, so NULL and quoting follow DuckDB's
// own rules instead of a second implementation in Go.
func CSV(dbPath, query string) ([]byte, error) {
	// An empty null string keeps a spreadsheet cell empty instead of the
	// literal "NULL" the CLI writes by default.
	cmd := exec.Command("duckdb", "-csv", "-header", "-nullvalue", "", "-c", query, dbPath)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("duckdb: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, errors.New("duckdb: empty result")
	}

	return out, nil
}

// Exec runs a script of one or more statements. -bail stops at the first error
// so a half-applied script cannot continue; the connection closing rolls the
// transaction back.
func Exec(dbPath, script string) error {
	cmd := exec.Command("duckdb", "-bail", "-c", script, dbPath)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("duckdb: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}
