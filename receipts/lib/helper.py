#!/usr/bin/env python3
"""Unified German grocery receipt downloader (PENNY + Kaufland).

Bash (receipts.sh) is the CLI; this Python helper exists because OAuth2/PKCE,
token refresh and SQLite are impractical in pure Bash. Stdlib only.

Providers (researched 2026-12-15, see ../README.md):
- PENNY DE: Keycloak OIDC (account.penny.de), client pennyandroid, PKCE,
  browser login + paste redirect; api.penny.de eBons list + PDF download.
- Kaufland: cidaas OAuth2 PKCE (account.kaufland.com), credentials posted to
  the login route (app redirect cannot be followed by a browser);
  p.crm-dynamics.schwarz transactions API returns structured JSON.
  No PDF endpoint is known; the structured payload is stored as .json and
  pdf_path points at it. German accounts: country=DE (reference defaults PL;
  DE is supported by the same API shape but unverified against a live DE
  account at build time — first sync is the verification).
"""
import argparse, base64, csv, fcntl, getpass, hashlib, json, os, re, secrets
import http.client as http_client, sqlite3, sys, time, urllib.error, urllib.parse, urllib.request, uuid
from datetime import date, datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DATA = Path(os.environ.get("RECEIPTS_DATA_DIR", ROOT / "data"))
TIMEOUT = float(os.environ.get("RECEIPTS_TIMEOUT", "30"))

def now(): return datetime.now(timezone.utc).isoformat()
def log(msg): print(f"[{now()}] {msg}", file=sys.stderr)

# ---------- HTTP with backoff ----------
class HttpError(RuntimeError):
    def __init__(self, status, body=b""):
        super().__init__(f"HTTP {status}: {body[:200]!r}"); self.status = status

def http(method, url, headers=None, body=None, retries=4):
    # curl transport: urllib dies with IncompleteRead on PENNY's chunked
    # Cloudflare responses; curl reads them fine (verified 2026-12-19).
    import subprocess
    delay = 1.0
    for attempt in range(retries + 1):
        cmd = ["curl", "-sS", "-X", method, "--max-time", str(TIMEOUT),
               "-w", "\n%{http_code}", url]
        for k, v in (headers or {}).items(): cmd += ["-H", f"{k}: {v}"]
        if body is not None: cmd += ["--data-binary", "@-"]
        try:
            p = subprocess.run(cmd, input=body, capture_output=True, timeout=TIMEOUT + 10)
            out, _, code = p.stdout.rpartition(b"\n")
            status = int(code or 0)
            if status in (429, 500, 502, 503, 504) and attempt < retries:
                time.sleep(delay); delay *= 2; continue
            if status == 0 and attempt < retries:
                time.sleep(delay); delay *= 2; continue
            return status, out, {}
        except (subprocess.TimeoutExpired, ValueError):
            if attempt < retries: time.sleep(delay); delay *= 2; continue
            raise
    raise RuntimeError("unreachable")

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k): return None

def http_noredirect(method, url, headers=None, body=None):
    opener = urllib.request.build_opener(NoRedirect)
    req = urllib.request.Request(url, data=body, method=method, headers=headers or {})
    try:
        with opener.open(req, timeout=TIMEOUT) as r: return r.status, r.read(), r.headers
    except urllib.error.HTTPError as e:
        return e.code, e.read(), e.headers

def pkce():
    v = base64.urlsafe_b64encode(secrets.token_bytes(64)).decode().rstrip("=")
    c = base64.urlsafe_b64encode(hashlib.sha256(v.encode()).digest()).decode().rstrip("=")
    return v, c

# ---------- credentials ----------
def cred_path(provider): return DATA / "credentials" / f"{provider}.json"
def load_creds(provider):
    p = cred_path(provider)
    return json.loads(p.read_text()) if p.exists() else None
def save_creds(provider, data):
    p = cred_path(provider); p.parent.mkdir(parents=True, exist_ok=True)
    tmp = p.with_suffix(".tmp"); tmp.write_text(json.dumps(data))
    os.chmod(tmp, 0o600); tmp.replace(p)

# ---------- database ----------
def db():
    path = DATA / "database" / "receipts.sqlite"; path.parent.mkdir(parents=True, exist_ok=True)
    con = sqlite3.connect(path); con.row_factory = sqlite3.Row
    con.executescript((ROOT / "database" / "schema.sql").read_text())
    return con

