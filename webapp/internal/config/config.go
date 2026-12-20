// Package config 读取并校验 nasweb 的配置文件。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config 对应 /etc/nasweb/config.json。
type Config struct {
	Root         string `json:"root"`          // 共享目录
	Trash        string `json:"trash"`         // 回收站目录，和共享目录在同一个分区
	DataDir      string `json:"data_dir"`      // 缩略图缓存和会话记录
	HTTPAddr     string `json:"http_addr"`     // HTTP 监听地址，如 ":80"；为空就不开
	HTTPSAddr    string `json:"https_addr"`    // HTTPS 监听地址，如 ":443"；为空就不开
	CertFile     string `json:"cert_file"`     // 服务器证书
	KeyFile      string `json:"key_file"`      // 服务器私钥
	CAFile       string `json:"ca_file"`       // CA 证书，给手机下载用
	Username     string `json:"username"`      // 账号名，只用于显示
	PasswordHash string `json:"password_hash"` // 登录密码的哈希，由 nasweb hash 生成；留空就是不设密码
}

// Load 读取配置文件并校验；配置里的相对路径按配置文件所在目录补全。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("解析配置 %s：%w", path, err)
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	for _, p := range []*string{&c.Root, &c.Trash, &c.DataDir, &c.CertFile, &c.KeyFile, &c.CAFile} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("配置 %s：%w", path, err)
	}
	return &c, nil
}

func (c *Config) validate() error {
	var missing []string
	// password_hash 不在其中：它可以留空，留空就是不设密码
	for _, f := range []struct{ name, val string }{
		{"root", c.Root},
		{"trash", c.Trash},
		{"data_dir", c.DataDir},
		{"username", c.Username},
	} {
		if strings.TrimSpace(f.val) == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必填项：%s", strings.Join(missing, "、"))
	}
	if c.HTTPAddr == "" && c.HTTPSAddr == "" {
		return errors.New("http_addr 和 https_addr 至少要配一个")
	}
	if c.HTTPSAddr != "" && (c.CertFile == "" || c.KeyFile == "") {
		return errors.New("配了 https_addr 就必须配 cert_file 和 key_file")
	}
	st, err := os.Stat(c.Root)
	if err != nil {
		return fmt.Errorf("打不开共享目录 %s：%w", c.Root, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("共享目录 %s 不是文件夹", c.Root)
	}
	return nil
}
