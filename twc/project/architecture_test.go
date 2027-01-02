// 本文件（architecture_test.go）：architecture.json v1 严格解析、glob、默认值与静态规则的单元测试。
//
// truss: v2.7.12-alpha

package project

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// validArchitectureJSON 是 0116 §4.1 的完整示例（用于解析、helper 与文件级规则测试）。
const validArchitectureJSON = `{
  "schemaVersion": "twc/v1",
  "mode": "framework",
  "sourceRoots": ["cmd/**", "internal/**", "twc/**", "sdk/**", "plugins/**"],
  "layers": [
    {"id": "core", "paths": ["cmd/**", "internal/**", "twc/**"]},
    {"id": "sdk", "paths": ["sdk/**"]},
    {"id": "plugins", "paths": ["plugins/**"]}
  ],
  "importRules": [
    {
      "from": ["plugins/**", "sdk/**"],
      "forbid": ["github.com/TimeOoout/truss/internal/**"],
      "message": "插件/SDK 只能依赖公开契约，不能 import Truss internal"
    }
  ],
  "sensitivePaths": [
    "truss.project/architecture.json",
    "truss.project/project.json",
    "truss.project/workflows/**",
    "cmd/**",
    "internal/**",
    "sdk/**",
    "twc/**"
  ],
  "decisionPaths": [
    "truss.project/architecture.json",
    "truss.project/workflows/**",
    "sdk/**",
    "internal/contract/**",
    "twc/**"
  ],
  "guards": {
    "review": {
      "baselineRef": "",
      "maxFiles": 10,
      "maxChangedLines": 500,
      "excludePaths": [".codereview/**", ".devnote/**", "docs/**", "ROADMAP.md", "README.md", "dist/**", ".truss/**"],
      "requireOnMilestone": true
    },
    "decision": {
      "requireOnMilestone": true
    }
  }
}`

func TestParseArchitectureSpecValid(t *testing.T) {
	spec, vs := ParseArchitectureSpec([]byte(validArchitectureJSON))
	if len(vs) != 0 {
		t.Fatalf("合法 architecture.json 不应有诊断: %v", vs)
	}
	if spec.SchemaVersion != "twc/v1" || spec.Mode != DevelopmentModeFramework {
		t.Fatalf("顶层字段解析错误: %+v", spec)
	}
	if len(spec.SourceRoots) != 5 || len(spec.Layers) != 3 || len(spec.ImportRules) != 1 {
		t.Fatalf("sourceRoots/layers/importRules 解析错误: %+v", spec)
	}
	if spec.Layers[0].ID != "core" || len(spec.Layers[0].Paths) != 3 {
		t.Fatalf("layers 解析错误: %+v", spec.Layers)
	}
	rule := spec.ImportRules[0]
	if len(rule.From) != 2 || len(rule.Forbid) != 1 || !strings.Contains(rule.Message, "公开契约") {
		t.Fatalf("importRules 解析错误: %+v", rule)
	}
	if spec.Guards == nil || spec.Guards.Review == nil || spec.Guards.Decision == nil {
		t.Fatalf("guards 解析错误: %+v", spec.Guards)
	}
	review := spec.EffectiveReview()
	if review.BaselineRef != "" || review.MaxFiles != 10 || review.MaxChangedLines != 500 || !review.RequireOnMilestone {
		t.Fatalf("review 有效配置错误: %+v", review)
	}
	if !reflect.DeepEqual(review.ExcludePaths, DefaultReviewExcludePaths()) {
		t.Fatalf("默认 excludePaths 不一致: %v", review.ExcludePaths)
	}
	if !spec.DecisionRequiresOnMilestone() || spec.ForbidTrussRuntime() {
		t.Fatalf("decision/forbidTrussRuntime 默认值错误")
	}
}

