package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"nasweb/internal/auth"
	"nasweb/internal/fsx"
	"nasweb/internal/thumbs"
)

const testPassword = "e2e-password"

// env 是一套跑在临时目录上的完整接口，外加一个会自动带 Cookie 的客户端。
type env struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	root   string
	thumbs *thumbs.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return newEnvWithHash(t, hash)
}

// newEnvWithHash 建一套接口；passwordHash 留空就是不设密码。
func newEnvWithHash(t *testing.T, passwordHash string) *env {
	t.Helper()
	base := t.TempDir()
	share := filepath.Join(base, "share")
	if err := os.MkdirAll(share, 0o775); err != nil {
		t.Fatal(err)
	}
	st, err := fsx.New(share)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := auth.NewService("cat", passwordHash, filepath.Join(base, "data"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	th, err := thumbs.New(filepath.Join(base, "data", "thumbs"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st, svc, th, "test-1").Routes())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &env{t: t, srv: srv, client: &http.Client{Jar: jar}, root: share, thumbs: th}
}

type resp struct {
	status int
	body   []byte
	header http.Header
}

// query 用成对的键值拼查询串。
func query(pairs ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Add(pairs[i], pairs[i+1])
	}
	return v.Encode()
}

func esc(s string) string { return url.QueryEscape(s) }

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (e *env) do(method, path string, body []byte, header map[string]string) resp {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, r)
	if err != nil {
		e.t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp{status: res.StatusCode, body: data, header: res.Header}
}

// json 发请求并把 JSON 响应解成 map。
func (e *env) json(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var data []byte
	switch b := body.(type) {
	case []byte: // 二进制内容原样发送，不能当 JSON 编码
		data = b
	case nil:
	default:
		data = mustJSON(e.t, body)
	}
	r := e.do(method, path, data, nil)
	m := map[string]any{}
	if len(r.body) > 0 {
		if err := json.Unmarshal(r.body, &m); err != nil {
			e.t.Fatalf("%s %s：响应不是 JSON（%d）：%s", method, path, r.status, r.body)
		}
	}
	return r.status, m
}

func entriesOf(m map[string]any) []map[string]any {
	raw, _ := m["entries"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, x := range raw {
		out = append(out, x.(map[string]any))
	}
	return out
}

func pathsOf(entries []map[string]any) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i], _ = e["path"].(string)
	}
	return out
}

func (e *env) wantStatus(r resp, want int, what string) {
	e.t.Helper()
	if r.status != want {
		e.t.Fatalf("%s：应回 %d，实际 %d：%s", what, want, r.status, r.body)
	}
}

