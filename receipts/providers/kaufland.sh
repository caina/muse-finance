#!/usr/bin/env bash
# Provider shim: kaufland logic lives in lib/helper.py (class Kaufland) implementing
# authenticate/refresh_token/list_receipts/download_receipt/get_receipt_metadata.
exec "$(dirname "$0")/../receipts.sh" sync --provider kaufland "$@"
