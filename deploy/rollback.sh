#!/usr/bin/env bash
# Roll back nginx config to the pre-rewrite Express proxy (valid only while the
# legacy Docker stack still exists; after cleanup use release symlink + SQLite
# backup rollback described in deploy/DEPLOY.md).
set -euo pipefail
BACKUP="${1:-/root/archive/sigao-legacy-20261215/nginx-sigao.app.pre-rewrite}"
if [ ! -f "$BACKUP" ]; then
  echo "backup not found: $BACKUP" >&2
  exit 1
fi
cp -a "$BACKUP" /etc/nginx/sites-available/sigao.app
rm -f /etc/nginx/conf.d/sigao-limits.conf
nginx -t
systemctl reload nginx
echo "nginx rolled back"