func TestAPIFlow(t *testing.T) {
	e := newEnv(t)

	// 健康检查不用登录
	r := e.do("GET", "/api/health", nil, nil)
	e.wantStatus(r, 200, "健康检查")
	if !strings.Contains(string(r.body), `"ok":true`) {
		t.Fatalf("健康检查的正文不对：%s", r.body)
	}

	// 没登录：受保护的接口一律 401
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/me"}, {"GET", "/api/fs/list?path="}, {"GET", "/api/fs/usage"},
		{"GET", "/api/raw?path=x"}, {"GET", "/api/fs/search?q=x"}, {"POST", "/api/fs/delete"},
		{"PUT", "/api/upload?path=&name=x&done=1"},
	} {
		e.wantStatus(e.do(c.method, c.path, nil, nil), 401, "没登录访问 "+c.path)
	}

	// 登录
	e.wantStatus(e.do("POST", "/api/login", []byte(`{"password":"wrong-password"}`), nil), 401, "错误的密码")
	e.wantStatus(e.do("POST", "/api/login", []byte(`not json`), nil), 400, "请求体不是 JSON")
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")

	status, m := e.json("GET", "/api/me", nil)
	if status != 200 || m["user"] != "cat" || m["https"] != false || m["version"] != "test-1" {
		t.Fatalf("/api/me 不对：%d %v", status, m)
	}

	// 空的根目录
	if status, m = e.json("GET", "/api/fs/list?path=", nil); status != 200 || len(entriesOf(m)) != 0 {
		t.Fatalf("空的根目录：%d %v", status, m)
	}
	if status, _ = e.json("GET", "/api/fs/usage", nil); status != 200 {
		t.Fatalf("空间使用情况应回 200，实际 %d", status)
	}

	// 新建文件夹（可以一次建多级）
	status, m = e.json("POST", "/api/fs/mkdir", map[string]string{"path": "", "name": "照片/2026"})
	if status != 200 || m["path"] != "照片/2026" || m["type"] != "dir" {
		t.Fatalf("新建文件夹：%d %v", status, m)
	}
	e.wantStatus(e.do("POST", "/api/fs/mkdir", mustJSON(t, map[string]string{"path": "", "name": "照片"}), nil), 409, "重复新建")
	e.wantStatus(e.do("POST", "/api/fs/mkdir", mustJSON(t, map[string]string{"path": "", "name": "../x"}), nil), 400, "名字带 ..")
	e.wantStatus(e.do("POST", "/api/fs/mkdir", mustJSON(t, map[string]string{"path": "nope", "name": "x"}), nil), 404, "在不存在的文件夹里新建")

	// 分片上传：先传 10 个字节，再从第 10 个字节续传
	chunk := func(data string, offset string, done bool) resp {
		return e.do("PUT", "/api/upload?"+query("path", "照片/2026", "name", "a.bin", "uid", "u1", "offset", offset, "done", map[bool]string{true: "1", false: "0"}[done]), []byte(data), nil)
	}
	r = chunk("0123456789", "0", false)
	e.wantStatus(r, 200, "第一片")
	if status, m = e.json("GET", "/api/upload/status?"+query("path", "照片/2026", "name", "a.bin", "uid", "u1"), nil); status != 200 || m["partSize"] != float64(10) {
		t.Fatalf("查询上传进度：%d %v", status, m)
	}
	e.wantStatus(chunk("x", "5", false), 409, "续传的位置对不上")
	status, m = e.json("PUT", "/api/upload?"+query("path", "照片/2026", "name", "a.bin", "uid", "u1", "offset", "10", "done", "1"), []byte("abcdefghij"))
	if status != 200 || m["size"] != float64(20) || m["path"] != "照片/2026/a.bin" {
		t.Fatalf("续传完成：%d %v", status, m)
	}
	r = e.do("GET", "/api/raw?path="+esc("照片/2026/a.bin"), nil, nil)
	e.wantStatus(r, 200, "读回续传的文件")
	if string(r.body) != "0123456789abcdefghij" {
		t.Fatalf("续传后的内容不对：%q", r.body)
	}

	// 同名不覆盖，自动改名；overwrite=1 才覆盖
	status, m = e.json("PUT", "/api/upload?"+query("path", "照片/2026", "name", "a.bin", "done", "1"), []byte("x"))
	if status != 200 || m["path"] != "照片/2026/a (1).bin" {
		t.Fatalf("同名应自动改名：%d %v", status, m)
	}
	status, m = e.json("PUT", "/api/upload?"+query("path", "照片/2026", "name", "a (1).bin", "done", "1", "overwrite", "1"), []byte("yy"))
	if status != 200 || m["path"] != "照片/2026/a (1).bin" || m["size"] != float64(2) {
		t.Fatalf("覆盖：%d %v", status, m)
	}
	// 上传到一半的临时文件不会出现在列表里
	e.json("PUT", "/api/upload?"+query("path", "照片/2026", "name", "half.bin", "uid", "u9", "done", "0"), []byte("hal"))
	if _, m = e.json("GET", "/api/fs/list?"+query("path", "照片/2026"), nil); len(entriesOf(m)) != 2 {
		t.Fatalf("临时文件不该出现在列表里：%v", m)
	}

	// 整个文件夹上传（名字带子路径），并保留原来的修改时间
	r = e.do("PUT", "/api/upload?"+query("path", "", "name", "手机相册/2026/pic.txt", "done", "1"), []byte("p"), map[string]string{"X-Mtime": "1700000000000"})
	e.wantStatus(r, 200, "带修改时间的上传")
	_, m = e.json("GET", "/api/fs/meta?"+query("path", "手机相册/2026/pic.txt"), nil)
	if mt, err := time.Parse(time.RFC3339Nano, m["mtime"].(string)); err != nil || mt.Sub(time.UnixMilli(1700000000000)).Abs() > time.Second {
		t.Fatalf("应保留上传时给的修改时间：%v", m["mtime"])
	}

	// 列目录：文件夹排在前面
	_, m = e.json("GET", "/api/fs/list?"+query("path", "", "sort", "name", "order", "asc"), nil)
	if got := pathsOf(entriesOf(m)); !reflect.DeepEqual(got, []string{"手机相册", "照片"}) {
		t.Fatalf("根目录列表：%v", got)
	}

	// 分段读取
	r = e.do("GET", "/api/raw?path="+esc("照片/2026/a.bin"), nil, map[string]string{"Range": "bytes=0-9"})
	e.wantStatus(r, 206, "Range 请求")
	if len(r.body) != 10 || r.header.Get("Content-Range") != "bytes 0-9/20" {
		t.Fatalf("Range 响应不对：%d 字节，Content-Range %q", len(r.body), r.header.Get("Content-Range"))
	}
	r = e.do("GET", "/api/raw?path="+esc("照片/2026/a.bin")+"&download=1", nil, nil)
	e.wantStatus(r, 200, "下载")
	if cd := r.header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''a.bin") {
		t.Fatalf("下载应带 attachment 的文件名：%q", cd)
	}
	e.wantStatus(e.do("GET", "/api/raw?path="+esc("手机相册"), nil, nil), 400, "读一个文件夹")
	e.wantStatus(e.do("GET", "/api/raw?path="+esc("nope.txt"), nil, nil), 404, "读不存在的文件")

	// 能在页面里跑代码的文件，即使不带 download=1 也只让下载
	e.wantStatus(e.do("PUT", "/api/upload?"+query("path", "", "name", "page.html", "done", "1"), []byte("<script>alert(1)</script>"), nil), 200, "上传网页")
	r = e.do("GET", "/api/raw?path=page.html", nil, nil)
	if !strings.HasPrefix(r.header.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("网页文件不该被浏览器直接显示：%q", r.header.Get("Content-Disposition"))
	}

	// 改名
	status, m = e.json("POST", "/api/fs/rename", map[string]string{"path": "手机相册/2026/pic.txt", "name": "note.txt"})
	if status != 200 || m["path"] != "手机相册/2026/note.txt" {
		t.Fatalf("改名：%d %v", status, m)
	}
	e.wantStatus(e.do("POST", "/api/fs/rename", mustJSON(t, map[string]string{"path": "手机相册", "name": "照片"}), nil), 409, "改成已存在的名字")
	e.wantStatus(e.do("POST", "/api/fs/rename", mustJSON(t, map[string]string{"path": "手机相册", "name": "a/b"}), nil), 400, "名字里带斜杠")

	// 移动、复制
	e.wantStatus(e.do("POST", "/api/fs/move", mustJSON(t, map[string]any{"paths": []string{"手机相册/2026/note.txt"}, "dest": "照片/2026"}), nil), 204, "移动文件")
	e.wantStatus(e.do("GET", "/api/fs/meta?"+query("path", "手机相册/2026/note.txt"), nil, nil), 404, "移动后旧位置应没有")
	e.wantStatus(e.do("POST", "/api/fs/move", mustJSON(t, map[string]any{"paths": []string{"照片"}, "dest": "照片/2026"}), nil), 409, "把文件夹移到自己里面")
	e.wantStatus(e.do("POST", "/api/fs/move", mustJSON(t, map[string]any{"paths": []string{}, "dest": ""}), nil), 400, "没有选中任何条目")
	e.wantStatus(e.do("POST", "/api/fs/copy", mustJSON(t, map[string]any{"paths": []string{"照片/2026/note.txt"}, "dest": ""}), nil), 204, "复制到根目录")
	e.wantStatus(e.do("GET", "/api/fs/meta?"+query("path", "note.txt"), nil, nil), 200, "复制出来的文件应存在")
	e.wantStatus(e.do("GET", "/api/fs/meta?"+query("path", "照片/2026/note.txt"), nil, nil), 200, "复制不该删掉原来的")

	// 搜索
	_, m = e.json("GET", "/api/fs/search?"+query("q", "NOTE", "limit", "50"), nil)
	if got := pathsOf(entriesOf(m)); !reflect.DeepEqual(got, []string{"note.txt", "照片/2026/note.txt"}) {
		t.Fatalf("搜索应不分大小写并包含子目录：%v", got)
	}
	if m["complete"] != true {
		t.Fatalf("搜完了应报告 complete：%v", m["complete"])
	}
	// 到了条数上限就不再搜：告诉前端结果可能不全
	_, m = e.json("GET", "/api/fs/search?"+query("q", "NOTE", "limit", "1"), nil)
	if m["complete"] != false || len(entriesOf(m)) != 1 {
		t.Fatalf("limit=1 时应只返回 1 条并说明没搜完：%v", m)
	}
	e.wantStatus(e.do("GET", "/api/fs/search?q=%20%20", nil, nil), 400, "关键字是空白")

	// 缩略图用的图片
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 4), uint8(y * 8), 200, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	e.wantStatus(e.do("PUT", "/api/upload?"+query("path", "照片/2026", "name", "pic.png", "done", "1"), pngBuf.Bytes(), nil), 200, "上传图片")
	e.wantStatus(e.do("PUT", "/api/upload?"+query("path", "", "name", "bin.dat", "done", "1"), []byte{0, 1, 0, 2, 0}, nil), 200, "上传二进制文件")

	// 打包下载
	zipNames := func(data []byte) []string {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("压缩包读不出来：%v", err)
		}
		names := []string{}
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		return names
	}
	r = e.do("GET", "/api/zip?"+query("paths[]", "照片/2026"), nil, nil)
	e.wantStatus(r, 200, "打包一个文件夹")
	if ct := r.header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("打包的 Content-Type 应是 application/zip，实际 %q", ct)
	}
	if !strings.HasPrefix(r.header.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("打包应作为附件下载：%q", r.header.Get("Content-Disposition"))
	}
	if got := zipNames(r.body); !reflect.DeepEqual(got, []string{"2026/a (1).bin", "2026/a.bin", "2026/note.txt", "2026/pic.png"}) {
		t.Fatalf("压缩包里的文件：%v", got)
	}
	r = e.do("GET", "/api/zip?"+query("paths[]", "note.txt", "paths[]", "page.html"), nil, nil)
	if got := zipNames(r.body); !reflect.DeepEqual(got, []string{"note.txt", "page.html"}) {
		t.Fatalf("打包多个文件：%v", got)
	}
	// 压缩包名里的中文也要编码
	if r = e.do("GET", "/api/zip?"+query("paths[]", "手机相册"), nil, nil); !strings.Contains(r.header.Get("Content-Disposition"), "%E6%89%8B%E6%9C%BA%E7%9B%B8%E5%86%8C.zip") {
		t.Fatalf("压缩包名里的中文应编码：%q", r.header.Get("Content-Disposition"))
	}
	e.wantStatus(e.do("GET", "/api/zip?"+query("paths[]", "nope"), nil, nil), 404, "打包不存在的路径")
	e.wantStatus(e.do("GET", "/api/zip", nil, nil), 400, "打包时没有选中任何条目")

	// 缩略图
	r = e.do("GET", "/api/thumb?"+query("path", "照片/2026/pic.png", "size", "256"), nil, nil)
	e.wantStatus(r, 200, "缩略图")
	if r.header.Get("Content-Type") != "image/jpeg" || !bytes.HasPrefix(r.body, []byte{0xFF, 0xD8, 0xFF}) {
		t.Fatalf("缩略图应是 JPEG：%q % x", r.header.Get("Content-Type"), r.body[:3])
	}
	if !strings.Contains(r.header.Get("Cache-Control"), "immutable") {
		t.Fatalf("缩略图应可长期缓存：%q", r.header.Get("Cache-Control"))
	}
	e.wantStatus(e.do("GET", "/api/thumb?"+query("path", "note.txt"), nil, nil), 415, "文本文件没有缩略图")
	e.wantStatus(e.do("GET", "/api/thumb?"+query("path", "照片"), nil, nil), 400, "文件夹没有缩略图")

	// 文本预览
	_, m = e.json("GET", "/api/text?"+query("path", "note.txt"), nil)
	if m["text"] != "p" || m["truncated"] != false {
		t.Fatalf("文本预览：%v", m)
	}
	e.wantStatus(e.do("GET", "/api/text?"+query("path", "bin.dat"), nil, nil), 415, "二进制文件不能当文本预览")

	// 删除：没有回收站，直接删掉，回 204
	e.wantStatus(e.do("POST", "/api/fs/delete", mustJSON(t, map[string]any{"paths": []string{"note.txt", "page.html"}}), nil), 204, "删除")
	e.wantStatus(e.do("GET", "/api/fs/meta?"+query("path", "note.txt"), nil, nil), 404, "删除后文件应该没有了")
	if _, err := os.Stat(filepath.Join(e.root, "note.txt")); err == nil {
		t.Fatal("删除后共享目录里不应该还有这个文件")
	}
	e.wantStatus(e.do("POST", "/api/fs/delete", mustJSON(t, map[string]any{"paths": []string{".."}}), nil), 400, "删除带 .. 的路径")
	e.wantStatus(e.do("POST", "/api/fs/delete", mustJSON(t, map[string]any{"paths": []string{""}}), nil), 400, "删除共享目录本身")
	e.wantStatus(e.do("POST", "/api/fs/delete", mustJSON(t, map[string]any{"paths": []string{}}), nil), 400, "没有选中任何条目")

	// 越界的路径一律拒绝，不返回任何文件内容
	for _, p := range []string{"../../etc", "/etc/passwd", "..", "a/../..", "../", "照片/../../etc/passwd"} {
		for _, path := range []string{"/api/raw?path=" + esc(p), "/api/fs/list?path=" + esc(p), "/api/fs/meta?path=" + esc(p), "/api/thumb?path=" + esc(p)} {
			if r = e.do("GET", path, nil, nil); r.status != 400 {
				t.Errorf("越界路径 %q 访问 %s 应回 400，实际 %d", p, path, r.status)
			} else if strings.Contains(string(r.body), "root:") {
				t.Errorf("越界路径 %q 竟然返回了文件内容", p)
			}
		}
	}
	e.wantStatus(e.do("GET", "/api/raw?path=..%2F..%2Fetc%2Fpasswd", nil, nil), 400, "编码过的越界路径")
	e.wantStatus(e.do("GET", "/api/fs/nope", nil, nil), 404, "不存在的接口")
	e.wantStatus(e.do("DELETE", "/api/fs/list?path=", nil, nil), 405, "方法不对")

	// 登出以后又要重新登录
	e.wantStatus(e.do("POST", "/api/logout", nil, nil), 204, "登出")
	e.wantStatus(e.do("GET", "/api/fs/list?path=", nil, nil), 401, "登出后")
}

