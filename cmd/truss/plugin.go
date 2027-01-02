// 本文件（plugin.go）：`truss plugin ...` —— 插件安装、状态与生命周期 CLI（M14 收口）。
//
// 通过运行中的 Truss 宿主 HTTP 端点执行；读取 -data/admin.token。
// 客户端地址优先 -addr，否则读取 <data>/truss.addr，最后回退 127.0.0.1:7777。
// `plugin install` 支持 zip 文件与目录（展开目录下 *.zip，按名字排序），可一次传多个实现 bundle 安装。
// `plugin new` 离线生成最小可运行 Python 插件骨架（v2-26，实现在 plugin_new.go，不依赖宿主）。
//
// truss: v2.7.12-alpha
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
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/TimeOoout/truss/internal/platform/datadir"
)

type hostHTTP struct {
	addr    string
	dataDir string
	// projectDir 非空时优先使用项目 token，并带 X-Truss-Project 选择项目上下文（M34）。
	projectDir string
	// headers 是请求级附加头（例如 X-Truss-Approval-Token）。
	headers map[string]string
}

func (c *hostHTTP) effectiveAddr() string {
	return resolveHostAddr(c.addr, c.dataDir)
}

func (c *hostHTTP) token() (string, error) {
	if c.projectDir != "" {
		_, pjDir, err := cliProjectContext(c.projectDir)
		if err != nil {
			return "", err
		}
		ptFile := projectTokenFile(c.dataDir, pjDir)
		stale := false
		if pi, perr := os.Stat(ptFile); perr != nil {
			stale = true
		} else if ai, aerr := os.Stat(filepath.Join(c.dataDir, "admin.token")); aerr == nil && ai.ModTime().After(pi.ModTime()) {
			stale = true
		}
		if !stale {
			if tok, terr := readProjectToken(c.dataDir, pjDir); terr == nil {
				return tok, nil
			}
		}
		// 0082 route B：项目作用域绝不回退 admin；缺失/过期时通过宿主级 ensure 重建。
		tok, terr := ensureCLIProjectToken(c.effectiveAddr(), c.dataDir, pjDir)
		if terr != nil {
			return "", fmt.Errorf("项目 token 不可用且无法重建: %w", datadir.AddHint(terr, c.dataDir))
		}
		return tok, nil
	}
	raw, err := os.ReadFile(filepath.Join(c.dataDir, "admin.token"))
	if err != nil {
		return "", datadir.AddHint(fmt.Errorf("读取管理员令牌失败（先启动 truss？）: %w", err), c.dataDir)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (c *hostHTTP) request(ctx context.Context, method, path string, body []byte, contentType string) (int, []byte, error) {
	tok, err := c.token()
	if err != nil {
		return 0, nil, err
	}
	tokens := []string{tok}
	base := hostBaseURL(c.effectiveAddr())
	client := &http.Client{Timeout: 90 * time.Second}
	for i, candidate := range tokens {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, rdr)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("X-Truss-Token", candidate)
		if c.projectDir != "" {
			req.Header.Set("X-Truss-Project", c.projectDir)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, hostRequestError(base, c.dataDir, err)
		}
		raw, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden && i+1 < len(tokens) {
			continue
		}
		return resp.StatusCode, raw, rerr
	}
	return 0, nil, fmt.Errorf("无可用的宿主令牌")
}

func printHostResponse(status int, raw []byte) bool {
	var pretty bytes.Buffer
	if json.Indent(&pretty, raw, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(raw))
	}
	return status >= 200 && status < 300
}

func usagePlugin() {
	fmt.Fprintln(os.Stderr, "用法: truss plugin install [-addr 地址] [-data 目录] [--builtin id,id] [--replace] [<插件.zip | 含 *.zip 的目录>...]\n      truss plugin list [-addr 地址] [-data 目录]\n      truss plugin status [-addr 地址] [-data 目录]\n      truss plugin open|close|uninstall <id|publisher/name|name>... [-addr 地址] [-data 目录]")
	fmt.Fprintln(os.Stderr, "      truss plugin manifest <id> [-addr 地址] [-data 目录]\n      truss plugin describe <id|publisher/name|name|name@version> [-addr 地址] [-data 目录]")
	fmt.Fprintln(os.Stderr, "      truss plugin new [-force] [-name 名称] [-publisher 发布者] [-version 版本] <目录>")
	fmt.Fprintln(os.Stderr, "      生命周期动作接受 UUID、publisher/name 或唯一短名；--replace 允许同版本重装（先卸载后安装，数据保留）。")
	fmt.Fprintln(os.Stderr, "      plugin new 离线生成最小可运行 Python 插件骨架（plugin.json / plugin.py / test_plugin.py / README.md）；拒绝符号链接/junction 路径。")
}

func runPlugin(args []string) int {
	if len(args) == 0 {
		usagePlugin()
		return 2
	}
	switch args[0] {
	case "install":
		return runPluginInstall(args[1:])
	case "list":
		return runPluginGet(args[1:], "list")
	case "status":
		return runPluginGet(args[1:], "status")
	case "manifest":
		return runPluginManifest(args[1:])
	case "describe":
		return runPluginDescribe(args[1:])
	case "open", "close", "uninstall":
		return runPluginAction(args[0], args[1:])
	case "call":
		return runPluginCall(args[1:])
	case "ui":
		return runPluginUI(args[1:])
	case "new":
		return runPluginNew(args[1:])
	default:
		usagePlugin()
		return 2
	}
}

