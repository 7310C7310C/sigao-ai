# 部署 / 切换 / 回滚手册

适用于 `sigao.app`（nginx + systemd，Go 单体 + SQLite + 静态站）。构建在 server1 上进行，产物拷回本机。

## 1. 构建（server1）

```bash
cd <repo>
go mod download
go test -timeout 120s ./...
go vet ./...
go build -trimpath -ldflags '-s -w' -o sigao ./cmd/sigao
```

将二进制和 `go.sum` 拷回本机 `/opt/sigao/bin/sigao`（root:root 0755），数据/静态目录归 `sigao` 用户。

## 2. 本机目录与权限

```bash
useradd --system --home-dir /opt/sigao --no-create-home --shell /usr/sbin/nologin sigao || true
mkdir -p /opt/sigao/{bin,data,backups} /var/www/sigao/releases
# 二进制 root 拥有（服务用户不可改），数据/备份/静态归 sigao
install -o root -g root -m 0755 sigao /opt/sigao/bin/sigao
chown -R sigao:sigao /opt/sigao/data /opt/sigao/backups /var/www/sigao
chmod 750 /opt/sigao/data /opt/sigao/backups
```

`/etc/sigao/sigao.env`（root:root 0600）至少包含：

```
APP_ENV=production
SITE_URL=https://sigao.app
LISTEN_ADDR=127.0.0.1:3210
DB_PATH=/opt/sigao/data/sigao.db
STATIC_ROOT=/var/www/sigao
BACKUP_DIR=/opt/sigao/backups
ADMIN_USERNAME=...
ADMIN_PASS=<随机强密码，不能含示例占位符>
SESSION_SECRET=<至少 32 字符随机值>
MAGISTERIUM_API_KEY=...
MAGISTERIUM_API_URL=https://www.magisterium.com/api/v1/chat/completions
MAGISTERIUM_MODEL=magisterium-1
MAGISTERIUM_STREAM=true
AI_DAILY_MAX=500
AI_PER_IP_HOUR=60
AI_FORCE_PER_IP_10MIN=5
AI_MAX_CONCURRENCY=3
```

## 3. 初始化数据与静态站

```bash
SIGAO_ENV_FILE=/etc/sigao/sigao.env /opt/sigao/bin/sigao import --file legacy.csv --build
SIGAO_ENV_FILE=/etc/sigao/sigao.env /opt/sigao/bin/sigao check
# 期望 books=73 verses=35740 notes=21
```

CLI 导入同样执行完整正典 guard（73 卷、1,328 章、≥35,000 行）并在导入前自动写入 `BACKUP_DIR/pre-import-*.db`。

## 4. systemd + nginx 切换

```bash
install -m 0644 deploy/sigao.service /etc/systemd/system/sigao.service
systemctl daemon-reload
systemctl enable --now sigao.service
curl -fsS http://127.0.0.1:3210/healthz

install -m 0644 deploy/nginx-sigao-limits.conf /etc/nginx/conf.d/sigao-limits.conf
cp /etc/nginx/sites-available/sigao.app /root/archive/sigao.app.pre-rewrite
install -m 0644 deploy/nginx-sigao.app.conf /etc/nginx/sites-available/sigao.app
nginx -t && systemctl reload nginx
```

nginx 默认请求体限制 8KB（`/admin/` 单独 40MB，`/api/` 8KB + 限流，`/search` 限流）。切换后运行 `deploy/verify.sh https://sigao.app`，再手工验证：真实 AI 生成（SSE 流 + 缓存命中）、后台登录/CSRF/导入页、`/search`、HSTS/CSP/cookie flags 及 10MB POST 返回 413。

## 5. 回滚

### 清理旧 Docker 之前
1. `cp /root/archive/sigao.app.pre-rewrite /etc/nginx/sites-available/sigao.app && nginx -t && systemctl reload nginx`（恢复旧 Express，停止向 Go 转发）。
2. `systemctl stop sigao.service`。
旧 Docker 仍在时即回到原站点。

### 清理旧 Docker 之后
1. 静态页回滚：把 `/var/www/sigao/current` 指回旧 `releases/<ts>`（`ln -sfn releases/<old> current.tmp && mv -T current.tmp current`）。
2. 数据回滚：`systemctl stop sigao`；用 `/opt/sigao/backups/pre-import-*.db` 或每日备份替换 `DB_PATH`；以 `sigao` 用户 `sigao check`；`systemctl start sigao`；必要时 `sigao build`。
3. 代码回滚：重新安装上一版二进制并重启服务。

## 6. 备份与恢复演练

- 每日 04:15 cron（`deploy/sigao-backup.cron` → `/usr/local/bin/sigao-backup.py`，保留 14 天）或手动 `/opt/sigao/bin/sigao backup`。
- 备份文件权限 0600，位于 `/opt/sigao/backups`。
- 恢复演练步骤：把备份复制到临时路径 → `sqlite3`/Python 校验 book/verse 计数 → 在停服务的前提下替换并启动验证 `/healthz`、章节页与搜索。
