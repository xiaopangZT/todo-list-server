# Sign up, log in, log out

A visitor registers with a username and password and is logged in at once, can log in again later, stays logged in across reloads, and is logged out for good by the logout button. Wrong credentials give one generic message, and repeated failures lock the login.

## Sub-features

- `auth-register` creates the account, logs in, shows the inbox.
- `auth-register-rules` rejects short names, short or common passwords, taken names (case-insensitive).
- `auth-login` logs in; wrong user or password both say `用户名或密码错误`.
- `auth-lockout` 5 wrong attempts for the same user from the same IP locks for 15 minutes (HTTP 429).
- `auth-reload` the session survives a page reload.
- `auth-logout` ends the session on the server.

## How to get to it (user POV)

- Open `$URL/` while logged out: redirected to `/login`.
- Link `还没有账号？去注册` on the login page, or `$URL/register`.
- Header button `登出` when logged in; header shows `当前用户：<name>`.

## Driving it with browser and api.sh

Preconditions: launch with `--no-seed` for a clean registration, or pick an unused username.

- **[UI] Register.** `new_page` to `$URL/register`; fill `用户名（3 到 32 个字符）` = `carol`, `密码（至少 8 位）` = `carol-pass-2026`; click `注册`. The header shows `当前用户：carol` and the sidebar lists `收件箱`. Screenshot `auth-register.png`.
- **[UI] Rules.** On `/register` submit `ab` / `short` → alert text mentions 3 到 32 / 8 位; `password123` → `太常见`; an existing name differing in case → `已被占用`. Each shows in a `role=alert` paragraph.
- **[UI] Reload.** `navigate_page type=reload`; header still shows `当前用户：carol`.
- **[UI] Logout.** Click `登出`; the page is the login form; `navigate_page type=back` does not show todos.
- **[UI] Wrong login.** `/login` with a right user and wrong password: alert `用户名或密码错误`; same text for an unknown user.
- **[API] Register/login.** `$V/api.sh $R anon POST /api/auth/register '{"username":"carol","password":"carol-pass-2026"}'` → 201 (jar is per user name, so use `carol` as the user arg: `$V/api.sh $R carol POST …`). `GET /api/auth/me` → 200 with the username; `POST /api/auth/logout` → 204; then `GET /api/auth/me` → 401 `unauthenticated`.
- **[API] Lockout.** Five `POST /api/auth/login` with a wrong password for `bob`, then the right password → 429 `too_many_attempts` with a `Retry-After` header. Use a user you will discard; this locks the baseline login.
- **Proof.** UI: snapshot + screenshot after register and after logout. API transcript `auth-session.transcript` showing the 401 after logout, and a second view: the old cookie value replayed with `curl -b 'session=<old>'` also gets 401.

## Gotchas

- Wrong-login messages must be identical for unknown and known users; compare the text, not only the status.
- The `session` cookie is HttpOnly: `document.cookie` does not show it, which is correct.
- Lockout survives only until the app process restarts (`docker compose restart app` in the run dir).
