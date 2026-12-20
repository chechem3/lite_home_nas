package auth

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("s3cret 密码")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("哈希格式不对：%s", hash)
	}
	if ok, err := VerifyPassword(hash, "s3cret 密码"); err != nil || !ok {
		t.Fatalf("正确的密码应通过：%v %v", ok, err)
	}
	if ok, err := VerifyPassword(hash, "wrong"); err != nil || ok {
		t.Fatalf("错误的密码不应通过：%v %v", ok, err)
	}
	if _, err := VerifyPassword("garbage", "x"); err == nil {
		t.Fatal("哈希格式不对时应报错")
	}
	again, _ := HashPassword("s3cret 密码")
	if again == hash {
		t.Fatal("同一个密码两次算出的哈希应不同（盐是随机的）")
	}
}

func TestSessionStore(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sessions.json")
	s, err := newSessionStore(file)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.create("cat", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if rec := s.lookup(token); rec == nil || rec.User != "cat" {
		t.Fatalf("刚建的会话应能查到：%+v", rec)
	}
	if s.lookup("") != nil || s.lookup("bogus") != nil {
		t.Fatal("空的或不存在的令牌不应查到会话")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), token) {
		t.Fatal("磁盘上不该出现明文的令牌")
	}

	// 服务重启后（重新加载）会话还在
	s2, err := newSessionStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if s2.lookup(token) == nil {
		t.Fatal("重新加载后会话应还在")
	}

	// 过期以后查不到，也不会再被存回去
	s2.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if s2.lookup(token) != nil {
		t.Fatal("过期的会话不应查到")
	}
	s3, err := newSessionStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if s3.lookup(token) != nil {
		t.Fatal("过期的会话不应被写回磁盘")
	}

	// 登出以后查不到
	token2, err := s3.create("cat", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s3.remove(token2)
	if s3.lookup(token2) != nil {
		t.Fatal("删除后的会话不应查到")
	}
}

func TestLoginFlow(t *testing.T) {
	hash, err := HashPassword("right-password")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService("cat", hash, t.TempDir(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	protected := svc.RequireSession("/api/health", "/api/login")(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	get := func(cookie *http.Cookie, path string) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, r)
		return rec.Code
	}

	if code := get(nil, "/api/fs/list?path="); code != http.StatusUnauthorized {
		t.Fatalf("没登录应回 401，实际 %d", code)
	}
	if code := get(nil, "/api/health"); code != http.StatusOK {
		t.Fatalf("健康检查不用登录，实际 %d", code)
	}

	login := func(password string, tlsOn bool) (*httptest.ResponseRecorder, error) {
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		r.RemoteAddr = "192.168.31.9:5000"
		if tlsOn {
			r.TLS = &tls.ConnectionState{}
		}
		rec := httptest.NewRecorder()
		err := svc.Login(rec, r, password)
		return rec, err
	}

	rec, err := login("wrong-password", false)
	if err == nil {
		t.Fatal("错误的密码应报错")
	}
	var authErr *Error
	if !errorsAs(err, &authErr) || authErr.Status != http.StatusUnauthorized {
		t.Fatalf("错误的密码应回 401：%v", err)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("登录失败不应发 Cookie")
	}

	rec, err = login("right-password", false)
	if err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != CookieName || !cookies[0].HttpOnly || cookies[0].Secure {
		t.Fatalf("登录应发一个 HttpOnly 的 Cookie（HTTP 下不带 Secure）：%+v", cookies)
	}
	if code := get(cookies[0], "/api/fs/list?path="); code != http.StatusOK {
		t.Fatalf("带着会话 Cookie 应放行，实际 %d", code)
	}

	// HTTPS 下 Cookie 加上 Secure
	rec, err = login("right-password", true)
	if err != nil {
		t.Fatal(err)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Fatalf("HTTPS 下 Cookie 应带 Secure：%+v", c)
	}

	// 登出以后原来的 Cookie 失效
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	logoutReq.AddCookie(cookies[0])
	svc.Logout(httptest.NewRecorder(), logoutReq)
	if code := get(cookies[0], "/api/fs/list?path="); code != http.StatusUnauthorized {
		t.Fatalf("登出后应回 401，实际 %d", code)
	}
}

func errorsAs(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

// TestNoPassword 不设密码（哈希留空）：不登录也能访问，登录接口谁来都成功，也不会被限速。
func TestNoPassword(t *testing.T) {
	if svc, err := NewService("cat", "garbage", t.TempDir(), time.Hour); err == nil {
		_ = svc
		t.Fatal("密码哈希不为空但格式不对时应该报错")
	}
	svc, err := NewService("cat", "", t.TempDir(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if svc.PasswordRequired() {
		t.Fatal("没设密码时 PasswordRequired 应为 false")
	}
	protected := svc.RequireSession("/api/health", "/api/login")(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	get := func(path string) int {
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code
	}
	if code := get("/api/fs/list?path="); code != http.StatusOK {
		t.Fatalf("不设密码时没登录也应放行，实际 %d", code)
	}

	// 登录接口照样成功：随便什么密码都行，连错很多次也不会被拦
	for i := 0; i < 8; i++ {
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		r.RemoteAddr = "192.168.31.9:5000"
		if err := svc.Login(httptest.NewRecorder(), r, "anything"); err != nil {
			t.Fatalf("不设密码时登录不该失败：%v", err)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter()
	now := time.Unix(1_700_000_000, 0)
	l.now = func() time.Time { return now }

	// 前 4 次失败不拦
	for i := 0; i < 4; i++ {
		l.fail("192.168.1.2")
	}
	if wait := l.blocked("192.168.1.2"); wait != 0 {
		t.Fatalf("连续错 4 次还不该拦：%v", wait)
	}
	// 第 5 次起每次都拦，越错等得越久，最长 5 秒
	waits := []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
	for i, want := range waits {
		l.fail("192.168.1.2")
		if got := l.blocked("192.168.1.2"); got != want {
			t.Fatalf("第 %d 次失败后应等 %v，实际 %v", i+5, want, got)
		}
		now = now.Add(want)
	}
	// 别的地址不受影响
	if wait := l.blocked("192.168.1.3"); wait != 0 {
		t.Fatalf("别的地址不该被拦：%v", wait)
	}
	// 登录成功后清零
	l.reset("192.168.1.2")
	if wait := l.blocked("192.168.1.2"); wait != 0 {
		t.Fatalf("清零后不该再拦：%v", wait)
	}
}