func TestLoginIsLimitedAfterFailures(t *testing.T) {
	e := newEnv(t)
	e.client.Jar = nil // 每次都不带 Cookie
	wrong := []byte(`{"password":"wrong-password"}`)
	right := mustJSON(t, map[string]string{"password": testPassword})

	// 前 4 次失败不被拦
	for i := 0; i < 4; i++ {
		start := time.Now()
		e.wantStatus(e.do("POST", "/api/login", wrong, nil), 401, "错密码")
		if time.Since(start) > 500*time.Millisecond {
			t.Fatalf("第 %d 次失败后还不该被限速", i+1)
		}
	}
	// 第 5 次失败后被拦 1 秒：这期间就算密码对了也先不放行
	e.wantStatus(e.do("POST", "/api/login", wrong, nil), 401, "第 5 次错密码")
	r := e.do("POST", "/api/login", right, nil)
	e.wantStatus(r, http.StatusTooManyRequests, "刚被拦下就重试")
	if r.header.Get("Retry-After") == "" {
		t.Fatal("被拦时应告诉客户端过多久再试")
	}
	time.Sleep(1200 * time.Millisecond)
	e.wantStatus(e.do("POST", "/api/login", right, nil), 204, "等够了再用正确的密码")
}

// TestAPINoPassword 不设密码：接口不登录就能用，/api/me 告诉前端没有密码，登录接口照样成功。
func TestAPINoPassword(t *testing.T) {
	e := newEnvWithHash(t, "")
	e.client.Jar = nil // 完全不带 Cookie

	// 设了密码的那套环境里，不登录是 401；登录后 /api/me 报告设了密码
	withPassword := newEnv(t)
	jar := withPassword.client.Jar
	withPassword.client.Jar = nil
	withPassword.wantStatus(withPassword.do("GET", "/api/fs/list?path=", nil, nil), 401, "设了密码时不登录应回 401")
	withPassword.client.Jar = jar
	withPassword.wantStatus(withPassword.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "设了密码时登录")
	_, me := withPassword.json("GET", "/api/me", nil)
	if me["password"] != true {
		t.Fatalf("设了密码时 /api/me 的 password 应为 true：%v", me)
	}

	for _, path := range []string{"/api/fs/list?path=", "/api/fs/search?q=x", "/api/me", "/api/fs/usage"} {
		e.wantStatus(e.do("GET", path, nil, nil), 200, "不设密码时不登录也能访问 "+path)
	}
	_, me = e.json("GET", "/api/me", nil)
	if me["password"] != false {
		t.Fatalf("不设密码时 /api/me 的 password 应为 false：%v", me)
	}
	// 登录接口不挑密码；文件操作也照常
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": ""}), nil), 204, "不设密码时登录照样成功")
	e.wantStatus(e.do("POST", "/api/fs/mkdir", mustJSON(t, map[string]string{"path": "", "name": "no-pass"}), nil), 200, "不设密码时新建文件夹")
	if _, err := os.Stat(filepath.Join(e.root, "no-pass")); err != nil {
		t.Fatalf("文件夹应建在共享目录里：%v", err)
	}
}

