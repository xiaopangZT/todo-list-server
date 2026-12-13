package app

import (
	"errors"
	"net/http"

	"todolist/internal/auth"
	"todolist/internal/tags"
)

func tagNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "标签不存在")
}

func (a *App) writeTagError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, tags.ErrNotFound):
		tagNotFound(w)
	case errors.Is(err, tags.ErrNameInvalid):
		writeError(w, http.StatusBadRequest, "tag_name_invalid", "标签名需要 1 到 30 个字符，且不能包含控制字符")
	case errors.Is(err, tags.ErrNameTaken):
		writeError(w, http.StatusConflict, "tag_name_taken", "已经有同名的标签了，请换一个名字")
	default:
		a.serverError(w, op, err)
	}
}

type tagInput struct {
	Name string `json:"name"`
}

func (a *App) listTags(w http.ResponseWriter, r *http.Request, u auth.User) {
	ts, err := a.tags.List(r.Context(), u.ID)
	if err != nil {
		a.serverError(w, "list tags", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": ts})
}

func (a *App) createTag(w http.ResponseWriter, r *http.Request, u auth.User) {
	var in tagInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := a.tags.Create(r.Context(), u.ID, in.Name)
	if err != nil {
		a.writeTagError(w, "create tag", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tag": t})
}

func (a *App) renameTag(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		tagNotFound(w)
		return
	}
	var in tagInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := a.tags.Rename(r.Context(), u.ID, id, in.Name)
	if err != nil {
		a.writeTagError(w, "rename tag", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tag": t})
}

func (a *App) deleteTag(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := pathID(r)
	if !ok {
		tagNotFound(w)
		return
	}
	if err := a.tags.Delete(r.Context(), u.ID, id); err != nil {
		a.writeTagError(w, "delete tag", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
