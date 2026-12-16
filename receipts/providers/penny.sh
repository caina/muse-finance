#!/usr/bin/env bash
# Provider shim: penny logic lives in lib/helper.py (class Penny) implementing
# authenticate/refresh_token/list_receipts/download_receipt/get_receipt_metadata.
exec "$(dirname "$0")/../receipts.sh" sync --provider penny "$@"
