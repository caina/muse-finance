#!/usr/bin/env bash
# Unified German grocery receipt downloader. Bash CLI; Python helper for
# OAuth2/PKCE + SQLite (impractical in pure Bash). Stdlib only, no Docker.
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
command -v python3 >/dev/null || { echo "python3 required" >&2; exit 1; }
command -v curl >/dev/null || echo "note: curl not found (helper uses python http)" >&2
command -v jq >/dev/null || echo "note: jq not found (optional)" >&2
command -v sqlite3 >/dev/null || echo "note: sqlite3 CLI not found (helper uses python sqlite3)" >&2
exec python3 "$DIR/lib/helper.py" "$@"
