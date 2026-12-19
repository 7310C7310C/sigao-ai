#!/usr/bin/env python3
"""Automated speed/health gate for sigao.app.

Checks static release budgets, HTTP delivery (gzip/CSP/HSTS/status/TTFB), and
optionally cold-start Core Web Vitals with Playwright Chromium. Exits non-zero
on any breach so CI/deploy can block regressions.
"""
import argparse
import http.client
import json
import ssl
import statistics
import sys
import time
from pathlib import Path
from urllib.parse import urlsplit

PAGES = [
    ("home", "/"), ("book", "/book/genesis/"), ("chapter-short", "/book/genesis/1/"),
    ("chapter-long", "/book/psalms/119/"), ("search", "/search?q=%E5%A4%A9%E4%B8%BB"),
    ("bookmarks", "/bookmarks/"), ("recent", "/recent/"), ("offline", "/offline/"),
    ("offline-search", "/offline-search/"), ("admin-login", "/admin/login"),
    ("404", "/definitely-not-a-page-perf-gate"),
]
STATIC_NAMES = {"home", "book", "chapter-short", "chapter-long", "bookmarks", "recent", "offline", "offline-search"}
GZIP_REQUIRED = {"home", "book", "chapter-short", "chapter-long", "offline-search"}
ASSET_LIMITS = [
    ("app.js.gz", 10500), ("extras.js.gz", 3000), ("app.css.gz", 7000),
    ("boot.js.gz", 700), ("offline.js.gz", 6500), ("offline-site.js.gz", 9500),
    ("offline-search.js.gz", 5500), ("zh-convert.js.gz", 2500),
]
LOCAL_HOSTS = {"127.0.0.1", "localhost", "::1"}


def base_parts(base):
    u = urlsplit(base)
    return u.scheme.lower(), (u.hostname or "").lower()


def is_local_base(base):
    return base_parts(base)[1] in LOCAL_HOSTS


def scan_release(root, fails):
    root = Path(root)
    html = list(root.rglob("*.html"))
    if len(html) < 1400:
        fails.append(f"release HTML count {len(html)} < 1400")
        return {}
    raw, gz, missing = [], [], 0
    for p in html:
        raw.append(p.stat().st_size)
        gzp = Path(str(p) + ".gz")
        if gzp.exists():
            gz.append(gzp.stat().st_size)
        else:
            missing += 1

    def med(v):
        return statistics.median(v) if v else 0

    out = {
        "html_count": len(html), "gz_missing": missing,
        "html_raw_median": int(med(raw)), "html_gz_median": int(med(gz)), "html_gz_max": max(gz) if gz else 0,
        "assets": {},
    }
    if missing:
        fails.append(f"missing .gz files: {missing}")
    if out["html_gz_median"] > 10000:
        fails.append(f"HTML gzip median {out['html_gz_median']} > 10000B")
    if out["html_gz_max"] > 17000:
        fails.append(f"HTML gzip max {out['html_gz_max']} > 17000B")
    assets = root / "assets"
    for name, limit in ASSET_LIMITS:
        p = assets / name
        if not p.exists():
            fails.append(f"missing asset {name}")
            continue
        size = p.stat().st_size
        rawp = assets / name[:-3]
        out["assets"][name] = {"gz": size, "raw": rawp.stat().st_size if rawp.exists() else None, "limit": limit}
        if size > limit:
            fails.append(f"{name} {size} > {limit}B")
    return out


