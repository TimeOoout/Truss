// 本文件（status.go）：`truss status` 与 `truss logs` —— 宿主级观测 CLI。
//
// truss: v2.7.4-alpha
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
)

func runStatus(args []string) int {
	fs := flag.NewFlagSet("truss status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	jsonOut := fs.Bool("json", false, "输出原始 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	hStatus, hRaw, err := client.request(ctx, http.MethodGet, "/healthz", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss status:", err)
		return 1
	}
	if hStatus != http.StatusOK {
		printHostResponse(hStatus, hRaw)
		return 1
	}
	pStatus, pRaw, err := client.request(ctx, http.MethodGet, "/v1/plugins/status", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss status:", err)
		return 1
	}
	if pStatus != http.StatusOK {
		printHostResponse(pStatus, pRaw)
		return 1
	}
	if *jsonOut {
		var health, plugins any
		_ = json.Unmarshal(hRaw, &health)
		_ = json.Unmarshal(pRaw, &plugins)
		out, _ := json.MarshalIndent(map[string]any{"health": health, "plugins": plugins}, "", "  ")
		fmt.Println(string(out))
		return 0
	}
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	var plugins struct {
		Plugins []struct {
			ID    string `json:"id"`
			State string `json:"state"`
			Layer int    `json:"layer"`
			Error string `json:"error"`
			Note  string `json:"note"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(hRaw, &health); err != nil {
		fmt.Fprintln(os.Stderr, "truss status: healthz 响应非法:", err)
		return 1
	}
	_ = json.Unmarshal(pRaw, &plugins)
	fmt.Printf("host: %s  version: %s  addr: %s\n", health.Status, health.Version, *addr)
	if len(plugins.Plugins) == 0 {
		fmt.Println("plugins: (none)")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATE\tLAYER\tERROR\tNOTE")
	for _, p := range plugins.Plugins {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", p.ID, p.State, p.Layer, p.Error, p.Note)
	}
	_ = tw.Flush()
	return 0
}

func runLogs(args []string) int {
	fs := flag.NewFlagSet("truss logs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	lines := fs.Int("lines", 50, "最近事件条数（1..500）")
	jsonOut := fs.Bool("json", false, "输出原始 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	if *lines < 1 || *lines > 500 {
		fmt.Fprintln(os.Stderr, "truss logs: -lines 必须在 1..500")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(ctx, http.MethodGet, fmt.Sprintf("/v1/logs?lines=%d", *lines), nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss logs:", err)
		return 1
	}
	if status != http.StatusOK {
		printHostResponse(status, raw)
		return 1
	}
	if *jsonOut {
		fmt.Println(string(raw))
		return 0
	}
	var out struct {
		Events []struct {
			TS     string         `json:"ts"`
			Level  string         `json:"level"`
			Name   string         `json:"name"`
			Fields map[string]any `json:"fields"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		fmt.Fprintln(os.Stderr, "truss logs: 响应非法:", err)
		return 1
	}
	for _, ev := range out.Events {
		fields, _ := json.Marshal(ev.Fields)
		fmt.Printf("%s %-5s %s %s\n", ev.TS, ev.Level, ev.Name, string(fields))
	}
	return 0
}
