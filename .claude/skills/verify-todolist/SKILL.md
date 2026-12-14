---
name: verify-todolist
description: Launch an isolated copy of the Todo List app (Go backend + React UI + MySQL 8.4 in Docker Compose), drive it like a user through the browser or the HTTP API, and capture proof. Use when asked to verify, demo, or smoke-test a change to registration/login, lists, todos, tags, filter/sort/overdue badges, account settings, or backup/restore, and when go tests alone are not enough.
---

# Verify the Todo List app

Surface: a same-origin web app. The Go server serves the built React UI at `/` and the JSON API at `/api/*`; data lives in MySQL. Two ways to drive it, and they are **not interchangeable**:

- **Browser (UI):** the user's real path. Use for anything about what the page shows or does.
- **HTTP API (`scripts/api.sh`):** the same endpoints the UI calls (cookie session + `X-Requested-With: XMLHttpRequest` on non-GET). Use for data rules, ordering, isolation, status codes. It does **not** prove the UI. If a feature file lists a UI entry point and you only drove the API, report the UI as unverified.

Automated tests exist and are separate: `cd backend && go test ./...` (HTTP + real MySQL container, ~1 min). Run them too; this skill is for what they cannot see (the built frontend, the container setup).

Paths below are relative to the repo root. Helpers live in `.claude/skills/verify-todolist/scripts/` (call it `$V`).

## Launch

```bash
V=.claude/skills/verify-todolist/scripts
$V/launch.sh            # ~2 min with a warm Docker cache, 5+ min cold (npm ci, go mod download)
```

It copies the **current working tree** (uncommitted changes included) into `/tmp/todolist-verify/<RUN_ID>/`, writes a throw-away `.env` with random passwords, picks a free port in 18100-18199, runs `docker compose up -d --build` under its own project name `todolist-<RUN_ID>`, waits until `/healthz` answers and the real frontend is served (migrations ran), then seeds the baseline users. It ends with `RUN_ID=…`, `URL=…`, `EVIDENCE=…`; keep them (`R=<RUN_ID>`). Starts from an empty database every time. Nothing of the user's real deployment (their own `.env`, `todolist_db-data` volume) is touched; several runs can coexist.

Baseline after launch (from `scripts/drill-data.sh seed`):

| user | password | list | tag | todos |
| --- | --- | --- | --- | --- |
| `alice` | `drill-alice-S3cret!` | `工作 💼` (+ inbox `收件箱`) | `紧急 🔥` | `写周报 📝` (due 2030-01-01T10:00Z, tagged), `写周报 📝 (已完成)` (done, no due) |
| `bob` | `drill-bob-S3cret!` | `Bob private` | `bob-only` | `Bob secret plan`, `Bob secret plan (已完成)` |

`launch.sh --no-seed` skips seeding (for registration journeys). Never drive an instance this run did not launch.

## Doctor

```bash
$V/doctor.sh $R         # read-only; exit 0 = worth driving
```

Checks: both containers running under this run's project, the port is published by this project's app container, MySQL is **not** published on the host, `/healthz` ok, real frontend served, unauthenticated `/api/auth/me` is 401, app runs non-root. Run it first whenever anything looks off. FAIL on the state file means the run was torn down.

Browser availability is **not** covered by doctor. On WSL with no Linux browser the `chrome-devtools` MCP fails with "Target closed" and `claude-in-chrome` lists no browsers. What does work there is the Windows Chrome: `scripts/shot.sh` opens a page in it (headless, throw-away profile, closed afterwards), optionally logged in as a baseline user, at a chosen font-size step and light/dark scheme, and saves a PNG; `EVAL='<js>' RELOAD=1` also runs JS and reloads first (this is how the font-size buttons were clicked and their persistence checked). It looks and can run JS, but it is not a full driver: real click journeys still need an MCP browser. If no browser works at all, say plainly that UI journeys could not be driven; do not substitute the API and call the UI verified, and do not install or download a browser without the user's OK.

## Drive

### Browser (chrome-devtools MCP: `new_page`, `take_snapshot`, `fill`, `click`, `handle_dialog`, `take_screenshot`)

