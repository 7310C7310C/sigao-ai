# 思高小助手（Sigao AI）

天主教思高圣经在线阅读助手：https://sigao.app

静态优先的读经站点：所有书卷与章节页在构建时生成真 HTML，无需等待 JavaScript；搜索由服务端内存索引直接渲染；AI 读经辅助（经文总结、历史背景、圣人诠释、祈祷指引）由服务端调用 Magisterium、清洗并缓存。

## 快速开始（开发）

要求：Go 1.26+。

```bash
cp .env.example .env
# 把 .env 里的 ADMIN_PASS、SESSION_SECRET、MAGISTERIUM_API_KEY 改为真实值
# （production 模式会拒绝示例占位符或弱密码；开发可设 APP_ENV=development）

go run ./cmd/sigao migrate
go run ./cmd/sigao import --file /path/to/bible.xlsx --build
go run ./cmd/sigao serve
```

`.env` 会在未显式设置 `SIGAO_ENV_FILE` 且 `/etc/sigao/sigao.env` 不存在时自动加载。静态页面生成在 `STATIC_ROOT/releases/<时间>/`，`current` 符号链接指向当前发布。

Excel 导入格式（第一个工作表，第一行表头）：

| 约别 | 经卷类别 | 卷名 | 章 | 节 | 经文内容 |
| --- | --- | --- | --- | --- | --- |
| 新约 | 福音 | 玛窦福音 | 1 | 1 | 亚巴郎之子…… |

- `节` 留空表示注释行（note）。
- 导入是原子的：校验失败不改动原数据；成功则在单个事务中替换经文、书卷、译本，并清空旧 AI 缓存。
- **完整正典 guard**：后台/CLI 导入要求 73 卷齐全、1,328 章且不少于 35,000 行经文，拒绝截断或不完整导出；上传限制 30MB，硬超限直接拒绝。
- 导入前自动做 SQLite 在线备份（`pre-import-<时间>.db` 保留最近 20 份）；后台导入成功后自动重建搜索索引与静态站（失败时提示旧静态页仍在线，可点「重建静态站」重试）。
- 已知的 73 卷思高书名会自动映射为英文 slug（如 `/book/matthew/1/`）。

## 管理后台

- 地址：`/admin/`
- 登录：`ADMIN_USERNAME` / `ADMIN_PASS`（强制强密码，仅保存在服务端环境变量；常量时间比较，登录失败限流）
- 会话：HMAC 签名的 HttpOnly + Secure + SameSite=Lax Cookie（12 小时）；所有写操作校验 CSRF token；登录失败限流。
- 功能：圣经导入、提示词编辑/启停（修改后自动重建静态页，缓存按提示词哈希自动失效）、AI 结果查看/查看原始 API 数据/删除/清空、静态站重建、用量/统计概览、审计日志（SQLite）。

## AI 说明

- 四个功能由 `ai_prompts` 表中启用的 function 提示词决定，章节页按钮由它们生成。
- 缓存键包含：书卷、章、功能、语言、经文输入哈希、提示词+模型哈希、模型名。修改经文或提示词后旧缓存自动失效（无需手动清理）。
- 搜索只索引编号经文（`type='verse'`），21 条注释行不参与搜索（有意设计）。
- 生成入口：`POST /api/ai/generate`，JSON body `{book_id, chapter, function_type, lang, stream, force}`。
  - 非流式（默认）：返回 `{ok, id, html, content, citations, cached, model}`。
  - 流式（`stream:true` 或 `Accept: text/event-stream`）：返回 SSE，事件 `html`（服务端即时渲染并清洗的 HTML 快照，客户端直接显示最终形态）、`done`（完整 `html` + citations）、`error`。不再输出裸 Markdown `delta`。
