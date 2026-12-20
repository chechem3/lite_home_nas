// Package web 托管前端：前端构建出来的静态文件都嵌在可执行文件里，板子上不用另装网页服务器。
package web

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

// Handler 返回托管前端的处理器。
func Handler() http.Handler {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err) // dist 是编译时嵌进去的，不可能打不开
	}
	return newHandler(sub)
}

// newHandler 用给定的文件系统托管前端。
//
//   - /assets/ 下的文件名带着内容哈希，可以永久缓存；
//   - 入口页、sw.js、manifest 每次都向服务器确认有没有新的；
//   - 找不到的路径如果是要网页，就回入口页，交给前端路由处理。
func newHandler(fsys fs.FS) http.Handler {
	files := http.FileServer(http.FS(fsys))
	isFile := func(name string) bool {
		f, err := fsys.Open(name)
		if err != nil {
			return false
		}
		defer f.Close()
		st, err := f.Stat()
		return err == nil && !st.IsDir()
	}
	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.Error(w, "前端还没有构建：请在电脑上运行 webapp/build.sh", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "只支持 GET", http.StatusMethodNotAllowed)
			return
		}
		// 前面补一个 / 再清理，".." 就逃不出去了
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		switch {
		case name == "sw.js":
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Service-Worker-Allowed", "/")
		case name == "manifest.webmanifest":
			w.Header().Set("Cache-Control", "no-cache")
		case strings.HasPrefix(name, "assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		if name == "index.html" {
			serveIndex(w, r)
			return
		}
		if isFile(name) {
			files.ServeHTTP(w, r)
			return
		}
		// 不是文件：浏览器要的是网页就回入口页，别的（比如缺失的图片）回 404
		if strings.Contains(r.Header.Get("Accept"), "text/html") {
			serveIndex(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

func init() {
	_ = mime.AddExtensionType(".webmanifest", "text/manifest+json; charset=utf-8")
}
