// 本文件（workspace_test.go）：WorkspaceSpec 与 workspace check 的测试。
//
// truss: v2.0.0-alpha

package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

const validProjectJSON = `{
  "schemaVersion": "twc/v1",
  "name": "exam",
  "description": "示例项目",
  "acceptance": ["ok"]
}`

const validWorkflowJSON = `{
  "schemaVersion": "twc/v1",
  "nodes": [{"id": "check", "builtin": "project-check"}]
}`

func hasRule(vs []Violation, rule string) bool {
	for _, v := range vs {
		if v.RuleID == rule {
			return true
		}
	}
	return false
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

func writeProject(t *testing.T, root, projectJSON string) {
	t.Helper()
	writeFile(t, filepath.Join(root, project.DirName, "project.json"), projectJSON)
	writeFile(t, filepath.Join(root, project.DirName, "workflows/default.json"), validWorkflowJSON)
}

func TestParseValidAndRules(t *testing.T) {
	valid := `{
  "schemaVersion": "twc/v1",
  "name": "default",
  "description": "默认工作区",
  "projects": [
    {"id": "exam", "path": "projects/exam"},
    {"id": "ext", "path": "/abs/ext"}
  ],
  "pluginDefaults": {"github.com/timeooout/reader": {"config": {"maxBytes": 1024}}},
  "permissions": ["fs.read"]
}`
	ws, vs := Parse([]byte(valid))
	if len(vs) != 0 {
		t.Fatalf("有效 workspace 不应有诊断: %v", vs)
	}
	if ws.Name != "default" || len(ws.Projects) != 2 || len(ws.PluginDefaults) != 1 {
		t.Fatalf("解析结果不对: %+v", ws)
	}

	cases := []struct {
		name string
		raw  string
		rule string
	}{
		{"schema 错误", `{"schemaVersion":"twc/v2","name":"w","description":"d"}`, "W-001"},
		{"name 非法", `{"schemaVersion":"twc/v1","name":"Bad","description":"d"}`, "W-002"},
		{"缺 description", `{"schemaVersion":"twc/v1","name":"w"}`, "W-003"},
		{"项目 id 重复", `{"schemaVersion":"twc/v1","name":"w","description":"d","projects":[{"id":"a","path":"a"},{"id":"a","path":"b"}]}`, "W-004"},
		{"相对路径逃逸", `{"schemaVersion":"twc/v1","name":"w","description":"d","projects":[{"id":"a","path":"../escape"}]}`, "W-004"},
		{"空路径", `{"schemaVersion":"twc/v1","name":"w","description":"d","projects":[{"id":"a","path":""}]}`, "W-004"},
		{"pluginDefaults config 非对象", `{"schemaVersion":"twc/v1","name":"w","description":"d","pluginDefaults":{"a/b":{"config":"x"}}}`, "W-007"},
		{"pluginDefaults 含疑似密钥", `{"schemaVersion":"twc/v1","name":"w","description":"d","pluginDefaults":{"a/b":{"config":{"apiKey":"x"}}}}`, "W-007"},
		{"permissions 含空串", `{"schemaVersion":"twc/v1","name":"w","description":"d","permissions":[""]}`, "W-008"},
		{"未知字段", `{"schemaVersion":"twc/v1","name":"w","description":"d","extra":1}`, "W-000"},
		{"顶层 null", `null`, "W-000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, vs := Parse([]byte(tc.raw))
			if !hasRule(vs, tc.rule) {
				t.Fatalf("应报 %s，实际: %v", tc.rule, vs)
			}
		})
	}
}

