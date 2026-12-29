// 本文件（docs_sync_test.go）：docs/mcp.md 与 MCP 工具/资源注册表的同步测试（防止 015/018 漂移）。
package mcp

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/support/contractdocs"
)

// TestMCPDocsCoversAllTools 遍历实际注册的工具，断言 docs/mcp.md 都出现，
// 并反向校验默认表与 -allow-write 表分别等于 toolDefinitions(false|true)。
func TestMCPDocsCoversAllTools(t *testing.T) {
	doc, err := contractdocs.ReadTopic("mcp")
	if err != nil {
		t.Fatalf("读取内嵌 docs/mcp.md: %v", err)
	}
	for _, tool := range toolDefinitions(true) {
		if !strings.Contains(doc, "`"+tool.Name+"`") {
			t.Errorf("docs/mcp.md 缺工具 %s", tool.Name)
		}
	}
	defaultDoc, writeDoc := toolTablesFromDocs(t, doc)
	wantDefault := namesOf(toolDefinitions(false))
	wantAll := namesOf(toolDefinitions(true))
	wantWrite := map[string]bool{}
	for name := range wantAll {
		if !wantDefault[name] {
			wantWrite[name] = true
		}
	}
	assertSameToolSet(t, "默认表", defaultDoc, wantDefault)
	assertSameToolSet(t, "-allow-write 表", writeDoc, wantWrite)
}

// TestMCPDocsListsAllResources 断言 docs/mcp.md 的 Resources 一节覆盖全部固定资源与 doc 专题。
func TestMCPDocsListsAllResources(t *testing.T) {
	doc, err := contractdocs.ReadTopic("mcp")
	if err != nil {
		t.Fatalf("读取内嵌 docs/mcp.md: %v", err)
	}
	for _, r := range fixedResources {
		if !strings.Contains(doc, r.URI) {
			t.Errorf("docs/mcp.md Resources 缺固定资源 %s", r.URI)
		}
	}
	for _, topic := range contractdocs.Topics() {
		if uri := "truss://doc/" + topic.ID; !strings.Contains(doc, uri) {
			t.Errorf("docs/mcp.md Resources 缺 %s", uri)
		}
	}
	for _, want := range []string{"resources/list", "resources/read", "truss docs"} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/mcp.md Resources 未说明入口 %s", want)
		}
	}
}

var docToolNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// toolTablesFromDocs 解析 docs/mcp.md 的「## 工具」一节：
// 「### ... -allow-write ...」小节的表格行归入 write，其余表格行归入 default。
func toolTablesFromDocs(t *testing.T, doc string) (defaultTools, writeTools map[string]bool) {
	t.Helper()
	defaultTools = map[string]bool{}
	writeTools = map[string]bool{}
	inTools, inWrite := false, false
	for _, line := range strings.Split(doc, "\n") {
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "## "):
			inTools = trim == "## 工具"
			inWrite = false
			continue
		case !inTools:
			continue
		case strings.HasPrefix(trim, "### "):
			inWrite = strings.Contains(trim, "-allow-write")
			continue
		case !strings.HasPrefix(trim, "|"):
			continue
		}
		cells := strings.Split(trim, "|")
		if len(cells) < 3 {
			continue
		}
		first := strings.TrimSpace(cells[1])
		if len(first) < 2 || first[0] != '`' || first[len(first)-1] != '`' {
			continue // 表头 / 分隔行
		}
		name := first[1 : len(first)-1]
		if !docToolNameRE.MatchString(name) {
			t.Fatalf("docs/mcp.md 工具表格首列不是合法工具名: %q", first)
		}
		if inWrite {
			writeTools[name] = true
		} else {
			defaultTools[name] = true
		}
	}
	return defaultTools, writeTools
}

func namesOf(defs []toolDef) map[string]bool {
	out := make(map[string]bool, len(defs))
	for _, d := range defs {
		out[d.Name] = true
	}
	return out
}

func assertSameToolSet(t *testing.T, label string, got, want map[string]bool) {
	t.Helper()
	var missing, extra []string
	for name := range want {
		if !got[name] {
			missing = append(missing, name)
		}
	}
	for name := range got {
		if !want[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("docs/mcp.md %s 与代码不一致: 缺 %v，多 %v", label, missing, extra)
	}
}
