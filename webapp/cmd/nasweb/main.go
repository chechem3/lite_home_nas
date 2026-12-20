// Command nasweb 是家庭网盘的 Web 服务：把共享目录里的文件用网页（也能装到手机主屏幕）提供出来。
//
//	nasweb -config /etc/nasweb/config.json   按配置启动
//	nasweb hash                               从标准输入读密码，输出它的哈希（写进配置的 password_hash）
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"nasweb/internal/auth"
	"nasweb/internal/config"
	"nasweb/internal/server"
)

// version 由构建时用 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash" {
		hashStdin()
		return
	}
	cfgPath := flag.String("config", "/etc/nasweb/config.json", "配置文件路径")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	srv, err := server.New(cfg, version)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for i, addr := range []string{cfg.HTTPAddr, cfg.HTTPSAddr} {
		if addr != "" {
			kind := "HTTP"
			if i == 1 {
				kind = "HTTPS"
			}
			log.Printf("nasweb %s 在 %s 上提供 %s（共享目录 %s）", version, addr, kind, cfg.Root)
		}
	}
	if err := srv.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

func hashStdin() {
	pw, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	hash, err := auth.HashPassword(strings.TrimRight(string(pw), "\r\n"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(hash)
}
