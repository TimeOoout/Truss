// 本文件（project.go）：`truss project check` 子命令。
//
// 职责：调用 twc/project 做离线项目校验，把诊断打印为文本或 JSON。
// 在全局：这是 TWC L1 的第一个用户入口；后续 MCP 治理面复用同一个 twc/project 检查。
//
// 技术路线：诊断以文本逐行输出（ruleId / path / message），-json 输出报告对象供工具读取；
// 有 error 级别诊断时退出码 1，只有 warning 时退出码 0。
//
// truss: v2.7.12-alpha

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/twc/project"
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
	case "activate":
		return runProjectActivate(args[1:])
	case "init":
		return runProjectInit(args[1:])
	case "mode":
		return runProjectMode(args[1:])
	case "list":
		return runProjectList(args[1:])
	case "remove":
		return runProjectRemove(args[1:])
	default:
		usageProject()
		return 2
	}
}

func usageProject() {
	fmt.Fprintln(os.Stderr, "用法: truss project check [-json] [目录]\n      truss project init [-force] [-template <名字|目录>] [-templates-dir <根>] [-mode <framework|embedded|governance>] [-list] [项目目录]\n      truss project activate [-data 目录] [项目目录]\n      truss project list [-json] [-addr 地址] [-data 目录]\n      truss project remove <project-id | 项目根目录 | project:<id>> [-addr 地址] [-data 目录]\n      truss project mode <framework|embedded|governance> [项目目录]")
}

// runProjectActivate 检查项目引用的插件是否已安装、硬依赖闭包是否可满足（M21）。
func runProjectActivate(args []string) int {
	fs := flag.NewFlagSet("truss project activate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data", defaultDataDir(), "数据目录")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "用法: truss project activate [-data 目录] [项目目录]")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "project activate:", err)
		return 1
	}
	rep := project.CheckProjectDir(pjDir)
	if !rep.OK {
		for _, v := range rep.Violations {
			fmt.Printf("%s %s %s: %s", v.Severity, v.RuleID, v.Path, v.Message)
			fmt.Println()
		}
		return 1
	}
	// 从已通过的检查结果读回规格（CheckProjectDir 已校验过）。
	rawSpec, err1 := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err1 != nil {
		fmt.Fprintln(os.Stderr, "读取项目规格失败")
		return 1
	}
	spec, _ := project.ParseProjectSpec(rawSpec)
	if spec == nil {
		fmt.Fprintln(os.Stderr, "项目规格解析失败")
		return 1
	}
	reg, err := registry.Open(*dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开注册表失败:", err)
		return 1
	}
	var installed []*manifest.Manifest
	for _, rec := range reg.List() {
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr == nil && m != nil {
			installed = append(installed, m)
		}
	}
	var vs []project.Violation
	wfs, _ := project.ListWorkflowFiles(pjDir)
	for _, wf := range wfs {
		_, rawDag, rerr := project.ReadWorkflow(pjDir, wf.ID)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, rerr)
			return 1
		}
		dag, _ := project.ParseWorkflowDAG(rawDag)
		if dag == nil {
			fmt.Fprintln(os.Stderr, "workflow 解析失败:", wf.ID)
			return 1
		}
		vs = append(vs, project.CheckActivationAt(spec, dag, installed, wf.Path)...)
	}
	if len(vs) == 0 {
		fmt.Println("project activate: OK（引用插件与硬依赖闭包已满足）")
		return 0
	}
	for _, v := range vs {
		fmt.Printf("%s %s %s: %s", v.Severity, v.RuleID, v.Path, v.Message)
		fmt.Println()
	}
	return 1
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
