# 部署 / 切换 / 回滚手册

适用于 `sigao.app`（nginx + systemd，Go 单体 + SQLite + 静态站）。构建在 server1 上进行，产物拷回本机。

## 1. 构建（server1）

```bash
cd <repo>
go mod download
go test -timeout 120s ./...
go vet ./...
make build   # -ldflags 注入 BuildCommit/BuildTree，可用 ./bin/sigao version 验证
# 或手动：
# go build -trimpath -ldflags "-s -w -X main.BuildCommit=$(git rev-parse HEAD) -X main.BuildTree=$(git rev-parse HEAD^{tree})" -o bin/sigao ./cmd/sigao
./bin/sigao version
```

将二进制和 `go.sum` 拷回本机 `/opt/sigao/bin/sigao`（root:root 0755），数据/静态目录归 `sigao` 用户。

## 2. 本机目录与权限

```bash
useradd --system --home-dir /opt/sigao --no-create-home --shell /usr/sbin/nologin sigao || true
install -d -m 0755 /opt/sigao /opt/sigao/bin /var/www/sigao /var/www/sigao/releases
install -d -m 0750 -o sigao -g sigao /opt/sigao/data /opt/sigao/backups
# 二进制 root 拥有（服务用户不可改），数据/备份/静态归 sigao
install -o root -g root -m 0755 bin/sigao /opt/sigao/bin/sigao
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
ADMIN_PASS=<见下方：随机强密码，勿保留占位符>
SESSION_SECRET=<至少 32 字符随机值，可用 openssl rand -hex 32>
MAGISTERIUM_API_KEY=...
MAGISTERIUM_API_URL=https://www.magisterium.com/api/v1/chat/completions
MAGISTERIUM_MODEL=magisterium-1
MAGISTERIUM_STREAM=true
AI_DAILY_MAX=500
AI_PER_IP_HOUR=60
AI_FORCE_PER_IP_10MIN=5
AI_MAX_CONCURRENCY=3
```

`ADMIN_PASS` 必须至少 12 个字符、包含至少两类字符且不能是占位符/全同字符；可用 `openssl rand -base64 24` 生成。`SESSION_SECRET` 必须至少 32 字符随机值（`openssl rand -hex 32`）。未知或拼错的 `APP_ENV` 一律按 production 处理。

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
install -m 0755 deploy/sigao-backup.py /usr/local/bin/sigao-backup.py
install -m 0644 deploy/sigao-backup.cron /etc/cron.d/sigao-backup
systemctl daemon-reload
systemctl enable --now sigao.service
curl -fsS http://127.0.0.1:3210/healthz

install -m 0644 deploy/nginx-sigao-limits.conf /etc/nginx/conf.d/sigao-limits.conf
cp /etc/nginx/sites-available/sigao.app /root/archive/sigao-legacy-20261215/nginx-sigao.app.pre-rewrite
install -m 0644 deploy/nginx-sigao.app.conf /etc/nginx/sites-available/sigao.app
nginx -t && systemctl reload nginx
```

nginx 默认请求体限制 8KB（`/admin/` 单独 40MB，`/api/` 8KB + 限流，`/search` 限流）。切换后运行 `deploy/verify.sh https://sigao.app`，再手工验证：真实 AI 生成（SSE 流 + 缓存命中）、后台登录/CSRF/导入页、`/search`、HSTS/CSP/cookie flags 及 10MB POST 返回 413。

### 4.1 CSP boot hash 双 hash 过渡（boot.js 变更时必做）

`web/static/boot.js` 以内联 `<script>` 输出，CSP 通过 sha256 放行。若候选与生产当前 boot hash 不同，不能先单侧切换（新页面配旧 hash 或旧页面配新 hash 都会被 CSP 拦截）：

