// Package api 是前端的 HTTP 接口：把请求转成 fsx、thumbs、auth 的调用。
package api

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"nasweb/internal/auth"
	"nasweb/internal/fsx"
	"nasweb/internal/thumbs"
)

// API 把全部接口挂在 /api/ 下。
type API struct {
	st      *fsx.Store
	auth    *auth.Service
	thumbs  *thumbs.Service
	version string
}

// New 建 API。version 是构建时注入的版本号，/api/me 会把它告诉前端。
func New(st *fsx.Store, a *auth.Service, th *thumbs.Service, version string) *API {
	return &API{st: st, auth: a, thumbs: th, version: version}
}

func init() {
	// 标准库不认识这两个扩展名，自己登记
	_ = mime.AddExtensionType(".webmanifest", "text/manifest+json; charset=utf-8")
	_ = mime.AddExtensionType(".md", "text/markdown; charset=utf-8")
}

// Routes 返回全部接口。除了健康检查和登录，其余都要有有效的会话。
//
// 这里没有“最近”和“回收站”的接口：出于隐私，这两个功能整个去掉了（见 doc/plans/records/20261221_lubancat1n_webapp_remove_recent_trash.md）。
// 不设密码时接口谁都能调，只藏页面不删接口的话，直接访问地址照样能列出文件名。
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("GET /api/fs/list", a.list)
	mux.HandleFunc("GET /api/fs/search", a.search)
	mux.HandleFunc("GET /api/fs/usage", a.usage)
	mux.HandleFunc("GET /api/fs/meta", a.meta)
	mux.HandleFunc("GET /api/fs/videoinfo", a.videoinfo)
	mux.HandleFunc("POST /api/fs/mkdir", a.mkdir)
	mux.HandleFunc("POST /api/fs/create", a.create)
	mux.HandleFunc("POST /api/fs/rename", a.rename)
	mux.HandleFunc("POST /api/fs/move", a.move)
	mux.HandleFunc("POST /api/fs/copy", a.copy)
	mux.HandleFunc("POST /api/fs/delete", a.delete)
	mux.HandleFunc("PUT /api/upload", a.upload)
	mux.HandleFunc("DELETE /api/upload", a.uploadAbort)
	mux.HandleFunc("GET /api/upload/status", a.uploadStatus)
	mux.HandleFunc("GET /api/raw", a.raw)
	mux.HandleFunc("GET /api/zip", a.zip)
	mux.HandleFunc("GET /api/thumb", a.thumb)
	mux.HandleFunc("GET /api/text", a.text)
	mux.HandleFunc("PUT /api/text", a.saveText)
	return a.auth.RequireSession("/api/health", "/api/login")(mux)
}

// ---- 不用登录的 ----

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.auth.Login(w, r, body.Password); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	a.auth.Logout(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// me 告诉前端：现在登录的是谁、是不是 HTTPS、服务是什么版本、是不是设了密码。
func (a *API) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":     a.auth.User(),
		"https":    r.TLS != nil,
		"version":  a.version,
		"password": a.auth.PasswordRequired(),
	})
}

// ---- 写响应的小工具 ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var authErr *auth.Error
	if errors.As(err, &authErr) {
		auth.WriteError(w, authErr)
		return
	}
	var fsErr *fsx.Error
	if errors.As(err, &fsErr) {
		code, message := fsErr.Code, fsErr.Message
		if code == fsx.CodeIO {
			message = "服务器读写文件时出错" // 系统错误的细节不告诉浏览器
		}
		auth.WriteError(w, &auth.Error{Status: statusFor(code), Code: code, Message: message})
		return
	}
	if errors.Is(err, thumbs.ErrUnsupported) {
		auth.WriteError(w, &auth.Error{Status: http.StatusUnsupportedMediaType,
			Code: fsx.CodeUnsupported, Message: "这种文件不能这样处理"})
		return
	}
	if errors.Is(err, thumbs.ErrNoConverter) {
		// HEIC 一类的图片要靠板子上的转换工具，它没装：回 503，界面照 message 里说的提示怎么装
		auth.WriteError(w, &auth.Error{Status: http.StatusServiceUnavailable, Code: "no_converter", Message: thumbs.NoConverterMessage})
		return
	}
	auth.WriteError(w, nil)
}

// statusFor 把 fsx 的错误码变成 HTTP 状态码。
func statusFor(code string) int {
	switch code {
	case fsx.CodeInvalid, fsx.CodeBadRequest, fsx.CodeNotDir:
		return http.StatusBadRequest
	case fsx.CodeNotFound:
		return http.StatusNotFound
	case fsx.CodeExists, fsx.CodeConflict:
		return http.StatusConflict
	case fsx.CodeTooLarge:
		return http.StatusRequestEntityTooLarge
	case fsx.CodeUnsupported:
		return http.StatusUnsupportedMediaType
	}
	return http.StatusInternalServerError
}

// decodeJSON 读请求体里的 JSON（最多 1MB）。
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return decodeJSONLimit(w, r, v, 1<<20)
}

// decodeJSONLimit 读请求体里的 JSON，最多 max 字节；超了回 413，不是 JSON 回 400。
func decodeJSONLimit(w http.ResponseWriter, r *http.Request, v any, max int64) error {
	body := http.MaxBytesReader(w, r.Body, max)
	if err := json.NewDecoder(body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &auth.Error{Status: http.StatusRequestEntityTooLarge, Code: fsx.CodeTooLarge, Message: "发过来的内容太大"}
		}
		return &auth.Error{Status: http.StatusBadRequest, Code: fsx.CodeBadRequest, Message: "请求的内容不是合法的 JSON"}
	}
	return nil
}

// contentTypeFor 按扩展名猜文件的类型；猜不出的一律当二进制流。
func contentTypeFor(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return "application/octet-stream"
	}
	ctype := mime.TypeByExtension(ext)
	if ctype == "" {
		return "application/octet-stream"
	}
	if strings.HasPrefix(ctype, "text/") && !strings.Contains(ctype, "charset") {
		ctype += "; charset=utf-8"
	}
	return ctype
}

// activeContent 报告这种文件能不能让浏览器直接显示。HTML、SVG、脚本这类能在页面里跑代码的，
// 一律只让下载，免得别人放进共享里的页面冒充这个应用。
func activeContent(ctype, name string) bool {
	if strings.Contains(ctype, "html") || strings.Contains(ctype, "javascript") || strings.Contains(ctype, "xml") {
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm", ".xhtml", ".shtml", ".svg", ".xml", ".js", ".mjs", ".xht":
		return true
	}
	return false
}

// disposition 生成 Content-Disposition：文件名用 UTF-8 编码（filename*），再给一个只含 ASCII 的备用名。
func disposition(name string, attachment bool) string {
	kind := "inline"
	if attachment {
		kind = "attachment"
	}
	var b strings.Builder
	for _, c := range []byte(name) {
		if c >= 0x20 && c < 0x7f && c != '"' && c != '\\' && c != '%' {
			b.WriteByte(c)
		}
	}
	fallback := strings.TrimSpace(b.String())
	if fallback == "" {
		fallback = "download"
	}
	return mime.FormatMediaType(kind, map[string]string{"filename": fallback}) +
		"; filename*=UTF-8''" + urlEscape(name)
}

// urlEscape 是 RFC 5987 要求的百分号编码：只保留 attr-char 和空格以外的可打印字符里的少数字符。
func urlEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
