// 本文件（twc_answer.go）：`truss twc answer` —— 回答等待中的 workflow decision 节点。
//
// truss: v2.7.10-alpha
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/TimeOoout/truss/internal/platform/datadir"
)

func runTWCAnswer(args []string) int {
	fs := flag.NewFlagSet("truss twc answer", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	runID := fs.String("run", "", "等待中的 workflow run id")
	node := fs.String("node", "", "decision 节点 id")
	answer := fs.String("answer", "", "回答文本")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	if strings.TrimSpace(*runID) == "" || strings.TrimSpace(*node) == "" {
		fmt.Fprintln(os.Stderr, "用法: truss twc answer -run <run-id> -node <节点> -answer <文本> [-addr 地址] [-data 数据目录]")
		return 2
	}
	if strings.TrimSpace(*answer) == "" {
		fmt.Fprintln(os.Stderr, "truss twc answer 需要非空 -answer（不能为空或纯空白）；本地直接拒绝，不消费 waiting run 的作答机会")
		return 2
	}
	rawTok, err := os.ReadFile(filepath.Join(*dataDir, "admin.token"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取管理员令牌失败（先启动 truss？）:", datadir.AddHint(err, *dataDir))
		return 1
	}
	body, _ := json.Marshal(map[string]string{"node": *node, "answer": *answer})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	u := hostBaseURL(*addr) + "/v1/runs/" + url.PathEscape(*runID) + "/answer"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc answer:", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", strings.TrimSpace(string(rawTok)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc answer:", hostRequestError(*addr, *dataDir, err))
		return 1
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "truss twc answer 失败:", strings.TrimSpace(string(raw)))
		return 1
	}
	fmt.Println(strings.TrimSpace(string(raw)))
	return 0
}
