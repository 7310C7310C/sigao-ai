# 内容变更审核与缓存失效清单

任何经文、注释、书卷导读或元数据修改合并前，按此清单执行：

1. **内容修订**：编辑 `internal/render/book_intros.go`、导入 CSV/DB 或经文元数据；保留来源与更新日期（书籍导读自动显示来源与 2026-12-19）。
2. **审核**：至少一名 Reviewer 核对（神学/事实/措辞），记录在 `.team/reviews/`；必要时由 Auditor 复核数据变更。
3. **缓存失效自动核对**：
   - 按卷内容指纹 `book-content-v1`（书卷元数据/导读/每章经文与注释）改变；
   - 全站内容版本 `site-content-v1`（书卷指纹 + 离线搜索索引）改变；
   - 离线搜索索引 URL、全站离线包、按卷离线包 URL 随构建哈希改变；
   - AI 缓存按 `inputHash`（经文）与 `promptHash`（系统/功能提示词/模型/温度）失效，修改经文的章节会重新生成；
   - 管理员/静态页无缓存（HTML `max-age=300, must-revalidate`），资源 URL 版本随静态资源变化。
4. **构建与回归**：`go test ./...`、`go test -race ./...`（server1）；`SIGAO_ENV_FILE=/etc/sigao/sigao.env /opt/sigao/bin/sigao build` 重建 1407 页；`verify.sh` 全通过。
5. **离线验收**：已下载全站包应显示有更新（内容版本变化），可用增量更新只拉变化书卷；按卷离线显示“有新版本可更新”；离线搜索索引命中新版本。
6. **记录**：在 `.team/task-log.md` / `.team/decisions.md` 记录改动范围、验收证据与部署 release；不删除 `/opt/sigao/backups` 与上一版 release。