- Screenshot-only fallback on WSL: `$V/shot.sh $R alice $EVIDENCE/home.png / 1 light` (args: run, user or `anon`, output, path, font step 0-5, `light`|`dark`, width, height).
- Open with `new_page url=$URL isolatedContext=verify-$R` so cookies never mix with the user's browser or another run.
- Always `take_snapshot` first and act by the **accessible name** in it (uids change per snapshot). Stable names in this app: login/register fields are labelled `用户名（3 到 32 个字符）` and `密码`; buttons `登录`, `注册`, `登出`; header link `设置` (route `/settings`); font-size buttons live on the settings page: `减小字号` / `增大字号` (middle button resets, shows the percentage); sidebar button `添加任务` opens the add dialog, whose title field is `新待办的标题` and submit button `添加`; list sidebar buttons `全部清单` and each list name; the filter selects are `按标签过滤` and `按完成状态过滤`; dialog fields `新待办的标题`, `备注`; sidebar fields `新清单的名字`, `新标签的名字`; icon buttons `编辑`, `删除`, `重命名` (aria-label); per-todo checkbox `完成：<标题>`.
- The app uses native `window.confirm` for deletes (todo, list, tag) and for account deletion: the click blocks until you call `handle_dialog action=accept|dismiss`. Read the dialog text as evidence.
- Overdue/today badges render as text `已逾期` / `今天截止` next to `截止：…` (`data-testid="badge-overdue"` / `"badge-today"`).

### HTTP API

```bash
$V/api.sh $R alice login
FEATURE=filter-sort $V/api.sh $R alice GET '/api/todos?done=false'
FEATURE=filter-sort $V/api.sh $R alice POST /api/lists/2/todos '{"title":"x","due_at":"2030-01-02T00:00:00Z"}'
```

`api.sh` prints `<status>  <body>` and appends to `$EVIDENCE/<FEATURE>.transcript`. Users: `alice`, `bob`, or `anon` (no login). Errors are `{"error":{"code","message"}}`. List ids are visible in `GET /api/lists`. Direct DB peek (second view of stored data), from the run dir: `cd /tmp/todolist-verify/$R && docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot --default-character-set=utf8mb4 "$MYSQL_DATABASE" -e "SELECT id,username FROM users"'`.

### Which journey

`.claude/skills/verify-todolist/features/README.md` indexes the features; each file has the recipe and the end state that proves it. A proof of a feature that drives one entry point is incomplete when the file lists others.

## Evidence

Everything goes to `$EVIDENCE` (= `/tmp/todolist-verify-evidence/<RUN_ID>/`), which `teardown.sh` never deletes. Per journey keep: the action and the resulting state (snapshot or transcript before **and** after), a screenshot with the page visible for UI journeys (`take_screenshot filePath=$EVIDENCE/<feature>-<step>.png`), and a read-only second view of any mutation (reload the page, GET the resource, or the DB peek). Proof standards:

- Exercise the real path: UI clicks, or the public endpoints. No test-only endpoints exist here; do not write to MySQL to fake state.
- Side effects count: for delete/cascade/account features check the rows are gone (DB peek), not only the page.
- The in-container `scripts/restore.sh`, `backup.sh` and `drill.sh` have their own proof run (`docs/ops-drill.md`); for backup changes run `scripts/drill.sh` (~6 min) instead of this skill.
- The browser's clock/zone decides "today" and "overdue"; the server never does. Build due times relative to `date -u`, not fixed dates.

## Cleanup

```bash
$V/teardown.sh $R       # compose down -v for THIS project only; deletes /tmp/todolist-verify/$R
```

Also close the browser page you opened (`close_page`). Never `docker rm`/`pkill` by name or prune. The evidence directory stays; tell the user where it is. If a launch failed half way, `launch.sh` already tears itself down; if you lost the RUN_ID, `ls /tmp/todolist-verify/`.

## Known limits

- No second instance of the *same* run dir; but separate runs are fully isolated (own project, port, volume).
- Login lockout (5 failures per IP+username, 15 min) is in process memory: wrong-password probing against `alice` locks the baseline login for this run; restart the app container (`docker compose restart app` in the run dir) or use a new run.
- Changing/deleting accounts mutates the baseline: relaunch (or register a fresh user) rather than reusing `alice` afterwards.
