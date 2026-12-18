// 本文件（project.go）：`truss project check` 子命令。
//
// 职责：调用 internal/project 做离线项目校验，把诊断打印为文本或 JSON。
// 在全局：这是 TWC L1 的第一个用户入口；后续 MCP 治理面复用同一个 internal/project 检查。
//
// 技术路线：诊断以文本逐行输出（ruleId / path / message），-json 输出报告对象供工具读取；
// 有 error 级别诊断时退出码 1，只有 warning 时退出码 0。
//
// truss: v2.0.0-alpha

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/TimeOoout/truss/internal/project"
)

// runProject 处理 `truss project ...` 子命令。
func runProject(args []string) int {
	if len(args) == 0 {
		usageProject()
		return 2
	}
	switch args[0] {
	case "check":
		return runProjectCheck(args[1:])
	default:
		usageProject()
		return 2
	}
}

func usageProject() {
	fmt.Fprintln(os.Stderr, "用法: truss project check [-json] [目录]")
}

func runProjectCheck(args []string) int {
	fs := flag.NewFlagSet("truss project check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	asJSON := fs.Bool("json", false, "以 JSON 输出报告")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		usageProject()
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}

	projectDir, err := project.FindProjectRoot(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "project check:", err)
		return 1
	}
	rep := project.CheckProjectDir(projectDir)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintln(os.Stderr, "project check:", err)
			return 1
		}
	} else if len(rep.Violations) == 0 {
		fmt.Printf("project check: OK（%s，%d 个文件）\n", projectDir, len(rep.Files))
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