func TestArchitectureSpecDefaultsAndHelpers(t *testing.T) {
	spec, vs := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1"}`))
	if len(vs) != 0 {
		t.Fatalf("最小 architecture.json 不应有诊断: %v", vs)
	}
	rc := spec.EffectiveReview()
	if rc.MaxFiles != DefaultReviewMaxFiles {
		t.Fatalf("默认 maxFiles 应为 %d，实际 %d", DefaultReviewMaxFiles, rc.MaxFiles)
	}
	if rc.MaxChangedLines != DefaultReviewMaxChangedLines {
		t.Fatalf("默认 maxChangedLines 应为 %d，实际 %d", DefaultReviewMaxChangedLines, rc.MaxChangedLines)
	}
	if DefaultReviewMaxFiles != 10 || DefaultReviewMaxChangedLines != 500 {
		t.Fatalf("默认阈值常量应为 10/500，实际 %d/%d", DefaultReviewMaxFiles, DefaultReviewMaxChangedLines)
	}
	if !rc.RequireOnMilestone || rc.BaselineRef != "" {
		t.Fatalf("默认 review 配置错误: %+v", rc)
	}
	if len(rc.ExcludePaths) != 7 {
		t.Fatalf("默认 excludePaths 应有 7 项，实际 %v", rc.ExcludePaths)
	}
	if !spec.ReviewRequiresOnMilestone() || !spec.DecisionRequiresOnMilestone() {
		t.Fatal("requireOnMilestone 默认应为 true")
	}
	if !rc.Excludes(".codereview/r/round.json") || !rc.Excludes("docs/a.md") || !rc.Excludes("ROADMAP.md") {
		t.Fatalf("默认排除集应命中记录/文档/构建物: %v", rc.ExcludePaths)
	}
	if rc.Excludes("cmd/main.go") || rc.Excludes("internal/a.go") || rc.Excludes("ROADMAPX.md") {
		t.Fatalf("默认排除集不应命中原代码或近似文件名: %v", rc.ExcludePaths)
	}

	// 显式配置覆盖默认值；显式 excludePaths=[] 表示不排除任何路径。
	explicit, vs := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1","mode":"embedded","guards":{
		"review":{"baselineRef":"v1.0.0","maxFiles":3,"maxChangedLines":20,"excludePaths":[],"requireOnMilestone":false},
		"decision":{"requireOnMilestone":false}}}`))
	if len(vs) != 0 {
		t.Fatalf("显式 guards 不应有诊断: %v", vs)
	}
	rc = explicit.EffectiveReview()
	if rc.BaselineRef != "v1.0.0" || rc.MaxFiles != 3 || rc.MaxChangedLines != 20 || rc.RequireOnMilestone {
		t.Fatalf("显式 review 配置未生效: %+v", rc)
	}
	if rc.ExcludePaths == nil || len(rc.ExcludePaths) != 0 {
		t.Fatalf("显式 excludePaths=[] 应表示不排除，实际 %#v", rc.ExcludePaths)
	}
	if rc.Excludes("docs/a.md") {
		t.Fatal("显式 excludePaths=[] 时不应命中 docs/a.md")
	}
	if explicit.ReviewRequiresOnMilestone() || explicit.DecisionRequiresOnMilestone() {
		t.Fatal("显式 requireOnMilestone=false 未生效")
	}

	// nil spec / nil guard 安全回退默认值。
	var nilSpec *ArchitectureSpec
	if got := nilSpec.EffectiveReview(); got.MaxFiles != 10 || got.MaxChangedLines != 500 || !got.RequireOnMilestone {
		t.Fatalf("nil spec 应回退默认 review 配置: %+v", got)
	}
	if !nilSpec.ReviewRequiresOnMilestone() || !nilSpec.DecisionRequiresOnMilestone() || nilSpec.ForbidTrussRuntime() {
		t.Fatal("nil spec 的布尔 helper 默认值错误")
	}
	var nilReview *ReviewGuard
	if nilReview.EffectiveMaxFiles() != 10 || nilReview.EffectiveMaxChangedLines() != 500 || !nilReview.RequireOnMilestoneEnabled() {
		t.Fatal("nil ReviewGuard 应回退默认值")
	}
	if !reflect.DeepEqual(nilReview.EffectiveExcludePaths(), DefaultReviewExcludePaths()) {
		t.Fatalf("nil ReviewGuard 应回退默认 excludePaths: %v", nilReview.EffectiveExcludePaths())
	}

	// DefaultReviewExcludePaths 返回副本：调用方修改不污染包内默认值。
	def := DefaultReviewExcludePaths()
	def[0] = "mutated"
	if DefaultReviewExcludePaths()[0] != ".codereview/**" {
		t.Fatal("DefaultReviewExcludePaths 应返回副本")
	}
	// RequiredFrameworkBuiltins 返回副本且顺序固定。
	req := RequiredFrameworkBuiltins()
	if !reflect.DeepEqual(req, []string{"arch-check", "decision-gate", "review-gate"}) {
		t.Fatalf("必需 builtin 节点列表错误: %v", req)
	}
	req[0] = "mutated"
	if RequiredFrameworkBuiltins()[0] != "arch-check" {
		t.Fatal("RequiredFrameworkBuiltins 应返回副本")
	}
}

func TestArchitectureGovernanceAccepted(t *testing.T) {
	spec, vs := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}`))
	if len(vs) != 0 {
		t.Fatalf("可选 governance 字段应被严格解析接受: %v", vs)
	}
	if !spec.ForbidTrussRuntime() {
		t.Fatal("governance.forbidTrussRuntime 应为 true")
	}
	off, vs := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1","governance":{}}`))
	if len(vs) != 0 || off.ForbidTrussRuntime() {
		t.Fatalf("空 governance 应合法且默认 false: %v %+v", vs, off.Governance)
	}
	// governance 内部同样严格：未知字段报 ARCH-000。
	if _, vs := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1","governance":{"forbidTrussRun":true}}`)); !hasRule(vs, "ARCH-000") {
		t.Fatalf("governance 未知字段应报 ARCH-000: %v", vs)
	}
}

