# Todo List Server

**English** | [简体中文](README.zh-CN.md)

A multi-user todo list website: Go backend, React/TypeScript/Vite frontend, MySQL 8.4. The built frontend is embedded in the backend binary and served from the same origin as the API. The specification is in `docs/spec-todo-list.md` (written in Chinese).

## Features

- Register, log in and out, with server-side sessions and a login rate limit.
- Lists (the default inbox can be renamed but not deleted), todos with notes, due times and tags.
- Filter by list, tag and done state; todos are sorted by due time and marked overdue or due today.
- Settings page: font size, change password, delete account.
- Strict per-user data isolation, backup/restore scripts and a documented migration drill.

## Screenshots

Dark theme shown; the UI follows the system light/dark setting.

| Log in | Todos |
|---|---|
| ![Log in page](docs/screenshots/login.webp) | ![Todo list with lists, tags and filters in the sidebar](docs/screenshots/todos.webp) |

![Settings page: font size, change password, delete account](docs/screenshots/settings.webp)

## Getting started

Requires Docker and Docker Compose.

```bash
cp .env.example .env     # then replace every CHANGE_ME in .env with your own password
docker compose up -d --build
curl http://localhost:8080/healthz    # {"status":"ok"}
```

- All configuration comes from environment variables (see `.env.example`). `.env` is ignored by git and the image contains no secrets.
- MySQL's port 3306 is not published to the host; only the `app` container can reach it. The app connects with `DB_USER`, which only has privileges on `DB_NAME`, never as root.
- Data lives in the named volume `todolist_db-data`. Recreating the app container (`docker compose up -d --build --force-recreate app`) keeps it.
  **`docker compose down -v` deletes the data volume, which means all user data, and cannot be undone.** Back up first (see below). `docker compose down` without `-v` is safe.
- On startup the app waits for MySQL to become healthy (with retries), then applies the embedded migrations. Starting again never re-applies them.

## Frontend development

The frontend is in `frontend/` (React + TypeScript + Vite). The image build compiles it in a node stage, and the final image contains only the output.

```bash
docker compose up -d --build     # start the real backend first (default :8080)
cd frontend && npm ci && npm run dev
```

