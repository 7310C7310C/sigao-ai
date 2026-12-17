# 思高小助手

天主教思高圣经在线阅读站点：静态优先、全文搜索、AI 读经辅助。

线上：<https://sigao.app>

## 快速开始

```bash
cp .env.example .env  # 先编辑：管理员密码、SESSION_SECRET、数据路径等
go run ./cmd/sigao import --file <bible.xlsx> --build
go run ./cmd/sigao serve
```

- 管理后台：`/admin/`
- 健康检查：`/healthz`
- 部署与运维：[`deploy/DEPLOY.md`](deploy/DEPLOY.md)

## 技术

Go · SQLite · 静态预渲染 · 原生 CSS / JavaScript · PWA
