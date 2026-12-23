// 本文件（http_server.go）：Host HTTP server 配置、serve/shutdown 与空闲插件回收循环。
//
// 调用方传入已构造好的 Handler、listener 与 reap/logging 端口；不持有 app stack。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// NewHTTPServer builds the host HTTP server with its timeout/header limits.
func NewHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler,
		// 防慢速攻击（Slowloris）：客户端只发一半请求头就挂着不动。
		ReadHeaderTimeout: 5 * time.Second,
		// ReadTimeout 覆盖读完整个请求体的耗时。
		ReadTimeout: 30 * time.Second,
		// WriteTimeout 给 /v1/repair 留足 CPU 密集操作时间，但不应无限占用连接。
		WriteTimeout: 60 * time.Second,
		// IdleTimeout 控制 keep-alive 空闲连接。
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}
}

// ServeHTTP serves until ctx cancellation or fatal server error, then graceful shutdown.
// The caller keeps ownership of the deferred stack stop so it still runs on all exit paths.
func ServeHTTP(ctx context.Context, srv *http.Server, ln net.Listener, idleTimeout time.Duration,
	reap func(context.Context) []string, logInfo func(string, map[string]any)) error {
	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()
	if idleTimeout > 0 {
		go func() {
			interval := idleTimeout / 2
			if interval < time.Second {
				interval = time.Second
			}
			if interval > time.Minute {
				interval = time.Minute
			}
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if reap == nil {
						continue
					}
					if ids := reap(ctx); len(ids) > 0 && logInfo != nil {
						logInfo("plugin.idle.reclaimed", map[string]any{"plugins": ids})
					}
				}
			}
		}()
	}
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
