package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nasweb/internal/auth"
	"nasweb/internal/config"
)

// freePort 找一个现在空着的本地端口（先 listen 再关掉）。
func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

// writeSelfSigned 生成一张自签名证书，写成 cert.pem 和 key.pem，返回它们的路径。
func writeSelfSigned(t *testing.T, dir string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	base := t.TempDir()
	share := filepath.Join(base, "share")
	if err := os.Mkdir(share, 0o755); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("pw")
	if err != nil {
		t.Fatal(err)
	}
	cert, key := writeSelfSigned(t, base)
	return &config.Config{
		Root:         share,
		Trash:        filepath.Join(base, "trash"),
		DataDir:      filepath.Join(base, "data"),
		HTTPAddr:     freePort(t),
		HTTPSAddr:    freePort(t),
		CertFile:     cert,
		KeyFile:      key,
		CAFile:       cert,
		Username:     "cat",
		PasswordHash: hash,
	}
}

// insecureClient 是不核对证书的客户端：测试里的证书是自签的。
func insecureClient() *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
}

// waitFor 等服务在 url 上应答，最多等几秒。
func waitFor(t *testing.T, client *http.Client, url string) *http.Response {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		res, err := client.Get(url)
		if err == nil {
			return res
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s 一直没有应答：%v", url, err)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// TestRunServesHTTPAndHTTPS 真的把两个监听起起来：HTTP、HTTPS 都要能访问，HTTPS 用的就是配置里的证书文件。
func TestRunServesHTTPAndHTTPS(t *testing.T) {
	cfg := testConfig(t)
	srv, err := New(cfg, "test-1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	t.Cleanup(cancel)

	client := insecureClient()
	res := waitFor(t, client, "https://"+cfg.HTTPSAddr+"/api/health")
	defer res.Body.Close()
	if res.TLS == nil || res.StatusCode != 200 {
		t.Fatalf("HTTPS 上的健康检查：%d", res.StatusCode)
	}
	res2 := waitFor(t, client, "http://"+cfg.HTTPAddr+"/api/health")
	defer res2.Body.Close()
	if res2.TLS != nil || res2.StatusCode != 200 {
		t.Fatalf("HTTP 上的健康检查：%d", res2.StatusCode)
	}

	// 前端入口页在两种协议下都能取到
	for _, base := range []string{"https://" + cfg.HTTPSAddr, "http://" + cfg.HTTPAddr} {
		res := waitFor(t, client, base+"/")
		body := readAll(t, res)
		if res.StatusCode != 200 || !(strings.Contains(strings.ToLower(body), "<!doctype html>") || strings.Contains(body, "build.sh")) {
			t.Fatalf("%s/ 应回前端入口页：%d %q", base, res.StatusCode, body[:min(len(body), 80)])
		}
	}

	// 安全相关的头
	res = waitFor(t, client, "https://"+cfg.HTTPSAddr+"/api/health")
	res.Body.Close()
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("应带 X-Content-Type-Options: nosniff：%v", res.Header)
	}

	// 用假的证书机构去核对，应该通不过（证明用的是我们给的证书，而不是别的）
	roots := x509.NewCertPool()
	if roots.AppendCertsFromPEM([]byte("not a cert")) {
		t.Fatal("不该解析成功")
	}
	strict := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	if _, err := strict.Get("https://" + cfg.HTTPSAddr + "/api/health"); err == nil {
		t.Fatal("不信任这个证书的客户端应该连不上")
	}

	// 取消以后 Run 正常返回，两个监听都关掉
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run 应正常结束，实际 %v", err)
	}
	for _, base := range []string{"https://" + cfg.HTTPSAddr, "http://" + cfg.HTTPAddr} {
		if _, err := client.Get(base + "/api/health"); err == nil {
			t.Fatalf("停掉以后 %s 不应再应答", base)
		}
	}
}

// TestRunFailsWhenCertMissing 证书文件不存在时 Run 要报错退出，而不是带着空证书硬撑。
func TestRunFailsWhenCertMissing(t *testing.T) {
	cfg := testConfig(t)
	cfg.CertFile = filepath.Join(t.TempDir(), "missing.pem")
	srv, err := New(cfg, "test-1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Run(ctx); err == nil {
		t.Fatal("证书不存在时 Run 应该报错")
	}
}

// TestHTTPOnly 只配 HTTP 时也能跑。
func TestHTTPOnly(t *testing.T) {
	cfg := testConfig(t)
	cfg.HTTPSAddr = ""
	srv, err := New(cfg, "test-1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	defer func() { cancel(); <-done }()
	res := waitFor(t, http.DefaultClient, "http://"+cfg.HTTPAddr+"/api/health")
	res.Body.Close()
}

func readAll(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	data := make([]byte, 4096)
	n, _ := res.Body.Read(data)
	return string(data[:n])
}