- 并发：同一缓存键的并发生成会合并（singleflight）；全局并发上限 `AI_MAX_CONCURRENCY`。
- 费用护栏：每 IP 每小时请求上限、每 IP 10 分钟强制重新生成上限、全局每日生成上限（SQLite 原子预占，失败释放；缓存命中不计费/不受限）。
- 输出：Markdown 在服务端用 goldmark（禁止 raw HTML）渲染并经 bluemonday 清洗后才缓存；引用链接只允许 http/https。若上游在回答前附上 `[Verified Bible text …]` 原文块，服务端会剥离，不显示也不缓存。

## 运维

```bash
# 手动重建静态站（后台也可点按钮）
/opt/sigao/bin/sigao build

# 命令行导入（服务运行时请优先使用后台导入，以便刷新内存索引）
/opt/sigao/bin/sigao import --file /path/bible.xlsx --build

# 检查数据库统计
/opt/sigao/bin/sigao check

# 在线备份（默认写入 BACKUP_DIR/sigao-<时间>.db，权限 600）
/opt/sigao/bin/sigao backup
```

- systemd：`deploy/sigao.service`（运行用户 `sigao`，`ProtectSystem=strict`，环境文件 `/etc/sigao/sigao.env`，仅 `/opt/sigao/data`、`/opt/sigao/backups`、`/var/www/sigao` 可写）。
- nginx：完整参考 `deploy/nginx-sigao.app.conf` 与限流 zone `deploy/nginx-sigao-limits.conf`；静态文件由 `/var/www/sigao/current` 直出（预压缩 `.gz` + HSTS），`/search`、`/api/`、`/admin/`、`/healthz` 反代至 `127.0.0.1:3210`（SSE：`proxy_buffering off`、`proxy_read_timeout 180s`；`/api/` body 限制 8KB）。
- 部署/切换/回滚/恢复步骤见 `deploy/DEPLOY.md`。
- 发布：`sigao build` 写入 `releases/<timestamp>/` 后原子切换 `current` 符号链接；保留最近 5 个版本。回滚：切回旧 `releases/<ts>` 符号链接并 reload nginx；数据回滚用对应 SQLite 备份（清理旧 Docker 后不再有 Express 回滚路径）。
- 备份：SQLite 单文件（WAL 模式）。`sigao backup` 或 `deploy/sigao-backup.py`（cron `/etc/cron.d/sigao-backup` 每日 04:15，保留 14 天）会做在线备份；恢复演练：停服务→替换 `DB_PATH`→`sigao check`→启动→`sigao build`。
- 健康检查：`GET /healthz` 返回 `{"ok":true}`。

## 安全基线

- 全站 CSP（`script-src 'self'`，无内联脚本）、HSTS、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`、全站 `noindex`；nginx `/api/` 限制 body 8KB 并做基础限流，`/search` 限流。
- 配置 fail-closed：production 拒绝 `.env.example` 占位符/弱密码/空或占位 `SESSION_SECRET`；未知 `APP_ENV` 一律按 production 处理。
- 所有模板使用 `html/template` 自动转义；唯一可信 HTML 是服务端清洗后的 AI `content_html`。
- 静态资源带内容哈希查询串，`/assets/` 长缓存；章节 HTML 可缓存但每次校验。
- 不在日志或仓库中保存密钥；`.env` 已忽略。

## 目录结构

```
cmd/sigao/            入口与服务/构建/导入 CLI
internal/config/      环境配置与校验
internal/db/          SQLite schema 与默认提示词种子
internal/store/       所有 SQLite 查询
internal/importer/    Excel/CSV 导入（校验、事务、slug）
internal/search/      中文内存倒排搜索
internal/ai/          上游客户端、Markdown 清洗、缓存、singleflight、护栏
internal/render/      html/template 数据契约与渲染器
internal/site/        静态站生成与原子发布
internal/server/      动态接口（/search /api /admin）、鉴权与中间件
web/templates/        页面模板（公开 + 后台）
web/static/           CSS/JS/图标
deploy/               systemd 单元与 nginx 配置片段
```
