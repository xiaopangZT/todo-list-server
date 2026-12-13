# Todo List Server

多用户待办清单网站（Go 后端 + React/TypeScript/Vite 前端 + MySQL 8.4）。前端构建产物嵌进后端程序，与接口同源托管。规格见 `docs/spec-todo-list.md`。

## 拉起

需要 Docker 与 Docker Compose。

```bash
cp .env.example .env     # 然后把 .env 里所有 CHANGE_ME 改成自己的密码
docker compose up -d --build
curl http://localhost:8080/healthz    # {"status":"ok"}
```

- 所有配置来自环境变量（见 `.env.example`）；`.env` 已被 git 忽略，镜像里不含任何秘密。
- MySQL 的 3306 不映射到宿主机，只有 `app` 容器能访问；应用用只对 `DB_NAME` 有权限的 `DB_USER` 连接，不用 root。
- 数据在命名卷 `todolist_db-data` 里。重建应用容器（`docker compose up -d --build --force-recreate app`）数据不丢；
  `docker compose down -v` 会删除数据卷，慎用。
- 启动时应用会等 MySQL 健康（并带重试），然后自动应用内嵌的迁移；重复启动不会重复执行。

## 前端开发

前端在 `frontend/`（React + TypeScript + Vite），镜像构建时在 node 阶段编译，最终镜像里只有产物。

```bash
docker compose up -d --build     # 先拉起真实后端（默认 :8080）
cd frontend && npm ci && npm run dev
```

开发服务器（默认 http://localhost:5173）把 `/api` 代理到真实后端；后端在别处时用 `BACKEND_URL=http://host:port npm run dev`。

```bash
npm run typecheck   # 类型检查
npm run build       # 类型检查 + 构建，产物写入 backend/internal/web/dist（git 忽略）
```

接口约定：所有接口在 `/api/` 下；未知的 `/api/*` 返回 JSON 错误 `{"error":{"code","message"}}`，其余路径回到前端入口（刷新、直接访问子路径可用）。
前端统一的接口层是 `frontend/src/api.ts`：所有非 GET 请求自动带 `X-Requested-With: XMLHttpRequest`（后端 CSRF 校验所需），
错误响应被解析成 `ApiError`。没构建前端时，后端会托管一个占位页，`go test` 不依赖前端构建。

## 测试

唯一的自动化测试接缝是「HTTP + 真实 MySQL」：测试会用 `docker run` 起一个真实的 `mysql:8.4.13` 容器，
再启动真实应用并通过 HTTP 请求驱动。需要本机有 Docker 和 Go（见 `backend/go.mod`）。

```bash
cd backend && go test ./...
```

后续测试复用 `backend/internal/testenv`：`testenv.NewDatabase(t)` 建一个独立数据库，
`testenv.StartApp(t, db)` 起应用，拿到 `URL` 和 `Client` 直接发请求。