// TestAPIRemovedEndpoints “最近”和“回收站”出于隐私去掉了。接口也不能留着：不设密码时谁都能直接访问地址。
// 这几个地址一律 404，正文里不带任何文件名；设了密码、登录以后也一样没有。
func TestAPIRemovedEndpoints(t *testing.T) {
	e := newEnvWithHash(t, "")
	e.client.Jar = nil
	upload := func(name, content string) {
		e.t.Helper()
		status, m := e.json("PUT", "/api/upload?"+query("path", "", "name", name, "done", "1"), []byte(content))
		if status != 200 {
			e.t.Fatalf("上传 %s：%d %v", name, status, m)
		}
	}
	upload("secret-plan.txt", "top secret")

	for _, c := range []struct{ method, path string }{
		{"GET", "/api/fs/recent"}, {"GET", "/api/fs/recent?limit=5"},
		{"GET", "/api/trash/list"}, {"POST", "/api/trash/restore"}, {"POST", "/api/trash/delete"}, {"POST", "/api/trash/empty"},
	} {
		r := e.do(c.method, c.path, nil, nil)
		e.wantStatus(r, 404, "去掉的接口 "+c.path)
		if bytes.Contains(r.body, []byte("secret-plan")) {
			e.t.Errorf("%s 竟然返回了文件名：%s", c.path, r.body)
		}
	}

	withPassword := newEnv(t)
	withPassword.wantStatus(withPassword.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")
	for _, path := range []string{"/api/fs/recent", "/api/trash/list"} {
		withPassword.wantStatus(withPassword.do("GET", path, nil, nil), 404, "登录以后访问 "+path)
	}
}

// TestAPISystemFoldersHidden NTFS 格式的移动硬盘（Windows 格式）的根目录就是共享目录，上面有 Windows 留下的系统文件夹；
// 以前回收站留下的 .trash 没清掉的话也还在。列表和搜索都不带上它们。
func TestAPISystemFoldersHidden(t *testing.T) {
	e := newEnvWithHash(t, "")
	e.client.Jar = nil
	for name, content := range map[string]string{
		"$RECYCLE.BIN/old.txt":            "junk",
		"System Volume Information/x.txt": "junk",
		".trash/1-abcd0000/item/gone.txt": "deleted long ago",
		"keep.txt":                        "keep",
	} {
		path := filepath.Join(e.root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o775); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o664); err != nil {
			t.Fatal(err)
		}
	}

	_, m := e.json("GET", "/api/fs/list?path=", nil)
	if got := pathsOf(entriesOf(m)); !reflect.DeepEqual(got, []string{"keep.txt"}) {
		t.Fatalf("根目录列表里不应该有系统文件夹：%v", got)
	}
	if _, m = e.json("GET", "/api/fs/search?"+query("q", "txt"), nil); !reflect.DeepEqual(pathsOf(entriesOf(m)), []string{"keep.txt"}) {
		t.Fatalf("搜索结果里不应该有系统文件夹里的文件：%v", m)
	}
}

