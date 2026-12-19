#!/usr/bin/env bash
# Cut nginx over to the new static+Go site. Run from repo root as root.
# Keeps a backup of the previous nginx config for pre-cleanup rollback.
# NOTE: installs the config with the current boot hash; for routine releases
# when boot.js changed, follow the dual-hash transition in deploy/DEPLOY.md §4.1.
set -euo pipefail
BACKUP_DIR="${BACKUP_DIR:-/root/archive/sigao-legacy-20261215}"
install -d -m 0700 "$BACKUP_DIR"
if [ -f /etc/nginx/sites-available/sigao.app ]; then
  cp -a /etc/nginx/sites-available/sigao.app "$BACKUP_DIR/nginx-sigao.app.pre-rewrite"
fi
install -m 0644 deploy/nginx-sigao-limits.conf /etc/nginx/conf.d/sigao-limits.conf
install -m 0644 deploy/nginx-sigao.app.conf /etc/nginx/sites-available/sigao.app
nginx -t
systemctl reload nginx
echo "nginx reloaded for sigao.app"
