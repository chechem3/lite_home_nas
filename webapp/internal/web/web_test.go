package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":             {Data: []byte("<!doctype html><title>家庭网盘</title>")},
		"sw.js":                  {Data: []byte("self.addEventListener('fetch', () => {})")},
		"manifest.webmanifest":   {Data: []byte(`{"name":"家庭网盘"}`)},
		"assets/app-B1uHq0kE.js": {Data: []byte("console.log(1)")},
		"icons/icon-192.png":     {Data: []byte{0x89, 'P', 'N', 'G'}},
		"icons/.DS_Store":        {Data: []byte("junk")},
	}
}

func get(h http.Handler, path, accept string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHandler(t *testing.T) {
	h := newHandler(testFS())

	// 入口页：每次都要向服务器确认
	rec := get(h, "/", "text/html")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "家庭网盘") || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("入口页：%d %q %q", rec.Code, rec.Header(), rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("入口页的类型：%s", ct)
	}

	// 前端路由的地址（不是文件）回入口页；浏览器要的是图片就回 404
	if rec = get(h, "/files/%E7%85%A7%E7%89%87/2026", "text/html,application/xhtml+xml"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "家庭网盘") {
		t.Fatalf("前端路由地址应回入口页：%d %s", rec.Code, rec.Body.String())
	}
	if rec = get(h, "/icons/missing.png", "image/avif,image/webp,*/*"); rec.Code != 404 {
		t.Fatalf("缺失的文件应回 404：%d", rec.Code)
	}

	// 带哈希的静态资源可以永久缓存
	rec = get(h, "/assets/app-B1uHq0kE.js", "*/*")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("静态资源：%d %q", rec.Code, rec.Header())
	}

	// Service Worker：不缓存，允许管整个站点
	rec = get(h, "/sw.js", "*/*")
	if rec.Code != 200 || rec.Header().Get("Service-Worker-Allowed") != "/" ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("sw.js：%d %q", rec.Code, rec.Header())
	}

	// manifest
	rec = get(h, "/manifest.webmanifest", "*/*")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/manifest+json") || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("manifest：%d %q", rec.Code, rec.Header())
	}

	// 普通静态文件
	if rec = get(h, "/icons/icon-192.png", "*/*"); rec.Code != 200 || rec.Body.Len() != 4 {
		t.Fatalf("图标：%d %d 字节", rec.Code, rec.Body.Len())
	}
	if rec = get(h, "/icons/.DS_Store", "*/*"); rec.Code != 200 {
		t.Fatalf("点开头的文件按普通文件处理：%d", rec.Code)
	}

	// 目录和不存在的资源
	if rec = get(h, "/icons/", "text/html"); rec.Code != 200 {
		t.Fatalf("目录路径回入口页：%d", rec.Code)
	}
	if rec = get(h, "/assets/nope.js", "*/*"); rec.Code != 404 {
		t.Fatalf("不存在的资源应回 404，不能回入口页：%d", rec.Code)
	}

	// 路径穿越到不了别处
	if rec = get(h, "/../go.mod", "*/*"); rec.Code != 404 {
		t.Fatalf("路径穿越应回 404：%d", rec.Code)
	}

	// HEAD 不带正文；别的方法不支持
	r := httptest.NewRequest(http.MethodHead, "/", nil)
	r.Header.Set("Accept", "text/html")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 200 || rec.Body.Len() != 0 {
		t.Fatalf("HEAD：%d %d 字节", rec.Code, rec.Body.Len())
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if rec = httptest.NewRecorder(); rec == nil {
			t.Fatal()
		}
		r = httptest.NewRequest(m, "/", nil)
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s 应回 405，实际 %d", m, rec.Code)
		}
	}
}

func TestHandlerWithoutBuild(t *testing.T) {
	// 前端还没构建（只有占位文件）：入口页给出清楚的提示，而不是莫名其妙的 404
	h := newHandler(fstest.MapFS{".keep": {Data: []byte("x")}})
	rec := get(h, "/", "text/html")
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "build.sh") {
		t.Fatalf("没构建前端时：%d %s", rec.Code, rec.Body.String())
	}
	if rec = get(h, "/missing.png", "image/png"); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
}