# ---------- providers ----------
class Provider:
    name = ""
    def authenticate(self): raise NotImplementedError
    def refresh_token(self, creds): raise NotImplementedError
    def list_receipts(self, creds): raise NotImplementedError  # -> [metadata dict]
    def download_receipt(self, creds, meta): raise NotImplementedError  # -> (bytes, ext)
    def get_receipt_metadata(self, raw): raise NotImplementedError
    def token(self):
        creds = load_creds(self.name)
        if not creds: creds = self.authenticate()
        if creds.get("expires_at", 0) < time.time() + 60:
            creds = self.refresh_token(creds)
        return creds

class Penny(Provider):
    name = "penny"
    CLIENT = "pennyandroid"; REDIRECT = "https://www.penny.de/app/login"
    DISCOVERY = "https://account.penny.de/realms/penny/.well-known/openid-configuration"
    API = os.environ.get("PENNY_API_BASE", "https://api.penny.de")
    def _endpoints(self):
        # The realm rejects urllib's default agent with 403; the app UA is read.
        s, b, _ = http("GET", self.DISCOVERY,
                       {"User-Agent": "PENNY-App/Android", "Accept": "application/json"})
        if s != 200: raise RuntimeError(f"PENNY OIDC discovery HTTP {s}")
        d = json.loads(b); return d["authorization_endpoint"], d["token_endpoint"]
    def authenticate(self):
        authz, token_ep = self._endpoints(); verifier, challenge = pkce(); state = secrets.token_urlsafe(16)
        url = authz + "?" + urllib.parse.urlencode({
            "client_id": self.CLIENT, "response_type": "code", "redirect_uri": self.REDIRECT,
            "scope": "openid", "code_challenge": challenge, "code_challenge_method": "S256", "state": state})
        print(f"Open this URL, log in, then paste the full redirect URL (or just the code):\n{url}", file=sys.stderr)
        pasted = input("Redirect URL or code: ").strip()
        code = urllib.parse.parse_qs(urllib.parse.urlparse(pasted).query).get("code", [pasted])[0]
        return self._token(token_ep, {"grant_type": "authorization_code", "code": code,
            "client_id": self.CLIENT, "redirect_uri": self.REDIRECT, "code_verifier": verifier})
    def _token(self, ep, form, previous=None):
        s, b, _ = http("POST", ep, {"Content-Type": "application/x-www-form-urlencoded"},
                       urllib.parse.urlencode(form).encode())
        if s != 200: raise RuntimeError(f"PENNY token endpoint HTTP {s}: {b[:200]!r}")
        d = json.loads(b)
        creds = {"access_token": d["access_token"],
                 "refresh_token": d.get("refresh_token") or (previous or {}).get("refresh_token"),
                 "expires_at": time.time() + float(d.get("expires_in", 300)),
                 "rewe_id": self._rewe_id(d["access_token"]) or (previous or {}).get("rewe_id")}
        if not creds["rewe_id"]: raise RuntimeError("PENNY: no reweId claim in access token")
        save_creds(self.name, creds); return creds
    @staticmethod
    def _rewe_id(token):
        try:
            payload = token.split(".")[1]; payload += "=" * (-len(payload) % 4)
            claims = json.loads(base64.urlsafe_b64decode(payload))
        except Exception: return None
        for k in ("reweId", "rewe_id", "customerId", "sub"):
            if claims.get(k): return str(claims[k])
        return None
    def refresh_token(self, creds):
        if not creds.get("refresh_token"): return self.authenticate()
        _, token_ep = self._endpoints()
        return self._token(token_ep, {"grant_type": "refresh_token",
            "refresh_token": creds["refresh_token"], "client_id": self.CLIENT}, creds)
    def _headers(self, creds, accept="application/json"):
        return {"Authorization": f"Bearer {creds['access_token']}", "Accept": accept,
                "Accept-Language": "de-DE,de;q=0.9", "User-Agent": "PENNY-App/Android",
                "correlation-id": str(uuid.uuid4())}
    def list_receipts(self, creds):
        out, page = [], 1
        while True:
            url = f"{self.API}/api/tenants/penny/customers/{creds['rewe_id']}/ebons?objectsPerPage=50&page={page}"
            s, b, _ = http("GET", url, self._headers(creds))
            if s == 401: raise PermissionError("PENNY token rejected (401); delete credentials and re-login")
            if s != 200: raise RuntimeError(f"PENNY eBons HTTP {s}")
            d = json.loads(b); items = d.get("items", [])
            out += [self.get_receipt_metadata(i) for i in items]
            pag = d.get("pagination", {})
            if not items or pag.get("currentPage", page) >= pag.get("pageCount", 1): break
            page += 1
        return out
    def get_receipt_metadata(self, raw):
        ts = raw.get("timestamp") or ""
        d, _, t = ts.partition("T")
        market = raw.get("market") or {}
        return {"external_id": str(raw.get("id")), "date": d[:10], "time": t[:8],
                "store": market.get("name", "") if isinstance(market, dict) else str(market),
                "location": market.get("city", "") if isinstance(market, dict) else "",
                "total": (raw.get("totalPrice") or 0) / 100, "currency": "EUR", "raw": raw}
    def download_receipt(self, creds, meta):
        url = f"{self.API}/api/tenants/penny/customers/{creds['rewe_id']}/ebons/{meta['external_id']}/pdf"
        s, b, _ = http("GET", url, self._headers(creds, "application/pdf"))
        if s != 200: raise RuntimeError(f"PENNY PDF HTTP {s}")
        if not b.startswith(b"%PDF"): raise RuntimeError("PENNY download is not a PDF")
        return b, "pdf"

