// 本文件（roadmap.go）：`truss roadmap check` —— ROADMAP.md 作为项目唯一事实来源的结构校验（M31）。
//
// truss: v2.5.1-alpha
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

var roadmapVersionRE = regexp.MustCompile(`\*\*v[0-9]+\.[0-9]+\.[0-9]+-(alpha|beta|rc|release)(?:\.[0-9]+)?\*\*`)
var roadmapLinkRE = regexp.MustCompile(`\]\(([^)]+)\)`)

var roadmapRequiredHeadings = []string{
	"## 里程碑",
	"## Workflows",
	"## 决策",
	"## CR / 验收",
	"## 变更记录",
}

// checkRoadmapDir 校验项目根的 ROADMAP.md；返回问题列表（空 = OK）。
func checkRoadmapDir(dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return []string{err.Error()}
	}
	root := abs
	if pjDir, err := project.FindProjectRoot(abs); err == nil {
		root = filepath.Dir(pjDir)
	}
	path := filepath.Join(root, "ROADMAP.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{"ROADMAP.md 不存在或不可读: " + err.Error()}
	}
	text := string(raw)
	var errs []string
	if !strings.HasPrefix(strings.TrimSpace(text), "# ROADMAP") {
		errs = append(errs, "缺少 `# ROADMAP` 标题")
	}
	if !strings.Contains(text, "唯一事实来源") {
		errs = append(errs, "缺少“唯一事实来源”声明")
	}
	if !strings.Contains(text, "- 当前版本：") || !roadmapVersionRE.MatchString(text) {
		errs = append(errs, "缺少合法的 `- 当前版本：**vX.Y.Z-stage**`")
	}
	if !strings.Contains(text, "- 阶段：") {
		errs = append(errs, "缺少 `- 阶段：`")
	}
	if !strings.Contains(text, "- 当前目标：") {
		errs = append(errs, "缺少 `- 当前目标：`")
	}
	for _, h := range roadmapRequiredHeadings {
		if !strings.Contains(text, h) {
			errs = append(errs, "缺少章节 "+h)
		}
	}
	// Workflows 章节里的链接必须指向存在的项目 workflow 文件。
	if i := strings.Index(text, "## Workflows"); i >= 0 {
		sec := text[i:]
		if j := strings.Index(sec[len("## Workflows"):], "\n## "); j >= 0 {
			sec = sec[:len("## Workflows")+j]
		}
		linked := map[string]bool{}
		for _, m := range roadmapLinkRE.FindAllStringSubmatch(sec, -1) {
			target := strings.TrimSpace(strings.SplitN(m[1], "#", 2)[0])
			if target == "" || strings.Contains(target, "://") {
				continue
			}
			linked[filepath.ToSlash(target)] = true
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil {
				errs = append(errs, "Workflow 链接不存在: "+target)
			}
		}
		if pjDir, err := project.FindProjectRoot(abs); err == nil {
			if files, _ := project.ListWorkflowFiles(pjDir); len(files) > 0 {
				for _, wf := range files {
					target := "truss.project/" + wf.Path
					if !linked[target] {
						errs = append(errs, "ROADMAP Workflows 表缺少 workflow: "+wf.ID)
					}
				}
			}
		}
	}
	return errs
}

func workflowDescription(id string) string {
	switch id {
	case "default":
		return "project-check 契约校验"
	case "devnote":
		return "devnote 决策记录（decision agent）"
	case "cr":
		return "CR 评审 / 验收（decision agent/human）"
	case "release":
		return "发布文档 / 批准（decision agent/human）"
	default:
		return "内建 workflow"
	}
}

// addWorkflowRowsToRoadmap 在 ROADMAP.md 的 Workflows 章节追加未列出的 workflow 行。
func addWorkflowRowsToRoadmap(text string, ids []string) string {
	lines := strings.Split(text, "\n")
	start, end := -1, len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) == "## Workflows" {
			start = i
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(lines[j], "## ") {
					end = j
					break
				}
			}
			break
		}
	}
	if start < 0 {
		return text
	}
	sec := strings.Join(lines[start:end], "\n")
	var add []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || strings.Contains(sec, "](truss.project/workflows/"+id+".json)") {
			continue
		}
		add = append(add, fmt.Sprintf("| [%s](truss.project/workflows/%s.json) | %s |", id, id, workflowDescription(id)))
	}
	if len(add) == 0 {
		return text
	}
	lastTable := -1
	for i := start + 1; i < end; i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			lastTable = i
		}
	}
	if lastTable < 0 {
		lastTable = start + 1
	}
	out := append([]string{}, lines[:lastTable+1]...)
	out = append(out, add...)
	out = append(out, lines[lastTable+1:]...)
	return strings.Join(out, "\n")
}

func addWorkflowToRoadmap(root, id string) error {
	p := filepath.Join(root, "ROADMAP.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	updated := addWorkflowRowsToRoadmap(string(raw), []string{id})
	if updated == string(raw) {
		return nil
	}
	return safeWriteExistingTree(root, "ROADMAP.md", []byte(updated), 0o644)
}

func runRoadmap(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" || args[0] != "check" {
		fmt.Fprintln(os.Stderr, "用法: truss roadmap check [-dir 项目目录]")
		return 2
	}
	fs := flag.NewFlagSet("truss roadmap check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("dir", ".", "项目目录")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	abs, _ := filepath.Abs(*dir)
	errs := checkRoadmapDir(*dir)
	if len(errs) > 0 {
		fmt.Fprintln(os.Stderr, "roadmap check: FAIL")
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "  -", e)
		}
		return 1
	}
	fmt.Printf("roadmap check: OK（%s）\n", filepath.Join(abs, "ROADMAP.md"))
	return 0
}
