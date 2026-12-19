#!/usr/bin/env bash
# Post-deploy smoke checks for https://sigao.app
set -uo pipefail
BASE="${1:-https://sigao.app}"
fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }
assert_cmd() {
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then ok "$name"; else bad "$name"; fi
}

code=$(curl -sS -o /tmp/sigao_health.json -w '%{http_code}' --max-time 10 "$BASE/healthz" || true)
[ "$code" = "200" ] && grep -q '"ok":true' /tmp/sigao_health.json && ok "healthz" || bad "healthz ($code)"

code=$(curl -sS -o /tmp/sigao_home.html -w '%{http_code}' --max-time 10 "$BASE/" || true)
[ "$code" = "200" ] && grep -q '思高小助手' /tmp/sigao_home.html && ok "home 200" || bad "home 200 ($code)"
assert_cmd "home book link" grep -q '/book/' /tmp/sigao_home.html

code=$(curl -sS -o /tmp/sigao_book.html -w '%{http_code}' --max-time 10 "$BASE/book/matthew/" || true)
[ "$code" = "200" ] && grep -q '玛窦福音' /tmp/sigao_book.html && grep -q 'id="offline-book"' /tmp/sigao_book.html && ok "book page" || bad "book page ($code)"

code=$(curl -sS --compressed -o /tmp/sigao_chapter.html -w '%{http_code}' --max-time 10 "$BASE/book/matthew/1/" || true)
[ "$code" = "200" ] && grep -q '亚巴郎之子' /tmp/sigao_chapter.html && grep -q 'id="v-1"' /tmp/sigao_chapter.html && ok "chapter page" || bad "chapter page ($code)"

code=$(curl -sS -o /tmp/sigao_search.html -w '%{http_code}' --max-time 10 --get --data-urlencode 'q=玛窦' "$BASE/search" || true)
[ "$code" = "200" ] && grep -q '玛窦福音' /tmp/sigao_search.html && ok "search" || bad "search ($code)"

code=$(curl -sS -o /tmp/sigao_search_xss.html -w '%{http_code}' --max-time 10 --get --data-urlencode 'q=<script>alert(1)</script>' "$BASE/search" || true)
if [ "$code" = "200" ] && ! grep -q '<script>alert(1)</script>' /tmp/sigao_search_xss.html; then ok "search XSS escaped"; else bad "search XSS escaped"; fi

code=$(curl -sS -o /tmp/sigao_recent.html -w '%{http_code}' --max-time 10 "$BASE/recent/" || true)
[ "$code" = "200" ] && ok "recent page" || bad "recent page ($code)"

code=$(curl -sS -o /tmp/sigao_bookmarks.html -w '%{http_code}' --max-time 10 "$BASE/bookmarks/" || true)
[ "$code" = "200" ] && grep -q '我的收藏' /tmp/sigao_bookmarks.html && ok "bookmarks page" || bad "bookmarks page ($code)"

code=$(curl -sS -o /tmp/sigao_sitemap.xml -w '%{http_code}' --max-time 10 "$BASE/sitemap.xml" || true)
[ "$code" = "200" ] && grep -q 'https://sigao.app/book/genesis/1/' /tmp/sigao_sitemap.xml && ok "sitemap" || bad "sitemap ($code)"

code=$(curl -sS -o /tmp/sigao_robots.txt -w '%{http_code}' --max-time 10 "$BASE/robots.txt" || true)
[ "$code" = "200" ] && grep -q 'Allow: /' /tmp/sigao_robots.txt && grep -q 'Sitemap:' /tmp/sigao_robots.txt && ok "robots allows indexing" || bad "robots allows indexing ($code)"

code=$(curl -sS -o /tmp/sigao_sw.js -w '%{http_code}' --max-time 10 "$BASE/sw.js" || true)
[ "$code" = "200" ] && grep -q "sigao-offline-v1" /tmp/sigao_sw.js && ok "service worker" || bad "service worker ($code)"

code=$(curl -sS -o /tmp/sigao_offline.html -w '%{http_code}' --max-time 10 "$BASE/offline/" || true)
[ "$code" = "200" ] && grep -q 'id="offline-site-panel"' /tmp/sigao_offline.html && grep -q '/assets/offline-manifest-' /tmp/sigao_offline.html && ok "offline page" || bad "offline page ($code)"

