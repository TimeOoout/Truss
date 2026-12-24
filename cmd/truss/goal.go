// 本文件（goal.go）：0084 方案 A 的 Goal CLI（Host API 客户端）。
//
// truss: v2.6.1-alpha
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
)

func runGoal(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(os.Stderr, "用法: truss goal start -file <goal.json> [-dir 目录] [-addr 地址] [-data 目录] [-session <session-id>]\n      truss goal status|context|next|check|finish|abort [-dir 目录] [-addr 地址] [-data 目录]")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	fs := flag.NewFlagSet("truss goal "+action, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("dir", ".", "项目目录")
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录")
	file := fs.String("file", "", "goal start 的 JSON 表单文件")
	outcome := fs.String("outcome", "done", "finish 的 outcome：done / failed")
	reason := fs.String("reason", "", "finish/abort 原因")
	sessionID := fs.String("session", defaultRoundSessionID(), "goal 阶段 round 所属 session ID（默认读取 DSH_SESSION_ID）")
	if err := fs.Parse(reorderFlagsFor(fs, args[1:])); err != nil {
		return 2
	}
	payload := map[string]any{}
	if action == "start" {
		if *file == "" {
			fmt.Fprintln(os.Stderr, "truss goal start 需要 -file <goal.json>")
			return 2
		}
		raw, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss goal start:", err)
			return 1
		}
		raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		if err := json.Unmarshal(raw, &payload); err != nil {
			fmt.Fprintln(os.Stderr, "truss goal start: JSON 非法:", err)
			return 1
		}
	}
	payload["dir"] = *dir
	if action == "finish" {
		payload["outcome"] = *outcome
	}
	if *reason != "" {
		payload["reason"] = *reason
	}
	if action == "start" {
		if sid := strings.TrimSpace(*sessionID); sid != "" {
			payload["sessionId"] = sid
		}
	}
	body, _ := json.Marshal(payload)
	client := &hostHTTP{addr: *addr, dataDir: *dataDir, projectDir: *dir}
	status, raw, err := client.request(context.Background(), http.MethodPost, "/v1/project/goal/"+action, body, "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss goal "+action+":", err)
		return 1
	}
	if status < 200 || status >= 300 {
		printHostResponse(status, raw)
		return 1
	}
	if prettyPrintRaw(raw) != 0 {
		return 1
	}
	return 0
}
