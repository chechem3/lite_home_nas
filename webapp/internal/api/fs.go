package api

import (
	"net/http"
	"strconv"
	"time"

	"nasweb/internal/auth"
	"nasweb/internal/fsx"
)

// searchTimeout 是一次搜索最多花的时间；到时间就返回已经找到的。
const searchTimeout = 5 * time.Second
const recentTimeout = 3 * time.Second

// ---- 请求体 ----

type pathsBody struct {
	Paths []string `json:"paths"`
}

type destBody struct {
	Paths []string `json:"paths"`
	Dest  string   `json:"dest"` // 目标文件夹
}

type nameBody struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type idsBody struct {
	IDs []string `json:"ids"`
}

func badRequest(message string) error {
	return &auth.Error{Status: http.StatusBadRequest, Code: fsx.CodeBadRequest, Message: message}
}

// ---- 浏览 ----

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path, err := fsx.CleanRel(q.Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	entries, err := a.st.List(path, q.Get("sort"), q.Get("order"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "entries": entries})
}

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	entries, complete, err := a.st.Search(q.Get("q"), q.Get("path"), limit, searchTimeout)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "complete": complete})
}

func (a *API) recent(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	entries, complete, err := a.st.Recent(limit, recentTimeout)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "complete": complete})
}

func (a *API) usage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.st.Usage())
}

func (a *API) meta(w http.ResponseWriter, r *http.Request) {
	abs, info, err := a.st.Stat(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.st.EntryAt(abs, info))
}

// ---- 新建、改名、移动、复制、删除 ----

func (a *API) mkdir(w http.ResponseWriter, r *http.Request) {
	var b nameBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	entry, err := a.st.Mkdir(b.Path, b.Name)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (a *API) rename(w http.ResponseWriter, r *http.Request) {
	var b nameBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	entry, err := a.st.Rename(b.Path, b.Name)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": entry.Path, "entry": entry})
}

func (a *API) move(w http.ResponseWriter, r *http.Request) {
	var b destBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.st.Move(b.Paths, b.Dest); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) copy(w http.ResponseWriter, r *http.Request) {
	var b destBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.st.Copy(b.Paths, b.Dest); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	var b pathsBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	ids, err := a.st.Delete(b.Paths)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids})
}

// ---- 回收站 ----

func (a *API) trashList(w http.ResponseWriter, _ *http.Request) {
	entries, err := a.st.TrashList()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (a *API) trashRestore(w http.ResponseWriter, r *http.Request) {
	var b idsBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	paths, err := a.st.Restore(b.IDs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paths": paths})
}

func (a *API) trashDelete(w http.ResponseWriter, r *http.Request) {
	var b idsBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.st.TrashDelete(b.IDs); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) trashEmpty(w http.ResponseWriter, _ *http.Request) {
	if err := a.st.EmptyTrash(); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