func TestDispositionAndTypes(t *testing.T) {
	// 备用的 ASCII 文件名里去掉了中文，只剩 "(1).jpg"
	if got := disposition("照片 (1).jpg", true); !strings.Contains(got, `attachment; filename="(1).jpg"`) {
		t.Fatalf("Content-Disposition 不对：%s", got)
	}
	if got := disposition("照片.jpg", false); !strings.Contains(got, "filename*=UTF-8''%E7%85%A7%E7%89%87.jpg") {
		t.Fatalf("中文文件名应百分号编码：%s", got)
	}
	if got := disposition("a\"b%.txt", true); strings.Contains(got, `"a"b`) || strings.Contains(got, `%.`) {
		t.Fatalf("备用文件名应去掉引号和百分号：%s", got)
	}
	if got := disposition("   ", true); !strings.Contains(got, `filename=download`) {
		t.Fatalf("只剩空白时应回退成 download：%s", got)
	}
	for ext, want := range map[string]string{
		".txt": "text/plain", ".html": "text/html", ".json": "application/json",
		".webmanifest": "text/manifest+json", ".md": "text/markdown", ".zzz": "application/octet-stream", "": "application/octet-stream",
	} {
		if got := contentTypeFor("file" + ext); !strings.HasPrefix(got, want) {
			t.Errorf("%s 的类型应是 %s…，实际 %s", ext, want, got)
		}
	}
	if got := contentTypeFor("x.txt"); !strings.Contains(got, "charset=utf-8") {
		t.Errorf("文本类型应带字符集：%s", got)
	}
	for _, name := range []string{"a.html", "a.svg", "a.js", "a.xhtml", "a.XML"} {
		if !activeContent(contentTypeFor(name), name) {
			t.Errorf("%s 应只让下载", name)
		}
	}
	for _, name := range []string{"a.png", "a.mp4", "a.pdf", "a.txt", "a.css"} {
		if activeContent(contentTypeFor(name), name) {
			t.Errorf("%s 可以直接显示", name)
		}
	}
	if zipMethod("a.mp4") != zip.Store || zipMethod("a.txt") != zip.Deflate {
		t.Fatal("压缩方式的选择不对")
	}
	if got := zipName("照片", 1); got != "照片.zip" {
		t.Fatalf("%s", got)
	}
	if got := zipName("a.txt", 3); got != "家庭网盘-3项.zip" {
		t.Fatalf("%s", got)
	}
}

