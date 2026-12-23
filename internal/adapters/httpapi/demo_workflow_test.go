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