func runPluginManifest(args []string) int {
	fs := flag.NewFlagSet("truss plugin manifest", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss plugin manifest <id> [-addr 地址] [-data 目录]")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(ctx, http.MethodGet, "/v1/plugins/"+url.PathEscape(fs.Arg(0))+"/manifest", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin manifest:", err)
		return 1
	}
	if status != http.StatusOK {
		printHostResponse(status, raw)
		return 1
	}
	printHostResponse(status, raw)
	return 0
}

func pluginZipArgs(args []string) ([]string, error) {
	var out []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			out = append(out, arg)
			continue
		}
		entries, rerr := os.ReadDir(arg)
		if rerr != nil {
			return nil, rerr
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".zip") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return nil, fmt.Errorf("目录 %s 下没有 *.zip", arg)
		}
		for _, name := range names {
			out = append(out, filepath.Join(arg, name))
		}
	}
	return out, nil
}

func runPluginInstall(args []string) int {
	fs := flag.NewFlagSet("truss plugin install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	builtin := fs.String("builtin", "", "安装 exe 内嵌 bundle（dev-workflow / cr-ledger，逗号分隔；无需本地 zip；site-workflow 不再内嵌）")
	replace := fs.Bool("replace", false, "同版本重装：卸载已安装的同 publisher/name@version 后再安装（默认拒绝并提示升版本）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	files, err := pluginZipArgs(fs.Args())
	ids := splitWorkflowIDs(*builtin)
	if err != nil || (len(files) == 0 && len(ids) == 0) {
		if err == nil {
			err = fmt.Errorf("需要 --builtin id 或至少一个 zip 文件/目录（内嵌: %s）", strings.Join(builtinBundleIDs(), ", "))
		}
		fmt.Fprintln(os.Stderr, "truss plugin install:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	okAll := true
	type payload struct {
		label string
		raw   []byte
	}
	var payloads []payload
	for _, id := range ids {
		raw, err := builtinBundleZip(id)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss plugin install:", err)
			okAll = false
			continue
		}
		payloads = append(payloads, payload{label: "builtin:" + id, raw: raw})
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss plugin install:", err)
			okAll = false
			continue
		}
		payloads = append(payloads, payload{label: file, raw: raw})
	}
	for _, p := range payloads {
		status, rawResp, err := client.request(ctx, http.MethodPost, "/v1/plugins/install", p.raw, "application/zip")
		if err != nil {
			fmt.Fprintf(os.Stderr, "truss plugin install %s: %v\n", p.label, err)
			okAll = false
			continue
		}
		if status == http.StatusBadRequest && strings.Contains(string(rawResp), "M-016") {
			if *replace {
				status, rawResp, err = replaceSameVersion(ctx, client, p.raw)
				if err != nil {
					fmt.Fprintf(os.Stderr, "truss plugin install %s --replace: %v\n", p.label, err)
					okAll = false
					continue
				}
			} else {
				fmt.Fprintln(os.Stderr, "提示: 同一 publisher/name@version 已安装；请升版本号，或加 --replace 卸载该版本后重装。")
			}
		}
		fmt.Printf("== %s ==\n", p.label)
		if !printHostResponse(status, rawResp) {
			okAll = false
		}
	}
	if !okAll {
		return 1
	}
	return 0
}

func runPluginGet(args []string, kind string) int {
	fs := flag.NewFlagSet("truss plugin "+kind, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	path := "/v1/plugins"
	if kind == "status" {
		path = "/v1/plugins/status"
	}
	status, raw, err := (&hostHTTP{addr: *addr, dataDir: *dataDir}).request(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin "+kind+":", err)
		return 1
	}
	ok := printHostResponse(status, raw)
	if !ok {
		return 1
	}
	return 0
}

func runPluginAction(action string, args []string) int {
	fs := flag.NewFlagSet("truss plugin "+action, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	ids := fs.Args()
	if len(ids) == 0 {
		usagePlugin()
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &hostHTTP{addr: *addr, dataDir: *dataDir}
	plugins, err := fetchPluginList(ctx, client)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin "+action+":", err)
		return 1
	}
	okAll := true
	for _, arg := range ids {
		id, rerr := resolvePluginSelector(plugins, arg)
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "truss plugin %s %s: %v\n", action, arg, rerr)
			okAll = false
			continue
		}
		method, path := http.MethodPost, "/v1/plugins/"+url.PathEscape(id)+"/"+action
		if action == "uninstall" {
			method, path = http.MethodDelete, "/v1/plugins/"+url.PathEscape(id)
		}
		status, raw, err := client.request(ctx, method, path, nil, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "truss plugin %s %s: %v\n", action, arg, err)
			okAll = false
			continue
		}
		if arg != id {
			fmt.Printf("== %s → %s ==\n", arg, id)
		} else {
			fmt.Printf("== %s ==\n", id)
		}
		if !printHostResponse(status, raw) {
			okAll = false
		}
	}
	if !okAll {
		return 1
	}
	return 0
}
