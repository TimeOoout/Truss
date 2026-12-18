// 本文件（project_init.go）：`truss project init` —— 生成 dev-workflow 的 truss.project 模板（M25）。
//
// 默认模板：check (project-check) → fix (fix/gofmt) → test (go-test) → doc-sync (doc-sync)。
// 只写两个文件；不覆盖已有 truss.project（除非 -force）；不执行任何 workflow。
//
// truss: v2.1.1-alpha
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

//go:embed templates/dev-workflow/truss.project/project.json.tmpl
var devWorkflowProject string

//go:embed templates/dev-workflow/truss.project/workflow.dag.json
var devWorkflowDAG []byte

var _ embed.FS

func runProjectInit(args []string) int {
	fs := flag.NewFlagSet("truss project init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "覆盖已存在的 truss.project")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "用法: truss project init [-force] [项目目录]")
		return 2
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss project init:", err)
		return 1
	}
	pj := filepath.Join(abs, "truss.project")
	if _, err := os.Stat(pj); err == nil && !*force {
		fmt.Fprintf(os.Stderr, "truss project init: %s 已存在（用 -force 覆盖）\n", pj)
		return 1
	}
	if err := os.MkdirAll(pj, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "truss project init:", err)
		return 1
	}
	name := templateProjectName(filepath.Base(abs))
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(strings.ReplaceAll(devWorkflowProject, "{{name}}", name)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "truss project init:", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(pj, "workflow.dag.json"), []byte(devWorkflowDAG), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "truss project init:", err)
		return 1
	}
	fmt.Printf("已创建 %s\n  %s\n  %s\n", pj, filepath.Join(pj, "project.json"), filepath.Join(pj, "workflow.dag.json"))
	return 0
}

func templateProjectName(base string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(base)) {
		if unicode.IsLower(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-._")
	if name == "" {
		return "project"
	}
	return name
}
