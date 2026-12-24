// 本文件（check.go）：`truss check` / `truss repair` —— 通过宿主 HTTP 调 TrussGate 的 CLI。
//
// 输入：一个或多个 manifest JSON 文件（单对象或数组），或省略文件从 stdin 读数组/含 manifests 的对象。
//
// truss: v2.5.0-alpha
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func readManifestInputs(files []string) ([]any, error) {
	var blobs [][]byte
	if len(files) == 0 {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, raw)
	} else {
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			blobs = append(blobs, raw)
		}
	}
	var out []any
	for _, raw := range blobs {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		switch x := v.(type) {
		case []any:
			out = append(out, x...)
		case map[string]any:
			if ms, ok := x["manifests"].([]any); ok {
				out = append(out, ms...)
			} else {
				out = append(out, x)
			}
		default:
			return nil, fmt.Errorf("manifest 输入必须是对象或数组")
		}
	}
	if out == nil {
		out = []any{}
	}
	return out, nil
}

func runGateCLI(kind string, args []string) int {
	fs := flag.NewFlagSet("truss "+kind, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	budget := fs.Int("budget", 0, "repair 预算上限（0 使用宿主默认）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	manifests, err := readManifestInputs(fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss "+kind+":", err)
		return 1
	}
	body := map[string]any{"manifests": manifests}
	path := "/v1/check"
	if kind == "repair" {
		body["budget"] = *budget
		path = "/v1/repair"
	}
	rawBody, _ := json.Marshal(body)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(ctx, http.MethodPost, path, rawBody, "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss "+kind+":", err)
		return 1
	}
	if status != http.StatusOK {
		printHostResponse(status, raw)
		return 1
	}
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	printHostResponse(status, raw)
	if kind == "check" {
		if ok, _ := parsed["ok"].(bool); !ok {
			return 1
		}
	}
	if kind == "repair" {
		if feasible, _ := parsed["feasible"].(bool); !feasible {
			return 1
		}
	}
	return 0
}