func TestAPICreateAndSaveText(t *testing.T) {
	e := newEnv(t)
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")

	// 没登录时这两个接口也要登录：换一个不带 Cookie 的客户端
	anon := &http.Client{}
	for _, c := range []struct{ method, path string }{{"POST", "/api/fs/create"}, {"PUT", "/api/text"}} {
		req, _ := http.NewRequest(c.method, e.srv.URL+c.path, strings.NewReader(`{}`))
		res, err := anon.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("没登录访问 %s 应回 401，实际 %d", c.path, res.StatusCode)
		}
	}

	// 新建文件
	status, m := e.json("POST", "/api/fs/create", map[string]string{"path": "", "name": "笔记.txt"})
	if status != 200 || m["name"] != "笔记.txt" || m["type"] != "file" || m["size"] != float64(0) || m["path"] != "笔记.txt" {
		t.Fatalf("新建文件：%d %v", status, m)
	}
	e.wantStatus(e.do("POST", "/api/fs/create", mustJSON(t, map[string]string{"path": "", "name": "笔记.txt"}), nil), 409, "同名文件已经存在")
	e.wantStatus(e.do("POST", "/api/fs/create", mustJSON(t, map[string]string{"path": "", "name": "a/b.txt"}), nil), 400, "名字里带路径")
	e.wantStatus(e.do("POST", "/api/fs/create", mustJSON(t, map[string]string{"path": "不存在的文件夹", "name": "x.txt"}), nil), 404, "在不存在的文件夹里新建")

	// 保存文本：返回新的条目（带新的修改时间）
	status, m = e.json("PUT", "/api/text", map[string]string{"path": "笔记.txt", "text": "你好\n"})
	if status != 200 || m["name"] != "笔记.txt" || m["type"] != "file" || m["size"] != float64(len("你好\n")) {
		t.Fatalf("保存文本：%d %v", status, m)
	}
	mtime1, _ := m["mtime"].(string)
	if _, err := time.Parse(time.RFC3339, mtime1); err != nil {
		t.Fatalf("保存后返回的修改时间不是 RFC3339：%q", mtime1)
	}
	if status, m = e.json("GET", "/api/text?path="+esc("笔记.txt"), nil); status != 200 || m["text"] != "你好\n" {
		t.Fatalf("保存后再读出来不对：%d %v", status, m)
	}

	// 带着正确的修改时间保存：成功
	status, m = e.json("PUT", "/api/text", map[string]string{"path": "笔记.txt", "text": "第二版\n", "mtime": mtime1})
	if status != 200 {
		t.Fatalf("带着正确的修改时间保存：%d %v", status, m)
	}
	// 带着旧的修改时间保存：从开始编辑到现在文件被改过了，409，内容不变
	e.wantStatus(e.do("PUT", "/api/text", mustJSON(t, map[string]string{"path": "笔记.txt", "text": "要盖掉的\n", "mtime": mtime1}), nil), 409, "带着旧的修改时间保存")
	if status, m = e.json("GET", "/api/text?path="+esc("笔记.txt"), nil); status != 200 || m["text"] != "第二版\n" {
		t.Fatalf("冲突时内容被改了：%d %v", status, m)
	}
	e.wantStatus(e.do("PUT", "/api/text", mustJSON(t, map[string]string{"path": "笔记.txt", "text": "x", "mtime": "昨天"}), nil), 400, "mtime 不合法")
	e.wantStatus(e.do("PUT", "/api/text", []byte(`不是 json`), nil), 400, "请求体不是 JSON")
}

