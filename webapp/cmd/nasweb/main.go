// Command nasweb 是家庭网盘的 Web 服务：把共享目录里的文件用网页（也能装到手机主屏幕）提供出来。
//
//	nasweb -config /etc/nasweb/config.json   按配置启动
//	nasweb hash                               从标准输入读密码，输出它的哈希（写进配置的 password_hash）
//	nasweb verify <hash>                      从标准输入读密码，核对它和这个哈希是否匹配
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
	if len(os.Args) == 3 && os.Args[1] == "verify" {
		verifyStdin()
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

// trimLineEnd 去掉末尾的换行：密码是用 echo 或 printf 从别的程序送进来的，会带一个。
func trimLineEnd(s string) string {
	return strings.TrimRight(s, lineEnd)
}

const lineEnd = "\r\n"

// verifyStdin 从标准输入读密码，和命令行给的哈希核对：一致退出码 0，不一致 1，用法不对 2。
// 部署脚本用它判断密码有没有变：没变就不必重写配置。
func verifyStdin() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "用法：nasweb verify <密码哈希>（密码从标准输入读）")
		os.Exit(2)
	}
	pw, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	ok, err := auth.VerifyPassword(os.Args[2], trimLineEnd(string(pw)))
	if err != nil {
		log.Fatal(err)
	}
	if !ok {
		os.Exit(1)
	}
}

func hashStdin() {
	pw, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	hash, err := auth.HashPassword(trimLineEnd(string(pw)))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(hash)
}
