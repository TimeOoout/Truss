// 本文件（run.go）：`truss run [目录]` —— 通过运行中的 Truss 宿主执行项目工作流（M21 CLI 入口）。
//
// 用法：先启动 truss，再在另一终端运行 `truss run [项目目录]`。
// 客户端地址优先 -addr，否则读取 <data>/truss.addr，最后回退 127.0.0.1:7777。
// 从 -data 目录的 admin.token 读取管理员令牌，POST /v1/project/run，并把结果 JSON 打到 stdout。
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
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func runWorkflowCLI(args []string) int {
	if len(args) > 0 && (args[0] == "list" || args[0] == "get") {
		return runWorkflowHistory(args[0], args[1:])
	}
	fs := flag.NewFlagSet("truss run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	workflowID := fs.String("workflow", "", "要执行的 workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
	project := fs.String("project", "", "项目目录（优先于位置参数；默认 cwd）")
	inputsFile := fs.String("inputs-file", "", "workflow inputs JSON 对象文件（适合结构化数据）")
	var inputRaw []string
	fs.Func("input", "workflow input key=value（字符串，可重复）", func(v string) error { inputRaw = append(inputRaw, v); return nil })
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	dir := "."
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "用法: truss run [-addr 地址] [-data 目录] [-workflow id] [项目目录]\n      truss run list [-addr 地址] [-data 目录] [-json]\n      truss run get <run-id> [-addr 地址] [-data 目录] [-json]")
		return 2
	}
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	if *project != "" {
		dir = *project
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss run:", err)
		return 1
	}
	token, err := (&hostHTTP{addr: *addr, dataDir: *dataDir, projectDir: abs}).token()
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss run:", err)
		return 1
	}
	roundID := ""
	roundWorkflow := ""
	var fencing uint64
	roundBody, _ := json.Marshal(map[string]string{"dir": abs})
	if status, stRaw, rerr := (&hostHTTP{addr: *addr, dataDir: *dataDir, projectDir: abs}).request(context.Background(), http.MethodPost, "/v1/project/round/state", roundBody, "application/json"); rerr == nil && status == http.StatusOK {
		var out struct {
			Result struct {
				Round *struct {
					ID           string `json:"id"`
					Workflow     string `json:"workflow"`
					Status       string `json:"status"`
					FencingToken uint64 `json:"fencingToken"`
				} `json:"round"`
			} `json:"result"`
		}
		if json.Unmarshal(stRaw, &out) == nil && out.Result.Round != nil && out.Result.Round.Status == "started" {
			roundID, fencing, roundWorkflow = out.Result.Round.ID, out.Result.Round.FencingToken, out.Result.Round.Workflow
		}
	}
	// CR-390：自动附带 round 凭据前先按显式 -workflow 比对；服务端还会用解析后的 workflow 再校验一次，
	// 所以即使这里没有显式指定 workflow，跨 workflow 复用凭据也会被服务端拒绝。
	if roundID != "" && *workflowID != "" && roundWorkflow != "" && strings.TrimSpace(*workflowID) != roundWorkflow {
		fmt.Fprintf(os.Stderr, "truss run: 项目有 active round %s（workflow %s）；本次 -workflow %s 与它不一致，不能复用该 round 凭据；请先 finish round，或运行与该 round 匹配的 workflow\n", roundID, roundWorkflow, strings.TrimSpace(*workflowID))
		return 1
	}
	inputs := map[string]json.RawMessage{}
	if *inputsFile != "" {
		raw, err := os.ReadFile(*inputsFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss run inputs-file:", err)
			return 1
		}
		if err := json.Unmarshal(trimUTF8BOM(raw), &inputs); err != nil {
			fmt.Fprintln(os.Stderr, "truss run inputs-file 必须是 JSON 对象:", err)
			return 1
		}
		if inputs == nil {
			fmt.Fprintln(os.Stderr, "truss run inputs-file 必须是 JSON 对象（不能为 null）")
			return 1
		}
	}
	for _, kv := range inputRaw {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			fmt.Fprintln(os.Stderr, "truss run --input 需要 key=value:", kv)
			return 2
		}
		key := kv[:i]
		if _, exists := inputs[key]; exists {
			fmt.Fprintln(os.Stderr, "truss run inputs 重复 key:", key)
			return 2
		}
		val, _ := json.Marshal(kv[i+1:])
		inputs[key] = val
	}
	body, _ := json.Marshal(map[string]any{"dir": abs, "workflow": *workflowID, "roundId": roundID, "fencing": fencing, "inputs": inputs})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hostBaseURL(*addr)+"/v1/project/run", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss run:", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", token)
	if root, _, perr := cliProjectContext(dir); perr == nil {
		req.Header.Set("X-Truss-Project", root)
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss run:", hostRequestError(*addr, *dataDir, err))
		return 1
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "truss run 失败:", strings.TrimSpace(string(raw)))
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
