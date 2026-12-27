// 本文件（activate.go）：项目激活期的依赖闭包检查（M21）。
//
// 职责：给定 ProjectSpec / WorkflowDAG 与已安装清单，检查项目引用的插件已安装、版本匹配，
// 且每个引用插件的硬依赖闭包在已安装集合内可满足。
// 在全局：`truss project activate` 的确定性检查；安装期不检查闭包（gate.CheckInstall），激活期在这里报 P-018。
//
// 技术路线：只做离线集合检查，不启动进程；规则号 P-018（诊断形状与 project check 相同）。
//
// truss: v2.0.0-alpha

package project

import (
	"fmt"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// RuleActivation 是激活期依赖闭包检查的规则号。
const RuleActivation = "P-018"

// CheckActivation 检查项目引用插件的安装与硬依赖闭包；installed 是已安装清单。
func CheckActivation(spec *ProjectSpec, dag *WorkflowDAG, installed []*manifest.Manifest) []Violation {
	return CheckActivationAt(spec, dag, installed, "")
}

// CheckActivationAt 与 CheckActivation 相同，但 P-018 的 node path 使用指定的 workflow 文件路径。
func CheckActivationAt(spec *ProjectSpec, dag *WorkflowDAG, installed []*manifest.Manifest, workflowPath string) []Violation {
	var vs []Violation
	add := func(path, msg string) {
		vs = append(vs, Violation{RuleID: RuleActivation, Severity: SeverityError, Path: path, Message: msg})
	}
	byName := map[string][]*manifest.Manifest{}
	for _, m := range installed {
		byName[m.Declared.Name] = append(byName[m.Declared.Name], m)
		if pid := manifest.PluginID(m); pid != m.Declared.Name {
			byName[pid] = append(byName[pid], m)
		}
	}
	find := func(pub, name, ver string) *manifest.Manifest {
		for _, m := range installed {
			if m.Declared.Name != name || m.Declared.Version != ver {
				continue
			}
			if strings.EqualFold(m.Declared.Publisher, pub) {
				return m
			}
		}
		return nil
	}

	ids := make([]string, 0, len(spec.Plugins))
	for id := range spec.Plugins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	roots := make([]*manifest.Manifest, 0, len(ids))
	for _, id := range ids {
		ref := spec.Plugins[id]
		pub, name := "", id
		if i := strings.LastIndex(id, "/"); i >= 0 {
			pub, name = id[:i], id[i+1:]
		}
		m := find(pub, name, ref.Version)
		if m == nil {
			add("project.json#plugins."+id, fmt.Sprintf("项目引用的插件 %s@%s 未安装", id, ref.Version))
			continue
		}
		roots = append(roots, m)
	}

	if dag != nil {
		for i, n := range dag.Nodes {
			if n.Plugin == "" {
				continue
			}
			if _, ok := spec.Plugins[n.Plugin]; !ok {
				path := fmt.Sprintf("workflows#nodes[%d].plugin", i)
				if strings.TrimSpace(workflowPath) != "" {
					path = fmt.Sprintf("%s#nodes[%d].plugin", workflowPath, i)
				}
				add(path,
					fmt.Sprintf("节点引用的插件 %q 未在 project.json 的 plugins 中声明", n.Plugin))
			}
		}
	}

	checked := map[string]bool{}
	var check func(m *manifest.Manifest)
	check = func(m *manifest.Manifest) {
		key := manifest.NodeIDFor(m)
		if checked[key] {
			return
		}
		checked[key] = true
		for _, dep := range m.Declared.Dependencies.Hard {
			r, err := manifest.ParseRange(dep.VersionRange)
			if err != nil {
				add("activation."+key, fmt.Sprintf("插件 %s 的依赖范围非法: %v", m.Declared.Name, err))
				continue
			}
			ok := false
			for _, cand := range byName[dep.Name] {
				v, verr := manifest.ParseVersion(cand.Declared.Version)
				if verr == nil && r.Contains(v) {
					ok = true
					check(cand)
					break
				}
			}
			if !ok {
				add("activation."+key,
					fmt.Sprintf("激活失败：插件 %s 的硬依赖 %q（%s）未安装或版本不满足", m.Declared.Name, dep.Name, dep.VersionRange))
			}
		}
	}
	for _, m := range roots {
		check(m)
	}
	return vs
}
