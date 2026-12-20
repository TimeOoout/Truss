// 本文件（workflows.go）：TWC L1 多 workflow 发现与选择。
//
// 布局：旧 workflow.dag.json 保留为默认（id "default"）；可选 workflows/<id>.json 多个命名 workflow。
// 未指定 id 时：有 workflow.dag.json → default；否则唯一 workflows/*.json → 它；否则要求显式选择。
//
// truss: v2.3.2-alpha
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const LegacyWorkflowFile = "workflow.dag.json"

// WorkflowFile 是一个可选择的 workflow 定义。
type WorkflowFile struct {
	ID     string `json:"id"`
	Path   string `json:"path"` // 相对 truss.project/ 的路径（/ 分隔）
	Legacy bool   `json:"legacy,omitempty"`
}

// ListWorkflowFiles 列出项目里的 workflow（legacy 默认 + workflows/*.json 按名排序）。
// 结构问题返回诊断（不读取文件内容）。
func ListWorkflowFiles(projectDir string) ([]WorkflowFile, []Violation) {
	var files []WorkflowFile
	var vs []Violation
	seen := map[string]string{}
	legacy := filepath.Join(projectDir, LegacyWorkflowFile)
	if fi, err := os.Stat(legacy); err == nil && !fi.IsDir() {
		files = append(files, WorkflowFile{ID: "default", Path: LegacyWorkflowFile, Legacy: true})
		seen["default"] = LegacyWorkflowFile
	}
	dir := filepath.Join(projectDir, "workflows")
	ents, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		vs = append(vs, errV("P-000", "workflows", readMsg(err)))
		return files, vs
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		id := strings.TrimSuffix(name, ".json")
		rel := "workflows/" + name
		if !nameRE.MatchString(id) {
			vs = append(vs, errV("P-020", rel, fmt.Sprintf("workflow id %q 非法（需匹配 [a-z0-9][a-z0-9._-]*）", id)))
			continue
		}
		if prev, dup := seen[id]; dup {
			vs = append(vs, errV("P-021", rel, fmt.Sprintf("workflow id %q 重复（已有 %s）", id, prev)))
			continue
		}
		seen[id] = rel
		files = append(files, WorkflowFile{ID: id, Path: rel})
	}
	return files, vs
}

// ResolveWorkflow 按显式 id 或默认规则选一个 workflow。
func ResolveWorkflow(projectDir, requested string) (WorkflowFile, error) {
	files, vs := ListWorkflowFiles(projectDir)
	if len(vs) > 0 {
		return WorkflowFile{}, fmt.Errorf("workflow 定义非法: %v", vs)
	}
	requested = strings.TrimSpace(requested)
	if requested != "" {
		for _, f := range files {
			if f.ID == requested {
				return f, nil
			}
		}
		ids := make([]string, 0, len(files))
		for _, f := range files {
			ids = append(ids, f.ID)
		}
		return WorkflowFile{}, fmt.Errorf("未找到 workflow %q（可用: %s）", requested, strings.Join(ids, ", "))
	}
	for _, f := range files {
		if f.ID == "default" {
			return f, nil
		}
	}
	if len(files) == 1 {
		return files[0], nil
	}
	if len(files) == 0 {
		return WorkflowFile{}, fmt.Errorf("找不到 workflow：需要 workflow.dag.json 或 workflows/<id>.json")
	}
	ids := make([]string, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	return WorkflowFile{}, fmt.Errorf("存在多个 workflow（%s），请用 workflow 参数指定", strings.Join(ids, ", "))
}

// ReadWorkflow 读取选中的 workflow 原文。
func ReadWorkflow(projectDir, requested string) (WorkflowFile, []byte, error) {
	wf, err := ResolveWorkflow(projectDir, requested)
	if err != nil {
		return WorkflowFile{}, nil, err
	}
	raw, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(wf.Path)))
	if err != nil {
		return WorkflowFile{}, nil, fmt.Errorf("读取 workflow %s 失败: %w", wf.ID, err)
	}
	return wf, raw, nil
}
