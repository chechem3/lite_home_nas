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

// videoinfo 返回视频用的编码，放不了的时候用来告诉人是 H.265 还是 H.264。
// 只读文件开头的一小段“目录”，不解码；不是 MP4 / MOV 这类文件的，codec 和 name 都是空串。
func (a *API) videoinfo(w http.ResponseWriter, r *http.Request) {
	abs, info, err := a.st.Stat(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if info.IsDir() {
		writeErr(w, badRequest("这是一个文件夹，不是视频"))
		return
	}
	codec, name, err := fsx.VideoCodec(abs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"codec": codec, "name": name})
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

// create 新建一个空文件。同名已经存在时回 409，不会覆盖它。
func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var b nameBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	entry, err := a.st.CreateFile(b.Path, b.Name)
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

// delete 直接删除（没有回收站，删掉就找不回来）。成功回 204。
// 文件夹里的文件还有程序开着时会暂时删不掉：fsx 等一会儿再试，还不行回 409，带上原因。
func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	var b pathsBody
	if err := decodeJSON(w, r, &b); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.st.Delete(b.Paths); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
