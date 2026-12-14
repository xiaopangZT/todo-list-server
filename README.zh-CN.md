# Todo List Server

[English](README.md) | **简体中文**

多用户待办清单网站（Go 后端 + React/TypeScript/Vite 前端 + MySQL 8.4）。前端构建产物嵌进后端程序，与接口同源托管。规格见 `docs/spec-todo-list.md`。

## 界面截图

下图为深色主题，界面会跟随系统的浅色/深色设置。

| 登录 | 待办 |
|---|---|
| ![登录页](docs/screenshots/login.webp) | ![待办页：左侧是清单、标签，中间是待办列表和过滤条件](docs/screenshots/todos.webp) |

![设置页：字号、修改密码、注销账号](docs/screenshots/settings.webp)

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
  **`docker compose down -v` 会删除数据卷，也就是删除全部用户数据，且无法撤销。** 执行前先备份（见下文）。不带 `-v` 的 `docker compose down` 是安全的。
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

## 认证

- 接口：`POST /api/auth/register`、`/login`、`/logout`，`GET /api/auth/me`。注册成功即登录。
- 用户名 3 到 32 个字符、不区分大小写唯一；密码 8 到 128 位，常见弱密码（内置列表，见 `backend/internal/auth/common_passwords.txt`）会被拒绝。密码用 Argon2id（64 MiB、2 轮）加唯一盐保存。
- 会话在服务端（MySQL `sessions` 表，只存令牌的 SHA-256）：空闲 7 天、绝对 30 天过期；cookie `session` 为 HttpOnly、SameSite=Lax，`COOKIE_SECURE=true` 时加 Secure。
- 登录限流：同一 IP 加同一用户名连续失败 5 次锁定 15 分钟（进程内存，重启清零）。IP 取 TCP 对端地址，不信任 `X-Forwarded-For`；以后在反向代理后部署时需要重新考虑。
- 所有非 GET 的接口必须带 `X-Requested-With: XMLHttpRequest`，否则 403 `csrf_rejected`。
- 日志只记录方法、路径、状态码和耗时，不记录请求体、查询串和 cookie。

## 清单

- 注册时自动创建“收件箱”：可以改名（改名后仍是收件箱，列表里排第一），但不能删除。`GET/POST /api/lists`、`GET/PUT/DELETE /api/lists/{id}`。
- 清单名 1 到 50 个字符，首尾空格会被去掉，同一用户下不分大小写不能重名，不同用户可以同名。
- 删除含待办的清单：不带确认返回 409 `list_not_empty`（说明待办数量），带 `?confirm=true` 才会连同待办一起删除。
- 数据隔离：清单的每条查询都以当前用户为条件；别人的清单与不存在的清单返回完全相同的 404（包括别人的收件箱）。
  `backend/integration/lists_test.go` 里的跨用户测试用“去掉 `user_id` 条件”的变异检查过确实能抓到漏洞。

## 待办

- `GET/POST /api/lists/{id}/todos`（某清单里的待办 / 新建）、`GET/PATCH/DELETE /api/todos/{id}`。`PATCH` 是部分更新：
  可改 `title`、`notes`、`due_at`（`null` 清空）、`list_id`（移到自己的另一个清单）、`done`；一次请求要么全部生效要么都不生效。
- 标题必填，最多 200 个字符；备注最多 2000 个字符；超长直接 400，不会截断。长度按字符（不是字节）计，中文、emoji 原样存取。
- `due_at` 用 RFC 3339 传输（可带时区偏移），服务端按 UTC 存储并以 UTC 返回；页面按浏览器时区显示和输入。
- 待办的所属清单必须是自己的：引用别人的待办编号或清单编号，响应与引用不存在的完全一致（404 `not_found`）。
  跨用户测试用“去掉 `user_id` 条件”的变异检查过：待办的读取、更新、删除、清单归属校验、按清单列出，5 处都能被测试抓到。

## 标签

- `GET/POST /api/tags`、`PUT/DELETE /api/tags/{id}`。标签名 1 到 30 个字符，同一用户下不分大小写不能重名，不同用户可以同名。
- 待办的读取结果里带 `tags`（没有标签时是 `[]`）。给待办设置标签用 `tag_ids`（创建时和 `PATCH` 时都可以）：
  它是待办标签的**完整集合**，传 `[]` 就摘掉全部，不传则不动；和其他字段一起提交时要么全部生效要么都不生效。
