#!/usr/bin/env bash
# Blocks financial data from entering this public repository.
#
# Usage:
#   scripts/privacy-scan.sh              # every tracked file (pre-push, CI)
#   scripts/privacy-scan.sh --dir DIR    # every file under DIR (self-test)
#
# Exit 0 clean, 1 violation, 2 misuse. Kept to bash 3.2 so it runs on macOS
# without installing anything.

set -u

mode="${1:---all}"
root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
files=""

case "$mode" in
  --all)
    if git -C "$root" rev-parse --git-dir >/dev/null 2>&1; then
      files="$(git -C "$root" ls-files)"
    else
      files="$(cd "$root" && find . -type f -not -path './.git/*' | sed 's|^\./||')"
    fi
    ;;
  --dir)
    dir="${2:-}"
    if [ -z "$dir" ]; then
      echo "privacy-scan: --dir needs a directory" >&2
      exit 2
    fi
    root="$dir"
    files="$(cd "$dir" && find . -type f -not -path './.git/*' | sed 's|^\./||')"
    ;;
  *)
    echo "usage: $0 [--all|--dir DIR]" >&2
    exit 2
    ;;
esac

violations=0

report() {
  printf 'BLOCKED: %s\n' "$1" >&2
  violations=$((violations + 1))
}

while IFS= read -r file; do
  [ -n "$file" ] || continue

  case "$file" in
    .git/*|node_modules/*|dist/*|.DS_Store) continue ;;
  esac

  lower="$(printf '%s' "$file" | tr '[:upper:]' '[:lower:]')"

  # 1. Data files never belong here, not even a "synthetic" one: a copied or
  # shape-cloned statement is still information about the owner's bank. Parser
  # tests build their input in memory.
  case "$lower" in
    *.duckdb|*.duckdb.wal|*.db|*.sqlite|*.sqlite3|*.csv|*.tsv|*.xlsx|*.parquet|*.ofx|*.qif|*.pdf|*.zip|*.gz)
      report "$file is a data file; financial data never enters this repository"
      continue
      ;;
  esac

  # 2. A path that advertises a ledger.
  case "/$lower/" in
    */canonical/*|*/generations/*|*/sources/*|*/inbox/*|*/data/*|*/read-model/*)
      report "$file is under a ledger directory"
      continue
      ;;
  esac

  [ -f "$root/$file" ] || continue
  [ -s "$root/$file" ] || continue

  # 3. Binary files are refused outright; only text belongs in the repo.
  # Sole exception: synthetic UI reference frames under docs/images/
  # (invented figures only, reviewed before commit; never screenshots of
  # the real ledger).
  case "$lower" in
    docs/images/*.svg) continue ;;
  esac
  if ! grep -Iq . "$root/$file" 2>/dev/null; then
    report "$file is binary or has no readable text"
    continue
  fi

  if grep -nEq 'DE[0-9]{20}|AT[0-9]{16}|NL[0-9]{2}[A-Z]{4}[0-9]{10}|PT50[0-9]{21}' "$root/$file" 2>/dev/null; then
    report "$file contains an IBAN-like identifier"
  fi

  if grep -nEiq '"(iban|account_number|accountnumber|pan|card_number|cardnumber)"[[:space:]]*:' "$root/$file" 2>/dev/null; then
    report "$file has a JSON key that looks like an account identifier"
  fi

  if grep -nEq '(^|[^0-9])(4[0-9]{12}([0-9]{3})?|5[1-5][0-9]{14}|3[47][0-9]{13})([^0-9]|$)' "$root/$file" 2>/dev/null; then
    report "$file contains a card-number-like digit run"
  fi

  if grep -nEq '(ghp_|gho_|ghu_|ghs_|ghr_|github_pat_)[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|BEGIN (RSA |OPENSSH |EC )?PRIVATE KEY' "$root/$file" 2>/dev/null; then
    report "$file contains what looks like a credential"
  fi
done <<EOF
$files
EOF

if [ "$violations" -gt 0 ]; then
  echo "" >&2
  echo "privacy-scan: $violations violation(s). Nothing was pushed." >&2
  echo "The rule: this repository is public. Financial data never enters it." >&2
  exit 1
fi

echo "privacy-scan: clean"
