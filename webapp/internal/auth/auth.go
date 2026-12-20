// Package auth 负责登录：密码核对、会话、登录限速。
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	iterations = 210000
	keyLength  = 32

	// CookieName 是会话 Cookie 的名字。
	CookieName = "nasweb_session"
)

// Error 是能直接变成 HTTP 响应的错误。
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// HashPassword 用 PBKDF2-HMAC-SHA256 算密码的哈希。
// 格式：pbkdf2-sha256$迭代次数$盐$结果（盐和结果都是 base64url）。
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s",
		iterations,
		base64.RawURLEncoding.EncodeToString(salt),
		base64.RawURLEncoding.EncodeToString(dk)), nil
}

// VerifyPassword 核对密码和哈希是否匹配；哈希的格式不对时返回错误。
func VerifyPassword(hash, password string) (bool, error) {
	parts, salt, want, err := parseHash(hash)
	if err != nil {
		return false, err
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, parts.iter, len(want))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

type hashParts struct {
	iter int
}

// parseHash 拆开密码哈希；格式不对时返回错误。
func parseHash(hash string) (hashParts, []byte, []byte, error) {
	var p hashParts
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return p, nil, nil, errors.New("密码哈希的格式不对")
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return p, nil, nil, errors.New("密码哈希里的迭代次数不对")
	}
	salt, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return p, nil, nil, errors.New("密码哈希里的盐不对")
	}
	want, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		return p, nil, nil, errors.New("密码哈希里的结果不对")
	}
	return hashParts{iter: iter}, salt, want, nil
}

// Service 提供登录、登出和“必须登录”的检查。
// passwordHash 为空表示不设密码：接口不要求登录，打开页面就能用。
type Service struct {
	username     string
	passwordHash string
	sessions     *sessionStore
	limiter      *limiter
	ttl          time.Duration
}

// NewService 建登录服务；会话记录存在 dataDir 下的 sessions.json。
// passwordHash 不为空但格式不对时返回错误，免得等到登录时才报服务器错误。
func NewService(username, passwordHash, dataDir string, ttl time.Duration) (*Service, error) {
	if passwordHash != "" {
		if _, _, _, err := parseHash(passwordHash); err != nil {
			return nil, err
		}
	}
	sessions, err := newSessionStore(filepath.Join(dataDir, "sessions.json"))
	if err != nil {
		return nil, err
	}
	return &Service{
		username:     username,
		passwordHash: passwordHash,
		sessions:     sessions,
		limiter:      newLimiter(),
		ttl:          ttl,
	}, nil
}

// User 是登录后显示的账号名。
func (s *Service) User() string { return s.username }

// PasswordRequired 报告是不是设了密码。
func (s *Service) PasswordRequired() bool { return s.passwordHash != "" }

// Login 核对密码；成功时发会话 Cookie。失败时返回带状态码的 *Error。
// 不设密码时不核对，谁来都成功。
func (s *Service) Login(w http.ResponseWriter, r *http.Request, password string) error {
	if !s.PasswordRequired() {
		return s.startSession(w, r)
	}
	key := clientKey(r)
	if wait := s.limiter.blocked(key); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		return &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts",
			Message: "尝试次数太多，请过一会儿再试"}
	}
	ok, err := VerifyPassword(s.passwordHash, password)
	if err != nil {
		log.Printf("核对密码失败：%v", err)
		return &Error{Status: http.StatusInternalServerError, Code: "server_error",
			Message: "服务器上的密码哈希无法核对"}
	}
	if !ok {
		s.limiter.fail(key)
		return &Error{Status: http.StatusUnauthorized, Code: "bad_password", Message: "密码不正确"}
	}
	s.limiter.reset(key)
	return s.startSession(w, r)
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request) error {
	token, err := s.sessions.create(s.username, s.ttl)
	if err != nil {
		log.Printf("保存会话失败：%v", err)
		return &Error{Status: http.StatusInternalServerError, Code: "server_error",
			Message: "保存登录状态失败"}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.ttl.Seconds()),
	})
	return nil
}