class Kaufland(Provider):
    name = "kaufland"
    BASE = "https://account.kaufland.com"; API = os.environ.get("KAUFLAND_API_BASE", "https://p.crm-dynamics.schwarz")
    CLIENT = "fb1b425b-ab2f-4140-aef9-20263b6cfa49"; LOYALTY = "88207bfc-780b-400d-92ee-893ae72dab40"
    REDIRECT = "com.kaufland.kaufland://oauth/callback"; COUNTRY = os.environ.get("KAUFLAND_COUNTRY", "DE")
    UA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
    def authenticate(self):
        email = os.environ.get("KAUFLAND_EMAIL") or input("Kaufland email: ").strip()
        password = os.environ.get("KAUFLAND_PASSWORD") or getpass.getpass("Kaufland password: ")
        verifier, challenge = pkce(); state = secrets.token_urlsafe(16)
        authz = self.BASE + "/authz-srv/authz?" + urllib.parse.urlencode({
            "client_id": self.CLIENT, "response_type": "code", "redirect_uri": self.REDIRECT,
            "ui_locales": f"{self.COUNTRY.lower()}-{self.COUNTRY}", "v": "1.5.22", "view_type": "login",
            "code_challenge": challenge, "code_challenge_method": "S256", "state": state})
        s, _, h = http_noredirect("GET", authz, {"User-Agent": self.UA})
        loc = h.get("Location", "")
        if s != 302 or "requestId=" not in loc: raise RuntimeError(f"Kaufland authorize HTTP {s}")
        rid = urllib.parse.parse_qs(urllib.parse.urlparse(loc).query)["requestId"][0]
        page = self.BASE + "/pages-app/login?" + urllib.parse.urlencode({
            "requestId": rid, "ui_locales": f"{self.COUNTRY.lower()}-{self.COUNTRY}",
            "v": "1.5.22", "view_type": "login", "username_type": "email"})
        http_noredirect("GET", page, {"User-Agent": self.UA})
        form = {"username": email, "password": password, "requestId": rid, "usernameType": "email",
                "verificationType": "", "exchangeId": "", "resetRequestId": "", "action": "login", "code": ""}
        result, redirect = self._post_login(page, form)
        if redirect is None and result and (result.get("otpFields") or result.get("exchangeId")):
            values = result.get("values") or {}
            form.update({"code": input("One-time code: ").strip(), "action": values.get("action", "verify"),
                         "exchangeId": result.get("exchangeId") or values.get("exchangeId", ""),
                         "verificationType": result.get("verificationType") or values.get("verificationType", "")})
            result, redirect = self._post_login(page, form)
        if result is not None and not result.get("success"):
            raise RuntimeError(f"Kaufland login rejected: {result.get('error') or result}")
        code = self._follow(redirect) or self._follow(authz)
        if not code: raise RuntimeError("Kaufland login: no callback code issued")
        return self._token({"grant_type": "authorization_code", "code": code, "client_id": self.CLIENT,
                            "redirect_uri": self.REDIRECT, "code_verifier": verifier, "v": "1.5.22"})
    def _post_login(self, page, form):
        s, b, h = http_noredirect("POST", page + "&_data=" + urllib.parse.quote("routes/$pages/login", safe=""),
            {"User-Agent": self.UA, "Accept": "*/*", "Content-Type": "application/x-www-form-urlencoded",
             "Origin": self.BASE, "Referer": page}, urllib.parse.urlencode(form).encode())
        redirect = h.get("X-Remix-Redirect") or h.get("Location")
        if redirect: return None, urllib.parse.urljoin(self.BASE, redirect)
        try: return json.loads(b), None
        except Exception: raise RuntimeError(f"Kaufland login route HTTP {s}: {b[:200]!r}")
    def _follow(self, url):
        for _ in range(10):
            if not url: return None
            if url.startswith("com.kaufland.kaufland://"):
                return urllib.parse.parse_qs(urllib.parse.urlparse(url).query).get("code", [None])[0]
            _, _, h = http_noredirect("GET", url, {"User-Agent": self.UA})
            loc = h.get("Location") or h.get("X-Remix-Redirect")
            if not loc: return None
            url = urllib.parse.urljoin(url, loc)
        return None
    def _token(self, form, previous=None):
        s, b, _ = http("POST", self.BASE + "/token-srv/token",
            {"Accept": "application/json", "Content-Type": "application/x-www-form-urlencoded"},
            urllib.parse.urlencode(form).encode())
        if s != 200: raise RuntimeError(f"Kaufland token HTTP {s}: {b[:200]!r}")
        d = json.loads(b)
        creds = {"access_token": d["access_token"],
                 "refresh_token": d.get("refresh_token") or (previous or {}).get("refresh_token"),
                 "expires_at": time.time() + float(d.get("expires_in", 3600)),
                 "user_id": (previous or {}).get("user_id")}
        if not creds["user_id"]:
            s, b, _ = http("GET", self.BASE + "/users-srv/userinfo",
                           {"Accept": "application/json", "Authorization": f"Bearer {d['access_token']}"})
            if s != 200: raise RuntimeError(f"Kaufland userinfo HTTP {s}")
            creds["user_id"] = str(json.loads(b)["sub"])
        save_creds(self.name, creds); return creds
    def refresh_token(self, creds):
        if not creds.get("refresh_token"): return self.authenticate()
        return self._token({"grant_type": "refresh_token", "refresh_token": creds["refresh_token"],
                            "client_id": self.CLIENT, "v": "1.5.22"}, creds)
    def list_receipts(self, creds):
        out, start = [], 0
        while True:
            q = urllib.parse.urlencode({"start": start, "limit": 50, "country": self.COUNTRY, "version": 2})
            url = f"{self.API}/api/v2/customers/{urllib.parse.quote(creds['user_id'], safe='')}/transactions?{q}"
            s, b, _ = http("GET", url, {"Accept": "application/json",
                "Authorization": f"Bearer {creds['access_token']}", "client-id": self.LOYALTY,
                "app-platform": "Android", "app-version": "6.17.1"})
            if s == 401:
                creds = self.refresh_token(creds); continue
            if s != 200: raise RuntimeError(f"Kaufland transactions HTTP {s}: {b[:200]!r}")
            payload = json.loads(b)
            batch = payload if isinstance(payload, list) else next(
                (payload[k] for k in ("transactions", "items", "receipts", "results", "data")
                 if isinstance(payload.get(k), list)), None)
            if batch is None: raise RuntimeError("Kaufland: unexpected response shape")
            out += [self.get_receipt_metadata(i) for i in batch]
            if len(batch) < 50: break
            start += len(batch)
        return out
    def get_receipt_metadata(self, raw):
        ts = raw.get("timestamp") or raw.get("date") or ""
        d, _, t = str(ts).partition("T")
        store = raw.get("store") if isinstance(raw.get("store"), dict) else {}
        total = raw.get("sum", 0)
        return {"external_id": str(raw.get("id")), "date": d[:10], "time": t[:8],
                "store": store.get("name", ""), "location": store.get("city", ""),
                "total": float(str(total).replace(",", ".")) / 100,
                "currency": raw.get("currency") or "EUR", "raw": raw}
    def download_receipt(self, creds, meta):
        # No PDF endpoint is known for Kaufland; store the structured payload.
        return json.dumps(meta["raw"], ensure_ascii=False, indent=2).encode(), "json"

