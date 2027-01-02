// 本文件（check.go）：truss.project 目录的发现与离线 project check。
//
// 本文件负责把 project.json / workflows/*.json / gap-plugins / templates / architecture.json
// 组织成一次完整的离线检查（跨文件规则在这里做，如节点引用的插件必须在项目里声明；
// 架构静态规则与 MODE-002/003 复用 architecture.go 的 CheckArchitecture，与 arch-check 共用）。
// 在全局：`truss project check` 与后续 MCP 的 project check 工具共用这一入口。
//
// 技术路线：只读文件系统 + 纯函数校验；缺失的必需文件是 P-000 错误，可选目录不存在不报错。
// 错误诊断不提前返回——一次给出全部问题，供 LLM / 用户一次修完。
//
// truss: v2.7.12-alpha

package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Report 是一次 project check 的结果。
type Report struct {
	Dir        string      `json:"dir"`
	Files      []string    `json:"files,omitempty"`
	Violations []Violation `json:"violations,omitempty"`
	OK         bool        `json:"ok"`
}

// FindProjectRoot 从 start 向上查找 truss.project 目录（类似 git 找 .git）。
func FindProjectRoot(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	if filepath.Base(abs) == DirName {
		if fi, statErr := os.Stat(abs); statErr == nil && fi.IsDir() {
			return abs, nil
		}
	}
	for {
		cand := filepath.Join(abs, DirName)
		if fi, statErr := os.Stat(cand); statErr == nil && fi.IsDir() {
			return cand, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("找不到 %s 目录（从 %q 向上查）", DirName, start)
		}
		abs = parent
	}
}

// CheckProjectDir 检查一个 truss.project 目录（传 FindProjectRoot 的返回值）。
func CheckProjectDir(projectDir string) Report {
	rep := Report{Dir: projectDir}

	var spec *ProjectSpec
	// 1) project.json（必需）
	if raw, err := os.ReadFile(filepath.Join(projectDir, "project.json")); err != nil {
		rep.Violations = append(rep.Violations, errV("P-000", "project.json", readMsg(err)))
	} else {
		rep.Files = append(rep.Files, "project.json")
		var vs []Violation
		spec, vs = ParseProjectSpec(raw)
		rep.Violations = append(rep.Violations, vs...)
	}

	// 2) workflow 定义：workflows/<id>.json（至少一个）
	workflows, wfVs := ListWorkflowFiles(projectDir)
	rep.Violations = append(rep.Violations, wfVs...)
	if len(workflows) == 0 && len(wfVs) == 0 {
		rep.Violations = append(rep.Violations, errV("P-000", "workflows", "缺少 workflow：需要 workflows/<id>.json"))
	}
	dags := make(map[string]*WorkflowDAG, len(workflows))
	for _, wf := range workflows {
		raw, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(wf.Path)))
		if err != nil {
			rep.Violations = append(rep.Violations, errV("P-000", wf.Path, readMsg(err)))
			continue
		}
		rep.Files = append(rep.Files, wf.Path)
		dag, vs := ParseWorkflowDAG(raw)
		rep.Violations = append(rep.Violations, rePrefix(vs, wf.Path)...)
		if dag != nil {
			dags[wf.ID] = dag
		}
		if dag != nil && spec != nil {
			for i, n := range dag.Nodes {
				if strings.TrimSpace(n.Plugin) == "" {
					continue // builtin 节点不引用插件
				}
				if _, ok := spec.Plugins[n.Plugin]; !ok {
					rep.Violations = append(rep.Violations, errV("P-017",
						fmt.Sprintf("%s#nodes[%d].plugin", wf.Path, i),
						fmt.Sprintf("节点引用的插件 %q 未在 project.json 的 plugins 中声明", n.Plugin)))
				}
			}
		}
	}

	// 3) gap-plugins/*.json（可选）
	rep = checkOptionalDir(rep, projectDir, "gap-plugins", func(prefix string, raw []byte) []Violation {
		_, vs := ParseGapPluginSpec(raw)
		return rePrefix(vs, prefix)
	})
	// 4) templates/*.json（可选）
	rep = checkOptionalDir(rep, projectDir, "templates", func(prefix string, raw []byte) []Violation {
		_, vs := ParseTemplateContract(raw)
		return rePrefix(vs, prefix)
	})

	// 5) framework 架构规则（ARCH-000/001/002）与模式静态一致性（MODE-002/003）：
	// 与 internal/services/archcheck 的 arch-check builtin 共用 CheckArchitecture。
	// 只有 framework 要求 architecture.json；其他模式下该文件存在时仍校验 schema 与静态规则。
	arch := CheckArchitecture(filepath.Dir(projectDir), spec, dags)
	if arch.ArchitecturePresent {
		rep.Files = append(rep.Files, ArchitectureRelPath)
	}
	rep.Violations = append(rep.Violations, arch.Violations...)

	rep.OK = true
	for _, v := range rep.Violations {
		if v.Severity == SeverityError {
			rep.OK = false
			break
		}
	}
	return rep
}

// checkOptionalDir 扫描可选子目录下的 *.json 并执行解析校验。
func checkOptionalDir(rep Report, projectDir, sub string, parse func(prefix string, raw []byte) []Violation) Report {
	dir := filepath.Join(projectDir, sub)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return rep
		}
		rep.Violations = append(rep.Violations, errV("P-000", sub, err.Error()))
		return rep
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		rel := sub + "/" + name
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			rep.Violations = append(rep.Violations, errV("P-000", rel, err.Error()))
			continue
		}
		rep.Files = append(rep.Files, rel)
		rep.Violations = append(rep.Violations, parse(rel, raw)...)
	}
	return rep
}

// rePrefix 把 Parse* 函数里的默认文件名前缀替换为实际相对路径。
func rePrefix(vs []Violation, actual string) []Violation {
	out := make([]Violation, 0, len(vs))
	for _, v := range vs {
		if strings.HasPrefix(v.Path, "workflow.json#") {
			v.Path = actual + strings.TrimPrefix(v.Path, "workflow.json")
		} else if v.Path == "workflow.json" {
			v.Path = actual
		} else if v.RuleID == "P-000" && v.Path == "gap-plugin.json" {
			v.Path = actual
		} else if strings.HasPrefix(v.Path, "gap-plugin.json#") {
			v.Path = actual + strings.TrimPrefix(v.Path, "gap-plugin.json")
		} else if strings.HasPrefix(v.Path, "template.json#") {
			v.Path = actual + strings.TrimPrefix(v.Path, "template.json")
		} else if v.Path == "template.json" {
			v.Path = actual
		}
		out = append(out, v)
	}
	return out
}

func readMsg(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "文件不存在（必需）"
	}
	return "读取失败: " + err.Error()
}
