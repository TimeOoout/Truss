// 本文件（workspace.go）：`truss workspace check` 子命令。
//
// 职责：调用 internal/workspace 做离线工作区校验并输出（文本或 JSON）。
// 在全局：TWC L1 工作区配置的第一个用户入口；后续 MCP 治理面复用同一个检查。
//
// 技术路线：与 `truss project check` 一致的输出与退出码约定；有 error 诊断时退出码 1。
//
// truss: v2.0.0-alpha

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/TimeOoout/truss/internal/workspace"
)

func runWorkspace(args []string) int {
	if len(args) == 0 {
		usageWorkspace()
		return 2
	}
	switch args[0] {
	case "check":
		return runWorkspaceCheck(args[1:])
	default:
		usageWorkspace()
		return 2
	}
}

func usageWorkspace() {
	fmt.Fprintln(os.Stderr, "用法: truss workspace check [-json] [目录]")
}

func runWorkspaceCheck(args []string) int {
	fs := flag.NewFlagSet("truss workspace check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	asJSON := fs.Bool("json", false, "以 JSON 输出报告")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		usageWorkspace()
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}

	wsDir, err := workspace.FindWorkspaceRoot(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "workspace check:", err)
		return 1
	}
	rep := workspace.CheckDir(wsDir)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintln(os.Stderr, "workspace check:", err)
			return 1
		}
	} else if len(rep.Violations) == 0 {
		fmt.Printf("workspace check: OK（%s，%d 个文件）\n", wsDir, len(rep.Files))
	} else {
		for _, v := range rep.Violations {
			fmt.Printf("%s %s %s: %s\n", v.Severity, v.RuleID, v.Path, v.Message)
		}
	}
	if !rep.OK {
		return 1
	}
	return 0
}
