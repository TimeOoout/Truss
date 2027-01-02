// 本文件（project_test.go）：TWC L1 schema 与 project check 的测试。
//
// truss: v2.7.10-alpha

package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

const validSpec = `{
  "schemaVersion": "twc/v1",
  "name": "exam-analysis",
  "description": "读取试卷 → 汇总 → 报告",
  "plugins": {
    "github.com/timeooout/reader": {"version": "1.0.0", "config": {"maxBytes": 1048576}},
    "github.com/timeooout/writer": {"version": "1.0.0"}
  },
  "acceptance": ["报告覆盖全部题目"],
  "permissions": ["fs.read"],
  "failurePolicy": "abort"
}`

const validDAG = `{
  "schemaVersion": "twc/v1",
  "inputs": {"submission": {"type": "string", "description": "submission"}},
  "nodes": [
    {"id": "read", "plugin": "github.com/timeooout/reader", "tool": "ReadNote",
     "inputs": {"file": "${inputs.submission}"}, "timeoutSeconds": 60, "onFailure": "abort"},
    {"id": "write", "plugin": "github.com/timeooout/writer", "tool": "Append", "after": ["read"],
     "inputs": {"text": "${read.output}"}}
  ]
}`

func hasRule(vs []Violation, rule string) bool {
	for _, v := range vs {
		if v.RuleID == rule {
			return true
		}
	}
	return false
}

func TestProjectSpecValid(t *testing.T) {
	spec, vs := ParseProjectSpec([]byte(validSpec))
	if len(vs) != 0 {
		t.Fatalf("有效清单不应有诊断: %v", vs)
	}
	if spec.Name != "exam-analysis" {
		t.Fatalf("name 解析错误: %q", spec.Name)
	}
	if len(spec.Plugins) != 2 || !strings.Contains(string(spec.Plugins["github.com/timeooout/reader"].Config), "maxBytes") {
		t.Fatalf("plugins/config 解析错误: %+v", spec.Plugins)
	}
}

func TestProjectSpecRules(t *testing.T) {
	valid := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`
	if _, vs := ParseProjectSpec([]byte(valid)); len(vs) != 0 {
		t.Fatalf("最小有效清单不应有诊断: %v", vs)
	}
	cases := []struct {
		name string
		raw  string
		rule string
	}{
		{"schemaVersion 错误", `{"schemaVersion":"twc/v2","name":"p","description":"d","acceptance":["ok"]}`, "P-001"},
		{"name 大写", `{"schemaVersion":"twc/v1","name":"BadName","description":"d","acceptance":["ok"]}`, "P-002"},
		{"缺 description", `{"schemaVersion":"twc/v1","name":"p","acceptance":["ok"]}`, "P-003"},
		{"缺 acceptance", `{"schemaVersion":"twc/v1","name":"p","description":"d"}`, "P-006"},
		{"failurePolicy 非法", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"failurePolicy":"explode"}`, "P-007"},
		{"已移除 workspace 字段", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"workspace":{"read":["root"]}}`, "P-000"},
		{"已移除 project outputs 字段", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"outputs":[{"name":"x","type":"file"}]}`, "P-000"},
		{"已移除 project inputs 字段", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"inputs":[{"name":"x","type":"file"}]}`, "P-000"},
		{"插件缺 version", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"a/b":{}}}`, "P-005"},
		{"未知字段", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"extra":1}`, "P-000"},
		{"顶层 null", `null`, "P-000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, vs := ParseProjectSpec([]byte(tc.raw))
			if !hasRule(vs, tc.rule) {
				t.Fatalf("应报 %s，实际: %v", tc.rule, vs)
			}
		})
	}
}

func TestPluginConfigValidation(t *testing.T) {
	base := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"a/b":{"version":"1.0.0"%s}}}`
	cases := []struct {
		name string
		cfg  string
		rule string
	}{
		{"合法对象", `,"config":{"maxBytes":1024,"nested":{"mode":"fast"}}`, ""},
		{"非对象", `,"config":[1,2]`, "P-005"},
		{"疑似密钥", `,"config":{"apiKey":"x"}`, "P-005"},
		{"嵌套疑似密钥", `,"config":{"nested":{"authToken":"x"}}`, "P-005"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(base, "%s", tc.cfg, 1)
			_, vs := ParseProjectSpec([]byte(raw))
			if tc.rule == "" {
				if len(vs) != 0 {
					t.Fatalf("合法配置不应有诊断: %v", vs)
				}
				return
			}
			if !hasRule(vs, tc.rule) {
				t.Fatalf("应报 %s，实际: %v", tc.rule, vs)
			}
		})
	}
}

