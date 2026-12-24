// 本文件（api.go）：`truss api` —— 通用 HTTP API CLI（覆盖插件令牌端点和任意新增端点）。
//
// 用法: truss api [-addr 地址] [-data 目录] [-token 令牌] [-body '<json>' | @file] [-header 'K: V']... METHOD PATH
// 默认使用 admin.token；capability / plugin call / bus 端点需要 -token <插件令牌>。
//
// truss: v2.5.0-alpha
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

type headerList []string

func (h *headerList) String() string { return strings.Join(*h, ", ") }
func (h *headerList) Set(v string) error {
	*h = append(*h, v)
	return nil
}

func runAPI(args []string) int {
	fs := flag.NewFlagSet("truss api", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（默认读取 admin.token）")
	token := fs.String("token", "", "覆盖 X-Truss-Token（插件端点传插件令牌；默认 admin.token）")
	bodyArg := fs.String("body", "", "JSON 请求体或 @文件路径")
	contentType := fs.String("content-type", "application/json", "请求 Content-Type")
	var headers headerList
	fs.Var(&headers, "header", "额外请求头 'Key: Value'（可重复）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	if fs.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "用法: truss api [-addr 地址] [-data 目录] [-token 令牌] [-body JSON|@file] [-header 'K: V']... METHOD PATH")
		return 2
	}
	method, path := strings.ToUpper(fs.Arg(0)), fs.Arg(1)
	if !strings.HasPrefix(path, "/") {
		fmt.Fprintln(os.Stderr, "truss api: PATH 必须以 / 开头")
		return 2
	}
	var body []byte
	if *bodyArg != "" {
		if strings.HasPrefix(*bodyArg, "@") {
			raw, err := os.ReadFile((*bodyArg)[1:])
			if err != nil {
				fmt.Fprintln(os.Stderr, "truss api:", err)
				return 1
			}
			body = raw
		} else {
			body = []byte(*bodyArg)
		}
	}
	tok := strings.TrimSpace(*token)
	if tok == "" {
		var err error
		tok, err = (&hostHTTP{addr: *addr, dataDir: *dataDir}).token()
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss api:", err)
			return 1
		}
	}
	base := strings.TrimSpace(*addr)
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rdr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss api:", err)
		return 1
	}
	req.Header.Set("X-Truss-Token", tok)
	if body != nil {
		req.Header.Set("Content-Type", *contentType)
	}
	for _, h := range headers {
		parts := strings.SplitN(h, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			fmt.Fprintln(os.Stderr, "truss api: 非法 -header:", h)
			return 2
		}
		req.Header.Set(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss api:", hostRequestError(*addr, *dataDir, err))
		return 1
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss api:", err)
		return 1
	}
	if !printHostResponse(resp.StatusCode, raw) {
		return 1
	}
	return 0
}
