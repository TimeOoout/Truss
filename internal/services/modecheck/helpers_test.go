// 本文件（helpers_test.go）：modecheck 测试的临时项目夹具与断言辅助。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/workflow"
)

// validEmbedJSON 是一份合法的 embedded v1 配置（含可选 lifecycle）。
const validEmbedJSON = `{"schemaVersion":"twc/v1","trussVersion":"v2.7.12-alpha","runtimeVariant":"cli-only","dataDir":"truss-embed-data","port":0,"lifecycle":{"start":"on-demand","stop":"graceful"}}`

// projectJSON 生成包含（或省略）developmentMode 的最小项目规格。
func projectJSON(mode string) string {
	if mode == "" {
		return `{"schemaVersion":"twc/v1","name":"fixture","description":"modecheck fixture","acceptance":["ok"]}`
	}
	return fmt.Sprintf(`{"schemaVersion":"twc/v1","name":"fixture","description":"modecheck fixture","acceptance":["ok"],"developmentMode":%q}`, mode)
}

// writeFixtureFile 在 root 下按 `/` 分隔的相对路径写入文件（Windows 下经 FromSlash 转换）。
func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// newProject 创建带 truss.project/project.json 的临时项目根。
func newProject(t *testing.T, mode string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, projectFileRel, projectJSON(mode))
	return root
}

// goSource 生成只包含 import 声明的 Go 源文件（parser ImportsOnly 可解析，无需编译）。
func goSource(imports ...string) string {
	var b strings.Builder
	b.WriteString("package fixture\n\n")
	if len(imports) == 0 {
		b.WriteString("func init() {}\n")
		return b.String()
	}
	b.WriteString("import (\n")
	for _, imp := range imports {
		fmt.Fprintf(&b, "\t_ %q\n", imp)
	}
	b.WriteString(")\n")
	return b.String()
}

// callModeBoundary 通过 Builtins() 注册的 mode-boundary 调用检查，覆盖接线路径。
func callModeBoundary(t *testing.T, root string) (json.RawMessage, error) {
	t.Helper()
	fn := Builtins()[BuiltinName]
	if fn == nil {
		t.Fatalf("Builtins() 未注册 %q", BuiltinName)
	}
	return fn(context.Background(), workflow.Env{ProjectRoot: root})
}

// hasViolation 报告违规列表是否存在满足全部非空条件的条目。
func hasViolation(vs []Violation, ruleID, pathSubstr, msgSubstr string) bool {
	for _, v := range vs {
		if ruleID != "" && v.RuleID != ruleID {
			continue
		}
		if pathSubstr != "" && !strings.Contains(v.Path, pathSubstr) {
			continue
		}
		if msgSubstr != "" && !strings.Contains(v.Message, msgSubstr) {
			continue
		}
		return true
	}
	return false
}

// formatViolations 把违规渲染为多行文本，便于断言/调试。
func formatViolations(vs []Violation) string {
	lines := make([]string, 0, len(vs))
	for _, v := range vs {
		lines = append(lines, v.String())
	}
	return strings.Join(lines, "\n")
}

// assertViolationsWellFormed 校验违规都带规则 ID、error 级别、路径、说明与非空修复建议。
func assertViolationsWellFormed(t *testing.T, vs []Violation) {
	t.Helper()
	for i, v := range vs {
		if v.RuleID == "" {
			t.Errorf("violation[%d] 缺少 ruleId: %+v", i, v)
		}
		if v.Severity != SeverityError {
			t.Errorf("violation[%d] severity=%q，期望 error: %+v", i, v.Severity, v)
		}
		if v.Path == "" {
			t.Errorf("violation[%d] 缺少 path: %+v", i, v)
		}
		if strings.TrimSpace(v.Message) == "" {
			t.Errorf("violation[%d] 缺少 message: %+v", i, v)
		}
		if strings.TrimSpace(v.Fix) == "" {
			t.Errorf("violation[%d] 缺少修复建议 fix: %+v", i, v)
		}
	}
}

// equalStrings 报告两个字符串切片是否逐项相等。
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