func TestParseArchitectureSpecRules(t *testing.T) {
	base := ArchitectureRelPath
	cases := []struct {
		name     string
		raw      string
		wantPath string
	}{
		{"schemaVersion 错误", `{"schemaVersion":"twc/v2"}`, base + "#schemaVersion"},
		{"缺 schemaVersion", `{"mode":"framework"}`, base + "#schemaVersion"},
		{"未知顶层字段", `{"schemaVersion":"twc/v1","enabled":true}`, base},
		{"顶层 null", `null`, base},
		{"坏 JSON", `{`, base},
		{"JSON 尾随内容", `{"schemaVersion":"twc/v1"} {}`, base},
		{"mode 大小写非法", `{"schemaVersion":"twc/v1","mode":"Framework"}`, base + "#mode"},
		{"mode 非法值", `{"schemaVersion":"twc/v1","mode":"server"}`, base + "#mode"},
		{"sourceRoots 空模式", `{"schemaVersion":"twc/v1","sourceRoots":[""]}`, base + "#sourceRoots[0]"},
		{"sourceRoots 绝对路径", `{"schemaVersion":"twc/v1","sourceRoots":["/cmd/**"]}`, base + "#sourceRoots[0]"},
		{"sourceRoots 越界", `{"schemaVersion":"twc/v1","sourceRoots":["../x"]}`, base + "#sourceRoots[0]"},
		{"sourceRoots 盘符", `{"schemaVersion":"twc/v1","sourceRoots":["C:\\cmd\\**"]}`, base + "#sourceRoots[0]"},
		{"layer id 重复", `{"schemaVersion":"twc/v1","layers":[{"id":"core","paths":["cmd/**"]},{"id":"core","paths":["sdk/**"]}]}`, base + "#layers[1].id"},
		{"layer id 为空", `{"schemaVersion":"twc/v1","layers":[{"id":"","paths":["cmd/**"]}]}`, base + "#layers[0].id"},
		{"layer id 含空白", `{"schemaVersion":"twc/v1","layers":[{"id":"co re","paths":["cmd/**"]}]}`, base + "#layers[0].id"},
		{"layer paths 为空", `{"schemaVersion":"twc/v1","layers":[{"id":"core","paths":[]}]}`, base + "#layers[0].paths"},
		{"layer paths 非法 glob", `{"schemaVersion":"twc/v1","layers":[{"id":"core","paths":["../x"]}]}`, base + "#layers[0].paths[0]"},
		{"layer 未知字段", `{"schemaVersion":"twc/v1","layers":[{"id":"core","paths":["cmd/**"],"owner":"x"}]}`, base},
		{"importRules 缺 from", `{"schemaVersion":"twc/v1","importRules":[{"forbid":["a/**"]}]}`, base + "#importRules[0].from"},
		{"importRules 缺 forbid", `{"schemaVersion":"twc/v1","importRules":[{"from":["plugins/**"]}]}`, base + "#importRules[0].forbid"},
		{"importRules 非法 forbid", `{"schemaVersion":"twc/v1","importRules":[{"from":["plugins/**"],"forbid":["../x"]}]}`, base + "#importRules[0].forbid[0]"},
		{"importRules 未知字段", `{"schemaVersion":"twc/v1","importRules":[{"from":["plugins/**"],"forbid":["a/**"],"severity":"error"}]}`, base},
		{"sensitivePaths 非法", `{"schemaVersion":"twc/v1","sensitivePaths":[""]}`, base + "#sensitivePaths[0]"},
		{"decisionPaths 非法", `{"schemaVersion":"twc/v1","decisionPaths":["/x"]}`, base + "#decisionPaths[0]"},
		{"guards 未知字段 enabled", `{"schemaVersion":"twc/v1","guards":{"review":{"enabled":false}}}`, base},
		{"guards 未知字段", `{"schemaVersion":"twc/v1","guards":{"enabled":false}}`, base},
		{"review 未知字段", `{"schemaVersion":"twc/v1","guards":{"review":{"unknown":1}}}`, base},
		{"decision 不提供 requireAccepted 配置项", `{"schemaVersion":"twc/v1","guards":{"decision":{"requireAccepted":true}}}`, base},
		{"maxFiles 为 0", `{"schemaVersion":"twc/v1","guards":{"review":{"maxFiles":0}}}`, base + "#guards.review.maxFiles"},
		{"maxFiles 为负", `{"schemaVersion":"twc/v1","guards":{"review":{"maxFiles":-1}}}`, base + "#guards.review.maxFiles"},
		{"maxFiles 为浮点", `{"schemaVersion":"twc/v1","guards":{"review":{"maxFiles":1.5}}}`, base},
		{"maxFiles 为字符串", `{"schemaVersion":"twc/v1","guards":{"review":{"maxFiles":"10"}}}`, base},
		{"maxChangedLines 为 0", `{"schemaVersion":"twc/v1","guards":{"review":{"maxChangedLines":0}}}`, base + "#guards.review.maxChangedLines"},
		{"maxChangedLines 为负", `{"schemaVersion":"twc/v1","guards":{"review":{"maxChangedLines":-5}}}`, base + "#guards.review.maxChangedLines"},
		{"excludePaths 非法", `{"schemaVersion":"twc/v1","guards":{"review":{"excludePaths":[".."]}}}`, base + "#guards.review.excludePaths[0]"},
		{"excludePaths 非数组", `{"schemaVersion":"twc/v1","guards":{"review":{"excludePaths":"docs/**"}}}`, base},
		{"requireOnMilestone 非布尔", `{"schemaVersion":"twc/v1","guards":{"review":{"requireOnMilestone":"yes"}}}`, base},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, vs := ParseArchitectureSpec([]byte(tc.raw))
			if len(vs) == 0 {
				t.Fatalf("非法配置应报 ARCH-000，实际无诊断: %s", tc.raw)
			}
			found := false
			for _, v := range vs {
				if v.RuleID != "ARCH-000" || v.Severity != SeverityError {
					t.Fatalf("应只报 ARCH-000 error，实际: %v", vs)
				}
				if v.Path == tc.wantPath {
					found = true
				}
				if !strings.Contains(v.Message, "修复") {
					t.Fatalf("ARCH-000 应含修复建议: %q", v.Message)
				}
			}
			if !found {
				t.Fatalf("期望诊断路径 %q，实际: %v", tc.wantPath, vs)
			}
		})
	}

	// 合法模式值与空 mode 在 schema 层都合法。
	for _, raw := range []string{
		`{"schemaVersion":"twc/v1"}`,
		`{"schemaVersion":"twc/v1","mode":""}`,
		`{"schemaVersion":"twc/v1","mode":"framework"}`,
		`{"schemaVersion":"twc/v1","mode":"embedded"}`,
		`{"schemaVersion":"twc/v1","mode":"governance"}`,
		`{"schemaVersion":"twc/v1","layers":[],"importRules":[],"sensitivePaths":[],"decisionPaths":[],"guards":{}}`,
	} {
		if _, vs := ParseArchitectureSpec([]byte(raw)); len(vs) != 0 {
			t.Fatalf("应合法: %s -> %v", raw, vs)
		}
	}
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		// * 不跨 /，** 任意深度（含 0 段）
		{"cmd/**", "cmd/main.go", true},
		{"cmd/**", "cmd/a/b/c.go", true},
		{"cmd/**", "cmd", true},
		{"cmd/**", "cmdline/main.go", false},
		{"cmd/**", "x/cmd/main.go", false},
		{"**/*.go", "main.go", true},
		{"**/*.go", "a/b/main.go", true},
		{"**/*.go", "a/b/main.txt", false},
		{"internal/**/testdata/**", "internal/foo/testdata/x.txt", true},
		{"internal/**/testdata/**", "internal/testdata/x.txt", true},
		{"internal/**/testdata/**", "internal/a/b/testdata/c/d.txt", true},
		{"internal/**/testdata/**", "internal/a/testdatax/d.txt", false},
		{"*.go", "main.go", true},
		{"*.go", "internal/main.go", false},
		{"docs/*.md", "docs/a.md", true},
		{"docs/*.md", "docs/sub/a.md", false},
		{"truss.project/architecture.json", "truss.project/architecture.json", true},
		{"truss.project/architecture.json", "./truss.project/architecture.json", true},
		{"truss.project/architecture.json", "truss.project/workflows/default.json", false},
		{"truss.project/**", "truss.project/workflows/default.json", true},
		{"a/**/b/**", "a/b/c", true},
		{"a/**/b/**", "a/x/y/b", true},
		{"a/**/b/**", "a/x/y/b/z/w", true},
		{"a/**/b/**", "a/x/y/bx/z", false},
		{"**", "anything/at/all.txt", true},
		{"?", "a", true},
		{"?ore", "core", true},
		{"?ore", "score", false},
		// Windows 反斜杠归一化（模式与路径两侧）
		{"cmd/**", `cmd\a\b.go`, true},
		{`cmd\**`, "cmd/a/b.go", true},
		{`sdk\**\*.go`, `sdk\p\x.go`, true},
		{`truss.project\architecture.json`, "truss.project/architecture.json", true},
		// ./ 与重复斜杠清理
		{"./cmd/**", "cmd/x.go", true},
		{"cmd//**", "cmd/x.go", true},
		{"cmd/**", "./cmd/x.go", true},
		// 非法模式/路径返回 false
		{"", "cmd/x.go", false},
		{"   ", "cmd/x.go", false},
		{"/cmd/**", "cmd/x.go", false},
		{"../cmd/**", "cmd/x.go", false},
		{`C:\cmd\**`, "cmd/x.go", false},
		{"cmd/**", "../cmd/x.go", false},
		{"cmd/**", "/cmd/x.go", false},
		{"cmd/**", "", false},
	}
	for _, tc := range cases {
		if got := MatchGlob(tc.pattern, tc.path); got != tc.want {
			t.Errorf("MatchGlob(%q, %q) = %v，期望 %v", tc.pattern, tc.path, got, tc.want)
		}
	}

	if MatchAnyGlob(nil, "cmd/x.go") {
		t.Error("空模式列表不应匹配")
	}
	if !MatchAnyGlob([]string{"sdk/**", "cmd/**"}, "cmd/x.go") {
		t.Error("MatchAnyGlob 应命中任一模式")
	}
	if MatchAnyGlob([]string{"", "/abs/**", "sdk/**"}, "cmd/x.go") {
		t.Error("MatchAnyGlob 应忽略非法模式且不误报")
	}
}

