#!/usr/bin/env python3
"""Tiny staging front for the CI performance gate.

Serves a candidate static release with precompressed .gz assets (like nginx)
and proxies dynamic routes to the locally running Go server.
"""
import argparse
import base64
import hashlib
import http.client
import mimetypes
import os
import posixpath
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import unquote, urlsplit

DYNAMIC_PREFIXES = ("/search", "/admin/", "/api/", "/healthz")


class StageServer(ThreadingHTTPServer):
    allow_reuse_address = True

    def __init__(self, addr, root, upstream):
        self.root = Path(root).resolve()
        self.upstream = upstream
        boot = self.root / "assets" / "boot.js"
        digest = base64.b64encode(hashlib.sha256(boot.read_bytes()).digest()).decode()
        self.csp = ("default-src 'self'; script-src 'self' 'sha256-" + digest + "'; "
                    "style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; "
                    "connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'")
        self.cache = {}
        up = urlsplit(upstream)
        self.up_host = up.hostname or "127.0.0.1"
        self.up_port = up.port or 80
        super().__init__(addr, StageHandler)


class StageHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):
        pass

    def do_GET(self):
        self.handle_request(head=False)

    def do_HEAD(self):
        self.handle_request(head=True)

    def handle_request(self, head):
        url = urlsplit(self.path)
        path = unquote(url.path)
        if any(path == p or path.startswith(p) for p in DYNAMIC_PREFIXES):
            self.proxy(head)
            return
        self.serve_static(path, head)

    def proxy(self, head):
        srv = self.server
        conn = http.client.HTTPConnection(srv.up_host, srv.up_port, timeout=30)
        headers = {}
        for k in ("Accept", "Accept-Encoding", "Content-Type", "Content-Length", "Cookie", "User-Agent"):
            if self.headers.get(k):
                headers[k] = self.headers[k]
        body = None
        if self.command in ("POST", "PUT", "PATCH"):
            length = int(self.headers.get("Content-Length") or 0)
            body = self.rfile.read(length) if length else b""
        try:
            conn.request(self.command, self.path, body=body, headers=headers)
            res = conn.getresponse()
            data = res.read()
            self.send_response(res.status)
            for k, v in res.getheaders():
                if k.lower() in ("transfer-encoding", "connection", "content-length"):
                    continue
                self.send_header(k, v)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            if not head:
                self.wfile.write(data)
        except Exception:
            self.send_error(502)
        finally:
            conn.close()

    def serve_static(self, path, head):
        srv = self.server
        rel = posixpath.normpath(path).lstrip("/")
        if path.endswith("/"):
            rel = os.path.join(rel, "index.html") if rel else "index.html"
        candidate = (srv.root / rel).resolve()
        try:
            candidate.relative_to(srv.root)
        except ValueError:
            self.not_found(head)
            return
        if candidate.is_dir():
            candidate = candidate / "index.html"
        status = 200
        if not candidate.is_file():
            if path.endswith("/") or "." in posixpath.basename(path):
                self.not_found(head)
                return
            candidate = (srv.root / rel / "index.html").resolve()
            if not candidate.is_file():
                self.not_found(head)
                return
        gz = Path(str(candidate) + ".gz")
        use_gz = ("gzip" in (self.headers.get("Accept-Encoding") or "")) and gz.is_file()
        cache_key = (str(candidate), use_gz)
        cached = srv.cache.get(cache_key)
        if cached is None:
            ctype = mimetypes.guess_type(str(candidate))[0] or "application/octet-stream"
            if candidate.suffix == ".html":
                ctype = "text/html; charset=utf-8"
            elif candidate.suffix == ".js":
                ctype = "text/javascript; charset=utf-8"
            elif candidate.suffix == ".json":
                ctype = "application/json; charset=utf-8"
            elif candidate.suffix == ".webmanifest":
                ctype = "application/manifest+json"
            data = gz.read_bytes() if use_gz else candidate.read_bytes()
            lines = ["HTTP/1.1 200 OK", "Content-Type: " + ctype, "Content-Length: " + str(len(data)),
                     "Cache-Control: no-cache", "Strict-Transport-Security: max-age=31536000; includeSubDomains",
                     "X-Content-Type-Options: nosniff", "X-Frame-Options: SAMEORIGIN",
                     "Referrer-Policy: strict-origin-when-cross-origin"]
            if use_gz:
                lines.append("Content-Encoding: gzip")
            if candidate.suffix == ".html":
                lines.append("Content-Security-Policy: " + srv.csp)
            header_bytes = ("\r\n".join(lines) + "\r\n\r\n").encode()
            cached = (header_bytes, data)
            srv.cache[cache_key] = cached
        header_bytes, data = cached
        self.wfile.write(header_bytes if head else header_bytes + data)

    def not_found(self, head):
        srv = self.server
        page = srv.root / "404.html"
        gz = Path(str(page) + ".gz")
        use_gz = ("gzip" in (self.headers.get("Accept-Encoding") or "")) and gz.is_file()
        key = ("404", use_gz)
        cached = srv.cache.get(key)
        if cached is None:
            data = gz.read_bytes() if use_gz else page.read_bytes()
            lines = ["HTTP/1.1 404 Not Found", "Content-Type: text/html; charset=utf-8",
                     "Content-Length: " + str(len(data)), "Cache-Control: no-cache",
                     "Content-Security-Policy: " + srv.csp]
            if use_gz:
                lines.append("Content-Encoding: gzip")
            cached = (("\r\n".join(lines) + "\r\n\r\n").encode(), data)
            srv.cache[key] = cached
        header_bytes, data = cached
        self.wfile.write(header_bytes if head else header_bytes + data)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", required=True)
    ap.add_argument("--upstream", required=True)
    ap.add_argument("--port", type=int, default=18081)
    args = ap.parse_args()
    srv = StageServer(("127.0.0.1", args.port), args.root, args.upstream)
    print(f"ci stage {args.root} on :{args.port} -> {args.upstream}", flush=True)
    srv.serve_forever()


if __name__ == "__main__":
    main()
