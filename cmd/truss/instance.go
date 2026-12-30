// 本文件（instance.go）：`truss instance` 注册表管理（list / register / unregister）。
//
// 注册表是 DSH hook dispatcher 与 MCP 会话 router 的自动发现入口；宿主启动时会
// 自动写入。register 用于把升级前已在运行的旧宿主补登记进注册表。
//
// truss: v2.7.7-alpha

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type instanceView struct {
	trussInstance
	Projects []string `json:"projects"`
	Alive    bool     `json:"alive"`
	// LiveVersion / LivePID 来自当前 addr 上的 /healthz（实时核对注册记录是否过期）。
	LiveVersion string `json:"liveVersion,omitempty"`
	LivePID     int    `json:"livePID,omitempty"`
	// PIDAlive 指示注册记录里的 pid 是否仍是当前进程。
	PIDAlive bool `json:"pidAlive"`
	// Stale 为 true 表示记录与实时宿主不一致（版本/pid 不同或 pid 已不在），
	// 例如注册写入失败后留下的旧记录，需要重新注册。
	Stale  bool   `json:"stale"`
	Reason string `json:"staleReason,omitempty"`
}

func instanceViews(entries []trussInstance) []instanceView {
	out := make([]instanceView, 0, len(entries))
	for _, entry := range entries {
		health := hostHealthAt(entry.Addr)
		alive := health.Alive
		view := instanceView{
			trussInstance: entry,
			Projects:      instanceProjects(entry),
			Alive:         alive,
			LiveVersion:   health.Version,
			LivePID:       health.PID,
		}
		if entry.PID > 0 {
			view.PIDAlive = processAlive(entry.PID)
		}
		switch {
		case alive && health.PID > 0 && entry.PID > 0 && health.PID != entry.PID:
			// 健康检查报告的进程 pid 与记录不同：记录属于旧进程。
			view.Stale = true
			view.Reason = fmt.Sprintf("记录 pid=%d 与健康检查 pid=%d 不一致", entry.PID, health.PID)
		case alive && health.Version != "" && entry.Version != "" && health.Version != entry.Version:
			// pid 一致（或旧宿主没有 pid 字段）但版本不同：记录版本过期。
			view.Stale = true
			view.Reason = fmt.Sprintf("记录 version=%s 与健康检查 version=%s 不一致", entry.Version, health.Version)
		case !alive && entry.PID > 0 && !view.PIDAlive:
			view.Stale = true
			view.Reason = fmt.Sprintf("记录 pid=%d 已不在且 addr 无应答", entry.PID)
		case !alive:
			view.Stale = true
			view.Reason = "addr 无应答"
		case health.PID == 0 && entry.PID > 0 && !view.PIDAlive:
			// 旧宿主（healthz 没有 pid）可信度较低：记录 pid 已不在时提示 stale。
			// 若 healthz 报出的 pid 与记录一致，则信任健康检查，不因本地探活失败误报。
			view.Stale = true
			view.Reason = fmt.Sprintf("记录 pid=%d 已不在（但 addr 仍有宿主应答）", entry.PID)
		}
		out = append(out, view)
	}
	return out
}

func printInstanceList(views []instanceView, jsonOut bool) error {
	if jsonOut {
		raw, err := json.MarshalIndent(views, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil
	}
	if len(views) == 0 {
		dir, _ := instanceRegistryDir()
		fmt.Printf("未发现已注册的 Truss 实例（注册目录：%s）\n", dir)
		return nil
	}
	for _, v := range views {
		alive := "no"
		if v.Alive {
			alive = "yes"
		}
		live := ""
		if v.Alive {
			live = fmt.Sprintf("  liveVersion=%s  livePID=%d", v.LiveVersion, v.LivePID)
		}
		stale := ""
		if v.Stale {
			stale = fmt.Sprintf("  STALE(%s)", v.Reason)
		}
		fmt.Printf("%s  alive=%s  version=%s  pid=%d  pidAlive=%t  addr=%s%s%s\n", v.ID, alive, v.Version, v.PID, v.PIDAlive, v.Addr, live, stale)
		fmt.Printf("  exe: %s\n", v.Exe)
		fmt.Printf("  dataDir: %s\n", v.DataDir)
		if v.Workspace != "" {
			fmt.Printf("  workspace: %s\n", v.Workspace)
		}
		if len(v.Projects) == 0 {
			fmt.Println("  projects: (none)")
		} else {
			fmt.Println("  projects:")
			for _, p := range v.Projects {
				fmt.Printf("    - %s\n", p)
			}
		}
	}
	return nil
}

func runInstance(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: truss instance list [-json] | register [-data 目录] [-exe truss] [-addr 地址] [-workspace 目录] [-version 版本] | unregister [-data 目录]")
		return 2
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("truss instance list", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		jsonOut := fs.Bool("json", false, "输出 JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		entries, errs := readInstanceRegistry()
		for _, err := range errs {
			fmt.Fprintln(os.Stderr, "truss instance list:", err)
		}
		if err := printInstanceList(instanceViews(entries), *jsonOut); err != nil {
			fmt.Fprintln(os.Stderr, "truss instance list:", err)
			return 1
		}
		return 0
	case "register":
		fs := flag.NewFlagSet("truss instance register", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		dataDir := fs.String("data", "", "数据目录（默认 defaultDataDir）")
		exe := fs.String("exe", "", "该实例使用的 truss 可执行文件（默认当前进程）")
		addr := fs.String("addr", "", "宿主地址（默认读取 <data>/truss.addr）")
		workspace := fs.String("workspace", "", "实例 workspace 根目录（默认 dataDir 名为 .truss 时取父目录）")
		ver := fs.String("version", "", "版本号（默认从 /healthz 读取，失败用当前版本）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		entry, err := buildInstanceEntry(*dataDir, *exe, *addr, *workspace, *ver)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss instance register:", err)
			return 1
		}
		entry, err = writeInstanceRegistration(entry)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss instance register:", err)
			return 1
		}
		path, _ := instanceRegistryFile(entry.ID)
		fmt.Printf("已注册 Truss 实例：%s\n", entry.ID)
		fmt.Printf("  注册文件：%s\n", path)
		fmt.Printf("  exe：%s\n  dataDir：%s\n", entry.Exe, entry.DataDir)
		if entry.Workspace != "" {
			fmt.Printf("  workspace：%s\n", entry.Workspace)
		}
		for _, p := range instanceProjects(entry) {
			fmt.Printf("  project：%s\n", p)
		}
		return 0
	case "unregister":
		fs := flag.NewFlagSet("truss instance unregister", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		dataDir := fs.String("data", "", "数据目录（默认 defaultDataDir）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*dataDir) == "" {
			*dataDir = defaultDataDir()
		}
		path, removed, err := removeInstanceRegistration(*dataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss instance unregister:", err)
			return 1
		}
		if removed {
			fmt.Printf("已移除实例注册：%s\n", path)
		} else {
			fmt.Printf("实例注册不存在（无需移除）：%s\n", path)
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "用法: truss instance list [-json] | register ... | unregister [-data 目录]")
		return 2
	}
}

// instanceRegistryPathForMessage is used by tests/help messages that need the default
// registry location without creating it.
func instanceRegistryPathForMessage() string {
	dir, err := instanceRegistryDir()
	if err != nil {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	return abs
}
