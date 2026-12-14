# Tags

A user labels todos with tags that work across lists. Tag names are unique per user (case-insensitive). Deleting a tag removes it from all todos but keeps the todos; deleting a todo keeps its tags.

## Sub-features

- `tag-create` / `tag-rules` create, empty or duplicate names rejected.
- `tag-rename` the new name shows on every todo carrying the tag.
- `tag-delete` removed from todos, todos stay.
- `tag-attach` tick tags in the create/edit form; several per todo.

## How to get to it (user POV)

- Sidebar section `我的标签`: field `新标签的名字` + `新建标签`; per-tag `重命名`, `删除`.
- Tag checkboxes in the todo create/edit forms; todos show the tag names as small pills.

## Driving it with browser and api.sh

Preconditions: baseline `alice` logged in; `紧急 🔥` exists on `写周报 📝`.

- **[UI] Create + attach.** Fill `新标签的名字` = `家务`, click `新建标签`. Click `编辑` on a todo, tick `家务`, `保存`: the row shows a `家务` pill.
- **[UI] Rename.** Click `重命名` next to `紧急 🔥`, fill `新的标签名` = `加急`, `保存`: `写周报 📝` now shows a `加急` pill after the page refreshes its todos.
- **[UI] Delete.** Click `删除` next to `加急`; dialog contains `待办本身会保留`; accept. The tag is gone from the sidebar and the row `写周报 📝` still exists without it.
- **[API]** `POST /api/tags '{"name":"紧急 🔥"}'` again → 409 duplicate; `PATCH /api/todos/<id> '{"tag_ids":[]}'` removes all tags; `{"tag_ids":[<bob's tag id>]}` as alice → 404 `not_found`.
- **Proof.** `GET /api/todos` before/after shows `tags` changing while the todo ids persist; DB peek `SELECT COUNT(*) FROM todo_tags` drops after a tag delete while `todos` count is unchanged.

## Gotchas

- The tag filter select (`按标签过滤`) falls back to `全部标签` if its tag was just deleted; that is expected, not an error.