```bash
HASH=$(python3 -c "import base64,hashlib; print(base64.b64encode(hashlib.sha256(open('web/static/boot.js','rb').read()).digest()).decode())")
# 1) 检查仓库配置已收敛到新 hash（app/locations 各 5 处公开 CSP）
grep -c "sha256-$HASH" deploy/nginx-sigao.app.conf deploy/nginx-sigao.locations.conf
# 2) 生产活动配置若尚未含新 hash：只对公开 CSP（form-action 'self' 的 5 行）在旧 hash 后追加 'sha256-$HASH'，
#    保留旧 hash 过渡，然后 nginx -t && systemctl reload nginx
# 3) 安装新二进制 → sigao build → verify.sh 全量 production strict 通过并归档
# 4) 确认稳定后 install -m 0644 deploy/nginx-sigao.app.conf /etc/nginx/sites-available/sigao.app
#    并 nginx -t && systemctl reload nginx（收敛为仅新 hash）；locations.conf 同步提交但不直接安装
```

回滚静态 release 时同样要求 nginx CSP 与目标 release 的 boot hash 匹配：回滚前恢复部署前备份的 nginx 配置，或临时把旧 boot hash 加回公开 CSP 后再切 `current`。

## 4b. 验收后清理旧站（仅在 verify + 真实 AI/后台验证通过后）

```bash
# 1) 记录新站状态（可选）
/opt/sigao/bin/sigao check
readlink /var/www/sigao/current

# 2) 移除旧 Docker 项目、MySQL 数据卷与旧源码（旧数据已备份到 /root/archive/sigao-legacy-20261215）
docker compose -p sigao-ai down -v --remove-orphans 2>/dev/null || true
docker rm -f sigao-ai-web-1 sigao-ai-mysql-1 2>/dev/null || true
docker volume rm sigao-ai_db_data 2>/dev/null || true
rm -rf /var/www/sigao-ai /var/www/sigao-tmp-20261120

# 3) 确认 3000 不再监听、3210/静态新站正常
ss -ltnp | grep -E ':3000|:3210' || true
curl -fsS https://sigao.app/healthz
```

清理后回滚只能使用静态 release 符号链接 + `/opt/sigao/backups` 的 SQLite 备份（见下节），旧 Express 回滚路径不再存在。

## 5. 回滚

### 清理旧 Docker 之前
1. `cp /root/archive/sigao-legacy-20261215/nginx-sigao.app.pre-rewrite /etc/nginx/sites-available/sigao.app && nginx -t && systemctl reload nginx`（恢复旧 Express，停止向 Go 转发）。
2. `systemctl stop sigao.service`。
旧 Docker 仍在时即回到原站点。

### 清理旧 Docker 之后
1. 静态页回滚：把 `/var/www/sigao/current` 指回旧 `releases/<ts>`（`ln -sfn releases/<old> current.tmp && mv -T current.tmp current`）。
2. 数据回滚：`systemctl stop sigao`；用 `/opt/sigao/backups/pre-import-*.db` 或每日备份替换 `DB_PATH`；以 `sigao` 用户 `sigao check`；`systemctl start sigao`；必要时 `sigao build`。
3. 代码回滚：重新安装上一版二进制并重启服务。

## 6. 备份与恢复演练

- 每日 04:15 cron（`deploy/sigao-backup.cron` → `/usr/local/bin/sigao-backup.py`，保留 14 天）或手动 `/opt/sigao/bin/sigao backup`。
- 备份文件权限 0600，位于 `/opt/sigao/backups`。
- 恢复演练步骤：把备份复制到临时路径 → `python3 -c "import sqlite3; c=sqlite3.connect('...'); print(c.execute('select count(*) from books').fetchone(), c.execute('select count(*) from verses').fetchone())"`（本机无 `sqlite3` CLI）或 `DB_PATH=... /opt/sigao/bin/sigao check` → 在停服务的前提下替换并启动验证 `/healthz`、章节页与搜索。
- 备份文件权限为 0600；旧文件如为 0644 请一并 `chmod 600`。
