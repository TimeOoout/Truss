// 本文件（workflows.go）：TWC L1 多 workflow 发现与选择（workflow.dag.json 已移除，不再兼容）。
//
// 布局：truss.project/workflows/<id>.json，一个文件一条 DAG；未指定 id 时仅在唯一时自动选择。
//
// truss: v2.4.0-alpha
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WorkflowFile 是一个可选择的 workflow 定义。
type WorkflowFile struct {
	ID   string `json:"id"`
	Path string `json:"path"` // 相对 truss.project/ 的路径（/ 分隔）
}

// WorkflowRelPath 校验 workflow id 并返回相对 truss.project/ 的路径。
func WorkflowRelPath(id string) (string, error) {
	id = strings.TrimSpace(id)
	if !nameRE.MatchString(id) {
		return "", fmt.Errorf("workflow id %q 非法（需匹配 [a-z0-9][a-z0-9._-]*）", id)
	}
	return "workflows/" + id + ".json", nil
}

// ListWorkflowFiles 列出项目 workflows/*.json（按文件名排序）；结构问题返回诊断。
func ListWorkflowFiles(projectDir string) ([]WorkflowFile, []Violation) {
	var files []WorkflowFile
	var vs []Violation
	dir := filepath.Join(projectDir, "workflows")
	ents, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return files, vs
		}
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
	seen := map[string]string{}
	for _, name := range names {
		id := strings.TrimSuffix(name, ".json")
		rel := "workflows/" + name
		if !nameRE.MatchString(id) {
			vs = append(vs, errV("P-023", rel, fmt.Sprintf("workflow id %q 非法（需匹配 [a-z0-9][a-z0-9._-]*）", id)))
			continue
		}
		if prev, dup := seen[id]; dup {
			vs = append(vs, errV("P-024", rel, fmt.Sprintf("workflow id %q 重复（已有 %s）", id, prev)))
			continue
		}
		seen[id] = rel
		files = append(files, WorkflowFile{ID: id, Path: rel})
	}
	return files, vs
}

// ResolveWorkflow 按显式 id 选择；未指定时仅在 workflows/*.json 唯一时自动选择。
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
	if len(files) == 1 {
		return files[0], nil
	}
	if len(files) == 0 {
		return WorkflowFile{}, fmt.Errorf("找不到 workflow：需要 workflows/<id>.json")
	}
	ids := make([]string, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	return WorkflowFile{}, fmt.Errorf("存在多个 workflow（%s），请用 workflow 参数指定", strings.Join(ids, ", "))
}

// ResolveWorkflowForWrite 用于 planner 写回：零个 workflow 时默认目标是 workflows/default.json；
// 其余规则同 ResolveWorkflow（多个且未指定仍报错）。
func ResolveWorkflowForWrite(projectDir, requested string) (WorkflowFile, error) {
	files, vs := ListWorkflowFiles(projectDir)
	if len(vs) > 0 {
		return WorkflowFile{}, fmt.Errorf("workflow 定义非法: %v", vs)
	}
	requested = strings.TrimSpace(requested)
	if requested != "" {
		return ResolveWorkflow(projectDir, requested)
	}
	if len(files) == 0 {
		return WorkflowFile{ID: "default", Path: "workflows/default.json"}, nil
	}
	return ResolveWorkflow(projectDir, "")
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
