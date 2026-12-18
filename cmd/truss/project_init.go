// 本文件（project_init.go）：`truss project init` —— 按模板生成 truss.project（M25）。
//
// 默认内置 dev-workflow（check→fix→test→doc-sync），可选 builtin minimal 或外部目录模板
// （-template <目录> / -templates-dir <根> -template <名字>）；{{name}} 替换为项目名；
// 不覆盖已有 truss.project（除非 -force）；写后跑 project.CheckProjectDir 校验。
//
// truss: v2.1.1-alpha
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/TimeOoout/truss/twc/project"
)

func runProjectInit(args []string) int {
	fs := flag.NewFlagSet("truss project init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "覆盖已存在的 truss.project")
	template := fs.String("template", "dev-workflow", "模板名（内置 dev-workflow / minimal）或模板目录")
	templatesDir := fs.String("templates-dir", "", "外部模板根目录（每子目录一套模板；默认 TRUSS_TEMPLATES_DIR）")
	list := fs.Bool("list", false, "列出可用模板后退出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *list {
		for _, name := range templateNames(*templatesDir) {
			if tpl, ok := builtinTemplates()[name]; ok {
				fmt.Printf("%-12s %s\n", name, tpl.Description)
			} else {
				fmt.Printf("%-12s external\n", name)
			}
		}
		return 0
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "用法: truss project init [-template 名称|目录] [-templates-dir 目录] [-list] [-force] [项目目录]")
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
	tpl, err := loadProjectTemplate(*template, *templatesDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss project init:", err)
		return 1
	}
	pj := filepath.Join(abs, "truss.project")
	if _, err := os.Stat(pj); err == nil && !*force {
		fmt.Fprintf(os.Stderr, "truss project init: %s 已存在（用 -force 覆盖）\n", pj)
		return 1
	}
	name := templateProjectName(filepath.Base(abs))
	names := make([]string, 0, len(tpl.Files))
	for rel := range tpl.Files {
		names = append(names, rel)
	}
	sortStrings(names)
	for _, rel := range names {
		target := filepath.Join(pj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "truss project init:", err)
			return 1
		}
		body := strings.ReplaceAll(string(tpl.Files[rel]), "{{name}}", name)
		if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "truss project init:", err)
			return 1
		}
	}
	rep := project.CheckProjectDir(pj)
	if !rep.OK {
		fmt.Fprintf(os.Stderr, "truss project init: 模板 %s 生成的 truss.project 未通过校验\n", tpl.ID)
		for _, v := range rep.Violations {
			fmt.Printf("%s %s %s: %s\n", v.Severity, v.RuleID, v.Path, v.Message)
		}
		return 1
	}
	fmt.Printf("已创建 %s（模板 %s，%d 个文件）\n", pj, tpl.ID, len(names))
	for _, rel := range names {
		fmt.Printf("  %s\n", filepath.Join(pj, filepath.FromSlash(rel)))
	}
	return 0
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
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
