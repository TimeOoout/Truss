// 本文件（project_registry.go）：`truss project list|remove` —— 项目注册管理 CLI（018）。
//
// 在线路径通过运行中宿主的 admin API（GET/DELETE /v1/admin/projects...，admin.token）；
// list 在宿主不可达（或旧宿主无该路由）时离线扫描 <data>/projects/<id>/ 注册文件；
// remove 仅在连接失败（或未配置 admin.token 且同 dataDir 宿主未运行）时离线删除注册文件。
// 注销只删 root.txt 与 project.token，绝不删除项目源码/工作区，保留 rounds/runs/插件数据。
//
// truss: v2.7.5-alpha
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
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/twc/project"
)

const (
	projectListProbeTimeout = 3 * time.Second
	projectRemoveTimeout    = 20 * time.Second
)

type adminProjectHTTP struct {
	addr  string
	token string
}

func (c *adminProjectHTTP) do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, hostBaseURL(c.addr)+path, rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-Truss-Token", c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, rerr := io.ReadAll(resp.Body)
	if rerr != nil {
		return resp.StatusCode, nil, rerr
	}
	return resp.StatusCode, raw, nil
}

func readAdminTokenFile(dataDir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dataDir, "admin.token"))
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", fmt.Errorf("admin.token 为空")
	}
	return tok, nil
}

// dataDirHostHealthy reports whether <dataDir>/truss.addr points at a healthy host,
// i.e. a host backed by this dataDir is (likely) still running.
func dataDirHostHealthy(dataDir string) bool {
	raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr"))
	if err != nil {
		return false
	}
	addr := strings.TrimSpace(string(raw))
	return addr != "" && hostHealthy(addr)
}

func offlineProjectSummaries(dataDir string) []host.ProjectSummary {
	regs := host.ListProjectRegistrations(dataDir)
	out := make([]host.ProjectSummary, 0, len(regs))
	for _, reg := range regs {
		out = append(out, host.ProjectSummary{
			ID: reg.ID, Root: reg.Root, PjDir: reg.PjDir,
			Registered: true, HasToken: reg.HasToken,
		})
	}
	return out
}

func printProjectSummaries(list []host.ProjectSummary, mode string) {
	if len(list) == 0 {
		fmt.Printf("没有已注册项目（%s）\n", mode)
		return
	}
	fmt.Printf("已注册项目（%s，共 %d 个）:\n", mode, len(list))
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tROOT\tTOKEN\tRUNTIME\tACTIVE")
	for _, p := range list {
		root := p.Root
		if root == "" {
			root = "-"
		}
		token := "no"
		if p.HasToken {
			token = "yes"
		}
		runtime := "no"
		if p.Runtime {
			runtime = "yes"
		}
		active := "no"
		if p.Active {
			active = fmt.Sprintf("yes(%d)", p.ActiveRuns)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", p.ID, root, token, runtime, active)
	}
	_ = tw.Flush()
}

func printProjectsJSON(projects []host.ProjectSummary) int {
	if projects == nil {
		projects = []host.ProjectSummary{}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"projects": projects}); err != nil {
		fmt.Fprintln(os.Stderr, "truss project list:", err)
		return 1
	}
	return 0
}

// runProjectList implements `truss project list [-json] [-addr 地址] [-data 目录]`.
func runProjectList(args []string) int {
	fs := flag.NewFlagSet("truss project list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token 与 projects/ 注册目录）")
	jsonOut := fs.Bool("json", false, "以 JSON 输出（在线为宿主响应，离线为同结构注册列表）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "用法: truss project list [-json] [-addr 地址] [-data 目录]")
		return 2
	}
	data := effectiveDataDir(*dataDir)
	resolved := resolveHostAddr(*addr, data)

	if tok, err := readAdminTokenFile(data); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), projectListProbeTimeout)
		status, raw, derr := (&adminProjectHTTP{addr: resolved, token: tok}).do(ctx, http.MethodGet, "/v1/admin/projects", nil)
		cancel()
		if derr == nil && status == http.StatusOK {
			if *jsonOut {
				return prettyPrintRaw(raw)
			}
			var out struct {
				Projects []host.ProjectSummary `json:"projects"`
			}
			if err := json.Unmarshal(raw, &out); err != nil {
				fmt.Fprintln(os.Stderr, "truss project list: 宿主响应非法:", err)
				return 1
			}
			printProjectSummaries(out.Projects, "宿主 "+resolved)
			return 0
		}
		if derr == nil && status != http.StatusNotFound {
			fmt.Fprintf(os.Stderr, "truss project list: 宿主返回 HTTP %d: %s\n", status, strings.TrimSpace(string(raw)))
			return 1
		}
		if derr != nil {
			fmt.Fprintf(os.Stderr, "truss project list: 宿主不可达，改为离线读取注册目录（%s）\n", data)
		} else {
			fmt.Fprintf(os.Stderr, "truss project list: 宿主不支持该管理接口（HTTP 404），改为离线读取注册目录（%s）\n", data)
		}
	} else {
		fmt.Fprintf(os.Stderr, "truss project list: 未找到可用的 admin.token，离线读取注册目录（%s）\n", data)
	}
	projects := offlineProjectSummaries(data)
	if *jsonOut {
		return printProjectsJSON(projects)
	}
	printProjectSummaries(projects, "离线，数据目录 "+data)
	return 0
}