func TestValidateArchPattern(t *testing.T) {
	ok := []struct{ in, want string }{
		{"cmd/**", "cmd/**"},
		{`cmd\**`, "cmd/**"},
		{"./cmd//**", "cmd/**"},
		{"  truss.project/architecture.json  ", "truss.project/architecture.json"},
		{"a/./b/**", "a/b/**"},
		{`github.com\TimeOoout\truss\internal\**`, "github.com/TimeOoout/truss/internal/**"},
	}
	for _, tc := range ok {
		got, err := ValidateArchPattern(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ValidateArchPattern(%q) = %q, %v；期望 %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "   ", "/cmd/**", "../x", "a/../b", ".", `C:\x`, "C:/x", "a//../b"} {
		if got, err := ValidateArchPattern(bad); err == nil {
			t.Errorf("ValidateArchPattern(%q) 应报错，实际 %q", bad, got)
		}
	}
}

func TestArchitectureSpecPathHelpers(t *testing.T) {
	spec, vs := ParseArchitectureSpec([]byte(validArchitectureJSON))
	if len(vs) != 0 {
		t.Fatalf("fixture 应合法: %v", vs)
	}
	for _, p := range []string{"truss.project/architecture.json", `truss.project\workflows\default.json`, "cmd/x.go", "internal/a/b.go", "sdk/sdk.go", "twc/project/check.go"} {
		if !spec.MatchesSensitivePath(p) {
			t.Errorf("sensitivePaths 应命中 %q", p)
		}
	}
	for _, p := range []string{"docs/a.md", "truss-plugins/p/plugin.json", "plugins/p/main.go"} {
		if spec.MatchesSensitivePath(p) {
			t.Errorf("sensitivePaths 不应命中 %q", p)
		}
	}
	for _, p := range []string{"truss.project/architecture.json", "truss.project/workflows/default.json", "sdk/x.go", "internal/contract/records.go", "twc/project/project.go"} {
		if !spec.MatchesDecisionPath(p) {
			t.Errorf("decisionPaths 应命中 %q", p)
		}
	}
	if spec.MatchesDecisionPath("cmd/main.go") || spec.MatchesDecisionPath("internal/services/devbuiltins/builtins.go") {
		t.Error("decisionPaths 不应命中未声明路径")
	}
	for _, p := range []string{"cmd/main.go", "internal/a.go", "twc/x.go", "sdk/x.go", "plugins/p/main.go"} {
		if !spec.MatchesSourceRoot(p) {
			t.Errorf("sourceRoots 应命中 %q", p)
		}
	}
	if spec.MatchesSourceRoot("docs/a.md") || spec.MatchesSourceRoot("truss-plugins/p/plugin.json") {
		t.Error("sourceRoots 不应命中未声明目录")
	}

	if ids := spec.LayerIDsForPath("cmd/x.go"); !reflect.DeepEqual(ids, []string{"core"}) {
		t.Errorf("cmd/x.go 应只归属 core，实际 %v", ids)
	}
	if ids := spec.LayerIDsForPath("internal/contract/x.go"); !reflect.DeepEqual(ids, []string{"core"}) {
		t.Errorf("internal/contract/x.go 应只归属 core，实际 %v", ids)
	}
	if ids := spec.LayerIDsForPath("sdk/x.go"); !reflect.DeepEqual(ids, []string{"sdk"}) {
		t.Errorf("sdk/x.go 应只归属 sdk，实际 %v", ids)
	}
	if ids := spec.LayerIDsForPath("docs/a.md"); len(ids) != 0 {
		t.Errorf("docs/a.md 不应归属任何 layer，实际 %v", ids)
	}
	// nil spec 安全。
	var nilSpec *ArchitectureSpec
	if nilSpec.MatchesSensitivePath("x") || nilSpec.MatchesDecisionPath("x") || nilSpec.MatchesSourceRoot("x") || nilSpec.LayerIDsForPath("x") != nil {
		t.Error("nil spec 的路径 helper 应返回零值")
	}
}

func TestImportPathForbidden(t *testing.T) {
	cases := []struct {
		pattern string
		imp     string
		want    bool
	}{
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internal/host", true},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internal", true},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internal/a/b/c", true},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internalx/host", false},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/sdk", false},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internal/host", true},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internal", true},
		{"github.com/TimeOoout/truss/internal/", "github.com/TimeOoout/truss/internal/host", true},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internals/x", false},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internal-beta/x", false},
		{"github.com/TimeOoout/truss/*/internal/**", "github.com/TimeOoout/truss/pkg/internal/x", true},
		{"github.com/TimeOoout/truss/*/internal/**", "github.com/TimeOoout/truss/pkg/a/internal/x", false},
		{"example.com/**", "example.com", true},
		{"example.com/**", "example.com.evil/x", false},
		{"", "github.com/x/y", false},
		{"../x", "github.com/x/y", false},
		{"github.com/x/y", "", false},
	}
	for _, tc := range cases {
		if got := importPathForbidden(tc.pattern, tc.imp); got != tc.want {
			t.Errorf("importPathForbidden(%q, %q) = %v，期望 %v", tc.pattern, tc.imp, got, tc.want)
		}
	}
}

