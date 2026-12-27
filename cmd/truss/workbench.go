// 本文件（workbench.go）：0099 `truss workbench` / `truss plugin ui` —— 本地 admin.token 申请一次性 UI ticket 并打开浏览器。
//
// truss: v2.6.2-alpha

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func runWorkbench(args []string) int {
	fs := flag.NewFlagSet("truss workbench", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	noOpen := fs.Bool("no-open", false, "只打印 URL，不自动打开浏览器")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(context.Background(), http.MethodPost, "/v1/workbench/tickets", []byte(`{}`), "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss workbench:", err)
		return 1
	}
	if status != http.StatusOK {
		fmt.Fprintln(os.Stderr, "truss workbench:", strings.TrimSpace(string(raw)))
		return 1
	}
	var out struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &out) != nil || out.URL == "" {
		fmt.Fprintln(os.Stderr, "truss workbench: 宿主返回的 ticket 响应无效")
		return 1
	}
	if !strings.HasPrefix(out.URL, "http://") && !strings.HasPrefix(out.URL, "https://") {
		base := *addr
		if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			base = "http://" + base
		}
		out.URL = strings.TrimRight(base, "/") + out.URL
	}
	fmt.Println(out.URL)
	if !*noOpen {
		if err := openBrowserURL(out.URL); err != nil {
			fmt.Fprintln(os.Stderr, "truss workbench: 无法自动打开浏览器:", err)
		}
	}
	return 0
}

func runPluginUI(args []string) int {
	fs := flag.NewFlagSet("truss plugin ui", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	noOpen := fs.Bool("no-open", false, "只打印 URL，不自动打开浏览器")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss plugin ui <plugin|publisher/name> [-addr 地址] [-data 目录] [-no-open]")
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(context.Background(), http.MethodPost, "/v1/plugins/"+url.PathEscape(fs.Arg(0))+"/ui-ticket", []byte(`{}`), "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin ui:", err)
		return 1
	}
	if status != http.StatusOK {
		fmt.Fprintln(os.Stderr, "truss plugin ui:", strings.TrimSpace(string(raw)))
		return 1
	}
	var out struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &out) != nil || out.URL == "" {
		fmt.Fprintln(os.Stderr, "truss plugin ui: 宿主返回的 ticket 响应无效")
		return 1
	}
	base := *addr
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	if strings.HasPrefix(out.URL, "/") {
		out.URL = strings.TrimRight(base, "/") + out.URL
	}
	fmt.Println(out.URL)
	if !*noOpen {
		if err := openBrowserURL(out.URL); err != nil {
			fmt.Fprintln(os.Stderr, "truss plugin ui: 无法自动打开浏览器:", err)
		}
		fmt.Fprintln(os.Stderr, "如果没有自动打开浏览器，请手动复制上面的 URL（一次性 ticket，60 秒内有效）。")
	}
	return 0
}

func openBrowserURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
