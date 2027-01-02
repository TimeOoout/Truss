package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/internal/services/recordsbuiltins"
)

func TestStandardProjectTemplatesAndWorkflowAddValidateIndex(t *testing.T) {
	root := t.TempDir()
	files, err := newProjectFiles("standard", nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for rel, raw := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code := runWorkflowCommand([]string{"add", "-dir", root, "devnote"}); code != 0 {
		t.Fatalf("workflow add devnote exit=%d", code)
	}
	if code := runWorkflowCommand([]string{"add", "-dir", root, "cr"}); code != 0 {
		t.Fatalf("workflow add cr exit=%d", code)
	}
	if _, _, err := records.LoadRoadmap(root); err != nil {
		t.Fatalf("ROADMAP meta invalid: %v", err)
	}
	devReadme, _ := os.ReadFile(filepath.Join(root, ".devnote", "README.md"))
	if !strings.Contains(string(devReadme), "## 索引（按时间）") || !strings.Contains(string(devReadme), records.DevnoteIndexStart) {
		t.Fatalf("standard devnote README missing index/table: %s", devReadme)
	}
	for _, rel := range []string{
		".devnote/_TEMPLATE.md",
		".codereview/_TEMPLATE/README.md",
		".codereview/_TEMPLATE/RESULT.md",
		".codereview/_TEMPLATE/acceptance.md",
		".codereview/_TEMPLATE/round.json",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing standard template %s: %v", rel, err)
		}
	}
	if err := recordsbuiltins.RunRecordsBuiltin("records-validate", root); err != nil {
		t.Fatalf("new standard project failed records-validate: %v", err)
	}
	if err := recordsbuiltins.RunRecordsBuiltin("index-build", root); err != nil {
		t.Fatalf("new standard project failed index-build: %v", err)
	}
	if err := recordsbuiltins.RunRecordsBuiltin("records-validate", root); err != nil {
		t.Fatalf("records-validate after index-build failed: %v", err)
	}
}

// TestRepositoryRecordsValidate 把仓库自身的 ROADMAP、.devnote、.codereview 与视图纳入
// 与 devnote/cr workflow 相同的 records-validate 门禁，防止记录 schema 漂移只在归档时暴露。
func TestRepositoryRecordsValidate(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if err := recordsbuiltins.RunRecordsBuiltin("records-validate", root); err != nil {
		t.Fatalf("仓库记录未通过 records-validate: %v", err)
	}
}

// TestRepositoryIndexesCurrent 校验仓库自身的 .devnote/README.md、.codereview/README.md
// 与 ROADMAP 决策/轮次表、truss-meta 是否与结构化记录一致；只检查、不写盘。
func TestRepositoryIndexesCurrent(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if err := recordsbuiltins.RunRecordsBuiltin("index-check", root); err != nil {
		t.Fatalf("仓库记录索引未通过 index-check: %v", err)
	}
}
