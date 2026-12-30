// 本文件（projecttemplates.go）：新项目/工作区治理骨架的生成核心（0112 slice 4b）。
//
// 内嵌资产（AGENTS 模板、workflow 模板）由调用方传入，服务只做选择、渲染与校验；
// CLI 仍负责参数、输出、文件系统安全写入。
//
// truss: v2.7.9-alpha

package projecttemplates

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

const defaultWorkflowJSON = `{
  "schemaVersion": "twc/v1",
  "nodes": [
    {"id": "project-check", "builtin": "project-check"}
  ]
}
`

// NewWorkspaceBytes 生成 truss.workspace/workspace.json 的初始内容。
func NewWorkspaceBytes(name string, projects []workspace.ProjectRef) []byte {
	spec := workspace.Workspace{
		SchemaVersion: workspace.SchemaVersion,
		Name:          name,
		Description:   name + " workspace（由 truss new 创建）",
		Projects:      projects,
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	return append(raw, '\n')
}

// DefaultProjectBytes 生成最小 truss.project/project.json。
func DefaultProjectBytes(name string) []byte {
	spec := map[string]any{
		"schemaVersion": "twc/v1",
		"name":          name,
		"description":   name + " 项目契约；当前目标/里程碑/验收以 ROADMAP.md 为唯一事实来源",
		"acceptance": []string{
			"truss project check 通过",
			"ROADMAP.md 记录当前目标/里程碑与验证证据",
		},
		"failurePolicy": "abort",
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	return append(raw, '\n')
}

// GovernanceTemplateFiles 返回标准治理记录骨架（空名字/日期占位）。
func GovernanceTemplateFiles() map[string][]byte {
	return records.GovernanceFiles("", "")
}

// NewProjectFiles 组装新项目治理骨架；extraWorkflowIDs 的模板由 workflowRaw 提供。
func NewProjectFiles(name string, extraWorkflowIDs []string, customAgents []byte, hasAgents bool, agentTemplate string, workflowRaw func(id string) ([]byte, error)) (map[string][]byte, error) {
	date := time.Now().Format("2006-01-02")
	roadmapText := string(records.RoadmapTemplate(name, date))
	files := map[string][]byte{
		"truss.project/project.json":           DefaultProjectBytes(name),
		"truss.project/workflows/default.json": []byte(defaultWorkflowJSON),
		"ROADMAP.md":                           []byte(roadmapText),
		".gitignore":                           []byte(".truss/\nruns/\nshared/\n.cache/\n"),
	}
	for rel, raw := range records.GovernanceFiles(name, date) {
		files[rel] = raw
	}
	if hasAgents {
		files["AGENTS.md"] = customAgents
	} else {
		files["AGENTS.md"] = []byte(strings.ReplaceAll(agentTemplate, "{{name}}", name))
	}
	for _, id := range extraWorkflowIDs {
		id = strings.TrimSpace(id)
		if id == "" || id == "default" {
			continue
		}
		raw, err := workflowRaw(id)
		if err != nil {
			return nil, err
		}
		if _, err := project.ParseWorkflowDAG(raw); err != nil {
			return nil, fmt.Errorf("内建 workflow %q 非法: %v", id, err)
		}
		rel := "truss.project/workflows/" + id + ".json"
		if _, exists := files[rel]; exists {
			return nil, fmt.Errorf("workflow 重复: %s", id)
		}
		files[rel] = raw
	}
	roadmapText = AddWorkflowRowsToRoadmap(roadmapText, extraWorkflowIDs)
	files["ROADMAP.md"] = []byte(roadmapText)
	return files, nil
}

// WorkflowDescription 返回内置 workflow 的默认用途说明。
func WorkflowDescription(id string) string {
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

// AddWorkflowRowsToRoadmap 在 ROADMAP.md 的 Workflows 章节追加未列出的 workflow 行。
func AddWorkflowRowsToRoadmap(text string, ids []string) string {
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
		add = append(add, fmt.Sprintf("| [%s](truss.project/workflows/%s.json) | %s |", id, id, WorkflowDescription(id)))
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
