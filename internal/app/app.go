// Package app 负责组装各组件、管理进程生命周期。
//
// 它知道所有子系统的存在，但子系统的实现包不应该反过来 import 它。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
)

// Config 是进程级配置，后续从文件或环境变量解析。
type Config struct {
	Addr    string // HTTP 监听地址
	Version string // 构建时注入的版本号
}

// Run 启动框架并阻塞直到 ctx 被取消。
func Run(ctx context.Context, cfg Config) error {
	srv := &http.Server{
		Handler:           httpapi.NewRouter(cfg.Version),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Addr, err)
	}
	slog.Info("truss started", "addr", ln.Addr().String(), "version", cfg.Version)

	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	slog.Info("truss stopped")
	return nil
}
