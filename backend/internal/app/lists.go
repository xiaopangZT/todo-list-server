package app

import (
	"errors"
	"net/http"
	"strconv"

	"todolist/internal/auth"
	"todolist/internal/lists"
)

// pathID parses a numeric {id} path segment. Anything unparsable is reported
// as "not found", exactly like an id that does not exist.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func listNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "清单不存在")
}

// writeListError maps list-domain errors to API errors; it returns false if err is not one of them.
func (a *App) writeListError(w http.ResponseWriter, op string, err error) {
	var notEmpty *lists.NotEmptyError
	switch {
	case errors.Is(err, lists.ErrNotFound):
		listNotFound(w)
	case errors.Is(err, lists.ErrNameInvalid):
		writeError(w, http.StatusBadRequest, "list_name_invalid", "清单名需要 1 到 50 个字符，且不能包含控制字符")
	case errors.Is(err, lists.ErrNameTaken):
		writeError(w, http.StatusConflict, "list_name_taken", "已经有同名的清单了，请换一个名字")
	case errors.Is(err, lists.ErrInboxLocked):
		writeError(w, http.StatusConflict, "inbox_protected", "收件箱不能重命名或删除")
	case errors.As(err, &notEmpty):
		writeError(w, http.StatusConflict, "list_not_empty",
			"这个清单里还有 "+strconv.Itoa(notEmpty.TodoCount)+" 条待办，删除清单会把它们一并删除，需要确认")
	default:
		a.serverError(w, op, err)
	}
}

func (a *App) listLists(w http.ResponseWriter, r *http.Request, u auth.User) {
	ls, err := a.lists.List(r.Context(), u.ID)
	if err != nil {
		a.serverError(w, "list lists", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lists": ls})
}

type listInput struct {
	Name string `json:"name"`
}

func (a *App) createList(w http.ResponseWriter, r *http.Request, u auth.User) {
	var in listInput
	if !readJSON(w, r, &in) {
		return
	}
	l, err := a.lists.Create(r.Context(), u.ID, in.Name)
	if err != nil {
		a.writeListError(w, "create list", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"list": l})
}

func (a *App) getList(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		listNotFound(w)
		return
	}
	l, err := a.lists.Get(r.Context(), u.ID, id)
	if err != nil {
		a.writeListError(w, "get list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"list": l})
}

func (a *App) renameList(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		listNotFound(w)
		return
	}
	var in listInput
	if !readJSON(w, r, &in) {
		return
	}
	l, err := a.lists.Rename(r.Context(), u.ID, id, in.Name)
	if err != nil {
		a.writeListError(w, "rename list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"list": l})
}

func (a *App) deleteList(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		listNotFound(w)
		return
	}
	confirmed := r.URL.Query().Get("confirm") == "true"
	if err := a.lists.Delete(r.Context(), u.ID, id, confirmed); err != nil {
		a.writeListError(w, "delete list", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
