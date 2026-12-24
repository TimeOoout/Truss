// 本文件（run_history.go）：`truss run list|get <id>` —— workflow 运行历史查询 CLI。
//
// truss: v2.5.0-alpha
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

func runWorkflowHistory(action string, args []string) int {
	fs := flag.NewFlagSet("truss run "+action, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	jsonOut := fs.Bool("json", false, "输出原始 JSON")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	if root, _, cerr := cliProjectContext(replCurrentProject); cerr == nil {
		client.projectDir = root
	}
	if action == "get" {
		if fs.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "用法: truss run get <run-id> [-addr 地址] [-data 目录]")
			return 2
		}
		status, raw, err := client.request(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(fs.Arg(0)), nil, "")
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss run get:", err)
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
		return prettyPrintRaw(raw)
	}
	status, raw, err := client.request(ctx, http.MethodGet, "/v1/runs", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss run list:", err)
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
		Runs []struct {
			RunID       string     `json:"runId"`
			Status      string     `json:"status"`
			StartedAt   time.Time  `json:"startedAt"`
			FinishedAt  *time.Time `json:"finishedAt"`
			Error       string     `json:"error"`
			ProjectRoot string     `json:"projectRoot"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		fmt.Fprintln(os.Stderr, "truss run list: 响应非法:", err)
		return 1
	}
	if len(out.Runs) == 0 {
		fmt.Println("(no runs)")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "RUN ID\tSTATUS\tSTARTED\tPROJECT")
	for _, r := range out.Runs {
		project := r.ProjectRoot
		if project == "" {
			project = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.RunID, r.Status, r.StartedAt.Format(time.RFC3339), project)
	}
	_ = tw.Flush()
	return 0
}

func prettyPrintRaw(raw []byte) int {
	var out strings.Builder
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	var v any
	if err := dec.Decode(&v); err != nil {
		fmt.Println(string(raw))
		return 0
	}
	_ = enc.Encode(v)
	fmt.Print(out.String())
	return 0
}