func TestWorkflowDAGValidAndRules(t *testing.T) {
	if _, vs := ParseWorkflowDAG([]byte(validDAG)); len(vs) != 0 {
		t.Fatalf("有效 workflow 不应有诊断: %v", vs)
	}
	cases := []struct {
		name string
		raw  string
		rule string
	}{
		{"schema 错误", `{"schemaVersion":"truss/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T"}]}`, "P-001"},
		{"没有节点", `{"schemaVersion":"twc/v1","nodes":[]}`, "P-010"},
		{"id 重复", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T"},{"id":"a","plugin":"p/q","tool":"T"}]}`, "P-011"},
		{"id 大写", `{"schemaVersion":"twc/v1","nodes":[{"id":"A","plugin":"p/q","tool":"T"}]}`, "P-011"},
		{"缺 plugin", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","tool":"T"}]}`, "P-012"},
		{"缺 tool", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q"}]}`, "P-012"},
		{"after 不存在", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","after":["z"]}]}`, "P-013"},
		{"after 指向自己", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","after":["a"]}]}`, "P-013"},
		{"环", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","after":["b"]},{"id":"b","plugin":"p/q","tool":"T","after":["a"]}]}`, "P-014"},
		{"onFailure 非法", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","onFailure":"retry"}]}`, "P-015"},
		{"超时为负", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","timeoutSeconds":-1}]}`, "P-016"},
		{"已移除 node slots 字段", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","slots":{"read":["root"]}}]}`, "P-000"},
		{"未知字段", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","foo":1}]}`, "P-000"},
		{"builtin 与 plugin 混用", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","builtin":"go-test","plugin":"p/q","tool":"T"}]}`, "P-012"},
		{"builtin 名非法", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","builtin":"Go Test"}]}`, "P-012"},
		{"builtin 也缺 plugin/tool", `{"schemaVersion":"twc/v1","nodes":[{"id":"a"}]}`, "P-012"},
		{"${<node>.output} 引用非上游节点（声明在前）", `{"schemaVersion":"twc/v1","nodes":[{"id":"b","plugin":"p/q","tool":"T"},{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${b.output}"}}]}`, "P-033"},
		{"${<node>.output} 引用下游节点", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${b.output}"}},{"id":"b","plugin":"p/q","tool":"T","after":["a"]}]}`, "P-033"},
		{"${<node>.output} 自引用", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${a.output}"}}]}`, "P-033"},
		{"${<node>.output} 节点不存在", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${z.output}"}}]}`, "P-033"},
		{"${inputs.name} 未声明", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${inputs.missing}"}}]}`, "P-033"},
		{"引用未整体包裹", `{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${project.root"}}]}`, "P-033"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, vs := ParseWorkflowDAG([]byte(tc.raw))
			if !hasRule(vs, tc.rule) {
				t.Fatalf("应报 %s，实际: %v", tc.rule, vs)
			}
		})
	}
}

func TestWorkflowBuiltinNodeValid(t *testing.T) {
	raw := `{"schemaVersion":"twc/v1","nodes":[
		{"id":"check","builtin":"project-check"},
		{"id":"test","builtin":"go-test","after":["check"],"timeoutSeconds":600}
	]}`
	if _, vs := ParseWorkflowDAG([]byte(raw)); len(vs) != 0 {
		t.Fatalf("builtin 节点应有效: %v", vs)
	}
	// 纯 builtin 的 workflow 不需要 project.plugins 声明（跨文件 P-017 不触发）。
	pj := t.TempDir()
	writeFile(t, filepath.Join(pj, "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeFile(t, filepath.Join(pj, "workflows/default.json"), raw)
	rep := CheckProjectDir(pj)
	if !rep.OK {
		t.Fatalf("builtin workflow 应通过 project check: %v", rep.Violations)
	}
}

func TestWorkflowDAGDescriptionOptionalAndRoundTrip(t *testing.T) {
	withDesc := `{"schemaVersion":"twc/v1","description":"日常改动与发布前门禁：检查契约并跑测试","nodes":[{"id":"check","builtin":"project-check"}]}`
	dag, vs := ParseWorkflowDAG([]byte(withDesc))
	if dag == nil || len(vs) != 0 {
		t.Fatalf("带 description 的 workflow 应合法: %v", vs)
	}
	if dag.Description != "日常改动与发布前门禁：检查契约并跑测试" {
		t.Fatalf("description 未保留: %q", dag.Description)
	}
	raw, err := json.Marshal(dag)
	if err != nil {
		t.Fatal(err)
	}
	again, vs := ParseWorkflowDAG(raw)
	if again == nil || len(vs) != 0 {
		t.Fatalf("带 description 的 workflow 往返后应合法: %s %v", raw, vs)
	}
	if again.Description != dag.Description || len(again.Nodes) != len(dag.Nodes) {
		t.Fatalf("description 往返丢失: %s -> %+v", raw, again)
	}

	withoutDesc := `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`
	legacy, vs := ParseWorkflowDAG([]byte(withoutDesc))
	if legacy == nil || len(vs) != 0 {
		t.Fatalf("旧 workflow（无 description）仍应合法: %v", vs)
	}
	if legacy.Description != "" {
		t.Fatalf("缺省 description 应为空字符串: %q", legacy.Description)
	}
	legacyRaw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacyRaw), `"description"`) {
		t.Fatalf("空 description 不应序列化（omitempty）: %s", legacyRaw)
	}
	if _, vs := ParseWorkflowDAG(legacyRaw); len(vs) != 0 {
		t.Fatalf("无 description 的序列化结果应可回读: %v", vs)
	}

	// description 不改变严格解码：未知字段照旧报 P-000。
	bad := `{"schemaVersion":"twc/v1","description":"d","nodes":[{"id":"a","builtin":"project-check"}],"extra":1}`
	if _, vs := ParseWorkflowDAG([]byte(bad)); !hasRule(vs, "P-000") {
		t.Fatalf("带 description 的未知字段仍应报 P-000: %v", vs)
	}
}

func TestWorkflowInputNameMessageIncludesRule(t *testing.T) {
	raw := `{"schemaVersion":"twc/v1","inputs":{"displayName":{"type":"string"}},"nodes":[{"id":"a","plugin":"p/q","tool":"T"}]}`
	_, vs := ParseWorkflowDAG([]byte(raw))
	found := false
	for _, v := range vs {
		if v.RuleID != "P-030" {
			continue
		}
		found = true
		for _, want := range []string{"^[a-z0-9][a-z0-9._-]*$", "display_name", "camelCase"} {
			if !strings.Contains(v.Message, want) {
				t.Fatalf("P-030 message should mention %q, got %q", want, v.Message)
			}
		}
	}
	if !found {
		t.Fatalf("camelCase input should report P-030, got %v", vs)
	}
	valid := `{"schemaVersion":"twc/v1","inputs":{"display_name":{"type":"string"}},"nodes":[{"id":"a","plugin":"p/q","tool":"T"}]}`
	if _, vs := ParseWorkflowDAG([]byte(valid)); hasRule(vs, "P-030") {
		t.Fatalf("snake_case input should be accepted, got %v", vs)
	}
}

func TestGapAndTemplateSchemas(t *testing.T) {
	validGap := `{"schemaVersion":"twc/v1","id":"gap-x","description":"缺一个清洗能力","inputs":[{"name":"raw","type":"file"}],"capabilityWhitelist":["fs.read"]}`
	if _, vs := ParseGapPluginSpec([]byte(validGap)); len(vs) != 0 {
		t.Fatalf("有效 gap 不应有诊断: %v", vs)
	}
	if _, vs := ParseGapPluginSpec([]byte(`{"schemaVersion":"twc/v1","id":"Bad","description":"d"}`)); !hasRule(vs, "P-034") || hasRule(vs, "P-020") {
		t.Fatalf("大写 gap id 应报 P-034（不复用 P-020）: %v", vs)
	}
	if _, vs := ParseGapPluginSpec([]byte(`{"schemaVersion":"twc/v1","id":"g","description":" "}`)); !hasRule(vs, "P-034") {
		t.Fatalf("空 gap description 应报 P-034: %v", vs)
	}
	if _, vs := ParseGapPluginSpec([]byte(`{"schemaVersion":"twc/v1","id":"g","description":"d","capabilityWhitelist":["fs.read",""]}`)); !hasRule(vs, "P-035") {
		t.Fatalf("capabilityWhitelist 空元素应报 P-035: %v", vs)
	}
	if _, vs := ParseGapPluginSpec([]byte(`{"schemaVersion":"twc/v1","id":"g","description":"d","extra":1}`)); !hasRule(vs, "P-000") {
		t.Fatalf("未知字段应报 P-000: %v", vs)
	}

	validTemplate := `{"schemaVersion":"twc/v1","id":"tpl","version":"1.0.0","compatible":"twc/v1","params":{"limit":{"type":"number","required":true}}}`
	if _, vs := ParseTemplateContract([]byte(validTemplate)); len(vs) != 0 {
		t.Fatalf("有效模板不应有诊断: %v", vs)
	}
	if _, vs := ParseTemplateContract([]byte(`{"schemaVersion":"twc/v1","id":"tpl","version":"1.0.0","params":{"x":{"type":"blob"}}}`)); !hasRule(vs, "P-021") || !hasRule(vs, "P-022") {
		t.Fatalf("缺 compatible 应报 P-021、坏参数应报 P-022: %v", vs)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowInputReferenceTransitiveUpstream(t *testing.T) {
	valid := `{"schemaVersion":"twc/v1","nodes":[
		{"id":"a","plugin":"p/q","tool":"T"},
		{"id":"b","plugin":"p/q","tool":"T","after":["a"],"inputs":{"from_a":"${a.output}"}},
		{"id":"c","plugin":"p/q","tool":"T","after":["b"],"inputs":{"from_a":"${a.output}","from_b":"${b.output}","root":"${project.root}"}}
	]}`
	if _, vs := ParseWorkflowDAG([]byte(valid)); len(vs) != 0 {
		t.Fatalf("after 传递闭包内的上游引用应通过: %v", vs)
	}
}

func TestWorkflowInputReferenceNonUpstreamMessage(t *testing.T) {
	raw := `{"schemaVersion":"twc/v1","nodes":[
		{"id":"b","plugin":"p/q","tool":"T"},
		{"id":"a","plugin":"p/q","tool":"T","inputs":{"x":"${b.output}"}}
	]}`
	_, vs := ParseWorkflowDAG([]byte(raw))
	found := false
	for _, v := range vs {
		if v.RuleID != "P-033" {
			continue
		}
		found = true
		for _, want := range []string{"after", "可达上游"} {
			if !strings.Contains(v.Message, want) {
				t.Fatalf("P-033 message should mention %q, got %q", want, v.Message)
			}
		}
	}
	if !found {
		t.Fatalf("非上游引用应报 P-033, got %v", vs)
	}
}

func TestCheckProjectDirAndFindRoot(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, DirName)
	writeFile(t, filepath.Join(pj, "project.json"), validSpec)
	writeFile(t, filepath.Join(pj, "workflows/default.json"), validDAG)

	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := FindProjectRoot(nested)
	if err != nil {
		t.Fatalf("FindProjectRoot: %v", err)
	}
	if found != pj {
		t.Fatalf("应找到 %s，实际 %s", pj, found)
	}

	rep := CheckProjectDir(pj)
	if !rep.OK {
		t.Fatalf("有效项目应通过: %v", rep.Violations)
	}
	if len(rep.Files) != 2 {
		t.Fatalf("应检查 2 个文件，实际 %v", rep.Files)
	}

	// 可选目录
	writeFile(t, filepath.Join(pj, "gap-plugins", "g1.json"),
		`{"schemaVersion":"twc/v1","id":"g1","description":"缺口"}`)
	writeFile(t, filepath.Join(pj, "templates", "t1.json"),
		`{"schemaVersion":"twc/v1","id":"t1","version":"1.0.0","compatible":"twc/v1"}`)
	rep = CheckProjectDir(pj)
	if !rep.OK || len(rep.Files) != 4 {
		t.Fatalf("可选文件解析失败: %v %v", rep.OK, rep.Violations)
	}

	// 跨文件：workflow 引用了未声明的插件
	writeFile(t, filepath.Join(pj, "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"a","plugin":"p/undeclared","tool":"T"}]}`)
	rep = CheckProjectDir(pj)
	if rep.OK || !hasRule(rep.Violations, "P-017") {
		t.Fatalf("应报 P-017: %v", rep.Violations)
	}

	// 可选文件里的坏 JSON
	writeFile(t, filepath.Join(pj, "workflows/default.json"), validDAG)
	writeFile(t, filepath.Join(pj, "gap-plugins", "bad.json"), `{`)
	rep = CheckProjectDir(pj)
	if rep.OK || !hasRule(rep.Violations, "P-000") {
		t.Fatalf("坏 JSON 应报 P-000: %v", rep.Violations)
	}
	foundBad := false
	for _, v := range rep.Violations {
		if v.RuleID == "P-000" && v.Path == "gap-plugins/bad.json" {
			foundBad = true
		}
	}
	if !foundBad {
		t.Fatalf("诊断路径应指向 gap-plugins/bad.json: %v", rep.Violations)
	}

	// 缺必需文件
	if err := os.Remove(filepath.Join(pj, "workflows/default.json")); err != nil {
		t.Fatal(err)
	}
	rep = CheckProjectDir(pj)
	if rep.OK || !hasRule(rep.Violations, "P-000") {
		t.Fatalf("缺 workflow 应报 P-000: %v", rep.Violations)
	}

	// 找不到项目目录：用用户缓存目录下的孤立临时目录（避免临时目录恰好落在仓库内，
	// 那样向上查找会找到本仓库自己的 truss.project/）。
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		outside, mkErr := os.MkdirTemp(base, "truss-no-project-")
		if mkErr == nil {
			defer os.RemoveAll(outside)
			if _, err := FindProjectRoot(outside); err == nil {
				t.Fatal("没有 truss.project 时应报错")
			}
		}
	}
}

func TestActivationCheck(t *testing.T) {
	spec := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"},
		Plugins: map[string]PluginRef{
			"github.com/timeooout/reader": {Version: "1.0.0"},
			"github.com/timeooout/writer": {Version: "1.0.0"},
		}}
	dag := &WorkflowDAG{SchemaVersion: SchemaVersion, Nodes: []WorkflowNode{
		{ID: "read", Plugin: "github.com/timeooout/reader", Tool: "R"},
	}}
	reader := &manifest.Manifest{Declared: manifest.Declared{Name: "reader", Publisher: "github.com/timeooout", Version: "1.0.0"}}
	writer := &manifest.Manifest{Declared: manifest.Declared{Name: "writer", Publisher: "github.com/timeooout", Version: "1.0.0",
		Dependencies: manifest.Dependencies{Hard: []manifest.Dependency{{Name: "ghost", VersionRange: "1.0.0", OnFailure: "abort"}}}}}
	vs := CheckActivation(spec, dag, []*manifest.Manifest{reader, writer})
	has := false
	for _, v := range vs {
		if v.RuleID == RuleActivation && strings.Contains(v.Message, "ghost") {
			has = true
		}
	}
	if !has {
		t.Fatalf("缺 ghost 依赖应报 P-018: %v", vs)
	}
	// 缺项目引用的插件也应报
	spec2 := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"},
		Plugins: map[string]PluginRef{"github.com/timeooout/missing": {Version: "1.0.0"}}}
	if vs := CheckActivation(spec2, dag, nil); len(vs) == 0 {
		t.Fatal("缺插件应报 P-018")
	}
	_ = json.RawMessage{}
}

func TestProjectPermissionsElementValidation(t *testing.T) {
	raw := []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"permissions":[""]}`)
	_, vs := ParseProjectSpec(raw)
	if !hasRule(vs, "P-019") {
		t.Fatalf("permissions 含空字符串应报 P-019: %v", vs)
	}
}

func TestTWCProviderValidation(t *testing.T) {
	raw := []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"twc":{"planner":""}}`)
	_, vs := ParseProjectSpec(raw)
	if !hasRule(vs, "P-020") {
		t.Fatalf("空 twc.planner 应报 P-020: %v", vs)
	}
}

func TestDevelopmentModeLegacyDefault(t *testing.T) {
	legacy := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`
	spec, vs := ParseProjectSpec([]byte(legacy))
	if spec == nil || len(vs) != 0 {
		t.Fatalf("旧项目缺 developmentMode 应合法: spec=%v vs=%v", spec, vs)
	}
	if spec.DevelopmentMode != "" {
		t.Fatalf("缺省值应保留为空字符串: %q", spec.DevelopmentMode)
	}
	if got := spec.EffectiveDevelopmentMode(); got != DevelopmentModeGovernance {
		t.Fatalf("缺省有效模式应为 governance，实际 %q", got)
	}
	// 空字符串字段同样合法且按 governance 处理。
	empty := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"developmentMode":""}`
	spec, vs = ParseProjectSpec([]byte(empty))
	if spec == nil || len(vs) != 0 {
		t.Fatalf("空 developmentMode 应合法: %v", vs)
	}
	if got := spec.EffectiveDevelopmentMode(); got != DevelopmentModeGovernance {
		t.Fatalf("空字符串有效模式应为 governance，实际 %q", got)
	}
}

func TestDevelopmentModeValidValuesAndNormalization(t *testing.T) {
	cases := []struct {
		raw        string
		normalized string
	}{
		{"framework", DevelopmentModeFramework},
		{" Framework ", DevelopmentModeFramework},
		{"EMBEDDED", DevelopmentModeEmbedded},
		{"governance", DevelopmentModeGovernance},
		{"\\tGovernance\\n", DevelopmentModeGovernance},
	}
	for _, tc := range cases {
		raw := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"developmentMode":"` + tc.raw + `"}`
		spec, vs := ParseProjectSpec([]byte(raw))
		if spec == nil || len(vs) != 0 {
			t.Fatalf("developmentMode=%q 应合法: %v", tc.raw, vs)
		}
		if spec.DevelopmentMode != tc.normalized {
			t.Fatalf("developmentMode=%q 应规范化为 %q，实际 %q", tc.raw, tc.normalized, spec.DevelopmentMode)
		}
		if got := spec.EffectiveDevelopmentMode(); got != tc.normalized {
			t.Fatalf("EffectiveDevelopmentMode=%q，期望 %q", got, tc.normalized)
		}
	}
	if got := (&ProjectSpec{DevelopmentMode: " Framework "}).EffectiveDevelopmentMode(); got != DevelopmentModeFramework {
		t.Fatalf("未规范化字段的 EffectiveDevelopmentMode=%q", got)
	}
	var nilSpec *ProjectSpec
	if got := nilSpec.EffectiveDevelopmentMode(); got != DevelopmentModeGovernance {
		t.Fatalf("nil spec 的有效模式应为 governance，实际 %q", got)
	}
	for _, mode := range []string{DevelopmentModeFramework, DevelopmentModeEmbedded, DevelopmentModeGovernance, ""} {
		if !IsValidDevelopmentMode(mode) {
			t.Fatalf("%q 应合法", mode)
		}
	}
	if IsValidDevelopmentMode("hybrid") {
		t.Fatal("hybrid 不应合法")
	}
	modes := DevelopmentModes()
	if len(modes) != 3 || modes[0] != DevelopmentModeFramework || modes[1] != DevelopmentModeEmbedded || modes[2] != DevelopmentModeGovernance {
		t.Fatalf("DevelopmentModes=%v", modes)
	}
}

func TestDevelopmentModeInvalidReportsMODE001(t *testing.T) {
	for _, bad := range []string{"hybrid", "Framework2", "none", "governance,framwork"} {
		raw := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"developmentMode":"` + bad + `"}`
		spec, vs := ParseProjectSpec([]byte(raw))
		if spec == nil {
			t.Fatalf("非法 mode 仍应能解析出 spec 供诊断: %q", bad)
		}
		if !hasRule(vs, "MODE-001") {
			t.Fatalf("developmentMode=%q 应报 MODE-001，实际: %v", bad, vs)
		}
		found := false
		for _, v := range vs {
			if v.RuleID != "MODE-001" {
				continue
			}
			found = true
			if v.Severity != SeverityError {
				t.Fatalf("MODE-001 应为 error: %v", v)
			}
			if v.Path != "project.json#developmentMode" {
				t.Fatalf("MODE-001 路径应为 project.json#developmentMode，实际 %q", v.Path)
			}
			for _, want := range []string{"framework", "embedded", "governance"} {
				if !strings.Contains(v.Message, want) {
					t.Fatalf("MODE-001 消息应列出可用值 %q: %q", want, v.Message)
				}
			}
		}
		if !found {
			t.Fatalf("缺少 MODE-001 诊断: %v", vs)
		}
	}
}

func TestDevelopmentModeStrictJSONAndRoundTrip(t *testing.T) {
	// 未知字段仍按严格解码报 P-000，不因新增 developmentMode 而放松。
	raw := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"developmentMode":"framework","extra":1}`
	if _, vs := ParseProjectSpec([]byte(raw)); !hasRule(vs, "P-000") {
		t.Fatalf("带 developmentMode 的未知字段仍应报 P-000: %v", vs)
	}
	// 缺省模式序列化时省略字段（旧版可读的缺省形态不额外写出）。
	minimal := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"}}
	encoded, err := json.Marshal(minimal)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "developmentMode") {
		t.Fatalf("空 developmentMode 应 omitempty: %s", encoded)
	}
	// 显式模式可往返。
	withMode := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"}, DevelopmentMode: DevelopmentModeEmbedded}
	encoded, err = json.Marshal(withMode)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(encoded, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["developmentMode"] != DevelopmentModeEmbedded {
		t.Fatalf("序列化 developmentMode=%v", obj["developmentMode"])
	}
	spec, vs := ParseProjectSpec(encoded)
	if spec == nil || len(vs) != 0 || spec.EffectiveDevelopmentMode() != DevelopmentModeEmbedded {
		t.Fatalf("developmentMode 往返失败: spec=%v vs=%v", spec, vs)
	}
}