code=$(curl -sS -o /tmp/sigao_offline_search.html -w '%{http_code}' --max-time 10 "$BASE/offline-search/" || true)
[ "$code" = "200" ] && grep -q 'id="offline-search-form"' /tmp/sigao_offline_search.html && grep -q '/assets/offline-search-' /tmp/sigao_offline_search.html && ok "offline search page" || bad "offline search page ($code)"

code=$(curl -sS -o /tmp/sigao_book_intro.html -w '%{http_code}' --max-time 10 "$BASE/book/genesis/" || true)
[ "$code" = "200" ] && grep -q '本卷导读' /tmp/sigao_book_intro.html && ok "book intro" || bad "book intro ($code)"

code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$BASE/admin/" || true)
[ "$code" = "303" ] && ok "admin redirects login" || bad "admin redirects login ($code)"

code=$(curl -sS -o /tmp/sigao_login.html -w '%{http_code}' --max-time 10 "$BASE/admin/login" || true)
[ "$code" = "200" ] && grep -q '管理后台登录' /tmp/sigao_login.html && ok "admin login page" || bad "admin login page ($code)"

code=$(curl -sS -o /tmp/sigao_404.html -w '%{http_code}' --max-time 10 "$BASE/definitely-not-a-page" || true)
[ "$code" = "404" ] && ok "404 status" || bad "404 status ($code)"

code=$(curl -sS -o /tmp/sigao_api404.json -w '%{http_code}' --max-time 10 "$BASE/api/nope" || true)
body_ok=0
grep -q '"ok":false' /tmp/sigao_api404.json && body_ok=1
[ "$code" = "404" ] && [ "$body_ok" = "1" ] && ok "api 404 json" || bad "api 404 json ($code)"

assert_cmd "static css" curl -fsS --max-time 10 "$BASE/assets/app.css"
assert_cmd "security header CSP" bash -c "curl -fsSI --max-time 10 '$BASE/' | grep -qi 'content-security-policy'"
assert_cmd "security header HSTS" bash -c "curl -fsSI --max-time 10 '$BASE/' | grep -qi 'strict-transport-security'"
n=$(curl -sSI --max-time 10 "$BASE/" | grep -ci 'x-powered-by' || true)
[ "$n" = "0" ] && ok "no old express header" || bad "no old express header"
n=$(curl -sSI --max-time 10 "$BASE/" | grep -ci '^x-robots-tag:.*noindex' || true)
[ "$n" = "0" ] && ok "public pages indexable" || bad "public pages indexable"
n=$(curl -sS -D - -o /dev/null --max-time 10 "$BASE/admin/login" | grep -ci '^x-robots-tag:.*noindex' || true)
[ "$n" = "1" ] && ok "admin noindex header" || bad "admin noindex header"

perf_out="${SIGAO_PERF_GATE_OUT:-/tmp/sigao_perf_gate.json}"
perf_log="${SIGAO_PERF_GATE_LOG:-/tmp/sigao_perf_gate.log}"
if [ ! -d /var/www/sigao/current ]; then
  bad "perf gate prerequisite: /var/www/sigao/current missing"
elif ! command -v python3 >/dev/null 2>&1; then
  bad "perf gate prerequisite: python3 missing"
elif python3 "$(dirname "$0")/perf_gate.py" --base "$BASE" --release-dir /var/www/sigao/current --profile production --browser --strict --out "$perf_out" >"$perf_log" 2>&1; then
  if python3 - "$perf_out" <<'PYCHK'
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
assert d.get("ok") is True
assert d.get("profile") == "production" and d.get("topology") == "remote" and d.get("strict") is True
for dev in ("desktop", "mobile"):
    pages = d["browser"][dev]
    for name in ("home", "book", "chapter-short", "chapter-long", "search", "bookmarks", "recent", "offline", "offline-search", "admin-login", "404"):
        p = pages[name]
        assert isinstance(p.get("runs"), int) and p["runs"] >= 3
        assert p.get("cls") == 0 and not p.get("errors")
PYCHK
  then
    ok "perf gate (release+http+browser strict production, topology=remote)"
  else
    bad "perf gate result incomplete/invalid ($perf_out)"
  fi
else
  bad "perf gate failed (see $perf_log $perf_out)"
fi

if [ "$fail" -ne 0 ]; then echo "SMOKE FAILED"; exit 1; fi
echo "ALL SMOKE CHECKS PASSED"
