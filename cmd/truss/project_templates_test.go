// 本文件（project_templates_test.go）：cmd/truss 的模板接口基础单测（CR-141）。
//
// truss: v2.2.0-alpha
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateProjectNameASCII(t *testing.T) {
	cases := map[string]string{
		"café": "caf", "中文项目": "project", "Hello World": "hello-world", "..": "project", "---": "project",
	}
	for in, want := range cases {
		if got := templateProjectName(in); got != want {
			t.Errorf("templateProjectName(%q)=%q, want %q", in, got, want)
		}
		if strings.ContainsAny(templateProjectName(in), "/\\\r\n") {
			t.Errorf("templateProjectName(%q) 含非法字符", in)
		}
	}
}

func TestBuiltinProjectTemplates(t *testing.T) {
	for _, id := range []string{"dev-workflow", "minimal"} {
		tpl, err := loadProjectTemplate(id, "")
		if err != nil {
			t.Fatalf("loadProjectTemplate(%q): %v", id, err)
		}
		for _, f := range []string{"project.json", "workflows/default.json"} {
			if len(tpl.Files[f]) == 0 {
				t.Errorf("模板 %q 缺文件 %q", id, f)
			}
		}
	}
}

func TestTemplateListDedupesAndFilters(t *testing.T) {
	root := t.TempDir()
	valid := filepath.Join(root, "minimal")
	if err := os.MkdirAll(filepath.Join(valid, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"project.json", "workflows/default.json"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(valid, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(valid, f), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "not-a-template"), 0o755); err != nil {
		t.Fatal(err)
	}
	names := templateNames(root)
	if strings.Count(strings.Join(names, "\n"), "minimal") != 1 {
		t.Fatalf("模板列表应去重且只含一个 minimal: %v", names)
	}
	for _, n := range names {
		if n == "not-a-template" {
			t.Fatalf("不含 project.json 的目录不应进模板列表: %v", names)
		}
	}
}

func TestExternalTemplateRejectsNestedOrInvalidWorkflow(t *testing.T) {
	for _, rel := range []string{"workflows/sub/x.json", "workflows/Bad_Name.json"} {
		t.Run(rel, func(t *testing.T) {
			root := t.TempDir()
			pj := filepath.Join(root, "truss.project")
			if err := os.MkdirAll(filepath.Join(pj, "workflows", "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(pj, filepath.FromSlash(rel)), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := loadDirProjectTemplate(root); err == nil {
				t.Fatalf("非法 template workflow %s 应被拒绝", rel)
			}
		})
	}
}
