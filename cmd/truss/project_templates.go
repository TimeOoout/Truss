// 本文件（project_templates.go）：可插拔的 truss project init 模板来源（内嵌 + 外部目录，M25）。
//
// 模板契约：一个目录含 project.json（必须）与 workflows/<id>.json（至少一个），其余文件（如 gap-plugins/*.json）可选；
// 文本中的 {{name}} 在 init 时替换为项目名。内置模板通过 go:embed 随 exe 分发；外部模板可用
// `truss project init -template <目录>` 或 `-templates-dir <根> -template <名字>`（根下每个子目录是一套模板）。
//
// truss: v2.1.1-alpha
package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

//go:embed templates/dev-workflow/truss.project/project.json.tmpl
var devWorkflowProject []byte

//go:embed templates/dev-workflow/truss.project/workflows/default.json
var devWorkflowDAG []byte

//go:embed templates/minimal/truss.project/project.json.tmpl
var minimalProject []byte

//go:embed templates/minimal/truss.project/workflows/default.json
var minimalDAG []byte

type projectTemplate struct {
	ID          string
	Description string
	Files       map[string][]byte
}

func builtinTemplates() map[string]projectTemplate {
	return map[string]projectTemplate{
		"dev-workflow": {
			ID:          "dev-workflow",
			Description: "check → fix → test",
			Files: map[string][]byte{
				"project.json":           devWorkflowProject,
				"workflows/default.json": devWorkflowDAG,
			},
		},
		"minimal": {
			ID:          "minimal",
			Description: "only project-check",
			Files: map[string][]byte{
				"project.json":           minimalProject,
				"workflows/default.json": minimalDAG,
			},
		},
	}
}

func externalTemplatesDir(flagDir string) string {
	if strings.TrimSpace(flagDir) != "" {
		return flagDir
	}
	return strings.TrimSpace(os.Getenv("TRUSS_TEMPLATES_DIR"))
}

func loadProjectTemplate(spec, templatesDir string) (projectTemplate, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		spec = "dev-workflow"
	}
	// 1) 直接目录（含 truss.project/ 或本身就是项目目录）
	if st, err := os.Stat(spec); err == nil && st.IsDir() {
		return loadDirProjectTemplate(spec)
	}
	// 2) 内置
	if tpl, ok := builtinTemplates()[spec]; ok {
		return tpl, nil
	}
	// 3) 外部模板根（-templates-dir 或 TRUSS_TEMPLATES_DIR）下按名字
	if root := externalTemplatesDir(templatesDir); root != "" && !strings.ContainsAny(spec, `/\`) && spec != "." && spec != ".." {
		cand := filepath.Join(root, spec)
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return loadDirProjectTemplate(cand)
		}
	}
	return projectTemplate{}, fmt.Errorf("未知模板 %q（可选内置: %s；也可给目录或用 -templates-dir）", spec, strings.Join(templateNames(templatesDir), ", "))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func templateNames(templatesDir string) []string {
	names := make([]string, 0, len(builtinTemplates()))
	for name := range builtinTemplates() {
		names = append(names, name)
	}
	sort.Strings(names)
	if root := externalTemplatesDir(templatesDir); root != "" {
		if entries, err := os.ReadDir(root); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				cand := filepath.Join(root, e.Name())
				if exists(filepath.Join(cand, "truss.project", "project.json")) || exists(filepath.Join(cand, "project.json")) {
					names = append(names, e.Name())
				}
			}
		}
	}
	sort.Strings(names)
	uniq := names[:0]
	for _, n := range names {
		if len(uniq) == 0 || uniq[len(uniq)-1] != n {
			uniq = append(uniq, n)
		}
	}
	return uniq
}

func loadDirProjectTemplate(dir string) (projectTemplate, error) {
	pj := dir
	if st, err := os.Stat(filepath.Join(dir, "truss.project")); err == nil && st.IsDir() {
		pj = filepath.Join(dir, "truss.project")
	}
	files := map[string][]byte{}
	err := filepath.WalkDir(pj, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("模板含非普通文件: %s", path)
		}
		rel, err := filepath.Rel(pj, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("模板路径非法: %s", path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = raw
		return nil
	})
	if err != nil {
		return projectTemplate{}, fmt.Errorf("读取模板 %s 失败: %w", dir, err)
	}
	if _, ok := files["project.json"]; !ok {
		return projectTemplate{}, fmt.Errorf("模板 %s 缺 project.json", dir)
	}
	hasWorkflow := false
	for rel := range files {
		rest, ok := strings.CutPrefix(rel, "workflows/")
		if !ok || strings.Contains(rest, "/") || !strings.HasSuffix(rest, ".json") {
			continue
		}
		if _, err := project.WorkflowRelPath(strings.TrimSuffix(rest, ".json")); err == nil {
			hasWorkflow = true
			break
		}
	}
	if !hasWorkflow {
		return projectTemplate{}, fmt.Errorf("模板 %s 缺 workflows/<id>.json", dir)
	}
	id := filepath.Base(filepath.Clean(dir))
	if id == "truss.project" {
		id = filepath.Base(filepath.Dir(filepath.Clean(dir)))
	}
	return projectTemplate{ID: id, Description: "external template", Files: files}, nil
}