func TestCheckDirAndFindRoot(t *testing.T) {
	root := t.TempDir()
	wsDir := filepath.Join(root, DirName)
	writeFile(t, filepath.Join(wsDir, "workspace.json"), `{
  "schemaVersion": "twc/v1",
  "name": "ws",
  "description": "测试工作区",
  "projects": [{"id": "exam", "path": "projects/exam"}]
}`)
	writeProject(t, filepath.Join(root, "projects", "exam"), validProjectJSON)

	nested := filepath.Join(root, "projects", "exam", "sub")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := FindWorkspaceRoot(nested)
	if err != nil {
		t.Fatalf("FindWorkspaceRoot: %v", err)
	}
	if found != wsDir {
		t.Fatalf("应找到 %s，实际 %s", wsDir, found)
	}

	rep := CheckDir(wsDir)
	if !rep.OK {
		t.Fatalf("有效工作区应通过: %v", rep.Violations)
	}
	if len(rep.Files) != 3 { // workspace.json + project.json + workflows/default.json
		t.Fatalf("应检查 3 个文件，实际 %v", rep.Files)
	}

	// 引用的项目规格非法：级联 project check，路径加 projects/<id>/ 前缀
	writeProject(t, filepath.Join(root, "projects", "exam"),
		`{"schemaVersion":"twc/v1","name":"BadName","description":"d","acceptance":["ok"]}`)
	rep = CheckDir(wsDir)
	if rep.OK || !hasRule(rep.Violations, "P-002") {
		t.Fatalf("应级联报 P-002: %v", rep.Violations)
	}
	prefixed := false
	for _, v := range rep.Violations {
		if v.RuleID == "P-002" && v.Path == "projects/exam/project.json#name" {
			prefixed = true
		}
	}
	if !prefixed {
		t.Fatalf("诊断路径应加 projects/exam/ 前缀: %v", rep.Violations)
	}
	writeProject(t, filepath.Join(root, "projects", "exam"), validProjectJSON)

	// 引用不存在的项目只是 warning（允许先声明后创建），不使工作区失败
	writeFile(t, filepath.Join(wsDir, "workspace.json"), `{
  "schemaVersion": "twc/v1",
  "name": "ws",
  "description": "测试工作区",
  "projects": [{"id": "exam", "path": "projects/exam"}, {"id": "ghost", "path": "projects/ghost"}]
}`)
	rep = CheckDir(wsDir)
	if !rep.OK {
		t.Fatalf("缺项目应只是 warning，工作区仍应通过: %v", rep.Violations)
	}
	foundWarn := false
	for _, v := range rep.Violations {
		if v.RuleID == "W-005" && v.Severity == project.SeverityWarning {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("应报 W-005 警告: %v", rep.Violations)
	}

	// 坏 JSON
	writeFile(t, filepath.Join(wsDir, "workspace.json"), `{`)
	rep = CheckDir(wsDir)
	if rep.OK || !hasRule(rep.Violations, "W-000") {
		t.Fatalf("坏 JSON 应报 W-000: %v", rep.Violations)
	}

	// 找不到工作区
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		if outside, mkErr := os.MkdirTemp(base, "truss-no-workspace-"); mkErr == nil {
			defer os.RemoveAll(outside)
			if _, err := FindWorkspaceRoot(outside); err == nil {
				t.Fatal("没有 truss.workspace 时应报错")
			}
		}
	}
}

func TestEnsureDefault(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data", ".truss")
	wsCfgDir, created, err := EnsureDefault(dataDir)
	if err != nil {
		t.Fatalf("EnsureDefault: %v", err)
	}
	if !created {
		t.Fatal("首次应创建默认工作区")
	}
	wantCfg := filepath.Join(filepath.Dir(dataDir), "workspace", DirName)
	if wsCfgDir != wantCfg {
		t.Fatalf("默认工作区位置不对: %s != %s", wsCfgDir, wantCfg)
	}
	if rep := CheckDir(wsCfgDir); !rep.OK {
		t.Fatalf("新建的默认工作区应通过检查: %v", rep.Violations)
	}
	fi, err := os.Stat(SharedDir(wsCfgDir))
	if err != nil || !fi.IsDir() {
		t.Fatalf("共享区目录应存在: %v", err)
	}

	// 幂等：第二次 created=false
	_, created2, err := EnsureDefault(dataDir)
	if err != nil || created2 {
		t.Fatalf("第二次 EnsureDefault 应幂等: created=%v err=%v", created2, err)
	}

	// 非法配置：返回错误且不覆盖
	cfg := filepath.Join(wsCfgDir, "workspace.json")
	writeFile(t, cfg, `{"schemaVersion":"twc/v1","name":"Bad","description":"d"}`)
	if _, _, err := EnsureDefault(dataDir); err == nil {
		t.Fatal("非法默认工作区配置应报错")
	}
	raw, _ := os.ReadFile(cfg)
	if string(raw) == defaultWorkspaceJSON {
		t.Fatal("不应覆盖用户已有配置")
	}
}

func TestWorkspaceTWCProviderValidation(t *testing.T) {
	raw := []byte(`{"schemaVersion":"twc/v1","name":"ws","description":"d","twc":{"planner":" "}}`)
	_, vs := Parse(raw)
	if !hasRule(vs, "W-009") {
		t.Fatalf("空 twc.planner 应报 W-009: %v", vs)
	}
}
