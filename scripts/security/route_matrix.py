#!/usr/bin/env python3
"""Route authorization matrix: calls every route registered in the Go services WITHOUT credentials (and with a bogus
token) against a base URL, and lists every route that answers something other than a refusal.

Run only against a staging stack you own (never production):  python scripts/security/route_matrix.py http://127.0.0.1:8080
Routes that send messages or lock accounts are skipped. Public routes are expected: they are listed in
scripts/security/public_routes.txt (one 'METHOD /path' per line); anything else open is reported as a failure.
"""
import re, sys, json, pathlib, urllib.request, urllib.error

SKIP = ("/auth/request-otp", "/auth/verify-otp", "/auth/staff/login", "/auth/google", "/auth/phone", "/webhooks/")
root = pathlib.Path(__file__).resolve().parents[2]
base = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else ""
if not base:
    sys.exit("usage: route_matrix.py <staging base url>")
if "trezutil.com" in base:
    sys.exit("refusing to probe production")

routes = set()
pat = re.compile(r'(?:HandleFunc|Handle)\("([A-Z]+) (/[^"]*)"')
for f in list((root / "cmd").rglob("*.go")) + list((root / "internal").rglob("*.go")):
    if f.name.endswith("_test.go"):
        continue
    for m in pat.finditer(f.read_text(encoding="utf-8", errors="ignore")):
        routes.add((m.group(1), m.group(2)))

public = set()
pf = root / "scripts/security/public_routes.txt"
if pf.exists():
    public = {l.strip() for l in pf.read_text().splitlines() if l.strip() and not l.startswith("#")}

def call(method, path, token):
    path = re.sub(r"\{[^}]+\}", "00000000-0000-0000-0000-000000000001", path)
    req = urllib.request.Request(base + path, method=method, data=b"{}" if method in ("POST", "PUT", "PATCH") else None)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    try:
        return urllib.request.urlopen(req, timeout=15).status
    except urllib.error.HTTPError as e:
        return e.code
    except Exception:
        return 0

open_routes, bogus_ok = [], []
for method, path in sorted(routes, key=lambda r: (r[1], r[0])):
    if not path.startswith("/api/v1/") or any(s in path for s in SKIP):
        continue
    a = call(method, path, "")
    b = call(method, path, "not.a.token")
    key = f"{method} {path}"
    if a not in (401, 403, 404, 405, 0):
        open_routes.append((key, a))
    if b not in (401, 403, 404, 405, 0) and a in (401, 403, 404, 405):
        bogus_ok.append((key, b))
unexpected = [(k, s) for k, s in open_routes if k not in public]
print(json.dumps({"routes": len(routes), "open_without_token": len(open_routes), "unexpected_open": unexpected,
                  "invalid_token_not_refused": bogus_ok}, indent=1))
sys.exit(1 if unexpected or bogus_ok else 0)
