// 本文件（approval.go）：`truss approval list|show|approve|deny` —— M32 运行时权限审批 CLI。
//
// truss: v2.5.2-alpha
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
)

func runApproval(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, "用法: truss approval list [-status pending] [-addr 地址] [-data 目录]\n      truss approval show <id> [...]\n      truss approval approve|deny <id> [-scope once|run] [-by human|agent] [-reason 文本] [...]")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "list":
		return runApprovalList(args[1:])
	case "show":
		return runApprovalShow(args[1:])
	case "approve", "deny":
		return runApprovalDecision(args[0], args[1:])
	default:
		fmt.Fprintf(os.Stderr, "truss approval: 未知子命令 %q\n", args[0])
		return 2
	}
}

// reorderValueFlags 允许 flag 出现在位置参数（approval id）之后；本子命令的 flag 都带值。
func reorderValueFlags(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") && args[i] != "-" {
			flags = append(flags, args[i])
			if !strings.Contains(args[i], "=") && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			pos = append(pos, args[i])
		}
	}
	return append(flags, pos...)
}

func runApprovalList(args []string) int {
	fs := flag.NewFlagSet("truss approval list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	status := fs.String("status", "", "过滤状态：pending / approved / denied / expired / consumed")
	project := fs.String("project", "", "项目目录（省略时从 cwd 向上查找）")
	if err := fs.Parse(reorderValueFlags(args)); err != nil {
		return 2
	}
	path := "/v1/approvals"
	if strings.TrimSpace(*status) != "" {
		path += "?status=" + url.QueryEscape(*status)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	if root, _, cerr := cliProjectContext(*project); cerr == nil {
		client.projectDir = root
	}
	code, raw, err := client.request(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss approval list:", err)
		return 1
	}
	if !printHostResponse(code, raw) {
		return 1
	}
	return 0
}

func runApprovalShow(args []string) int {
	fs := flag.NewFlagSet("truss approval show", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	project := fs.String("project", "", "项目目录（省略时从 cwd 向上查找）")
	if err := fs.Parse(reorderValueFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss approval show <id> [-addr 地址] [-data 目录]")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	if root, _, cerr := cliProjectContext(*project); cerr == nil {
		client.projectDir = root
	}
	code, raw, err := client.request(ctx, http.MethodGet, "/v1/approvals/"+url.PathEscape(fs.Arg(0)), nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss approval show:", err)
		return 1
	}
	if !printHostResponse(code, raw) {
		return 1
	}
	return 0
}

func runApprovalDecision(action string, args []string) int {
	fs := flag.NewFlagSet("truss approval "+action, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	scope := fs.String("scope", "once", "批准范围：once / run")
	by := fs.String("by", "human", "human 时附带 TRUSS_APPROVAL_TOKEN 人类确认；agent 时不带（服务端按凭据派生 actor）")
	reason := fs.String("reason", "", "审批理由")
	project := fs.String("project", "", "项目目录（省略时从 cwd 向上查找）")
	if err := fs.Parse(reorderValueFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss approval "+action+" <id> [-scope once|run] [-by human|agent] [-reason 文本]")
		return 2
	}
	decision := "approve"
	if action == "deny" {
		decision = "deny"
	}
	body, _ := json.Marshal(map[string]any{"decision": decision, "scope": *scope, "reason": *reason})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	if root, _, cerr := cliProjectContext(*project); cerr == nil {
		client.projectDir = root
	}
	if *by == "human" {
		// CR-234：不再自动读取审批文件；人类须在独立终端显式提供环境变量作为确认通道。
		if tok := strings.TrimSpace(os.Getenv("TRUSS_APPROVAL_TOKEN")); tok != "" {
			client.headers = map[string]string{"X-Truss-Approval-Token": tok}
		}
	}
	code, raw, err := client.request(ctx, http.MethodPost, "/v1/approvals/"+url.PathEscape(fs.Arg(0))+"/decision", body, "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss approval "+action+":", err)
		return 1
	}
	if !printHostResponse(code, raw) {
		return 1
	}
	return 0
}
