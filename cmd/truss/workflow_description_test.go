// 本文件（workflow_description_test.go）：workflow 用途说明（description）覆盖守卫。
//
// 内建 workflow 模板、项目模板与仓库自举 workflow 都必须带面向用户的用途说明，
// 且带 description 的 workflow 仍必须通过严格 schema 校验。
//
// truss: v2.7.11-alpha

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestBuiltinWorkflowTemplatesHaveDescriptions(t *testing.T) {
	ids := workflowTemplateNames()
	for _, want := range []string{"cr", "devnote", "release"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("内建 workflow 模板缺少 %q，实际 %v", want, ids)
		}
	}
	for _, id := range append([]string{"default"}, ids...) {
		raw, err := workflowTemplateRaw(id)
		if err != nil {
			t.Fatalf("workflowTemplateRaw(%q): %v", id, err)
		}
		dag, vs := project.ParseWorkflowDAG(raw)
		if dag == nil || len(vs) != 0 {
			t.Fatalf("内建 workflow %q 应合法: %v", id, vs)
		}
		if strings.TrimSpace(dag.Description) == "" {
			t.Fatalf("内建 workflow %q 应有用途说明", id)
		}
	}
}

func TestBuiltinProjectTemplateWorkflowsHaveDescriptions(t *testing.T) {
	for id, tpl := range builtinTemplates() {
		for rel, raw := range tpl.Files {
			if !strings.HasPrefix(rel, "workflows/") || !strings.HasSuffix(rel, ".json") {
				continue
			}
			dag, vs := project.ParseWorkflowDAG(raw)
			if dag == nil || len(vs) != 0 {
				t.Fatalf("模板 %q 的 %s 应合法: %v", id, rel, vs)
			}
			if strings.TrimSpace(dag.Description) == "" {
				t.Fatalf("模板 %q 的 %s 应有用途说明", id, rel)
			}
		}
	}
}

func TestRepoWorkflowsHaveDescriptions(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "truss.project", "workflows", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		dag, vs := project.ParseWorkflowDAG(raw)
		if dag == nil || len(vs) != 0 {
			t.Fatalf("仓库 workflow %s 应合法: %v", p, vs)
		}
		if strings.TrimSpace(dag.Description) == "" {
			t.Fatalf("仓库 workflow %s 应有用途说明", p)
		}
		seen[strings.TrimSuffix(filepath.Base(p), ".json")] = true
	}
	for _, id := range []string{"default", "cr", "devnote", "page"} {
		if !seen[id] {
			t.Fatalf("仓库 workflows 缺少 %q: %v", id, seen)
		}
	}
}