- 删除标签：从所有待办上摘掉，待办保留。删除待办：标签保留。
- 隔离：引用别人的标签（重命名、删除、挂到待办上）和引用不存在的标签，响应完全一致（404 `not_found`）。
  数据库层面还有一道防线：`todo_tags` 带 `user_id`，并用复合外键保证待办和标签必须属于同一个用户。

## 账号管理

- 改密码：`POST /api/auth/password`，body `{"current_password","new_password"}`，成功 204。当前密码缺失或错误返回 403 `current_password_wrong`
  （不用 401，免得前端误以为会话丢了）；新密码同样要过密码规则。成功后当前会话保留，该用户其他所有会话在服务端作废。
- 注销账号：`DELETE /api/auth/me`，body `{"password"}`，成功 204 并清掉 cookie。数据库外键级联删除该用户的会话、清单、标签、待办和待办标签关联，
  不影响其他用户；原用户名可以被重新注册。页面上的入口在顶部的“设置”，注销前有“不可恢复”警告和二次确认。
- 管理员重置密码（忘记密码时的唯一找回方式，没有邮件）：应用自带子命令，新密码从**标准输入**读第一行，不放在命令行参数里，免得进 shell 历史和进程列表：

```bash
printf '%s\n' '新密码' | docker compose exec -T app server reset-password 用户名
```

  用户不存在会报错并退出码非 0；新密码要过密码规则；重置后该用户的所有旧会话立刻失效。

## 备份、恢复与搬服务器

备份是基于 `mysqldump` 的逻辑备份，两个脚本都在仓库的 `scripts/` 下，在拉起 Compose 的那个目录里运行，数据库容器要在运行。

```bash
scripts/backup.sh                       # 写到 backups/todolist-<时间>.sql.gz
scripts/backup.sh /path/to/file.sql.gz  # 或指定位置
scripts/restore.sh /path/to/file.sql.gz # 恢复到运行中的数据库
```

- 备份用 `--single-transaction`，不用停应用；文件是 gzip，并且校验过 `mysqldump` 的结尾标记，不会把一份写到一半的备份当成成功。备份里有密码哈希，文件权限是 600，`backups/` 已被 git 忽略；请自行把备份拷到别的机器上。
- 恢复会先停应用、导入、再启动应用。数据库里已经有用户时，脚本**拒绝**恢复，以免覆盖现有数据；确定要覆盖时加 `--force`。
- 重置用户密码（忘记密码）见上面的“账号管理”一节。

**搬到新服务器的完整步骤**

1. 在旧服务器上：`scripts/backup.sh /tmp/todolist.sql.gz`，把这个文件拷到新服务器（`scp` 等）。
2. 在新服务器上：安装 Docker 与 Compose，拿到这份代码，`cp .env.example .env`，把所有 `CHANGE_ME` 换成**新的**密码（数据库密码不必和旧服务器一样，备份里不含它）；用 HTTPS 时设 `COOKIE_SECURE=true`。
3. `docker compose up -d --build`，等 `curl http://localhost:8080/healthz` 返回 ok。
4. `scripts/restore.sh /path/to/todolist.sql.gz`，等应用重新启动，然后用旧账号登录检查数据。
5. 确认无误后再停掉旧服务器。旧服务器上的数据卷在你确认前不要执行 `down -v`。

这套流程在全新目录里完整演练过，步骤、结果和安全检查记录在 `docs/ops-drill.md`，一键复现用 `scripts/drill.sh`。
浏览器里的手工验收清单在 `docs/manual-acceptance.md`。

## 测试

唯一的自动化测试接缝是「HTTP + 真实 MySQL」：测试会用 `docker run` 起一个真实的 `mysql:8.4.13` 容器，
再启动真实应用并通过 HTTP 请求驱动。需要本机有 Docker 和 Go（见 `backend/go.mod`）。

```bash
cd backend && go test ./...
```

后续测试复用 `backend/internal/testenv`：`testenv.NewDatabase(t)` 建一个独立数据库，
`testenv.StartApp(t, db)` 起应用；`srv.NewClient(t)` 得到一个带 cookie jar 的“浏览器”，
`srv.Clock.Advance(...)` 推进应用时钟（会话过期、登录锁定都不用真实等待）。