func TestAPISaveTextRefuses(t *testing.T) {
	e := newEnv(t)
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")
	e.wantStatus(e.do("POST", "/api/fs/mkdir", mustJSON(t, map[string]string{"path": "", "name": "文件夹"}), nil), 200, "新建文件夹")
	// 开头带空字节的“图片”（PNG 的文件头就是这样）
	e.wantStatus(e.do("PUT", "/api/upload?path=&name="+esc("图片.png")+"&done=1", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00"), nil), 200, "上传图片")
	e.wantStatus(e.do("POST", "/api/fs/create", mustJSON(t, map[string]string{"path": "", "name": "笔记.txt"}), nil), 200, "新建文件")

	for _, c := range []struct {
		what, path, text string
		want             int
	}{
		{"越界的路径", "../x.txt", "x", 400},
		{"文件夹", "文件夹", "x", 400},
		{"不是文本文件", "图片.png", "x", 415},
		{"内容超过 256KB", "笔记.txt", strings.Repeat("a", 256<<10+1), 413},
	} {
		r := e.do("PUT", "/api/text", mustJSON(t, map[string]string{"path": c.path, "text": c.text}), nil)
		if r.status != c.want {
			t.Errorf("%s：应回 %d，实际 %d：%s", c.what, c.want, r.status, r.body)
		}
	}
	e.wantStatus(e.do("PUT", "/api/text", mustJSON(t, map[string]string{"path": "笔记.txt", "text": strings.Repeat("a", 2<<20)}), nil), 413, "整个请求体超过 2MB")
	e.wantStatus(e.do("POST", "/api/fs/create", mustJSON(t, map[string]string{"path": "", "name": "a/b.txt"}), nil), 400, "名字里带路径")

	// 这些被拒绝的请求没有改动已有的文件（新建的那个还是空的）
	if status, m := e.json("GET", "/api/text?path="+esc("笔记.txt"), nil); status != 200 || m["text"] != "" {
		t.Fatalf("被拒绝的保存改动了文件：%d %v", status, m)
	}
	// 也没有在硬盘上多出任何文件（连界面上看不到的临时文件也没有）
	dirents, err := os.ReadDir(e.root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range dirents {
		names = append(names, d.Name())
	}
	if strings.Join(names, "|") != "图片.png|文件夹|笔记.txt" {
		t.Fatalf("硬盘上多出了文件：%v", names)
	}
}

// movHeader 拼一个只有“目录”的 MOV 文件头：一条画面的轨道（编码标记是 codec，4 个字符），后面一条声音的轨道。
// 没有画面数据，但和真文件一样能认出编码。
func movHeader(codec string) []byte {
	be := func(n uint32) []byte { return []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)} }
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	box := func(typ string, body ...[]byte) []byte {
		content := join(body...)
		return join(be(uint32(8+len(content))), []byte(typ), content)
	}
	pad := func(n int) []byte { return make([]byte, n) }
	track := func(handler, fourcc string) []byte {
		return box("trak", box("mdia", box("hdlr", pad(8), []byte(handler), pad(12)), box("minf", box("stbl", box("stsd", be(0), be(1), box(fourcc, pad(78)))))))
	}
	return join(box("ftyp", []byte("qt  "), pad(12)), box("mdat", pad(64)), box("moov", track("vide", codec), track("soun", "mp4a")))
}

// videoinfo 在视频放不了时告诉人是 H.265 还是 H.264。不是 MP4 家族的、认不出来的，不报错，两项都是空串。
func TestAPIVideoInfo(t *testing.T) {
	e := newEnv(t)
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 8, 6))); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"IMG_0001.MOV": movHeader("hvc1"),
		"clip.mp4":     movHeader("avc1"),
		"movie.mkv":    {0x1A, 0x45, 0xDF, 0xA3, 0, 0, 0, 0, 1, 2, 3},
		"broken.mp4":   movHeader("hvc1")[:30],
		"pic.png":      pngBuf.Bytes(),
	} {
		if err := os.WriteFile(filepath.Join(e.root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string][2]string{
		"IMG_0001.MOV": {"hvc1", "H.265"},
		"clip.mp4":     {"avc1", "H.264"},
		"movie.mkv":    {"", ""},
		"broken.mp4":   {"", ""},
		"pic.png":      {"", ""},
	} {
		status, m := e.json("GET", "/api/fs/videoinfo?"+query("path", path), nil)
		if status != 200 || m["codec"] != want[0] || m["name"] != want[1] {
			t.Errorf("videoinfo %s：应回 %v，实际 %d %v", path, want, status, m)
		}
	}
	e.wantStatus(e.do("GET", "/api/fs/videoinfo?"+query("path", "../x"), nil, nil), 400, "越界的路径")
	if err := os.Mkdir(filepath.Join(e.root, "照片"), 0o775); err != nil {
		t.Fatal(err)
	}
	e.wantStatus(e.do("GET", "/api/fs/videoinfo?"+query("path", "照片"), nil, nil), 400, "文件夹")
	e.wantStatus(e.do("GET", "/api/fs/videoinfo?"+query("path", "nope.mov"), nil, nil), 404, "不存在的文件")

	// 没有登录时也要登录
	res, err := http.Get(e.srv.URL + "/api/fs/videoinfo?path=clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("没登录访问 videoinfo 应回 401，实际 %d", res.StatusCode)
	}
}

// HEIC 这类浏览器不认的图片：板子上没有转换工具时回 503，写明怎么装（电脑上没有这个工具，正好这样测）；
// 内容根本不是 HEIF 的（只是扩展名叫 .heic，或者文件坏了）回 415。两种情况都不在缓存里留东西。
func TestAPIThumbHeic(t *testing.T) {
	e := newEnv(t)
	e.thumbs.SetConverter("this-heif-convert-does-not-exist")
	e.wantStatus(e.do("POST", "/api/login", mustJSON(t, map[string]string{"password": testPassword}), nil), 204, "登录")
	for name, data := range map[string][]byte{
		"IMG_0001.HEIC": append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), []byte("fake heic")...),
		"broken.heic":   []byte("this is not a heif file"),
	} {
		if err := os.WriteFile(filepath.Join(e.root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	r := e.do("GET", "/api/thumb?"+query("path", "IMG_0001.HEIC"), nil, nil)
	e.wantStatus(r, 503, "没有转换工具")
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatal(err)
	}
	if msg, _ := m["message"].(string); m["error"] != "no_converter" || !strings.Contains(msg, "libheif-examples") {
		t.Fatalf("503 应写明怎么装：%s", r.body)
	}
	if strings.Contains(r.header.Get("Cache-Control"), "immutable") {
		t.Fatalf("失败不该被长期缓存：%q", r.header.Get("Cache-Control"))
	}
	e.wantStatus(e.do("GET", "/api/thumb?"+query("path", "broken.heic"), nil, nil), 415, "坏的 HEIC")

	if des, err := os.ReadDir(e.thumbs.Dir()); err != nil || len(des) != 0 {
		t.Fatalf("缓存目录里不该留下东西：%v %v", des, err)
	}
}
