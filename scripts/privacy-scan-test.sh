#!/usr/bin/env bash
# Self-test for privacy-scan.sh. Tiny on purpose: the guard is the last line of
# defence for a public repository, so it gets a test that fails if it stops
# catching the obvious shapes.
#
#   scripts/privacy-scan-test.sh

set -eu

here="$(cd "$(dirname "$0")" && pwd)"
scan="$here/privacy-scan.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fail=0

expect_pass() {
  if ! "$scan" --dir "$1" >/dev/null 2>&1; then
    echo "FAIL: $2 should have passed" >&2
    fail=1
  fi
}

expect_block() {
  if "$scan" --dir "$1" >/dev/null 2>&1; then
    echo "FAIL: $2 should have been blocked" >&2
    fail=1
  fi
}

mkdir -p "$tmp/clean/docs"
printf 'A page about the plan.\n' >"$tmp/clean/docs/a.md"
expect_pass "$tmp/clean" "a clean tree"

mkdir -p "$tmp/synthetic/fixtures/synthetic"
printf '{"months":[]}\n' >"$tmp/synthetic/fixtures/synthetic/read-model.json"
expect_pass "$tmp/synthetic" "a synthetic fixture"

mkdir -p "$tmp/csv"
printf 'date;amount\n2026-01-01;10\n' >"$tmp/csv/ledger.csv"
expect_block "$tmp/csv" "a CSV export"

# Built by concatenation so this file does not itself trip the scan.
iban="DE""89370400440532013000"
mkdir -p "$tmp/iban/docs"
printf 'pay to %s please\n' "$iban" >"$tmp/iban/docs/note.md"
expect_block "$tmp/iban" "an IBAN in prose"

token="ghp_""abcdefghijklmnopqrstuvwxyz0123"
mkdir -p "$tmp/key"
printf 'token %s\n' "$token" >"$tmp/key/leak.txt"
expect_block "$tmp/key" "a GitHub token"

mkdir -p "$tmp/binary"
printf '\000\001\002' >"$tmp/binary/blob.bin"
expect_block "$tmp/binary" "a binary file"

mkdir -p "$tmp/ledger-dir/data"
printf 'hello\n' >"$tmp/ledger-dir/data/rows.txt"
expect_block "$tmp/ledger-dir" "a ledger directory name"

if [ "$fail" -ne 0 ]; then
  echo "privacy-scan self-test: FAILED" >&2
  exit 1
fi

echo "privacy-scan self-test: ok"