func TestExtractGoImports(t *testing.T) {
	src := "package p\n\nimport (\n\t\"fmt\"\n\talias \"github.com/TimeOoout/truss/internal/host\"\n\t_ \"github.com/TimeOoout/truss/sdk\"\n\t`github.com/TimeOoout/truss/twc/project`\n)\n\nimport \"net/http\"\n\nfunc X() {}\n"
	got := extractGoImports("x.go", []byte(src))
	want := []string{
		"fmt",
		"github.com/TimeOoout/truss/internal/host",
		"github.com/TimeOoout/truss/sdk",
		"github.com/TimeOoout/truss/twc/project",
		"net/http",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("import 解析错误:\n got %v\nwant %v", got, want)
	}

	// 没有 import 的合法文件返回空。
	if got := extractGoImports("y.go", []byte("package p\n\nfunc Y() {}\n")); len(got) != 0 {
		t.Fatalf("无 import 文件应为空，实际 %v", got)
	}

	// 语法损坏时退化为逐行扫描（单行 import、别名、raw string 与 import 块）。
	broken := "package p\n\nimport (\n\t\"fmt\"\n\talias \"github.com/TimeOoout/truss/internal/host\" // 注释\n\t`github.com/x/y`\n)\n\nimport \"net/http\"\nimport z \"github.com/z/z\"\n\nfunc broken( {\n"
	got = extractGoImports("broken.go", []byte(broken))
	want = []string{"fmt", "github.com/TimeOoout/truss/internal/host", "github.com/x/y", "net/http", "github.com/z/z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("回退 import 扫描错误:\n got %v\nwant %v", got, want)
	}

	// 单行 import 块。
	got = scanGoImportsFallback([]byte("package p\nimport (\"a/b\"; alias \"c/d\")\n"))
	if !reflect.DeepEqual(got, []string{"a/b", "c/d"}) {
		t.Fatalf("单行 import 块回退扫描错误: %v", got)
	}
}

