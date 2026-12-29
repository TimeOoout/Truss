// 本文件（plugin_describe.go）：`truss plugin describe <selector>` —— 插件发现详情（016）。
//
// 与 MCP plugin_describe、GET /v1/plugins/describe?plugin=... 共用同一宿主端点与字段：
// 返回插件身份、运行状态，以及每个工具的 description/inputSchema/outputSchema/capabilities。
//
// truss: v2.7.6-alpha

package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
)

func runPluginDescribe(args []string) int {
	fs := flag.NewFlagSet("truss plugin describe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss plugin describe <安装记录 id | publisher/name | name | name@version> [-addr 地址] [-data 目录]")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	q := url.Values{}
	q.Set("plugin", fs.Arg(0))
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(ctx, http.MethodGet, "/v1/plugins/describe?"+q.Encode(), nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin describe:", err)
		return 1
	}
	if !printHostResponse(status, raw) {
		return 1
	}
	return 0
}
