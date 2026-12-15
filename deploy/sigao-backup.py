#!/usr/bin/env python3
"""Daily online backup of the Sigao SQLite database (run as user sigao)."""
import glob
import os
import sqlite3
import time

SRC = os.environ.get("DB_PATH", "/opt/sigao/data/sigao.db")
DIR = os.environ.get("BACKUP_DIR", "/opt/sigao/backups")
KEEP_DAYS = 14


def main():
    os.makedirs(DIR, exist_ok=True)
    dst = os.path.join(DIR, "sigao-" + time.strftime("%Y%m%d") + ".db")
    tmp = dst + ".tmp"
    src = sqlite3.connect("file:" + SRC + "?mode=ro", uri=True)
    out = sqlite3.connect(tmp)
    try:
        src.backup(out)
    finally:
        out.close()
        src.close()
    os.chmod(tmp, 0o600)
    os.replace(tmp, dst)
    cutoff = time.time() - KEEP_DAYS * 86400
    for p in glob.glob(os.path.join(DIR, "sigao-*.db")):
        try:
            if os.path.getmtime(p) < cutoff:
                os.remove(p)
        except OSError:
            pass


if __name__ == "__main__":
    main()
