package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write 把配置内容写进 dir 里的 config.json，返回它的路径。
func write(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// shareDir 在 dir 里建一个共享目录，返回可以写进 JSON 的路径（正斜杠）。
func shareDir(t *testing.T, dir string) string {
	t.Helper()
	share := filepath.Join(dir, "share")
	if err := os.Mkdir(share, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(share)
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	// 这里故意用相对路径：应该按配置文件所在目录补全
	path := write(t, dir, `{
		"root": "share", "data_dir": "data",
		"http_addr": ":80", "https_addr": ":443", "cert_file": "c.pem", "key_file": "k.pem",
		"username": "cat", "password_hash": "pbkdf2-sha256$1$a$b"
	}`)
	shareDir(t, dir)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{
		"root": cfg.Root, "data_dir": cfg.DataDir,
		"cert_file": cfg.CertFile, "key_file": cfg.KeyFile,
	} {
		if !strings.HasPrefix(got, dir) {
			t.Errorf("%s 应按配置文件所在目录补全：%s", name, got)
		}
	}
	if cfg.HTTPAddr != ":80" || cfg.HTTPSAddr != ":443" || cfg.Username != "cat" || cfg.CAFile != "" {
		t.Errorf("配置读得不对：%+v", cfg)
	}
}

func TestLoadRejects(t *testing.T) {
	dir := t.TempDir()
	share := shareDir(t, dir)
	quote := func(s string) string { return `"` + s + `"` }
	good := `"root": ` + quote(share) + `, "data_dir": "data", "http_addr": ":80",
		"username": "cat", "password_hash": "pbkdf2-sha256$1$a$b"`
	cases := map[string]string{
		"不是 JSON":      `{not json`,
		"缺 root":       strings.Replace(good, quote(share), `""`, 1),
		"两个监听都没配":      strings.Replace(good, `"http_addr": ":80",`, ``, 1),
		"开了 HTTPS 没证书": strings.Replace(good, `"http_addr": ":80",`, `"http_addr": ":80", "https_addr": ":443",`, 1),
		"共享目录不存在":      strings.Replace(good, quote(share), quote(filepath.Join(dir, "no-such-dir")), 1),
		"共享目录是文件":      strings.Replace(good, quote(share), quote(write(t, dir, "x")), 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, t.TempDir(), "{"+body+"}")); err == nil {
				t.Fatalf("%s 应该报错", name)
			}
		})
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("配置文件不存在应该报错")
	}
}

// TestLoadAllowsNoPassword 密码哈希留空是允许的：表示不设密码。
func TestLoadAllowsNoPassword(t *testing.T) {
	dir := t.TempDir()
	share := shareDir(t, dir)
	for name, field := range map[string]string{
		"不写这一项": ``,
		"写成空串":  `, "password_hash": ""`,
	} {
		body := `{"root": ` + `"` + share + `", "data_dir": "data", "http_addr": ":80", "username": "cat"` + field + `}`
		cfg, err := Load(write(t, dir, body))
		if err != nil {
			t.Fatalf("%s：应该能读进来，实际 %v", name, err)
		}
		if cfg.PasswordHash != "" {
			t.Fatalf("%s：密码哈希应为空，实际 %q", name, cfg.PasswordHash)
		}
	}
}

// TestLoadIgnoresOldTrash 旧版本的配置里有回收站目录（trash）。现在没有回收站了：这一项不再必填，
// 旧配置文件原样放着也能读进来，这一项被忽略，也不要求那个目录存在。
func TestLoadIgnoresOldTrash(t *testing.T) {
	dir := t.TempDir()
	share := shareDir(t, dir)
	for name, trash := range map[string]string{
		"旧配置里的回收站目录": `, "trash": "` + filepath.ToSlash(filepath.Join(dir, "no-such-trash")) + `"`,
		"没有这一项的新配置":  ``,
	} {
		body := `{"root": "` + share + `", "data_dir": "data", "http_addr": ":80", "username": "cat"` + trash + `}`
		if _, err := Load(write(t, dir, body)); err != nil {
			t.Errorf("%s：应该能读进来，实际 %v", name, err)
		}
	}
}
