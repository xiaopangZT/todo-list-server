# Filter, sort, overdue marks

The todo panel can show the todos of one list or of all lists, narrowed by one tag and by completion state, always ordered by due time (earliest first, undated last, ties in creation order). Unfinished todos past their due time get a red `已逾期` mark, unfinished ones due later today get an orange `今天截止` mark, done todos get none. Empty results explain themselves.

## Sub-features

- `fs-list` sidebar list vs `全部清单`.
- `fs-tag` select `按标签过滤`.
- `fs-status` select `按完成状态过滤`: `全部` / `未完成` / `已完成`.
- `fs-combine` all three together.
- `fs-sort` due order, undated last, stable ties.
- `fs-badges` `已逾期` and `今天截止` rules, judged in the browser's time zone.
- `fs-empty` `还没有任何待办，在左侧点“添加任务”开始吧。` for an account with no todos, `没有符合当前过滤条件的待办。…` when filters match nothing.
- `fs-isolation` another user's list/tag id in a filter looks exactly like a missing id.

## How to get to it (user POV)

- Sidebar buttons `全部清单` and each list; the two selects above the todo list; API `GET /api/todos?list_id=&tag_id=&done=true|false|all`.

## Driving it with browser and api.sh

Preconditions: baseline `alice`; add todos with due times relative to now (all `[API]`, so they show up in the UI):

```bash
L=$($V/api.sh $R alice GET /api/lists | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)   # inbox id
d() { date -u -d "$1" +%Y-%m-%dT%H:%M:%SZ; }
for spec in "past|$(d '-2 days')" "later|$(d '+3 days')" "undated|"; do
  t=${spec%%|*}; due=${spec#*|}
  FEATURE=filter-sort $V/api.sh $R alice POST /api/lists/$L/todos "{\"title\":\"$t\"${due:+,\"due_at\":\"$due\"}}"
done
```

- **[API] Sort.** `GET /api/todos` → titles in order: `past`, `写周报 📝` (2030…) after `later` (+3 days), undated (`写周报 📝 (已完成)`, `undated`) last in creation order.
- **[API] Filters.** `?done=false` omits the done todo; `?done=true` only it; `?list_id=<工作 id>&tag_id=<紧急 id>&done=false` → just `写周报 📝`; `?done=maybe` → 400 `filter_invalid`.
- **[API] Isolation.** As bob: `GET /api/todos?list_id=<alice's list id>` and `?list_id=987654` return byte-identical 404 `not_found` bodies; same for `tag_id`.
- **[UI] Sort and badges.** Log in as alice, click `全部清单`. Snapshot order matches the API order. The row `past` shows `截止：…` followed by `已逾期`; `later` shows no badge; tick `完成：past` → the badge disappears.
- **[UI] Today.** Create (API) a todo due in 1-2 hours that is still the same calendar day in the browser's zone: its row shows `今天截止`. One due in the past today shows `已逾期`, not `今天截止`.
- **[UI] Filters.** Select `未完成` in `按完成状态过滤`: no struck-through rows. Choose a tag in `按标签过滤` and a list in the sidebar: only matching rows. Choose a combination with no match: the paragraph `没有符合当前过滤条件的待办。` appears.
- **[UI] Empty account.** Register a new user (`launch.sh --no-seed` or a fresh name): the panel says `还没有任何待办，在左侧点“添加任务”开始吧。`.
- **Proof.** UI: snapshot + screenshot `fs-badges.png` of the `全部清单` view. API: transcript `filter-sort.transcript`.

## Gotchas

- Which badge shows depends on the *browser's* clock and zone, not the server's. A todo due in 1 hour at 23:30 local is due tomorrow, so it shows neither badge. Pick times that cannot cross local midnight, or record the local time in the proof.
- Ties on equal due times follow creation order; create two todos with the same `due_at` to check.
- The tag select resets to `全部标签` when its tag is deleted.
