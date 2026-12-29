// 本文件（twc.go）：`truss twc plan` —— 通过运行中的 Truss 宿主调用 TWC planner（CLI 客户端，v2.1.0-alpha）。
//
// 用法：truss twc plan -provider planner -intent "..." [-dir 项目目录] [-apply] [-max-attempts 2]
// 读取 -data/admin.token，POST /v1/twc/plan；-apply 表示候选通过 L1 后写回真实项目（宿主先备份）。
//
// truss: v2.7.4-alpha
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/TimeOoout/truss/internal/platform/datadir"
)

func runTWC(args []string) int {
	if len(args) > 0 && args[0] == "round" {
		return runTWCRound(args[1:])
	}
	if len(args) > 0 && args[0] == "context" {
		return runTWCContext(args[1:])
	}
	if len(args) > 0 && args[0] == "answer" {
		return runTWCAnswer(args[1:])
	}
	if len(args) == 0 || args[0] != "plan" {
		fmt.Fprintln(os.Stderr, "用法: truss twc plan -provider <插件短名> -intent <意图> [-workflow id] [-dir 项目目录] [-apply] [-addr 地址] [-data 数据目录]\n      truss twc context -node <节点> [-workflow id] [-dir 项目目录]\n      truss twc round start|finish ...\n      truss twc answer -run <run-id> -node <节点> -answer <文本> [-addr 地址] [-data 数据目录]")
		return 2
	}
	fs := flag.NewFlagSet("truss twc plan", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	provider := fs.String("provider", "", "TWC planner 插件短名；留空时宿主按 project.twc.planner > TRUSS_TWC_PLANNER 解析")
	intent := fs.String("intent", "", "规划意图（必填）")
	dir := fs.String("dir", "", "写回目标项目目录（-apply 时可留空 = 宿主启动项目根）")
	apply := fs.Bool("apply", false, "候选通过 L1 后写回真实项目（宿主先备份、写后校验失败回滚）")
	workflowID := fs.String("workflow", "", "目标 workflow id（省略时按项目唯一 workflow 解析；多个必须指定）")
	maxAttempts := fs.Int("max-attempts", 2, "L1 反馈重试次数（上限 3）")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	if strings.TrimSpace(*intent) == "" {
		fmt.Fprintln(os.Stderr, "缺少 -intent")
		return 2
	}
	rawTok, err := os.ReadFile(filepath.Join(*dataDir, "admin.token"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取管理员令牌失败（先启动 truss？）:", datadir.AddHint(err, *dataDir))
		return 1
	}
	absDir := ""
	if strings.TrimSpace(*dir) != "" {
		absDir, err = filepath.Abs(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss twc plan:", err)
			return 1
		}
	}
	body, _ := json.Marshal(map[string]any{
		"provider": *provider,
		"request": map[string]any{
			"intent":   *intent,
			"workflow": *workflowID,
			"limits":   map[string]any{"maxAttempts": *maxAttempts},
		},
		"apply": *apply,
		"dir":   absDir,
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hostBaseURL(*addr)+"/v1/twc/plan", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc plan:", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", strings.TrimSpace(string(rawTok)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc plan:", hostRequestError(*addr, *dataDir, err))
		return 1
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "truss twc plan 失败:", strings.TrimSpace(string(raw)))
		return 1
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, raw, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(raw))
	}
	return 0
}
