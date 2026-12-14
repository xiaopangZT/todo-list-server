package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"todolist/internal/auth"
	"todolist/internal/todos"
)

func todoNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "待办不存在")
}

func (a *App) writeTodoError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, todos.ErrNotFound):
		todoNotFound(w)
	case errors.Is(err, todos.ErrListNotFound):
		listNotFound(w)
	case errors.Is(err, todos.ErrTagNotFound):
		tagNotFound(w)
	case errors.Is(err, todos.ErrTitleRequired):
		writeError(w, http.StatusBadRequest, "todo_title_required", "请填写待办的标题")
	case errors.Is(err, todos.ErrTitleTooLong):
		writeError(w, http.StatusBadRequest, "todo_title_too_long", "标题不能超过 200 个字符")
	case errors.Is(err, todos.ErrNotesTooLong):
		writeError(w, http.StatusBadRequest, "todo_notes_too_long", "备注不能超过 2000 个字符")
	default:
		a.serverError(w, op, err)
	}
}

// parseDue parses an RFC 3339 timestamp into UTC.
func parseDue(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || t.Year() < 1970 || t.Year() > 9999 {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func dueInvalid(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "due_at_invalid", "截止时刻格式不正确，需要 RFC 3339 格式，例如 2026-12-25T18:00:00+08:00")
}

type createTodoInput struct {
	Title  string  `json:"title"`
	Notes  string  `json:"notes"`
	DueAt  *string `json:"due_at"`
	TagIDs []int64 `json:"tag_ids"`
}

func (a *App) createTodo(w http.ResponseWriter, r *http.Request, u auth.User) {
	listID, ok := pathID(r)
	if !ok {
		listNotFound(w)
		return
	}
	var in createTodoInput
	if !readJSON(w, r, &in) {
		return
	}
	nt := todos.NewTodo{Title: in.Title, Notes: in.Notes, TagIDs: in.TagIDs}
	if in.DueAt != nil {
		due, ok := parseDue(*in.DueAt)
		if !ok {
			dueInvalid(w)
			return
		}
		nt.DueAt = &due
	}
	t, err := a.todos.Create(r.Context(), u.ID, listID, nt)
	if err != nil {
		a.writeTodoError(w, "create todo", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"todo": t})
}

func (a *App) listTodosInList(w http.ResponseWriter, r *http.Request, u auth.User) {
	listID, ok := pathID(r)
	if !ok {
		listNotFound(w)
		return
	}
	ts, err := a.todos.ListInList(r.Context(), u.ID, listID)
	if err != nil {
		a.writeTodoError(w, "list todos", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todos": ts})
}

// queryID reads an optional numeric id from the query string. A present but
// unparsable id is reported with ok == false, which callers treat as "not found",
// exactly like an id that does not exist.
func queryID(r *http.Request, key string) (id *int64, ok bool) {
	q := r.URL.Query()
	if !q.Has(key) {
		return nil, true
	}
	n, err := strconv.ParseInt(q.Get(key), 10, 64)
	if err != nil || n <= 0 {
		return nil, false
	}
	return &n, true
}

// listTodos serves GET /api/todos: all of the user's todos, optionally filtered
// by list_id, tag_id and done (true or false; omitted or "all" means both).
func (a *App) listTodos(w http.ResponseWriter, r *http.Request, u auth.User) {
	var f todos.Filter
	var ok bool
	if f.ListID, ok = queryID(r, "list_id"); !ok {
		listNotFound(w)
		return
	}
	if f.TagID, ok = queryID(r, "tag_id"); !ok {
		tagNotFound(w)
		return
	}
	if q := r.URL.Query(); q.Has("done") {
		switch q.Get("done") {
		case "all":
		case "true", "false":
			done := q.Get("done") == "true"
			f.Done = &done
		default:
			writeError(w, http.StatusBadRequest, "filter_invalid", "done 只能是 true、false 或 all")
			return
		}
	}
	ts, err := a.todos.List(r.Context(), u.ID, f)
	if err != nil {
		a.writeTodoError(w, "filter todos", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todos": ts})
}

func (a *App) getTodo(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		todoNotFound(w)
		return
	}
	t, err := a.todos.Get(r.Context(), u.ID, id)
	if err != nil {
		a.writeTodoError(w, "get todo", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": t})
}

// optionalDue tells "due_at omitted" (UnmarshalJSON never runs) from
// "due_at": null (set, no value: clear it) and "due_at": "..." (set to a value).
type optionalDue struct {
	set   bool
	value *string
}

func (o *optionalDue) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	o.value = &s
	return nil
}

type patchTodoInput struct {
	Title  *string     `json:"title"`
	Notes  *string     `json:"notes"`
	DueAt  optionalDue `json:"due_at"`
	ListID *int64      `json:"list_id"`
	Done   *bool       `json:"done"`
	TagIDs *[]int64    `json:"tag_ids"`
}

func (a *App) patchTodo(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		todoNotFound(w)
		return
	}
	var in patchTodoInput
	if !readJSON(w, r, &in) {
		return
	}
	p := todos.Patch{Title: in.Title, Notes: in.Notes, ListID: in.ListID, Done: in.Done, TagIDs: in.TagIDs, DueSet: in.DueAt.set}
	if in.DueAt.value != nil {
		due, ok := parseDue(*in.DueAt.value)
		if !ok {
			dueInvalid(w)
			return
		}
		p.DueAt = &due
	}
	t, err := a.todos.Update(r.Context(), u.ID, id, p)
	if err != nil {
		a.writeTodoError(w, "update todo", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": t})
}

func (a *App) deleteTodo(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		todoNotFound(w)
		return
	}
	if err := a.todos.Delete(r.Context(), u.ID, id); err != nil {
		a.writeTodoError(w, "delete todo", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
