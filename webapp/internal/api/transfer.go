package api

import (
	"archive/zip"
	"bytes"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nasweb/internal/fsx"
	"nasweb/internal/thumbs"
)

// ---- 上传 ----

// upload 接收一次上传的数据。查询参数：
//
//	path 目标文件夹；name 文件名（可带子路径）；uid 这次上传的标识（可选）
//	offset 从临时文件的哪个字节开始写（默认 0）；done=1 表示这是最后一片；overwrite=1 表示覆盖同名文件
//
// 请求头 X-Mtime 可以带上文件的修改时间（毫秒时间戳）。
func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, err := strconv.ParseInt(q.Get("offset"), 10, 64)
	if err != nil && q.Get("offset") != "" {
		writeErr(w, badRequest("offset 不是整数"))
		return
	}
	var mtime *time.Time
	if ms, err := strconv.ParseInt(r.Header.Get("X-Mtime"), 10, 64); err == nil && ms > 0 {
		t := time.UnixMilli(ms)
		mtime = &t
	}
	done := q.Get("done") == "1"
	entry, size, err := a.st.Upload(q.Get("path"), q.Get("name"), q.Get("uid"), r.Body,
		offset, done, q.Get("overwrite") == "1", mtime)
	if err != nil {
		writeErr(w, err)
		return
	}
	if done {
		writeJSON(w, http.StatusOK, entry)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"partSize": size})
}

func (a *API) uploadStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	size, err := a.st.UploadStatus(q.Get("path"), q.Get("name"), q.Get("uid"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"partSize": size})
}

