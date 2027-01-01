// 本文件（demo_workflow_test.go）：内嵌演示模板的 workflow 选择入口与安全回归测试。
// 演示页不再挂载（/demo/ 重定向到 /workbench/，handleDemo 已删除），仅保留模板内容回归。
//
// truss: v2.7.10-alpha
package httpapi

import (
	"strings"
	"testing"

	"github.com/TimeOoout/truss/templates"
)

func TestDemoPageIncludesWorkflowSelector(t *testing.T) {
	page := string(templates.DemoIndexHTML)
	for _, want := range []string{`id="runWorkflow"`, `const payload = { dir: dir }`, `if (workflow) payload.workflow = workflow`, `JSON.stringify(payload)`} {
		if !strings.Contains(page, want) {
			t.Fatalf("demo 页缺少 workflow 选择入口：%q", want)
		}
	}
}

func TestDemoPageHasNoInjectedToken(t *testing.T) {
	page := string(templates.DemoIndexHTML)
	for _, forbidden := range []string{"__TRUSS_ADMIN_TOKEN__", "v-secret-token"} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("演示模板不应包含 admin token 或注入占位符 %q", forbidden)
		}
	}
	if !strings.Contains(page, `const INJECTED_TOKEN = "";`) {
		t.Fatal("演示模板不应在服务端注入 token")
	}
}
