# Lists

A user organises todos into lists. Every account has an undeletable inbox, extra lists have unique names (case-insensitive, per user), and deleting a list that still has todos needs an explicit confirmation and takes the todos with it.

## Sub-features

- `list-create` new list appears in the sidebar with a count.
- `list-rules` empty name, over 50 characters, duplicate name are rejected.
- `list-rename` rename a non-inbox list.
- `list-delete-empty` delete an empty list after a confirm.
- `list-delete-nonempty` warning with the todo count; todos are deleted too.
- `list-inbox` the inbox can be renamed (it stays first and stays the inbox) but has no `删除` button; deleting it by API is 409 `inbox_protected`.

## How to get to it (user POV)

- Sidebar section `我的清单` after logging in.
- Field `新清单的名字` plus button `新建清单`.
- Per-list buttons `重命名` and `删除` next to each non-inbox list.

## Driving it with browser and api.sh

Preconditions: baseline `alice` logged in (`$V/api.sh $R alice login` for API; the UI login form for UI).

- **[UI] Create.** Fill `新清单的名字` = `买菜 🛒`, click `新建清单`. The sidebar shows `买菜 🛒 （0）`.
- **[UI] Duplicate.** Create `买菜 🛒` again, or `工作 💼` in other case: alert `已经有同名的清单了`.
- **[UI] Rename.** Click `重命名` on `买菜 🛒`, fill `新的清单名` = `菜市场`, click `保存`.
- **[UI] Delete non-empty.** Select `工作 💼`, click its `删除`: the dialog text contains `里有 1 条待办` (alice's `写周报` is in it, `写周报 (已完成)` too → `2 条`) and `无法恢复`; `handle_dialog accept`. The list disappears and `全部清单` shows no `写周报`.
- **[UI] Inbox.** The row `收件箱` has a `重命名` button but no `删除` button in the snapshot. Rename it to `我的待办 ✨`: the sidebar and the panel heading show the new name and it stays the first row.
- **[API] Rules.** `$V/api.sh $R alice POST /api/lists '{"name":""}'` → 400 `list_name_invalid`; `{"name":"工作 💼"}` → 409 `list_name_taken`; `DELETE /api/lists/<non-empty id>` → 409 `list_not_empty` and the message holds the count; `DELETE /api/lists/<id>?confirm=true` → 204. Inbox: `PUT` renames it (200), `DELETE` → 409 `inbox_protected`.
- **Proof.** Before/after `GET /api/lists` (counts) and for delete, the DB peek `SELECT COUNT(*) FROM todos WHERE list_id=<id>` = 0 afterwards.

## Gotchas

- Seed puts alice's todos in `工作 💼`, so that list is "non-empty"; a freshly created list is empty.
- The sidebar count `（n）` is the todo count of the list, refreshed after each todo change.
