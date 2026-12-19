import base64, json, pathlib, sys, tempfile, unittest
sys.path.insert(0, str(pathlib.Path(__file__).parent.parent / "lib"))
import parse

KAUFLAND = """         Kaufland - Beispielweg 1
              12345 Beispielstadt
                                 Preis EUR
  Beispiel Joghurt                          \n   2 * 1,11                         2,22 B
  K Card XTRA Rabatt               -0,24
  Pfandartikel     2 * 3,10         6,20 A
  Leergut Getränke                 -4,07 A
  Zwischensumme          4,11
  Summe                            4,11
  Kartenzahlung                    4,11
  Steuer %    Brutto     Netto    Steuer
  B 7,00%      4,11       3,84      0,27
"""

class ParseTest(unittest.TestCase):
    def test_kaufland_sums_and_categories(self):
        payload = {"timestamp": "2026-01-02T10:00:00+01:00", "sum": 411,
                   "receiptText": base64.b64encode(KAUFLAND.encode()).decode()}
        with tempfile.NamedTemporaryFile("w", suffix=".json") as f:
            json.dump(payload, f); f.flush()
            doc = parse.parse_kaufland(f.name, {})
        self.assertEqual(doc["totalCents"], 411)
        self.assertEqual(doc["items"][0]["quantity"], "2")
        self.assertEqual(doc["discounts"][0]["amountCents"], -24)
        self.assertEqual(doc["deposits"][0]["amountCents"], 620)

    def test_penny_text(self):
        txt = "PENNY Beispiel\nButtercroissant 1,47 B\n 3 Stk x 0,49\nApp-Rabatt -0,20 B\n SUMME EUR 1,27\n02.01.2026 10:00\n"
        date, total, items, discounts, _ = parse.parse_penny_text(txt, {})
        self.assertEqual((date, total), ("2026-01-02", 127))
        self.assertEqual(items[0]["category"], "bakery")
        self.assertEqual(discounts[0]["amountCents"], -20)

    def test_sum_mismatch_raises(self):
        with self.assertRaises(ValueError):
            parse.document("kaufland", "Kaufland", "2026-01-02", 999, [], [], [])

if __name__ == "__main__":
    unittest.main()
