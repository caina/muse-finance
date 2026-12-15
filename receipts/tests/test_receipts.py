import importlib.util, json, os, sys, tempfile, unittest
from pathlib import Path
spec = importlib.util.spec_from_file_location("helper", Path(__file__).parent.parent / "lib" / "helper.py")
H = importlib.util.module_from_spec(spec); spec.loader.exec_module(H)

def meta(i, d="2026-01-05"):
    return {"external_id": str(i), "date": d, "time": "10:00:00", "store": "S", "location": "WOB",
            "total": 1.23, "currency": "EUR", "raw": {"id": i}}

class Fake(H.Provider):
    name = "penny"; fail = False; metas = [meta(1), meta(2, "2026-02-01")]
    def authenticate(self): return {"access_token": "x", "expires_at": 9999999999}
    def refresh_token(self, c): return self.authenticate()
    def list_receipts(self, c):
        if self.fail: raise RuntimeError("auth down")
        return list(self.metas)
    def download_receipt(self, c, m): return b"%PDF-fake-" + m["external_id"].encode(), "pdf"
    def get_receipt_metadata(self, raw): return raw

class T(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(); H.DATA = Path(self.tmp.name)
        H.PROVIDERS = {"penny": Fake, "kaufland": Fake}; Fake.fail = False
        Fake.metas = [meta(1), meta(2, "2026-02-01")]; self.con = H.db()
    def tearDown(self): self.tmp.cleanup()
    def test_first_and_incremental_dedupe(self):
        s = H.sync_provider(self.con, "penny", None, None, False)
        self.assertEqual((s["downloaded"], s["failed"]), (2, 0))
        s = H.sync_provider(self.con, "penny", None, None, True)
        self.assertEqual(s["downloaded"], 0)  # checkpoint/date filter + dedupe
    def test_date_range_backfill_keeps_checkpoint(self):
        H.sync_provider(self.con, "penny", None, None, False)
        before = self.con.execute("SELECT last_successful_to_date FROM sync_state WHERE provider='penny'").fetchone()[0]
        s = H.sync_provider(self.con, "penny", "2026-01-01", "2026-01-31", False)
        self.assertEqual(s["available"], 1)
        after = self.con.execute("SELECT last_successful_to_date FROM sync_state WHERE provider='penny'").fetchone()[0]
        self.assertEqual(before, after)
    def test_corrupt_pdf_recovered(self):
        H.sync_provider(self.con, "penny", None, None, False)
        p = Path(self.con.execute("SELECT pdf_path FROM receipts LIMIT 1").fetchone()[0]); p.write_bytes(b"junk")
        s = H.sync_provider(self.con, "penny", None, None, False)
        self.assertEqual(s["downloaded"], 1)
    def test_partial_failure_isolated(self):
        Fake.fail = True
        s = H.sync_provider(self.con, "kaufland", None, None, False)
        self.assertEqual(s["failed"], 1)
        Fake.fail = False
        s = H.sync_provider(self.con, "penny", None, None, False)
        self.assertEqual(s["downloaded"], 2)
    def test_metadata_parsing(self):
        p = H.Penny().get_receipt_metadata({"id": "a", "timestamp": "2026-01-05T10:11:12", "totalPrice": 713, "market": {"name": "Penny", "city": "WOB"}})
        self.assertEqual((p["date"], p["total"]), ("2026-01-05", 7.13))
        k = H.Kaufland().get_receipt_metadata({"id": "b", "timestamp": "2026-01-05T10:11:12", "sum": 8483, "currency": "EUR", "store": {"name": "Kaufland", "city": "WOB"}})
        self.assertEqual(k["total"], 84.83)
    def test_export_csv(self):
        H.sync_provider(self.con, "penny", None, None, False)
        out = Path(self.tmp.name) / "x.csv"
        os.environ["RECEIPTS_DATA_DIR"] = str(H.DATA)
        rc = H.main(["export", "--provider", "penny", "--format", "csv", "--out", str(out)])
        self.assertEqual(rc, 0); self.assertIn("Receipt ID", out.read_text(encoding="utf-8-sig"))

if __name__ == "__main__":
    unittest.main()
