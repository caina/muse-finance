CREATE TABLE IF NOT EXISTS receipts(
 id INTEGER PRIMARY KEY, provider TEXT NOT NULL, external_receipt_id TEXT NOT NULL,
 purchase_date TEXT, purchase_time TEXT, store_name TEXT, store_location TEXT,
 total_amount REAL, currency TEXT, pdf_path TEXT, downloaded_at TEXT,
 download_status TEXT, sha256 TEXT, metadata_json TEXT,
 UNIQUE(provider, external_receipt_id));
CREATE TABLE IF NOT EXISTS sync_state(
 provider TEXT PRIMARY KEY, last_attempt_at TEXT, last_success_at TEXT,
 last_successful_from_date TEXT, last_successful_to_date TEXT, status TEXT);