The dev server (default http://localhost:5173) proxies `/api` to the real backend. If the backend runs elsewhere, use `BACKEND_URL=http://host:port npm run dev`.

```bash
npm run typecheck   # type check
npm run build       # type check + build; output goes to backend/internal/web/dist (git-ignored)
```

API conventions: every endpoint lives under `/api/`. An unknown `/api/*` path returns a JSON error `{"error":{"code","message"}}`; every other path falls back to the frontend entry point, so refreshing or opening a sub-path directly works.
The frontend talks to the API through `frontend/src/api.ts`: every non-GET request automatically carries `X-Requested-With: XMLHttpRequest` (required by the backend's CSRF check), and error responses are parsed into `ApiError`.
If the frontend has not been built, the backend serves a placeholder page, so `go test` does not depend on a frontend build.

## Authentication

- Endpoints: `POST /api/auth/register`, `/login`, `/logout`, and `GET /api/auth/me`. A successful registration logs the user in.
- Usernames are 3 to 32 characters and unique case-insensitively. Passwords are 8 to 128 characters; common weak passwords (built-in list in `backend/internal/auth/common_passwords.txt`) are rejected. Passwords are stored with Argon2id (64 MiB, 2 passes) and a unique salt.
- Sessions live on the server (MySQL `sessions` table, storing only the SHA-256 of the token). They expire after 7 days idle or 30 days absolute. The `session` cookie is HttpOnly and SameSite=Lax, and also Secure when `COOKIE_SECURE=true`.
- Login rate limit: 5 consecutive failures for the same IP and username lock that pair for 15 minutes (in process memory, reset on restart). The IP is the TCP peer address; `X-Forwarded-For` is not trusted, so this needs revisiting if you deploy behind a reverse proxy.
- Every non-GET endpoint must send `X-Requested-With: XMLHttpRequest`, otherwise it returns 403 `csrf_rejected`.
- Logs record only method, path, status code and duration, never request bodies, query strings or cookies.

## Lists

- Registration creates an inbox automatically. It can be renamed (it stays the inbox and stays first in the list) but not deleted. Endpoints: `GET/POST /api/lists`, `GET/PUT/DELETE /api/lists/{id}`.
- List names are 1 to 50 characters, trimmed, and unique per user case-insensitively. Different users may use the same name.
- Deleting a list that contains todos: without confirmation it returns 409 `list_not_empty` (with the todo count); with `?confirm=true` the list is deleted together with its todos.
- Data isolation: every list query is scoped to the current user. Another user's list and a nonexistent list return exactly the same 404 (including another user's inbox).
  The cross-user tests in `backend/integration/lists_test.go` were mutation-checked by removing the `user_id` condition and confirming they catch the leak.

## Todos

- `GET/POST /api/lists/{id}/todos` (todos in a list / create) and `GET/PATCH/DELETE /api/todos/{id}`. `PATCH` is a partial update:
  `title`, `notes`, `due_at` (`null` clears it), `list_id` (move to another of your own lists) and `done` can change. One request either applies fully or not at all.
- `GET /api/todos?list_id=&tag_id=&done=true|false|all` lists across lists. Results are ordered by due time ascending with undated todos last, then by id. A malformed or foreign id returns the same 404 as a missing one; an invalid `done` returns 400 `filter_invalid`.
- The title is required, up to 200 characters; notes are up to 2000 characters. Anything longer is rejected with 400, never truncated. Lengths count characters (not bytes), and Chinese text and emoji round-trip unchanged.
- `due_at` is exchanged as RFC 3339 (a timezone offset is allowed). The server stores and returns UTC; the page displays and accepts the browser's timezone.
  The page marks a todo "overdue" or "due today" based on the browser's local day.
- A todo's list must be your own: referencing another user's todo id or list id gives exactly the same response as referencing a nonexistent one (404 `not_found`).
  The cross-user tests were mutation-checked by removing the `user_id` condition: reading, updating and deleting todos, validating list ownership, and listing by list are all caught by tests.

## Tags

- `GET/POST /api/tags`, `PUT/DELETE /api/tags/{id}`. Tag names are 1 to 30 characters and unique per user case-insensitively; different users may reuse a name.
- Todo responses include `tags` (`[]` when there are none). Set a todo's tags with `tag_ids`, on create or on `PATCH`:
  it is the **complete** set of tags for the todo, `[]` removes them all, and omitting it leaves them untouched. Combined with other fields, the update still applies fully or not at all.
- Deleting a tag removes it from all todos and keeps the todos. Deleting a todo keeps the tags.
- Isolation: referencing another user's tag (rename, delete, attach to a todo) gives exactly the same response as referencing a nonexistent one (404 `not_found`).
  The database adds a second line of defence: `todo_tags` carries `user_id` and a composite foreign key guarantees that a todo and a tag belong to the same user.

## Account management

- Change password: `POST /api/auth/password` with body `{"current_password","new_password"}`, returns 204. A missing or wrong current password returns 403 `current_password_wrong`
  (not 401, so the frontend does not think the session was lost). The new password must satisfy the same rules. On success the current session stays valid and all other sessions of that user are invalidated on the server.
- Delete account: `DELETE /api/auth/me` with body `{"password"}`, returns 204 and clears the cookie. Foreign keys cascade to delete the user's sessions, lists, tags, todos and todo-tag links without touching other users; the username can be registered again.
  In the UI this is under "Settings" in the header, with an irreversible-action warning and a second confirmation.
- Admin password reset (the only recovery path when a password is forgotten; there is no email). The app ships a subcommand. The new password is read from the first line of **standard input**, not from a command-line argument, so it stays out of shell history and the process list:

```bash
printf '%s\n' 'new-password' | docker compose exec -T app server reset-password <username>
```

  An unknown user is an error with a non-zero exit code, the new password must satisfy the password rules, and all of that user's existing sessions are invalidated immediately.

## Backup, restore and moving to a new server

Backups are logical backups made with `mysqldump`. Both scripts live in `scripts/`; run them from the directory where Compose was started, with the database container running.

```bash
scripts/backup.sh                       # writes backups/todolist-<timestamp>.sql.gz
scripts/backup.sh /path/to/file.sql.gz  # or choose the location
scripts/restore.sh /path/to/file.sql.gz # restore into the running database
```

- Backups use `--single-transaction`, so the app does not need to stop. The file is gzip, and the `mysqldump` end marker is checked so a half-written backup is never reported as success. Backups contain password hashes: the file mode is 600 and `backups/` is git-ignored. Copy backups to another machine yourself.
- Restore stops the app, imports, then starts the app again. If the database already contains users the script **refuses** to restore so it cannot overwrite existing data; pass `--force` when you really mean to overwrite.
- For a forgotten password, see "Account management" above.

**Moving to a new server, step by step**

1. On the old server run `scripts/backup.sh /tmp/todolist.sql.gz` and copy the file to the new server (`scp` or similar).
2. On the new server install Docker and Compose, get this code, run `cp .env.example .env` and replace every `CHANGE_ME` with **new** passwords (the database password does not need to match the old server, since the backup does not contain it). Set `COOKIE_SECURE=true` if you serve over HTTPS.
3. Run `docker compose up -d --build` and wait until `curl http://localhost:8080/healthz` returns ok.
4. Run `scripts/restore.sh /path/to/todolist.sql.gz`, wait for the app to restart, then log in with an old account and check the data.
5. Only stop the old server once everything checks out. Do not run `down -v` on the old server's volume before then.

This procedure was rehearsed end to end in a fresh directory. The steps, results and security checks are recorded in `docs/ops-drill.md` (in Chinese), and `scripts/drill.sh` reproduces it in one command.
The manual browser acceptance checklist is in `docs/manual-acceptance.md` (in Chinese).

## Tests

The only automated test seam is "HTTP + real MySQL": tests start a real `mysql:8.4.13` container with `docker run`,
launch the real app, and drive it over HTTP. You need Docker and Go (see `backend/go.mod`) on the machine.

```bash
cd backend && go test ./...
```

New tests should reuse `backend/internal/testenv`: `testenv.NewDatabase(t)` creates an isolated database,
`testenv.StartApp(t, db)` starts the app, `srv.NewClient(t)` returns a "browser" with a cookie jar,
and `srv.Clock.Advance(...)` moves the app's clock forward (session expiry and login lockout need no real waiting).
