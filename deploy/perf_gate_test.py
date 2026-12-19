#!/usr/bin/env python3
"""Unit tests for perf_gate URL/profile/browser-result guards."""
import base64
import hashlib
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import perf_gate as pg  # noqa: E402


PAGE_NAMES = [name for name, _ in pg.PAGES]


def full_browser_result(runs=3):
    out = {}
    for dev in ("desktop", "mobile"):
        out[dev] = {
            name: {"runs": runs, "lcp": 100, "cls": 0.0, "errors": [], "lcp_samples": [100] * runs}
            for name in PAGE_NAMES
        }
    return out


class PerfGateGuardTests(unittest.TestCase):
    def test_local_host_matrix(self):
        local = [
            "localhost", "localhost.", "LOCALHOST", "foo.localhost", "foo.localhost.",
            "127.0.0.1", "127.0.0.1.", "127.0.0.2", "127.1", "2130706433",
            "0.0.0.0", "::1", "::ffff:127.0.0.1", "[::1]", "[::ffff:127.0.0.1]",
        ]
        remote = ["sigao.app", "localhost.evil.com", "8.8.8.8", "192.168.1.1", "example.com", ""]
        for host in local:
            self.assertTrue(pg.is_local_host(host), host)
        for host in remote:
            self.assertFalse(pg.is_local_host(host), host)

    def test_url_parsing_matches_http_and_browser(self):
        self.assertEqual(pg.base_parts("HTTPS://SIGAO.APP/path"), ("https", "sigao.app", 443))
        self.assertEqual(pg.base_parts("http://[::1]:18381/x"), ("http", "::1", 18381))
        self.assertEqual(pg.base_parts("https://localhost.:18381"), ("https", "localhost", 18381))
        self.assertEqual(pg.canonical_base("HTTPS://SIGAO.APP/x"), "https://sigao.app")
        self.assertEqual(pg.canonical_base("http://[::1]:18081/a"), "http://[::1]:18081")
        self.assertTrue(pg.is_local_base("https://localhost.:18381"))
        self.assertTrue(pg.is_local_base("https://[::ffff:127.0.0.1]/"))
        self.assertFalse(pg.is_local_base("https://SIGAO.APP"))

    def test_profile_validation(self):
        rejected_prod = [
            "https://localhost.:18381", "https://127.0.0.1", "https://127.0.0.2",
            "https://127.1", "https://2130706433", "https://0.0.0.0",
            "https://[::1]/", "https://[::ffff:127.0.0.1]/", "http://sigao.app",
        ]
        for base in rejected_prod:
            with self.assertRaises(ValueError, msg=base):
                pg.validate_profile("production", base, True, True, False, False, "/tmp/release")
        pg.validate_profile("production", "https://SIGAO.APP", True, True, False, False, "/tmp/release")
        for kwargs in (
            dict(strict=False, browser=True, http_only=False, release_only=False, release_dir="/tmp/r"),
            dict(strict=True, browser=False, http_only=False, release_only=False, release_dir="/tmp/r"),
            dict(strict=True, browser=True, http_only=True, release_only=False, release_dir="/tmp/r"),
            dict(strict=True, browser=True, http_only=False, release_only=True, release_dir="/tmp/r"),
            dict(strict=True, browser=True, http_only=False, release_only=False, release_dir=""),
        ):
            with self.assertRaises(ValueError, msg=repr(kwargs)):
                pg.validate_profile("production", "https://sigao.app", **kwargs)
        pg.validate_profile("local-ci", "http://[::1]:18081", True, True, False, False, "/tmp/release")
        pg.validate_profile("local-ci", "http://localhost.:18081", True, True, False, False, "/tmp/release")
        for base in ("https://sigao.app", "http://example.com", "https://127.0.0.1"):
            with self.assertRaises(ValueError, msg=base):
                pg.validate_profile("local-ci", base, True, True, False, False, "/tmp/release")

    def test_browser_result_must_be_complete(self):
        fails = []
        pg.validate_browser_result({"skipped": "no playwright"}, fails, strict=True)
        self.assertTrue(fails)
        fails = []
        pg.validate_browser_result({}, fails, strict=True)
        self.assertTrue(fails)
        partial = full_browser_result(3)
        partial["desktop"]["home"]["runs"] = 1
        fails = []
        pg.validate_browser_result(partial, fails, strict=True)
        self.assertTrue(any("desktop home" in f for f in fails))
        fails = []
        pg.validate_browser_result(full_browser_result(3), fails, strict=True)
        self.assertFalse(fails)
        fails = []
        pg.validate_browser_result(full_browser_result(1), fails, strict=True)
        self.assertTrue(fails)

    def test_deploy_nginx_boot_csp_hash_matches_boot_js(self):
        root = Path(__file__).resolve().parent.parent
        boot = (root / "web" / "static" / "boot.js").read_bytes()
        digest = base64.b64encode(hashlib.sha256(boot).digest()).decode()
        for name in ("nginx-sigao.app.conf", "nginx-sigao.locations.conf"):
            text = (root / "deploy" / name).read_text(encoding="utf-8")
            public_lines = [
                line for line in text.splitlines()
                if "Content-Security-Policy" in line and "form-action 'self'" in line
            ]
            self.assertGreaterEqual(len(public_lines), 5, msg=name)
            for line in public_lines:
                m = re.search(r"script-src[^;]*", line)
                self.assertIsNotNone(m, msg=name)
                hashes = re.findall(r"sha256-([A-Za-z0-9+/=]+)", m.group(0))
                self.assertEqual(hashes, [digest], msg=f"{name}: {m.group(0)}")


if __name__ == "__main__":
    unittest.main(verbosity=2)