// Logout 注销当前请求里的会话。
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		s.sessions.remove(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

// RequireSession 没有有效会话的请求回 401；except 里的路径不用登录。
// 不设密码时所有请求都放行。
func (s *Service) RequireSession(except ...string) func(http.Handler) http.Handler {
	public := make(map[string]bool, len(except))
	for _, p := range except {
		public[p] = true
	}
	open := !s.PasswordRequired()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !open && !public[r.URL.Path] && s.sessions.lookup(cookieToken(r)) == nil {
				WriteError(w, &Error{Status: http.StatusUnauthorized, Code: "unauthorized",
					Message: "请先登录"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func cookieToken(r *http.Request) string {
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value
	}
	return ""
}

func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// WriteError 把 *Error 写成 JSON 响应。
func WriteError(w http.ResponseWriter, err error) {
	var e *Error
	if !errors.As(err, &e) {
		e = &Error{Status: http.StatusInternalServerError, Code: "server_error", Message: "服务器内部错误"}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(e.Status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": e.Code, "message": e.Message})
}

// ---- 会话 ----

type sessionRecord struct {
	User    string    `json:"user"`
	Expires time.Time `json:"expires"`
}

// sessionStore 把会话放在内存里，并写一份到磁盘，服务重启后不用重新登录。
// 磁盘上只存令牌的哈希，拿到文件也冒充不了谁。
type sessionStore struct {
	mu   sync.Mutex
	file string
	m    map[string]*sessionRecord
	now  func() time.Time
}

func newSessionStore(file string) (*sessionStore, error) {
	s := &sessionStore{file: file, m: map[string]*sessionRecord{}, now: time.Now}
	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读会话记录 %s：%w", file, err)
	}
	if len(data) > 0 {
		var loaded map[string]*sessionRecord
		if err := json.Unmarshal(data, &loaded); err != nil {
			log.Printf("会话记录 %s 读不懂（%v），当它为空", file, err)
		}
		for k, rec := range loaded {
			if rec != nil && s.now().Before(rec.Expires) {
				s.m[k] = rec
			}
		}
	}
	return s, nil
}

func tokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *sessionStore) create(user string, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[tokenKey(token)] = &sessionRecord{User: user, Expires: s.now().Add(ttl)}
	if err := s.saveLocked(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *sessionStore) lookup(token string) *sessionRecord {
	if token == "" {
		return nil
	}
	key := tokenKey(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.m[key]
	if !ok {
		return nil
	}
	if !s.now().Before(rec.Expires) {
		delete(s.m, key)
		_ = s.saveLocked()
		return nil
	}
	copied := *rec
	return &copied
}

func (s *sessionStore) remove(token string) {
	if token == "" {
		return
	}
	key := tokenKey(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[key]; ok {
		delete(s.m, key)
		_ = s.saveLocked()
	}
}

// saveLocked 把会话写进文件；调用方必须已经加锁。
func (s *sessionStore) saveLocked() error {
	data, err := json.Marshal(s.m)
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	// 偶尔会有别的程序（杀毒软件、搜索索引）正开着旧文件，改名会被拒绝（Windows 上重复测试时
	// 见到过），这种拒绝是暂时的：稍等重试几次
	for i := 0; i < 5; i++ {
		if err = os.Rename(tmp, s.file); err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

// ---- 登录限速 ----

// limiter 按来源地址记登录失败的次数：连续错 5 次以后，每再错一次都要先等 1–5 秒才能重试。
type limiter struct {
	mu    sync.Mutex
	fails map[string]*failRecord
	now   func() time.Time
}

type failRecord struct {
	count        int
	blockedUntil time.Time
}

func newLimiter() *limiter {
	return &limiter{fails: map[string]*failRecord{}, now: time.Now}
}

// blocked 返回这个地址还要等多久才能重试；0 表示可以立刻试。
func (l *limiter) blocked(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.fails[key]
	if !ok {
		return 0
	}
	if wait := rec.blockedUntil.Sub(l.now()); wait > 0 {
		return wait
	}
	return 0
}

func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.fails[key]
	if !ok {
		if len(l.fails) > 10000 {
			l.gcLocked()
		}
		rec = &failRecord{}
		l.fails[key] = rec
	}
	rec.count++
	if rec.count >= 5 {
		rec.blockedUntil = l.now().Add(time.Duration(min(rec.count-4, 5)) * time.Second)
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

// gcLocked 清掉早就不再被拦的记录；调用方必须已经加锁。
func (l *limiter) gcLocked() {
	now := l.now()
	for k, rec := range l.fails {
		if now.After(rec.blockedUntil) {
			delete(l.fails, k)
		}
	}
}