func (a *API) uploadAbort(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := a.st.AbortUpload(q.Get("path"), q.Get("name"), q.Get("uid")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- 下载和预览 ----

// raw 返回文件本身，支持 Range（视频、音频拖动进度条要靠它）。download=1 时让浏览器存成文件。
func (a *API) raw(w http.ResponseWriter, r *http.Request) {
	abs, info, err := a.st.Stat(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if info.IsDir() {
		writeErr(w, &fsx.Error{Code: fsx.CodeNotDir, Message: "这是一个文件夹，请用打包下载"})
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer f.Close()
	name := info.Name()
	ctype := contentTypeFor(name)
	// 能在页面里跑代码的文件（网页、脚本等）一律只让下载
	download := r.URL.Query().Get("download") == "1" || activeContent(ctype, name)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", disposition(name, download))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

// zip 把选中的条目打成一个 zip 流式返回。查询参数 paths 可以重复。
func (a *API) zip(w http.ResponseWriter, r *http.Request) {
	rels := r.URL.Query()["paths[]"]
	if len(rels) == 0 {
		writeErr(w, badRequest("没有选中任何条目"))
		return
	}
	type item struct {
		rel  string
		abs  string
		name string
		info os.FileInfo
	}
	items := make([]item, 0, len(rels))
	for _, rel := range rels {
		abs, info, err := a.st.Stat(rel)
		if err != nil {
			writeErr(w, err)
			return
		}
		items = append(items, item{rel: rel, abs: abs, name: info.Name(), info: info})
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", disposition(zipName(items[0].name, len(items)), true))
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	for _, it := range items {
		top := it.abs
		multi := it.info.IsDir()
		err := a.st.Walk(it.rel, func(abs string, info os.FileInfo) error {
			nameInZip := it.name
			if multi {
				if inner, err := filepath.Rel(top, abs); err == nil {
					nameInZip = it.name + "/" + filepath.ToSlash(inner)
				}
			}
			return addZipFile(zw, filepath.ToSlash(nameInZip), abs, info)
		})
		if err != nil {
			// 响应头已经发出去了，改不了状态码，只能记日志并停下
			log.Printf("打包 %s 时出错：%v", it.rel, err)
			break
		}
	}
	if err := zw.Close(); err != nil {
		log.Printf("结束压缩包时出错：%v", err)
	}
}

// zipMethod 决定压缩包里的文件要不要压缩：图片、音视频这些本身已经压缩过的不压，省这块小板子的处理器。
func zipMethod(name string) uint16 {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic",
		".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v",
		".mp3", ".aac", ".m4a", ".flac", ".ogg", ".wav",
		".zip", ".rar", ".7z", ".gz", ".bz2", ".xz",
		".pdf", ".docx", ".xlsx", ".pptx":
		return zip.Store
	}
	return zip.Deflate
}

func addZipFile(zw *zip.Writer, name, abs string, info os.FileInfo) error {
	fh := &zip.FileHeader{
		Name:     name,
		Method:   zipMethod(name),
		Modified: info.ModTime().UTC(),
	}
	fh.SetMode(info.Mode())
	out, err := zw.CreateHeader(fh)
	if err != nil {
		return err
	}
	in, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(out, in)
	return err
}

func zipName(first string, count int) string {
	if count == 1 {
		return strings.TrimSuffix(first, filepath.Ext(first)) + ".zip"
	}
	return "家庭网盘-" + strconv.Itoa(count) + "项.zip"
}

// thumb 返回图片的缩略图；size 是最长边的像素数（256 或 1024）。
func (a *API) thumb(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	abs, info, err := a.st.Stat(q.Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if info.IsDir() {
		writeErr(w, &fsx.Error{Code: fsx.CodeNotDir, Message: "这是一个文件夹，没有缩略图"})
		return
	}
	size := 256
	if q.Get("size") == "1024" {
		size = 1024
	}
	cachePath, err := a.thumbs.Ensure(abs, info.ModTime(), size)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// 缓存文件名由路径、修改时间、尺寸算出，文件变了名字就变，所以可以长期缓存
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, cachePath)
}

// textLimit 是文本预览最多读多少字节。
const textLimit = 256 << 10

// text 返回文本文件的开头一段，给预览用。
func (a *API) text(w http.ResponseWriter, r *http.Request) {
	abs, info, err := a.st.Stat(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if info.IsDir() {
		writeErr(w, &fsx.Error{Code: fsx.CodeNotDir, Message: "这是一个文件夹"})
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer f.Close()
	buf := make([]byte, textLimit+1)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	// 开头 8KB 里有空字节就当它是二进制文件
	if bytes.IndexByte(buf[:min(n, 8192)], 0) >= 0 {
		writeErr(w, thumbs.ErrUnsupported)
		return
	}
	encodingName := "utf-8"
	text := string(buf[:min(n, textLimit)])
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
		encodingName = "unknown"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"text":      text,
		"truncated": n > textLimit,
		"encoding":  encodingName,
	})
}

// textBodyLimit 是保存文本时请求体的上限。text 本身最多 256KB，但放进 JSON 以后某些字符会被转义成 6 个字节
// （比如 < 会变成 \u003c），所以上限要放宽到 2MB。
const textBodyLimit = 2 << 20

type textBody struct {
	Path  string `json:"path"`
	Text  string `json:"text"`
	MTime string `json:"mtime"` // 开始编辑时文件的修改时间（接口返回条目时的写法）；给了就核对
}

// saveText 把一个文本文件的全部内容换成请求里的 text，返回新的条目。
// 带着编辑时看到的 mtime：从那时到现在文件在别处被改过了就回 409，不盖掉。
// text 超过 256KB 回 413；不是文本文件（开头有空白字节）回 415；替换不了（文件被别的程序开着）回 409 并说明原因。
func (a *API) saveText(w http.ResponseWriter, r *http.Request) {
	var b textBody
	if err := decodeJSONLimit(w, r, &b, textBodyLimit); err != nil {
		writeErr(w, err)
		return
	}
	var expectMtime time.Time
	if b.MTime != "" {
		t, err := time.Parse(time.RFC3339, b.MTime)
		if err != nil {
			writeErr(w, badRequest("mtime 不是合法的时间"))
			return
		}
		expectMtime = t
	}
	entry, err := a.st.SaveText(b.Path, b.Text, expectMtime)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}
