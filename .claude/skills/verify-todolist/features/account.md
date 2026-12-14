# Account settings

A logged-in user changes their password (current password required, other devices are logged out), deletes their account (password again, plus an unmistakable warning and a confirm; all their data disappears, nobody else's is touched), and an admin can reset a forgotten password from the command line.

## Sub-features

- `acct-font-size` the `字号` section steps the whole interface through 87.5 / 100 / 112.5 / 125 / 137.5 / 150 %, remembered across reloads.
- `acct-change-password` wrong/missing current password refused (403 `current_password_wrong`), weak new password refused, success keeps this session and ends the others.
- `acct-delete` password required, warning shown, confirm dialog, everything removed.
- `acct-reset-cli` `server reset-password <username>` with the new password on stdin ends all sessions.

## How to get to it (user POV)

- Header link `设置` (route `/settings`; `/account` redirects), sections `字号`, `修改密码` and `注销账号` (red warning `无法恢复`).
- Admin: `docker compose exec -T app server reset-password <username>`.

## Driving it with browser and api.sh

Preconditions: use a throw-away user (changing/deleting alice breaks the baseline). Register `dave` / `dave-pass-2026` via the API with data (a list, tag, todo), and log `dave` in on two jars: `$V/api.sh $R dave login`, and a second login with `curl -c /tmp/dave2.jar` (the "phone").

- **[UI] Font size.** On `/settings` click `增大字号` twice: the middle button reads `125%`, the sample text and the whole page grow; `navigate_page type=reload` keeps it (`getComputedStyle(document.documentElement).fontSize` = `20px`, `localStorage['todolist.fontStep']` = `3`); the middle button resets to `100%`. Screenshot at 125% and at 150% (`$V/shot.sh $R alice $EVIDENCE/fs150.png /settings 5`) to check nothing overflows.
- **[UI] Change password.** Click `设置`, fill `当前密码` (first field) and `新密码（至少 8 位）`, click `修改密码`. Status text `密码已修改，其他设备上的登录已全部退出。`; page stays logged in. Wrong current password → alert `当前密码不正确`.
- **[API] Other session dies.** The "phone" cookie now gets 401 on `GET /api/auth/me`; a new login with the old password gets 401, with the new one 200.
- **[UI] Delete account.** In `注销账号` the red note contains `无法恢复`. Fill `当前密码`, click `永久注销账号`; `handle_dialog` text contains `永久删除` and `无法恢复`; accept. The page returns to `/login` with `账号及其全部数据已注销`; login with the old password fails.
- **[API/DB] Cascade.** Before: `SELECT COUNT(*) FROM lists/todos/tags/todo_tags/sessions WHERE user_id=<dave>` > 0. After: all 0 and `SELECT COUNT(*) FROM users WHERE username='dave'` = 0; alice's and bob's counts are unchanged; registering `dave` again works and shows only an empty inbox.
- **[CLI] Admin reset.** `cd /tmp/todolist-verify/$R && printf '%s\n' 'new-pass-2026' | docker compose exec -T app server reset-password dave` prints `password of "dave" was reset…`; the old cookie gets 401, the new password logs in; an unknown name prints `user "x" does not exist` and exits non-zero (`echo $?`).
- **Proof.** UI: snapshot + screenshots of the warning and of the login page after deletion; DB peek counts before/after; transcript `account.transcript`.

## Gotchas

- Wrong-current-password is 403 on purpose; a 401 would make the frontend log the user out.
- `docker compose exec -T` is required (no TTY) for the stdin password; the password must not appear on the command line.
- There is no rate limit on wrong current passwords for these two endpoints (only login has one).
