// 本文件（hostaddr.go）：客户端宿主地址解析——显式 -addr 优先，否则读取 <data>/truss.addr，最后回退默认端口。
//
// truss: v2.6.2-alpha

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const fallbackHostAddr = "127.0.0.1:7777"

// hostBaseURL returns a scheme-qualified base URL without a trailing slash.
// All HTTP clients must accept both host:port and http(s)://host:port forms.
func hostBaseURL(addr string) string {
	base := strings.TrimSpace(addr)
	lower := strings.ToLower(base)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		base = "http://" + base
	}
	return strings.TrimRight(base, "/")
}

// resolveHostAddr 解析客户端要连接的宿主地址。
// 仅当 addr 为空时读取 <dataDir>/truss.addr；文件不存在或为空才回退 fallbackHostAddr。
func resolveHostAddr(addr, dataDir string) string {
	if v := strings.TrimSpace(addr); v != "" {
		return v
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	if raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr")); err == nil {
		if v := strings.TrimSpace(string(raw)); v != "" {
			return v
		}
	}
	return fallbackHostAddr
}

// hostRequestError keeps the original network error, but tells users of non-default
// daemons where the client looks for the address instead of silently retrying 7777.
func hostRequestError(addr, dataDir string, err error) error {
	if err == nil {
		return nil
	}
	file := filepath.Join(dataDir, "truss.addr")
	return fmt.Errorf("连接宿主 %s 失败：%w；请确认宿主已启动。若宿主用了非默认 -addr，请显式传同一个 -addr，或确认 %s 指向它", addr, err, file)
}
