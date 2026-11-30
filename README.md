# QQ Official Bot Manager (`bot-manager`)

QQ 官方接口（OpenAPI v2 + WebSocket，支持正式/沙箱环境）机器人群管后台：Go + GORM + PostgreSQL/SQLite + 嵌入式 shadcn/ui 前端（单文件部署）。

## 目录结构

- `backend/` — Go 后端（Gin + GORM，支持 SQLite 与 PostgreSQL 双驱动，通过 `go:embed` 内嵌 `internal/webui/dist`）
- `web/` — 前端源码（Vite + React + TypeScript + shadcn/ui `--preset b27GcrRo --base aria`，构建产物直接输出到 `backend/internal/webui/dist`）
- `docker-compose.yml` — 本地 PostgreSQL 16 开发服务

## 快速开始

### 打包单文件（前端自动内嵌到 Go 二进制）

```bash
cd web && yarn build
cd ../backend && go build -o ../bot-manager ./cmd/server
cp .env.example ../.env
cd .. && ./bot-manager
```

启动后直接访问 `http://localhost:8080` 即可打开管理后台。

### 开发模式（前后端热重载）

```bash
# 终端 1：后端
cd backend && go run ./cmd/server

# 终端 2：前端（自动代理 /api -> :8080）
cd web && yarn dev
```
