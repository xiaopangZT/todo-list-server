# Todos

A user adds todos to a list with a title, optional notes, optional due time and tags, edits them, ticks them done, moves them between lists, and deletes them. Titles are 1-200 characters and notes up to 2000; too long is rejected, never truncated.

## Sub-features

- `todo-create` add with title, notes, due time, list, tags.
- `todo-edit` change fields, including moving to another list.
- `todo-done` tick and untick.
- `todo-delete` delete after a confirm.
- `todo-limits` title over 200 / notes over 2000 rejected; unicode counted in characters.
- `todo-tz` the due time is entered and shown in the browser's time zone, stored as UTC.

## How to get to it (user POV)

- Main panel to the right of the sidebar: the todo list, and the form under it (`新待办的标题`, `备注`, `所属清单`, `截止时刻（可选）`, tag checkboxes, `添加待办`).
- Per-todo `编辑`, `删除`, and the checkbox `完成：<标题>`.

## Driving it with browser and api.sh

Preconditions: baseline `alice` logged in; her `收件箱` is selected in the sidebar.

- **[UI] Create.** Fill `新待办的标题` = `买牛奶 🥛`, `备注` = `要全脂的`, a `截止时刻（可选）` of tomorrow, click `添加待办`. The new row shows the title, notes, `截止：<local time>`.
- **[UI] Done.** Tick `完成：买牛奶 🥛`: the title is struck through; untick restores it.
- **[UI] Edit/move.** Click `编辑`, change `所属清单` to `工作 💼`, click `保存`; the row leaves `收件箱` and appears under `工作 💼`.
- **[UI] Delete.** Click `删除`, dialog text `确定删除待办“买牛奶 🥛”吗？删除后无法恢复。`, `handle_dialog accept`; the row is gone.
- **[API] Limits.** Create with a 201-character title → 400 `todo_title_too_long`; 2001-character notes → 400 `todo_notes_too_long`; 200 emoji characters as title → 201 (characters, not bytes). `due_at` must be RFC 3339: `"tomorrow"` → 400 `due_at_invalid`; `+08:00` offsets are stored as UTC (`Z`) in the response.
- **Proof.** After each mutation reload the page (or `GET /api/todos/<id>`) and compare; screenshot `todos-after-create.png`.

## Gotchas

- Rows for done todos stay in the list; use the status filter (see filter-sort-overdue) to hide them.
- The form's `所属清单` defaults to the selected list, or the inbox under `全部清单`.
- `datetime-local` inputs are awkward to fill via accessibility tools: `fill` with `2030-01-02T10:00` format.