def http_checks(base, strict, fails):
    base = base.rstrip("/")
    parsed = base.split("://", 1)
    scheme = parsed[0]
    host = parsed[1].split("/", 1)[0]
    hostname = host.split(":", 1)[0]
    port = int(host.split(":", 1)[1]) if ":" in host else (443 if scheme == "https" else 80)

    def connect():
        if scheme == "https":
            return http.client.HTTPSConnection(hostname, port, timeout=15, context=ssl.create_default_context())
        return http.client.HTTPConnection(hostname, port, timeout=15)

    is_local = is_local_base(base)
    out = {"pages": {}, "ttfb_ms": {}, "topology": "local" if is_local else "remote"}
    conn = connect()
    static_times, search_times = [], []
    for name, path in PAGES:
        last = {}
        for rep in range(7 if name == "search" else 5):
            if name == "search" and rep > 0:
                time.sleep(0.25)
            try:
                t0 = time.perf_counter()
                conn.request("GET", path, headers={"Accept-Encoding": "gzip"})
                res = conn.getresponse()
                ttfb = (time.perf_counter() - t0) * 1000
                body = res.read()
            except Exception as e:
                fails.append(f"{name} request error: {e}")
                try:
                    conn.close()
                except Exception:
                    pass
                conn = connect()
                break
            if name == "404":
                if res.status != 404:
                    fails.append(f"{name} status {res.status} != 404")
            elif res.status != 200:
                fails.append(f"{name} status {res.status} != 200")
            if name in GZIP_REQUIRED and res.getheader("content-encoding") != "gzip":
                fails.append(f"{name} missing gzip encoding")
            if name in STATIC_NAMES:
                static_times.append(ttfb)
            if name == "search":
                search_times.append(ttfb)
            last = {"status": res.status, "transfer": len(body), "encoding": res.getheader("content-encoding"),
                    "ttfb_ms": round(ttfb, 3)}
        out["pages"][name] = last
    conn.close()
    headers = {}
    try:
        conn = connect()
        conn.request("HEAD", "/", headers={"Accept-Encoding": "gzip"})
        r = conn.getresponse()
        r.read()
        headers = {k.lower(): v for k, v in r.getheaders()}
        conn.close()
    except Exception as e:
        fails.append(f"header check error: {e}")
    for h in ("content-security-policy", "strict-transport-security", "x-content-type-options"):
        if not headers.get(h):
            fails.append(f"missing header {h}")
    out["ttfb_ms"]["static_median"] = round(statistics.median(static_times), 3) if static_times else None
    out["ttfb_ms"]["search_median"] = round(statistics.median(search_times), 3) if search_times else None
    if strict:
        static_limit = 3.0 if is_local else 1.0
        search_limit = 75.0 if is_local else 20.0
    else:
        static_limit, search_limit = 500.0, 2000.0
    if static_times and out["ttfb_ms"]["static_median"] > static_limit:
        fails.append(f"static TTFB median {out['ttfb_ms']['static_median']}ms > {static_limit}ms")
    if search_times and out["ttfb_ms"]["search_median"] > search_limit:
        fails.append(f"search TTFB median {out['ttfb_ms']['search_median']}ms > {search_limit}ms")
    return out