func TestCheckArchitectureImportsRules(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "plugins", "p", "main.go"),
		"package p\n\nimport (\n\t\"github.com/TimeOoout/truss/internal/host\"\n\t\"github.com/TimeOoout/truss/sdk\"\n)\n")
	writeFile(t, filepath.Join(root, "plugins", "p", "ok.go"), "package p\n")
	// _test.go 不参与 ARCH-001：同模块测试允许使用 internal 做 e2e（与 repocheck 依赖门禁一致）。
	writeFile(t, filepath.Join(root, "plugins", "p", "main_test.go"),
		"package p\n\nimport \"github.com/TimeOoout/truss/internal/host\"\n")
	writeFile(t, filepath.Join(root, "sdk", "sdk.go"),
		"package sdk\n\nimport \"github.com/TimeOoout/truss/internal/contract\"\n")
	writeFile(t, filepath.Join(root, "sdk", "capability_e2e_test.go"),
		"package sdk\n\nimport \"github.com/TimeOoout/truss/internal/adapters/httpapi\"\n")
	// from 未命中的目录不检查。
	writeFile(t, filepath.Join(root, "cmd", "main.go"),
		"package main\n\nimport \"github.com/TimeOoout/truss/internal/host\"\n")
	// 忽略隐藏目录/.truss/.cache/vendor/node_modules。
	for _, dir := range []string{"vendor", "node_modules", ".cache", ".truss", "plugins/.hidden", ".git"} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(dir), "ignored.go"),
			"package x\n\nimport \"github.com/TimeOoout/truss/internal/host\"\n")
	}

	spec, vs := ParseArchitectureSpec([]byte(validArchitectureJSON))
	if len(vs) != 0 {
		t.Fatalf("fixture 应合法: %v", vs)
	}
	got := CheckArchitectureImports(root, spec)
	if len(got) != 2 {
		t.Fatalf("应报 2 条 ARCH-001（plugins/p/main.go、sdk/sdk.go），实际 %d: %v", len(got), got)
	}
	byPath := map[string]Violation{}
	for _, v := range got {
		if v.RuleID != "ARCH-001" || v.Severity != SeverityError {
			t.Fatalf("应只报 ARCH-001 error，实际: %v", v)
		}
		byPath[v.Path] = v
	}
	pluginV, ok := byPath["plugins/p/main.go"]
	if !ok {
		t.Fatalf("缺少 plugins/p/main.go 的违规: %v", got)
	}
	for _, want := range []string{
		"github.com/TimeOoout/truss/internal/host",
		"importRules[0]",
		"github.com/TimeOoout/truss/internal/**",
		"插件/SDK 只能依赖公开契约，不能 import Truss internal",
		"修复：",
	} {
		if !strings.Contains(pluginV.Message, want) {
			t.Errorf("ARCH-001 信息应含 %q，实际 %q", want, pluginV.Message)
		}
	}
	if _, ok := byPath["sdk/sdk.go"]; !ok {
		t.Fatalf("缺少 sdk/sdk.go 的违规: %v", got)
	}
	for _, skip := range []string{"plugins/p/main_test.go", "sdk/capability_e2e_test.go", "cmd/main.go", "vendor/ignored.go", ".cache/ignored.go", "plugins/.hidden/ignored.go"} {
		if _, hit := byPath[skip]; hit {
			t.Errorf("%s 不应被 ARCH-001 命中", skip)
		}
	}

	// 无 importRules 或 nil spec 直接通过。
	if got := CheckArchitectureImports(root, nil); len(got) != 0 {
		t.Fatalf("nil spec 不应报错: %v", got)
	}
	noRules, _ := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1"}`))
	if got := CheckArchitectureImports(root, noRules); len(got) != 0 {
		t.Fatalf("无 importRules 不应报错: %v", got)
	}

	// 非 Go 文件与未匹配 forbid 的 import 不报。
	root2 := t.TempDir()
	writeFile(t, filepath.Join(root2, "plugins", "p", "main.go"), "package p\n\nimport \"github.com/TimeOoout/truss/sdk\"\n")
	writeFile(t, filepath.Join(root2, "plugins", "p", "data.json"), `{"import":"github.com/TimeOoout/truss/internal/host"}`)
	if got := CheckArchitectureImports(root2, spec); len(got) != 0 {
		t.Fatalf("允许的 import 不应报错: %v", got)
	}
}

