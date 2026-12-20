package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

func TestTemplateExportImportRoundTrip(t *testing.T) {
	root := newProjectTestTemp(t)
	src := filepath.Join(root, "srcproj")
	if code := runNewProjectMode([]string{src}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	if code := runWorkflowCommand([]string{"add", "-dir", src, "devnote"}); code != 0 {
		t.Fatalf("workflow add exit=%d", code)
	}
	archive := filepath.Join(root, "roundtrip.truss-template.zip")
	if code := runTemplateExport([]string{"-o", archive, src}); code != 0 {
		t.Fatalf("template export exit=%d", code)
	}
	dst := filepath.Join(root, "copyproj")
	if code := runTemplateImport([]string{archive, dst}); code != 0 {
		t.Fatalf("template import exit=%d", code)
	}
	if rep := project.CheckProjectDir(filepath.Join(dst, "truss.project")); !rep.OK {
		t.Fatalf("imported project check: %v", rep.Violations)
	}
	if rep := workspace.CheckDir(filepath.Join(dst, "truss.workspace")); !rep.OK {
		t.Fatalf("imported workspace check: %v", rep.Violations)
	}
	if _, err := os.Stat(filepath.Join(dst, "truss.project", "workflows", "devnote.json")); err != nil {
		t.Fatalf("template 未带 workflow: %v", err)
	}
	agents, _ := os.ReadFile(filepath.Join(dst, "AGENTS.md"))
	if !strings.Contains(string(agents), "copyproj") || strings.Contains(string(agents), "srcproj") {
		t.Fatalf("AGENTS 未按目标项目名渲染: %s", agents)
	}
	roadmap, _ := os.ReadFile(filepath.Join(dst, "ROADMAP.md"))
	if !strings.Contains(string(roadmap), "copyproj") {
		t.Fatalf("ROADMAP 未按目标项目名渲染: %s", roadmap)
	}
}