def browser_checks(base, strict, fails):
    try:
        from playwright.sync_api import sync_playwright
    except Exception as e:
        print("SKIP browser: playwright not installed:", e)
        return {"skipped": "playwright not installed"}
    is_local = is_local_base(base)
    if strict:
        lcp_limits = {"desktop": 500 if is_local else 300, "mobile": 1500 if is_local else 1000}
    else:
        lcp_limits = {"desktop": 600, "mobile": 1500}
    cls_limit = 0.0 if strict else 0.01
    runs = 3 if strict else 1
    out = {}
    init = """() => {
      window.__pg={fcp:0,lcp:0,cls:0};
      try{new PerformanceObserver(function(l){l.getEntries().forEach(function(e){if(!e.hadRecentInput)window.__pg.cls+=e.value;});}).observe({type:'layout-shift',buffered:true});}catch(e){}
      try{new PerformanceObserver(function(l){l.getEntries().forEach(function(e){window.__pg.lcp=e.startTime;});}).observe({type:'largest-contentful-paint',buffered:true});}catch(e){}
      try{new PerformanceObserver(function(l){l.getEntries().forEach(function(e){if(e.name==='first-contentful-paint')window.__pg.fcp=e.startTime;});}).observe({type:'paint',buffered:true});}catch(e){}
    }"""
    with sync_playwright() as p:
        b = p.chromium.launch(headless=True, args=["--no-sandbox"])
        # Warm up Chromium once so cold first-load overhead does not skew page 1.
        try:
            warm_ctx = b.new_context(viewport={"width": 1200, "height": 800})
            warm_pg = warm_ctx.new_page()
            warm_pg.goto(base.rstrip("/") + "/", wait_until="load", timeout=45000)
            warm_pg.wait_for_timeout(300)
            warm_ctx.close()
        except Exception:
            pass
        for dev in ("desktop", "mobile"):
            out[dev] = {}
            for name, path in PAGES:
                samples, errors = [], []
                for run in range(runs):
                    ctx = b.new_context(viewport={"width": 1200, "height": 800} if dev == "desktop" else {"width": 390, "height": 844},
                                        is_mobile=dev == "mobile", has_touch=dev == "mobile")
                    pg = ctx.new_page()
                    errs = []
                    pg.on("pageerror", lambda e: errs.append(str(e)))
                    pg.add_init_script("(" + init + ")();")
                    if dev == "mobile":
                        cdp = ctx.new_cdp_session(pg)
                        cdp.send("Network.enable")
                        cdp.send("Network.emulateNetworkConditions", {"offline": False, "latency": 150, "downloadThroughput": 512 * 1024, "uploadThroughput": 384 * 1024, "connectionType": "cellular4g"})
                        cdp.send("Emulation.setCPUThrottlingRate", {"rate": 4})
                    try:
                        pg.goto(base.rstrip("/") + path, wait_until="load", timeout=45000)
                        pg.wait_for_timeout(700)
                        data = pg.evaluate("() => ({fcp: Math.round(window.__pg.fcp), lcp: Math.round(window.__pg.lcp), cls: Math.round(window.__pg.cls * 10000) / 10000})")
                    except Exception as e:
                        fails.append(f"browser {dev} {name} run{run+1}: {e}")
                        ctx.close()
                        continue
                    samples.append(data)
                    errors.extend(errs)
                    ctx.close()
                if not samples:
                    continue
                lcp_samples = [x["lcp"] for x in samples]
                fcp_samples = [x["fcp"] for x in samples]
                cls_samples = [x["cls"] for x in samples]
                data = {
                    "fcp": int(statistics.median(fcp_samples)),
                    "lcp": int(statistics.median(lcp_samples)),
                    "cls": max(cls_samples),
                    "lcp_samples": lcp_samples,
                    "fcp_samples": fcp_samples,
                    "cls_samples": cls_samples,
                    "errors": errors[:4],
                    "runs": len(samples),
                }
                out[dev][name] = data
                limit = lcp_limits[dev]
                if data["lcp"] > limit:
                    fails.append(f"{dev} {name} median LCP {data['lcp']}ms > {limit}ms (samples={lcp_samples})")
                if data["cls"] > cls_limit:
                    fails.append(f"{dev} {name} max CLS {data['cls']} > {cls_limit} (samples={cls_samples})")
                if errors:
                    fails.append(f"{dev} {name} pageerrors: {errors[:2]}")
        b.close()
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="https://sigao.app")
    ap.add_argument("--release-dir", default="")
    ap.add_argument("--http-only", action="store_true")
    ap.add_argument("--release-only", action="store_true")
    ap.add_argument("--browser", action="store_true")
    ap.add_argument("--strict", action="store_true", help="strict budgets; production HTTPS uses LCP 300/1000ms, CLS=0, TTFB 1/20ms; local CI stage uses 500/1500ms, CLS=0, 3/75ms")
    ap.add_argument("--profile", choices=["auto", "local-ci", "production"], default="auto",
                    help="production requires non-local HTTPS + browser + release-dir; local-ci requires local HTTP; auto infers from strict/base")
    ap.add_argument("--out", default="")
    args = ap.parse_args()
    scheme, hostname = base_parts(args.base)
    local = hostname in LOCAL_HOSTS
    profile = args.profile
    if profile == "auto":
        if args.strict:
            profile = "local-ci" if local else "production"
        else:
            profile = "relaxed"
    if profile == "production":
        if scheme != "https" or local:
            ap.error("--profile production requires a non-local HTTPS base URL")
        if not args.strict or not args.browser or args.http_only or args.release_only:
            ap.error("--profile production requires --strict --browser (no --http-only/--release-only)")
        if not args.release_dir:
            ap.error("--profile production requires --release-dir for release budgets")
    elif profile == "local-ci":
        if scheme != "http" or not local:
            ap.error("--profile local-ci requires a local HTTP base URL")
        if not args.strict or not args.browser or args.http_only or args.release_only:
            ap.error("--profile local-ci requires --strict --browser (no --http-only/--release-only)")
        if not args.release_dir:
            ap.error("--profile local-ci requires --release-dir for release budgets")
    elif profile == "relaxed":
        args.strict = False
    fails = []
    result = {
        "base": args.base, "strict": args.strict, "profile": profile,
        "topology": "local" if local else "remote",
        "release": {}, "http": {}, "browser": {},
    }
    if args.release_dir:
        result["release"] = scan_release(args.release_dir, fails)
    if not args.release_only:
        result["http"] = http_checks(args.base, args.strict, fails)
        if args.browser and not args.http_only:
            result["browser"] = browser_checks(args.base, args.strict, fails)
    result["ok"] = not fails
    result["failures"] = fails
    if args.out:
        Path(args.out).write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(result, ensure_ascii=False, indent=2))
    if fails:
        print("PERF GATE FAILED", file=sys.stderr)
        sys.exit(1)
    print("PERF GATE PASSED")


if __name__ == "__main__":
    main()
