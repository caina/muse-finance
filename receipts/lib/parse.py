#!/usr/bin/env python3
"""Parse downloaded PENNY PDFs / Kaufland JSON into finance.receipt JSON.

Usage:
  parse.py penny <receipt.pdf> [--note-cats cats.json]   (needs pdftotext)
  parse.py kaufland <receipt.json> [--note-cats cats.json]
Prints one finance.receipt document (docs/receipt-import.md) to stdout.
Items+discounts+deposits must sum to the total; exits non-zero otherwise.
Categorisation: owner note->category map first, then keyword rules,
default groceries. Synthetic fixtures only in tests; never commit receipts.
"""
import base64, json, re, subprocess, sys

KW = [
    ("beer", r"veltins|hasser|pilsener|pils\b|becks|corona|jever|radeberger|wolters|bier"),
    ("pet-food", r"hundefutter|katzenfutter|lucky dog"),
    ("household", r"weichspüler|reiniger|spül|wasch|papier|tücher|lenor|ariel"),
    ("sweets", r"nutella|duplo|schoko|alpenmilch|keks|haribo|goldbär|ritter|m&m"),
    ("bakery", r"croissant|brötchen|toast|\bbrot\b"),
    ("dairy", r"philadelphia|mozzarella|butter|käse|joghurt|milch|sahne|fruchtzwerge|tilsiter"),
    ("meat", r"bockwurst|salami|putenbrust|hackfl|kabanos|wurst|schinken"),
    ("snacks", r"chips|flips|pring"),
    ("coffee", r"kaffee|espresso"),
    ("beverages", r"cola|saft|mate tee|eistee|capri"),
    ("clothing", r"tchibo|socken|shirt"),
]

def categorise(name, note_cats):
    n = name.lower()
    if n in note_cats:
        return note_cats[n]
    for slug, pat in KW:
        if re.search(pat, n):
            return slug
    return "groceries"

def cents(s):
    return int(s.replace(".", "").replace(",", ""))

def document(origin, store, date, total, items, discounts, deposits):
    s = sum(i["amountCents"] for i in items + discounts + deposits)
    if s != total:
        raise ValueError(f"sum {s} != total {total} ({store} {date})")
    return {"schemaVersion": 1, "kind": "finance.receipt", "origin": origin,
            "store": store, "date": date, "currency": "EUR",
            "totalCents": total, "category": "groceries",
            "items": items, "discounts": discounts, "deposits": deposits}

def parse_kaufland_text(txt, note_cats):
    items, discounts, deposits, pending = [], [], [], None
    for line in txt.splitlines():
        if re.match(r"\s*Summe\s", line):
            break
        if re.match(r"\s*Zwischensumme", line):
            pending = None
            continue
        q = re.match(r"^\s{2,3}([\d]+) \* ([\d]+,\d{2})\s+(-?[\d]+,\d{2})\s*[AB]?\s*$", line)
        if q and pending:
            amt = cents(q.group(3))
            if amt < 0:
                discounts.append({"name": pending, "amountCents": amt})
            elif "pfand" in pending.lower():
                deposits.append({"name": pending, "amountCents": amt})
            else:
                items.append({"name": pending, "amountCents": amt,
                              "category": categorise(pending, note_cats),
                              "quantity": q.group(1), "unit": "piece",
                              "unitPriceCents": cents(q.group(2))})
            pending = None
            continue
        m = re.match(r"^\s{2}(.+?)\s+(-?[\d]+,\d{2})\s*[AB]?\s*$", line)
        if not m:
            nm = re.match(r"^\s{2}(\S.*?)\s*$", line)
            if nm and not re.search(r"Kaufland|Wolfsburg|Tel\.|Preis|Steuer|Summe|Kartenzahlung|Rabattaktion|Card XTRA:|DE\d", nm.group(1)):
                pending = nm.group(1).strip()
            continue
        name, amt = m.group(1).strip(), cents(m.group(2))
        if "summe" in name.lower() or "kartenzahlung" in name.lower():
            continue
        iq = re.match(r"^(.+?)\s+([\d]+) \* ([\d]+,\d{2})$", name)
        if amt < 0:
            discounts.append({"name": name, "amountCents": amt})
        elif "pfand" in name.lower():
            deposits.append({"name": name, "amountCents": amt})
        elif iq:
            items.append({"name": iq.group(1), "amountCents": amt,
                          "category": categorise(iq.group(1), note_cats),
                          "quantity": iq.group(2), "unit": "piece",
                          "unitPriceCents": cents(iq.group(3))})
        else:
            items.append({"name": name, "amountCents": amt,
                          "category": categorise(name, note_cats)})
        pending = None
    return items, discounts, deposits

def parse_kaufland(path, note_cats):
    d = json.load(open(path))
    if not d.get("receiptText"):
        raise ValueError("no receiptText in Kaufland payload")
    txt = base64.b64decode(d["receiptText"]).decode("utf-8", "replace")
    items, discounts, deposits = parse_kaufland_text(txt, note_cats)
    return document("kaufland", "Kaufland", d["timestamp"][:10], d["sum"],
                    items, discounts, deposits)

def parse_penny_text(txt, note_cats):
    items, discounts, deposits = [], [], []
    date = total = None
    done = False
    for line in txt.splitlines():
        dm = re.search(r"(\d{2})\.(\d{2})\.(\d{4})", line)
        if dm and date is None:
            date = f"{dm.group(3)}-{dm.group(2)}-{dm.group(1)}"
        if re.match(r"\s*SUMME\b", line):
            tm = re.search(r"([\d]+,\d{2})\s*$", line)
            if tm:
                total = cents(tm.group(1))
            done = True
            continue
        if done:
            continue
        q = re.match(r"^\s*(\d+) Stk x\s+([\d]+,\d{2})\s*$", line)
        if q and items:
            items[-1]["quantity"] = q.group(1)
            items[-1]["unit"] = "piece"
            items[-1]["unitPriceCents"] = cents(q.group(2))
            continue
        m = re.match(r"^\s*(.+?)\s+(-?[\d]+,\d{2})\s*[ABC]?\s*\*?\s*$", line)
        if not m:
            continue
        name, amt = m.group(1).strip(), cents(m.group(2))
        if re.search(r"^(summe|gesamt|mwst|steuer|netto|brutto|gegeben|rückgeld|kartenzahlung)\b|zu zahlen", name.lower()):
            continue
        if amt < 0:
            discounts.append({"name": name, "amountCents": amt})
        elif "pfand" in name.lower():
            deposits.append({"name": name, "amountCents": amt})
        else:
            items.append({"name": name, "amountCents": amt,
                          "category": categorise(name, note_cats)})
    if date is None or total is None:
        raise ValueError("PENNY receipt: date or total not found")
    return date, total, items, discounts, deposits

def parse_penny(path, note_cats):
    txt = subprocess.check_output(["pdftotext", "-layout", path, "-"], text=True)
    date, total, items, discounts, deposits = parse_penny_text(txt, note_cats)
    return document("penny", "PENNY", date, total, items, discounts, deposits)

def main(argv):
    if len(argv) < 3 or argv[1] not in ("penny", "kaufland"):
        print(__doc__, file=sys.stderr)
        return 2
    note_cats = {}
    if "--note-cats" in argv:
        note_cats = {k.lower(): v for k, v in
                     json.load(open(argv[argv.index("--note-cats") + 1])).items()}
    fn = parse_penny if argv[1] == "penny" else parse_kaufland
    print(json.dumps(fn(argv[2], note_cats), ensure_ascii=False))
    return 0

if __name__ == "__main__":
    sys.exit(main(sys.argv))
