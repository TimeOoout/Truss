// 本文件（projecttemplates_test.go）：项目骨架生成、workflow 行渲染与文件系统 helper 的直接单测。
//
// truss: v2.7.9-alpha

package projecttemplates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestDefaultProjectAndWorkspaceBytes(t *testing.T) {
	var spec map[string]any
	if err := json.Unmarshal(DefaultProjectBytes("demo"), &spec); err != nil {
		t.Fatal(err)
	}
	if spec["schemaVersion"] != "twc/v1" || spec["name"] != "demo" || spec["failurePolicy"] != "abort" {
		t.Fatalf("unexpected project bytes: %v", spec)
	}
	if ws := NewWorkspaceBytes("demo", nil); !strings.Contains(string(ws), `"truss.workspace/v1"`) && !strings.Contains(string(ws), `"schemaVersion"`) {
		t.Fatalf("unexpected workspace bytes: %s", ws)
	}
}

func TestNewProjectFilesRendersAgentAndWorkflows(t *testing.T) {
	wf := []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"project-check","builtin":"project-check"}]}`)
	files, err := NewProjectFiles("demo", []string{"dev"}, nil, false, "hello {{name}}", func(id string) ([]byte, error) {
		if id != "dev" {
			t.Fatalf("unexpected workflow id %q", id)
		}
		return wf, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(files["AGENTS.md"]), string(ManagedAgentsBlock("hello demo")); got != want {
		t.Fatalf("AGENTS.md=%q", got)
	}
	if string(files["truss.project/workflows/dev.json"]) != string(wf) {
		t.Fatal("workflow file not written")
	}
	if !strings.Contains(string(files["ROADMAP.md"]), "truss.project/workflows/dev.json") {
		t.Fatalf("ROADMAP missing workflow row: %s", files["ROADMAP.md"])
	}
	if _, ok := files["truss.project/project.json"]; !ok {
		t.Fatal("project.json missing")
	}
}

func TestNewProjectDefaultWorkflowHasDescription(t *testing.T) {
	files, err := NewProjectFiles("demo", nil, nil, false, "hello {{name}}", func(id string) ([]byte, error) {
		t.Fatalf("unexpected workflow id %q", id)
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := files["truss.project/workflows/default.json"]
	if string(raw) != GovernanceDefaultWorkflowJSON {
		t.Fatalf("默认（governance）workflow 应使用 GovernanceDefaultWorkflowJSON: %s", raw)
	}
	dag, vs := project.ParseWorkflowDAG(raw)
	if dag == nil || len(vs) != 0 {
		t.Fatalf("默认 workflow 应合法: %v", vs)
	}
	if strings.TrimSpace(dag.Description) == "" {
		t.Fatal("默认 workflow 应带用途说明")
	}
	builtins := map[string]bool{}
	for _, n := range dag.Nodes {
		builtins[n.Builtin] = true
	}
	if !builtins["project-check"] || !builtins["mode-boundary"] {
		t.Fatalf("governance 默认 workflow 应含 project-check 与 mode-boundary: %+v", dag.Nodes)
	}
	// DefaultWorkflowJSON 仍是最小兼容预设，不被本次改动改变。
	legacy, lvs := project.ParseWorkflowDAG([]byte(DefaultWorkflowJSON))
	if legacy == nil || len(lvs) != 0 || len(legacy.Nodes) != 1 || legacy.Nodes[0].Builtin != "project-check" {
		t.Fatalf("DefaultWorkflowJSON 应保持最小 project-check 预设: %+v %v", legacy, lvs)
	}
}

func TestWorkflowDescriptionBuiltinFallbacks(t *testing.T) {
	for _, id := range []string{"default", "devnote", "cr", "page", "release"} {
		desc := WorkflowDescription(id)
		if strings.TrimSpace(desc) == "" {
			t.Fatalf("WorkflowDescription(%q) 应有内置回退说明", id)
		}
	}
	if got := WorkflowDescription("custom"); got != "" {
		t.Fatalf("未知 workflow id 应返回空字符串，实际 %q", got)
	}
}

func TestCommitNewDirAndTemplateProjectName(t *testing.T) {
	base := t.TempDir()
	tmp := filepath.Join(base, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(base, "dest")
	if err := commitNewDir(tmp, dest, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("dest not created: %v", err)
	}
	// 目标非空且没有 force 时必须拒绝；force 时通过注入的写入函数落盘。
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := commitNewDir(tmp, dest, false, map[string][]byte{"a": []byte("1")}, func(string, map[string][]byte) error {
		t.Fatal("write should not be called without force")
		return nil
	}); err == nil {
		t.Fatal("non-empty target without force should fail")
	}
	called := false
	if err := commitNewDir(tmp, dest, true, map[string][]byte{"a": []byte("1")}, func(root string, files map[string][]byte) error {
		called = true
		return os.WriteFile(filepath.Join(root, "a"), files["a"], 0o644)
	}); err != nil || !called {
		t.Fatalf("force write failed: called=%v err=%v", called, err)
	}
	if got := templateProjectName("My Project!"); got != "my-project" {
		t.Fatalf("templateProjectName=%q", got)
	}
	if got := templateProjectName(""); got != "project" {
		t.Fatalf("templateProjectName(empty)=%q", got)
	}
}

func TestDefaultProjectBytesModes(t *testing.T) {
	cases := []struct {
		name  string
		modes []string
		want  string
	}{
		{"legacy", nil, "governance"},
		{"empty", []string{""}, "governance"},
		{"explicit", []string{"governance"}, "governance"},
		{"framework", []string{"framework"}, "framework"},
		{"embedded", []string{"embedded"}, "embedded"},
		{"normalized", []string{"  Framework "}, "framework"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var spec map[string]any
			if err := json.Unmarshal(DefaultProjectBytes("demo", tc.modes...), &spec); err != nil {
				t.Fatal(err)
			}
			if spec["developmentMode"] != tc.want {
				t.Fatalf("developmentMode=%v，期望 %s", spec["developmentMode"], tc.want)
			}
			if spec["schemaVersion"] != "twc/v1" || spec["name"] != "demo" || spec["failurePolicy"] != "abort" {
				t.Fatalf("unexpected project bytes: %v", spec)
			}
		})
	}
}

func TestComposeAgents(t *testing.T) {
	base := "# AGENTS.md — {{name}}\r\n\r\nbase line\r\n"
	overlay := "## 开发模式：framework\r\n\r\nframework rule for {{name}}\r\n"
	got := ComposeAgents(base, overlay, "demo")
	want := "# AGENTS.md — demo\n\nbase line\n\n## 开发模式：framework\n\nframework rule for demo\n"
	if got != want {
		t.Fatalf("ComposeAgents=%q，期望 %q", got, want)
	}
	if strings.Contains(got, AgentsBlockBegin) || strings.Contains(got, AgentsBlockEnd) {
		t.Fatalf("ComposeAgents 不应生成托管块标记: %q", got)
	}
	if got := ComposeAgents(base, "", "demo"); got != "# AGENTS.md — demo\n\nbase line\n" {
		t.Fatalf("无 overlay=%q", got)
	}
	if got := ComposeAgents("", "## only overlay {{name}}\n", "demo"); got != "## only overlay demo\n" {
		t.Fatalf("无 base=%q", got)
	}
	if got := ComposeAgents("", "", "demo"); got != "" {
		t.Fatalf("空模板=%q", got)
	}
}

func TestManagedAgentsBlockAndUpsert(t *testing.T) {
	body := "# AGENTS.md — demo\n\nbody\n"
	block := AgentsBlockBegin + "\n# AGENTS.md — demo\n\nbody\n" + AgentsBlockEnd + "\n"
	if got := string(ManagedAgentsBlock(body)); got != block {
		t.Fatalf("ManagedAgentsBlock=%q，期望 %q", got, block)
	}
	// 传入已带一层标记的完整块时不产生第二层标记。
	if got := string(ManagedAgentsBlock(block)); got != block {
		t.Fatalf("ManagedAgentsBlock(block)=%q", got)
	}

	// 没有 AGENTS.md：直接写入托管块。
	got, err := UpsertAgentsBlock("", body)
	if err != nil || string(got) != block {
		t.Fatalf("空 existing: %q err=%v", got, err)
	}

	// 有 AGENTS.md 但没有标记：保留原内容，空行分隔后追加托管块。
	custom := "# 自定义约定\n\n不要覆盖我。\n"
	got, err = UpsertAgentsBlock(custom, body)
	if err != nil {
		t.Fatal(err)
	}
	if gotStr := string(got); !strings.HasPrefix(gotStr, custom+"\n") || !strings.HasSuffix(gotStr, block) {
		t.Fatalf("无标记 existing 应保留原内容并追加托管块: %q", gotStr)
	}
	if strings.Count(string(got), AgentsBlockBegin) != 1 || strings.Count(string(got), AgentsBlockEnd) != 1 {
		t.Fatalf("托管块标记数量不对: %q", got)
	}
	// 原内容末尾没有换行时也要保留内容并补空行。
	got, err = UpsertAgentsBlock("# custom no newline", body)
	if err != nil {
		t.Fatal(err)
	}
	if gotStr := string(got); !strings.HasPrefix(gotStr, "# custom no newline\n\n"+block) {
		t.Fatalf("无结尾换行的 existing=%q", gotStr)
	}

	// 有且仅有一对标记：只替换两标记之间内容，块外文本逐字节保留。
	existing := "前言行\n\n" + AgentsBlockBegin + "\nold body\n" + AgentsBlockEnd + "\n\n尾部自定义\n"
	got, err = UpsertAgentsBlock(existing, body)
	if err != nil {
		t.Fatal(err)
	}
	want := "前言行\n\n" + block + "\n尾部自定义\n"
	if string(got) != want {
		t.Fatalf("替换块内内容=%q，期望 %q", got, want)
	}
	// 再跑一次幂等。
	again, err := UpsertAgentsBlock(string(got), body)
	if err != nil || string(again) != string(got) {
		t.Fatalf("重复 Upsert 应幂等: %q err=%v", again, err)
	}
	// 传完整托管块（带标记）等价于传正文。
	got, err = UpsertAgentsBlock("", block)
	if err != nil || string(got) != block {
		t.Fatalf("完整块输入: %q err=%v", got, err)
	}
	// CRLF 输入规范化为 LF，块外文字内容保留。
	got, err = UpsertAgentsBlock("custom\r\nline\r\n", body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "custom\nline\n\n"+block) {
		t.Fatalf("CRLF existing=%q", got)
	}
}

func TestUpsertAgentsBlockRejectsMalformedMarkers(t *testing.T) {
	body := "new body\n"
	existingCases := map[string]string{
		"only begin":       AgentsBlockBegin + "\nold\n",
		"only end":         "old\n" + AgentsBlockEnd + "\n",
		"end before begin": AgentsBlockEnd + "\nold\n" + AgentsBlockBegin + "\n",
		"duplicate begin":  AgentsBlockBegin + "\n" + AgentsBlockBegin + "\nold\n" + AgentsBlockEnd + "\n",
		"duplicate end":    AgentsBlockBegin + "\nold\n" + AgentsBlockEnd + "\n" + AgentsBlockEnd + "\n",
		"inline marker":    "text " + AgentsBlockBegin + " more\n" + AgentsBlockEnd + "\n",
		"two blocks":       AgentsBlockBegin + "\na\n" + AgentsBlockEnd + "\n" + AgentsBlockBegin + "\nb\n" + AgentsBlockEnd + "\n",
	}
	for name, existing := range existingCases {
		t.Run(name, func(t *testing.T) {
			if _, err := UpsertAgentsBlock(existing, body); err == nil {
				t.Fatalf("畸形标记应拒绝写入: %q", existing)
			}
		})
	}
	managedCases := map[string]string{
		"only begin":   AgentsBlockBegin + "\nno end\n",
		"only end":     "no begin\n" + AgentsBlockEnd + "\n",
		"two blocks":   AgentsBlockBegin + "\nx\n" + AgentsBlockEnd + "\n" + AgentsBlockBegin + "\ny\n" + AgentsBlockEnd + "\n",
		"outer text":   "prefix\n" + AgentsBlockBegin + "\nx\n" + AgentsBlockEnd + "\n",
		"inline begin": "a " + AgentsBlockBegin + " b\n",
	}
	for name, managed := range managedCases {
		t.Run("managed "+name, func(t *testing.T) {
			if _, err := UpsertAgentsBlock("", managed); err == nil {
				t.Fatalf("畸形 managed 应报错: %q", managed)
			}
		})
	}
}

func TestNewProjectFilesFrameworkMode(t *testing.T) {
	agents := AgentTemplates{
		Base: "# AGENTS.md — {{name}}\n\nbase\n",
		Overlays: map[string]string{
			project.DevelopmentModeFramework:  "## framework\n\nrules for {{name}}\n",
			project.DevelopmentModeGovernance: "## governance\n",
			project.DevelopmentModeEmbedded:   "## embedded\n",
		},
	}
	files, err := NewProjectFiles("demo", nil, nil, false, "legacy {{name}}", func(string) ([]byte, error) {
		t.Fatal("不应请求额外 workflow")
		return nil, nil
	}, ProjectOptions{Mode: "framework", Agents: agents})
	if err != nil {
		t.Fatal(err)
	}

	var spec map[string]any
	if err := json.Unmarshal(files["truss.project/project.json"], &spec); err != nil {
		t.Fatal(err)
	}
	if spec["developmentMode"] != "framework" {
		t.Fatalf("framework project.json developmentMode=%v", spec["developmentMode"])
	}

	agentsMD := string(files["AGENTS.md"])
	if !strings.HasPrefix(agentsMD, AgentsBlockBegin+"\n") || !strings.HasSuffix(agentsMD, AgentsBlockEnd+"\n") {
		t.Fatalf("新项目 AGENTS.md 应带托管块: %q", agentsMD)
	}
	if !strings.Contains(agentsMD, "# AGENTS.md — demo") || !strings.Contains(agentsMD, "rules for demo") {
		t.Fatalf("AGENTS.md 应包含 base + framework overlay: %q", agentsMD)
	}
	if strings.Contains(agentsMD, "legacy") {
		t.Fatalf("Agents.Base 应优先于位置参数: %q", agentsMD)
	}

	if string(files["truss.project/architecture.json"]) != FrameworkArchitectureJSON {
		t.Fatalf("framework 应生成 architecture.json 预设: %s", files["truss.project/architecture.json"])
	}
	var arch map[string]any
	if err := json.Unmarshal(files["truss.project/architecture.json"], &arch); err != nil {
		t.Fatal(err)
	}
	if arch["schemaVersion"] != "twc/v1" || arch["mode"] != "framework" {
		t.Fatalf("architecture 预设字段不对: %v", arch)
	}
	for _, field := range []string{"sourceRoots", "layers", "importRules", "sensitivePaths", "decisionPaths", "guards"} {
		if _, ok := arch[field]; !ok {
			t.Fatalf("architecture 预设缺少 %s: %v", field, arch)
		}
	}
	for _, field := range []string{"sensitivePaths", "decisionPaths"} {
		list, _ := arch[field].([]any)
		found := false
		for _, v := range list {
			if v == "truss.project/architecture.json" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s 必须包含 truss.project/architecture.json: %v", field, list)
		}
	}
	guards, _ := arch["guards"].(map[string]any)
	review, _ := guards["review"].(map[string]any)
	if review["maxFiles"] != float64(10) || review["maxChangedLines"] != float64(500) || review["requireOnMilestone"] != true {
		t.Fatalf("guards.review 预设不对: %v", review)
	}
	if _, ok := review["excludePaths"]; !ok {
		t.Fatalf("guards.review 缺 excludePaths: %v", review)
	}
	decision, _ := guards["decision"].(map[string]any)
	if decision["requireOnMilestone"] != true {
		t.Fatalf("guards.decision 预设不对: %v", decision)
	}

	dag, vs := project.ParseWorkflowDAG(files["truss.project/workflows/default.json"])
	if dag == nil || len(vs) != 0 {
		t.Fatalf("framework default workflow 应合法: %v", vs)
	}
	builtins := map[string]bool{}
	for _, n := range dag.Nodes {
		builtins[n.Builtin] = true
	}
	for _, want := range []string{"project-check", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"} {
		if !builtins[want] {
			t.Fatalf("framework default workflow 缺少 builtin %q: %+v", want, dag.Nodes)
		}
	}

	// 生成结果应能直接通过 project check（含 task-25 的 MODE-002/MODE-003 静态校验）。
	root := t.TempDir()
	for rel, raw := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(root, project.DirName)); !rep.OK {
		t.Fatalf("framework 新项目应通过 project check: %v", rep.Violations)
	}
}

func TestNewProjectFilesGovernanceAndCustomAgents(t *testing.T) {
	agents := AgentTemplates{
		Base: "base {{name}}",
		Overlays: map[string]string{
			project.DevelopmentModeGovernance: "gov {{name}}",
			project.DevelopmentModeFramework:  "fw {{name}}",
		},
	}
	files, err := NewProjectFiles("demo", nil, nil, false, "", nil, ProjectOptions{Mode: "governance", Agents: agents})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["truss.project/architecture.json"]; ok {
		t.Fatal("governance 不应生成 architecture.json")
	}
	if string(files["truss.project/workflows/default.json"]) != GovernanceDefaultWorkflowJSON {
		t.Fatalf("governance default workflow 应使用 GovernanceDefaultWorkflowJSON: %s", files["truss.project/workflows/default.json"])
	}
	govDag, govVs := project.ParseWorkflowDAG(files["truss.project/workflows/default.json"])
	if govDag == nil || len(govVs) != 0 {
		t.Fatalf("governance default workflow 应合法: %v", govVs)
	}
	govBuiltins := map[string]bool{}
	for _, n := range govDag.Nodes {
		govBuiltins[n.Builtin] = true
	}
	if !govBuiltins["project-check"] || !govBuiltins["mode-boundary"] {
		t.Fatalf("governance default workflow 应含 project-check 与 mode-boundary: %+v", govDag.Nodes)
	}
	var spec map[string]any
	if err := json.Unmarshal(files["truss.project/project.json"], &spec); err != nil {
		t.Fatal(err)
	}
	if spec["developmentMode"] != "governance" {
		t.Fatalf("governance project.json developmentMode=%v", spec["developmentMode"])
	}
	if got := string(files["AGENTS.md"]); !strings.Contains(got, "base demo\n\ngov demo\n") {
		t.Fatalf("governance AGENTS.md 应含 base + governance overlay: %q", got)
	}

	// --agents 自定义：原样复制、不追加托管块；developmentMode/预设仍按 --mode。
	custom := []byte("# custom agents\nuse my workflow\n")
	files, err = NewProjectFiles("demo", nil, custom, true, "", nil, ProjectOptions{Mode: "framework", Agents: agents})
	if err != nil {
		t.Fatal(err)
	}
	if string(files["AGENTS.md"]) != string(custom) {
		t.Fatalf("自定义 AGENTS 应原样复制: %q", files["AGENTS.md"])
	}
	if strings.Contains(string(files["AGENTS.md"]), AgentsBlockBegin) {
		t.Fatal("自定义 AGENTS 不应追加托管块")
	}
	var fwSpec map[string]any
	if err := json.Unmarshal(files["truss.project/project.json"], &fwSpec); err != nil {
		t.Fatal(err)
	}
	if fwSpec["developmentMode"] != "framework" {
		t.Fatalf("--agents 与 --mode 同用时仍应写 mode: %v", fwSpec["developmentMode"])
	}
	if _, ok := files["truss.project/architecture.json"]; !ok {
		t.Fatal("--mode framework + --agents 仍应生成 architecture.json")
	}

	if _, err := NewProjectFiles("demo", nil, nil, false, "base {{name}}", nil, ProjectOptions{Mode: "bogus"}); err == nil {
		t.Fatal("非法 mode 应报错")
	}
}

func TestNewProjectFilesEmbeddedMode(t *testing.T) {
	agents := AgentTemplates{
		Base: "base {{name}}",
		Overlays: map[string]string{
			project.DevelopmentModeEmbedded: "embedded {{name}}",
		},
	}
	files, err := NewProjectFiles("demo", nil, nil, false, "", nil, ProjectOptions{
		Mode: "embedded", Agents: agents, TrussVersion: "v2.7.12-alpha",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["truss.project/architecture.json"]; ok {
		t.Fatal("embedded 不应生成 framework 的 architecture.json")
	}
	var embed map[string]any
	if err := json.Unmarshal(files["truss.project/embed.json"], &embed); err != nil {
		t.Fatalf("embed.json 非法: %v", err)
	}
	if embed["schemaVersion"] != "twc/v1" || embed["trussVersion"] != "v2.7.12-alpha" || embed["runtimeVariant"] != "cli-only" {
		t.Fatalf("embed.json 预设字段不对: %v", embed)
	}
	dag, vs := project.ParseWorkflowDAG(files["truss.project/workflows/default.json"])
	if dag == nil || len(vs) != 0 {
		t.Fatalf("embedded default workflow 应合法: %v", vs)
	}
	found := false
	for _, n := range dag.Nodes {
		if n.Builtin == "mode-boundary" {
			found = true
		}
	}
	if !found {
		t.Fatalf("embedded default workflow 应包含 mode-boundary: %+v", dag.Nodes)
	}
	if got := string(files["AGENTS.md"]); !strings.Contains(got, "embedded demo") || !strings.HasPrefix(got, AgentsBlockBegin+"\n") {
		t.Fatalf("embedded AGENTS.md 应含 base + overlay 托管块: %q", got)
	}
}

func TestGovernanceDefaultWorkflowIncludesModeBoundary(t *testing.T) {
	// 模式映射：governance/空值使用含 mode-boundary 的 governance 预设；
	// framework/embedded 保持各自预设；非法值由项目校验报 MODE-001，这里回退 governance 预设。
	if got := DefaultWorkflowJSONForMode("governance"); got != GovernanceDefaultWorkflowJSON {
		t.Fatalf("governance 预设不对: %s", got)
	}
	for _, mode := range []string{"", "  Governance  "} {
		if got := DefaultWorkflowJSONForMode(mode); got != GovernanceDefaultWorkflowJSON {
			t.Fatalf("mode %q 应回退 governance 预设: %s", mode, got)
		}
	}
	if got := DefaultWorkflowJSONForMode("framework"); got != FrameworkDefaultWorkflowJSON {
		t.Fatalf("framework 预设不应改变: %s", got)
	}
	if got := DefaultWorkflowJSONForMode("embedded"); got != EmbeddedDefaultWorkflowJSON {
		t.Fatalf("embedded 预设不应改变: %s", got)
	}
	if got := DefaultWorkflowJSONForMode("bogus"); got != GovernanceDefaultWorkflowJSON {
		t.Fatalf("非法 mode 应回退 governance 预设: %s", got)
	}

	dag, vs := project.ParseWorkflowDAG([]byte(GovernanceDefaultWorkflowJSON))
	if dag == nil || len(vs) != 0 {
		t.Fatalf("governance default workflow 应合法: %v", vs)
	}
	if len(dag.Nodes) != 2 || dag.Nodes[0].Builtin != "project-check" || dag.Nodes[1].Builtin != "mode-boundary" {
		t.Fatalf("governance default workflow 节点顺序应为 project-check → mode-boundary: %+v", dag.Nodes)
	}
	if len(dag.Nodes[1].After) != 1 || dag.Nodes[1].After[0] != dag.Nodes[0].ID {
		t.Fatalf("mode-boundary 应 after project-check: %+v", dag.Nodes[1])
	}
	if strings.TrimSpace(dag.Description) == "" {
		t.Fatal("governance default workflow 应带用途说明")
	}

	// governance 新项目骨架加入 architecture.json#governance.forbidTrussRuntime=true 后，
	// default workflow 必须仍包含 mode-boundary（否则 GOV-002 不会执行），且项目静态校验通过。
	files, err := NewProjectFiles("gov-demo", nil, nil, false, "base {{name}}", nil, ProjectOptions{
		Mode: project.DevelopmentModeGovernance,
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(files["truss.project/workflows/default.json"]) != GovernanceDefaultWorkflowJSON {
		t.Fatalf("governance 新项目应生成 GovernanceDefaultWorkflowJSON: %s", files["truss.project/workflows/default.json"])
	}
	files["truss.project/architecture.json"] = []byte(`{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}` + "\n")
	wfDag, wfVs := project.ParseWorkflowDAG(files["truss.project/workflows/default.json"])
	if wfDag == nil || len(wfVs) != 0 {
		t.Fatalf("governance default workflow 应合法: %v", wfVs)
	}
	hasModeBoundary := false
	for _, n := range wfDag.Nodes {
		if n.Builtin == "mode-boundary" {
			hasModeBoundary = true
		}
	}
	if !hasModeBoundary {
		t.Fatalf("forbidTrussRuntime=true 的 governance 新项目 default workflow 必须包含 mode-boundary: %+v", wfDag.Nodes)
	}
	root := t.TempDir()
	for rel, raw := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(root, project.DirName)); !rep.OK {
		t.Fatalf("带 governance.forbidTrussRuntime 配置的 governance 新项目应通过 project check: %v", rep.Violations)
	}
}