PROVIDERS = {"penny": Penny, "kaufland": Kaufland}

# ---------- sync ----------
def receipt_path(provider, meta, ext):
    d = meta["date"] or "unknown"
    y, m = (d[:4], d[5:7]) if len(d) >= 7 else ("unknown", "unknown")
    safe = re.sub(r"[^A-Za-z0-9._-]", "_", meta["external_id"])
    return DATA / "receipts" / provider / y / m / f"{d}_{safe}.{ext}"

def store_file(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp"); tmp.write_bytes(data); tmp.replace(path)
    return hashlib.sha256(data).hexdigest()

def sync_provider(con, name, frm, to, incremental, force_ids=None):
    stats = {"available": 0, "downloaded": 0, "skipped": 0, "failed": 0}
    con.execute("INSERT INTO sync_state(provider,last_attempt_at,status) VALUES(?,?,?) "
                "ON CONFLICT(provider) DO UPDATE SET last_attempt_at=excluded.last_attempt_at,status='running'",
                (name, now(), "running")); con.commit()
    try:
        prov = PROVIDERS[name](); creds = prov.token()
        metas = prov.list_receipts(creds)
        if incremental and not frm:
            row = con.execute("SELECT last_successful_to_date FROM sync_state WHERE provider=?", (name,)).fetchone()
            frm = row[0] if row else None
        metas = [m for m in metas if (not frm or m["date"] >= frm) and (not to or m["date"] <= to)]
        stats["available"] = len(metas)
        for meta in metas:
            row = con.execute("SELECT pdf_path,sha256,download_status FROM receipts "
                              "WHERE provider=? AND external_receipt_id=?", (name, meta["external_id"])).fetchone()
            ok = row and row["download_status"] == "ok" and row["pdf_path"] and Path(row["pdf_path"]).exists() \
                 and hashlib.sha256(Path(row["pdf_path"]).read_bytes()).hexdigest() == row["sha256"]
            if ok and not (force_ids and meta["external_id"] in force_ids):
                stats["skipped"] += 1; continue
            try:
                data, ext = prov.download_receipt(creds, meta)
                path = receipt_path(name, meta, ext); sha = store_file(path, data)
                con.execute("""INSERT INTO receipts(provider,external_receipt_id,purchase_date,purchase_time,
                    store_name,store_location,total_amount,currency,pdf_path,downloaded_at,download_status,sha256,metadata_json)
                    VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
                    ON CONFLICT(provider,external_receipt_id) DO UPDATE SET purchase_date=excluded.purchase_date,
                    purchase_time=excluded.purchase_time,store_name=excluded.store_name,store_location=excluded.store_location,
                    total_amount=excluded.total_amount,currency=excluded.currency,pdf_path=excluded.pdf_path,
                    downloaded_at=excluded.downloaded_at,download_status='ok',sha256=excluded.sha256,metadata_json=excluded.metadata_json""",
                    (name, meta["external_id"], meta["date"], meta["time"], meta["store"], meta["location"],
                     meta["total"], meta["currency"], str(path), now(), "ok", sha,
                     json.dumps(meta["raw"], ensure_ascii=False)))
                con.commit(); stats["downloaded"] += 1
            except Exception as e:
                log(f"{name} {meta['external_id']}: {e}"); stats["failed"] += 1
        if stats["failed"] == 0 and not frm:
            con.execute("UPDATE sync_state SET last_success_at=?,last_successful_to_date=?,status='ok' WHERE provider=?",
                        (now(), date.today().isoformat(), name))
        elif stats["failed"] == 0:
            con.execute("UPDATE sync_state SET last_success_at=?,status='ok' WHERE provider=?", (now(), name))
        else:
            con.execute("UPDATE sync_state SET status='partial' WHERE provider=?", (name,))
        con.commit()
    except Exception as e:
        log(f"{name}: {e}")
        con.execute("UPDATE sync_state SET status=? WHERE provider=?", (f"error: {e}"[:200], name)); con.commit()
        stats["failed"] += 1
    return stats

def main(argv=None):
    p = argparse.ArgumentParser(prog="receipts.sh", description="Download PENNY + Kaufland digital receipts")
    sub = p.add_subparsers(dest="cmd")
    for cmd in ("sync", "list", "export"):
        sp = sub.add_parser(cmd); sp.add_argument("--provider", choices=list(PROVIDERS))
        sp.add_argument("--from", dest="frm"); sp.add_argument("--to")
        if cmd == "sync": sp.add_argument("--incremental", action="store_true")
        if cmd == "export": sp.add_argument("--format", default="csv", choices=["csv"]); sp.add_argument("--out")
    sub.add_parser("status")
    dl = sub.add_parser("download"); dl.add_argument("--provider", required=True, choices=list(PROVIDERS)); dl.add_argument("--id", required=True)
    a = p.parse_args(argv); cmd = a.cmd or "sync"
    # A bare "receipts.sh" has no sub-parser, so the shared flags do not exist
    # on the namespace yet. Default them before anything reads them.
    for name, default in (("provider", None), ("frm", None), ("to", None),
                          ("incremental", False), ("format", "csv"), ("out", None)):
        if not hasattr(a, name):
            setattr(a, name, default)
    DATA.mkdir(parents=True, exist_ok=True)
    lock = open(DATA / ".sync.lock", "w")
    try: fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError: print("another receipts run is active", file=sys.stderr); return 2
    con = db()
    if cmd == "sync":
        names = [a.provider] if a.provider else list(PROVIDERS)
        print("Grocery Receipt Synchronization\n================================")
        tot_d = tot_f = 0
        for n in names:
            s = sync_provider(con, n, getattr(a, "frm", None), getattr(a, "to", None), getattr(a, "incremental", False))
            print(f"{n.upper()}\n  Available:   {s['available']}\n  Downloaded:  {s['downloaded']}\n  Skipped:     {s['skipped']}\n  Failed:      {s['failed']}")
            tot_d += s["downloaded"]; tot_f += s["failed"]
        print(f"TOTAL\n  Downloaded:  {tot_d}\n  Failed:      {tot_f}\nDatabase: {DATA/'database'/'receipts.sqlite'}")
        return 1 if tot_f else 0
    if cmd == "download":
        s = sync_provider(con, a.provider, None, None, False, force_ids={a.id})
        # force path: re-run filtered to the id by deleting ok flag is complex; report stats
        print(s); return 0 if s["failed"] == 0 else 1
    if cmd == "status":
        for r in con.execute("SELECT * FROM sync_state ORDER BY provider"):
            print(dict(r))
        for r in con.execute("SELECT provider,count(*) n FROM receipts GROUP BY provider"):
            print(r["provider"], r["n"], "receipts")
        return 0
    rows = con.execute("SELECT * FROM receipts WHERE (? IS NULL OR provider=?) AND (? IS NULL OR purchase_date>=?) "
                       "AND (? IS NULL OR purchase_date<=?) ORDER BY purchase_date",
                       (a.provider, a.provider, a.frm, a.frm, a.to, a.to)).fetchall()
    if cmd == "list":
        for r in rows: print(r["provider"], r["purchase_date"], r["external_receipt_id"], r["total_amount"], r["currency"], r["pdf_path"])
        return 0
    if cmd == "export":
        out = open(a.out, "w", newline="", encoding="utf-8-sig") if a.out else sys.stdout
        w = csv.writer(out); w.writerow(["Provider", "Receipt ID", "Purchase date", "Purchase time", "Store", "Location", "Total", "Currency", "PDF path"])
        for r in rows: w.writerow([r["provider"], r["external_receipt_id"], r["purchase_date"], r["purchase_time"],
                                   r["store_name"], r["store_location"], f"{r['total_amount']:.2f}", r["currency"], r["pdf_path"]])
        if a.out: out.close(); print(a.out)
        return 0
    return 0

if __name__ == "__main__":
    sys.exit(main())