// resolveProjectIDArg accepts a 16-hex id, `project:<id>`, a project root dir,
// its truss.project dir, or any dir inside the project. The root may already be
// deleted: `<root>/truss.project` is then used to derive the id.
func resolveProjectIDArg(arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Errorf("缺少项目 ID 或项目目录")
	}
	if strings.HasPrefix(arg, "project:") {
		id := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(arg, "project:")))
		if !host.ValidProjectID(id) {
			return "", fmt.Errorf("非法项目 ID %q（需要 16 位十六进制）", id)
		}
		return id, nil
	}
	id := strings.ToLower(arg)
	if host.ValidProjectID(id) {
		return id, nil
	}
	if pjDir, err := project.FindProjectRoot(arg); err == nil {
		return host.ProjectIDFor(pjDir), nil
	}
	cand := filepath.Clean(arg)
	if filepath.Base(cand) != project.DirName {
		cand = filepath.Join(cand, project.DirName)
	}
	return host.ProjectIDFor(cand), nil
}

func reportProjectRemoved(raw []byte, via string) int {
	var out struct {
		Project host.ProjectSummary `json:"project"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Project.ID == "" {
		if len(bytes.TrimSpace(raw)) > 0 {
			fmt.Println(strings.TrimSpace(string(raw)))
		} else {
			fmt.Printf("已通过%s注销项目注册\n", via)
		}
		return 0
	}
	root := out.Project.Root
	if root == "" {
		root = "-"
	}
	fmt.Printf("已通过%s注销项目 %s（root=%s）；仅删除注册，项目源码/工作区与 rounds/runs/插件数据均保留\n", via, out.Project.ID, root)
	return 0
}

// runProjectRemove implements `truss project remove <id|root|project:id> [-addr 地址] [-data 目录]`.
func runProjectRemove(args []string) int {
	fs := flag.NewFlagSet("truss project remove", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 admin.token 与 projects/ 注册目录）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss project remove <project-id | 项目根目录 | project:<id>> [-addr 地址] [-data 目录]")
		return 2
	}
	data := effectiveDataDir(*dataDir)
	id, err := resolveProjectIDArg(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss project remove:", err)
		return 1
	}
	resolved := resolveHostAddr(*addr, data)

	if tok, terr := readAdminTokenFile(data); terr == nil {
		ctx, cancel := context.WithTimeout(context.Background(), projectRemoveTimeout)
		status, raw, derr := (&adminProjectHTTP{addr: resolved, token: tok}).do(ctx, http.MethodDelete, "/v1/admin/projects/"+url.PathEscape(id), nil)
		cancel()
		if derr == nil {
			if status < 200 || status >= 300 {
				fmt.Fprintf(os.Stderr, "truss project remove: 宿主拒绝注销（HTTP %d）：%s\n", status, strings.TrimSpace(string(raw)))
				return 1
			}
			return reportProjectRemoved(raw, "宿主")
		}
		// 仅确认宿主不可达时才允许离线注销；宿主仍健康时不能用离线删除绕过其内存注册表。
		if hostHealthy(resolved) {
			fmt.Fprintln(os.Stderr, "truss project remove: 宿主可达但注销请求失败，未修改注册文件:", derr)
			return 1
		}
		fmt.Fprintf(os.Stderr, "truss project remove: 宿主不可达（%v），改为离线注销注册文件；仅删除注册，不删除项目源码/工作区\n", derr)
	} else {
		// 没有 admin.token 就无法走 admin API；若同一 dataDir 的宿主在运行（truss.addr 健康），拒绝离线删除。
		if dataDirHostHealthy(data) {
			fmt.Fprintln(os.Stderr, "truss project remove: 同一数据目录的宿主正在运行但读不到 admin.token，未修改注册文件；请用与宿主相同的 -data 重试")
			return 1
		}
		fmt.Fprintln(os.Stderr, "truss project remove: 未找到 admin.token，按离线方式注销注册文件；仅删除注册，不删除项目源码/工作区")
	}

	reg, ok := host.ReadProjectRegistration(data, id)
	if !ok {
		fmt.Fprintf(os.Stderr, "truss project remove: 未找到已注册项目 %s（数据目录 %s）\n", id, data)
		return 1
	}
	if err := host.RemoveProjectRegistration(data, id); err != nil {
		fmt.Fprintln(os.Stderr, "truss project remove:", err)
		return 1
	}
	root := reg.Root
	if root == "" {
		root = "-"
	}
	fmt.Printf("已离线注销项目 %s（root=%s）；仅删除 root.txt/project.token，项目源码/工作区与 rounds/runs/插件数据均保留\n", id, root)
	return 0
}