func TestCheckArchitectureLayersRules(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cmd", "main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "sdk", "sdk.go"), "package sdk\n")
	writeFile(t, filepath.Join(root, "plugins", "p", "main.go"), "package p\n")
	writeFile(t, filepath.Join(root, "docs", "readme.md"), "docs\n")
	writeFile(t, filepath.Join(root, "orphan", "x.go"), "package orphan\n")
	writeFile(t, filepath.Join(root, "overlap", "x.go"), "package overlap\n")
	writeFile(t, filepath.Join(root, ".hidden", "x.go"), "package hidden\n") // 隐藏目录不参与扫描

	raw := `{
	  "schemaVersion": "twc/v1",
	  "sourceRoots": ["cmd/**", "sdk/**", "plugins/**", "orphan/**", "overlap/**", "notthere/**", ".hidden/**"],
	  "layers": [
	    {"id": "core", "paths": ["cmd/**", "overlap/**"]},
	    {"id": "sdk", "paths": ["sdk/**", "overlap/**"]},
	    {"id": "plugins", "paths": ["plugins/**"]}
	  ]
	}`
	spec, vs := ParseArchitectureSpec([]byte(raw))
	if len(vs) != 0 {
		t.Fatalf("schema 应合法（重叠由 ARCH-002 报）: %v", vs)
	}
	got := CheckArchitectureLayers(root, spec)
	if len(got) != 2 {
		t.Fatalf("应报 2 条 ARCH-002（overlap 重叠 + orphan 未归属；notthere 命中 sourceRoots 但无文件不报），实际 %d: %v", len(got), got)
	}
	byPath := map[string]Violation{}
	for _, v := range got {
		if v.RuleID != "ARCH-002" || v.Severity != SeverityError {
			t.Fatalf("应只报 ARCH-002 error，实际: %v", v)
		}
		byPath[v.Path] = v
	}
	overlap, ok := byPath["overlap/x.go"]
	if !ok {
		t.Fatalf("缺少 overlap/x.go 的重叠违规: %v", got)
	}
	for _, want := range []string{"多个 layer", "core", "sdk", "修复：", "layers[].paths"} {
		if !strings.Contains(overlap.Message, want) {
			t.Errorf("重叠违规信息应含 %q，实际 %q", want, overlap.Message)
		}
	}
	orphan, ok := byPath["orphan/x.go"]
	if !ok {
		t.Fatalf("缺少 orphan/x.go 的未归属违规: %v", got)
	}
	for _, want := range []string{"sourceRoots", "未归属任何 layer", "修复："} {
		if !strings.Contains(orphan.Message, want) {
			t.Errorf("未归属违规信息应含 %q，实际 %q", want, orphan.Message)
		}
	}
	for _, fine := range []string{"cmd/main.go", "sdk/sdk.go", "plugins/p/main.go", "docs/readme.md", ".hidden/x.go"} {
		if _, hit := byPath[fine]; hit {
			t.Errorf("%s 不应报 ARCH-002", fine)
		}
	}

	// 未声明 sourceRoots 时只检查 layer 重叠，不要求所有文件归属。
	onlyOverlap := `{"schemaVersion":"twc/v1","layers":[{"id":"a","paths":["**"]},{"id":"b","paths":["overlap/**"]}]}`
	spec2, vs := ParseArchitectureSpec([]byte(onlyOverlap))
	if len(vs) != 0 {
		t.Fatalf("schema 应合法: %v", vs)
	}
	got2 := CheckArchitectureLayers(root, spec2)
	if len(got2) != 1 || got2[0].Path != "overlap/x.go" {
		t.Fatalf("无 sourceRoots 时只应报 overlap/x.go 重叠，实际: %v", got2)
	}
	for _, want := range []string{"a", "b", "多个 layer"} {
		if !strings.Contains(got2[0].Message, want) {
			t.Errorf("重叠违规信息应含 %q，实际 %q", want, got2[0].Message)
		}
	}

	// sourceRoots 声明的目录不存在时不误伤；没有文件时也不报。
	empty := t.TempDir()
	spec3, _ := ParseArchitectureSpec([]byte(`{"schemaVersion":"twc/v1","sourceRoots":["cmd/**","sdk/**"],"layers":[{"id":"core","paths":["cmd/**"]}]}`))
	if got := CheckArchitectureLayers(empty, spec3); len(got) != 0 {
		t.Fatalf("空项目不应因 sourceRoots 报错: %v", got)
	}
	if got := CheckArchitectureLayers(root, nil); len(got) != 0 {
		t.Fatalf("nil spec 不应报错: %v", got)
	}
}
