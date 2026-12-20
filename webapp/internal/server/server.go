// Package server 把接口、前端和登录检查拼成一个完整的 Web 服务，并负责 HTTP、HTTPS 两个监听。
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"nasweb/internal/api"
	"nasweb/internal/auth"
	"nasweb/internal/config"
	"nasweb/internal/fsx"
	"nasweb/internal/thumbs"
	"nasweb/internal/web"
)

// sessionTTL 是登录一次以后多久不用重新登录。
const sessionTTL = 30 * 24 * time.Hour

type Server struct {
	handler  http.Handler
	servers  []*http.Server
	useTLS   []bool
	certFile string // HTTPS 用的证书和私钥
	keyFile  string
}

// New 按配置建好服务：共享目录、登录、缩略图缓存、路由。
func New(cfg *config.Config, version string) (*Server, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("建数据目录 %s：%w", cfg.DataDir, err)
	}
	st, err := fsx.New(cfg.Root, cfg.Trash)
	if err != nil {
		return nil, err
	}
	authSvc, err := auth.NewService(cfg.Username, cfg.PasswordHash, cfg.DataDir, sessionTTL)
	if err != nil {
		return nil, err
	}
	th, err := thumbs.New(filepath.Join(cfg.DataDir, "thumbs"))
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(st, authSvc, th, version).Routes())
	mux.HandleFunc("GET /ca.crt", func(w http.ResponseWriter, r *http.Request) {
		if cfg.CAFile == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, cfg.CAFile)
	})
	mux.Handle("/", web.Handler())

	s := &Server{handler: withSecurityHeaders(mux), certFile: cfg.CertFile, keyFile: cfg.KeyFile}
	for _, l := range []struct {
		addr string
		tls  bool
	}{{cfg.HTTPAddr, false}, {cfg.HTTPSAddr, true}} {
		if l.addr == "" {
			continue
		}
		s.servers = append(s.servers, &http.Server{
			Addr:              l.addr,
			Handler:           s.handler,
			ReadHeaderTimeout: 30 * time.Second, // 慢连接不能把读请求头的协程一直占着
			IdleTimeout:       120 * time.Second,
			// 不设 WriteTimeout：下载大文件、看视频要连着写很久
			MaxHeaderBytes: 1 << 20,
		})
		s.useTLS = append(s.useTLS, l.tls)
	}
	return s, nil
}

// Handler 是完整的路由，测试里直接用它。
func (s *Server) Handler() http.Handler { return s.handler }

// Run 起监听并一直服务到 ctx 被取消，或者某个监听出错。
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, len(s.servers))
	for i, srv := range s.servers {
		tls := s.useTLS[i]
		go func() {
			var err error
			if tls {
				err = srv.ListenAndServeTLS(s.certFile, s.keyFile)
			} else {
				err = srv.ListenAndServe()
			}
			if errors.Is(err, http.ErrServerClosed) {
				err = nil
			}
			errCh <- err
		}()
	}
	select {
	case err := <-errCh:
		s.shutdown()
		return err
	case <-ctx.Done():
		s.shutdown()
		return nil
	}
}

func (s *Server) shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, srv := range s.servers {
		_ = srv.Shutdown(ctx)
	}
	log.Print("nasweb 已停止")
}

// withSecurityHeaders 给所有响应加上几个安全相关的头。
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		next.ServeHTTP(w, r)
	})
}
