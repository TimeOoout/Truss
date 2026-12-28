// 本文件（plugin_call.go）：0089 `truss plugin call <plugin> <tool> --input/--inputs-file`。
//
// truss: v2.7.2-alpha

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

func runPluginCall(args []string) int {
	fs := flag.NewFlagSet("truss plugin call", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	inputsFile := fs.String("inputs-file", "", "input JSON 对象文件")
	var inputRaw []string
	fs.Func("input", "input key=value（字符串，可重复）", func(v string) error { inputRaw = append(inputRaw, v); return nil })
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	if fs.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "用法: truss plugin call <plugin[@version]> <tool> [--input key=value ...] [--inputs-file <json>] [-addr 地址] [-data 目录]")
		return 2
	}
	plugin, tool := fs.Arg(0), fs.Arg(1)
	inputs := map[string]json.RawMessage{}
	if *inputsFile != "" {
		raw, err := os.ReadFile(*inputsFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss plugin call inputs-file:", err)
			return 1
		}
		if err := json.Unmarshal(trimUTF8BOM(raw), &inputs); err != nil {
			fmt.Fprintln(os.Stderr, "inputs-file 必须是 JSON 对象:", err)
			return 2
		}
		if inputs == nil {
			fmt.Fprintln(os.Stderr, "inputs-file 必须是 JSON 对象（不能为 null）")
			return 2
		}
	}
	for _, kv := range inputRaw {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			fmt.Fprintln(os.Stderr, "truss plugin call --input 需要 key=value:", kv)
			return 2
		}
		if _, exists := inputs[kv[:i]]; exists {
			fmt.Fprintln(os.Stderr, "inputs 重复 key:", kv[:i])
			return 2
		}
		val, _ := json.Marshal(kv[i+1:])
		inputs[kv[:i]] = val
	}
	body, _ := json.Marshal(map[string]any{"plugin": plugin, "tool": tool, "input": inputs})
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	client.headers = map[string]string{"X-Truss-Caller": "cli"}
	status, raw, err := client.request(context.Background(), http.MethodPost, "/v1/plugins/call", body, "application/json")
	if err != nil {
		// 未启动宿主时复用 hook 的自动拉起行为；日志走 stderr，不污染 stdout。
		_ = startDaemon(*addr, *dataDir, 0)
		status, raw, err = client.request(context.Background(), http.MethodPost, "/v1/plugins/call", body, "application/json")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin call:", err)
		return 1
	}
	if status < 200 || status >= 300 {
		fmt.Fprintln(os.Stderr, "truss plugin call 失败:", strings.TrimSpace(string(raw)))
		return 1
	}
	var out struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil || len(out.Data) == 0 {
		fmt.Println(string(raw))
		return 0
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, out.Data, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(out.Data))
	}
	return 0
}
