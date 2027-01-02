package main

import (
	"strings"
	"testing"
)

func TestDocsAndExplainCLI(t *testing.T) {
	if code := runDocs(nil); code != 0 {
		t.Fatalf("docs list exit=%d", code)
	}
	if code := runDocs([]string{"plugin"}); code != 0 {
		t.Fatalf("docs plugin exit=%d", code)
	}
	for _, topic := range []string{"plugin-ui", "workbench", "notes", "dsh-plugin", "modes"} {
		if code := runDocs([]string{topic}); code != 0 {
			t.Fatalf("docs %s exit=%d", topic, code)
		}
	}
	if code := runDocs([]string{"no-such-topic"}); code != 2 {
		t.Fatalf("unknown docs topic exit=%d", code)
	}
	if code := runExplain([]string{"P-026"}); code != 0 {
		t.Fatalf("explain P-026 exit=%d", code)
	}
	if code := runExplain([]string{"NOT-A-RULE"}); code == 0 {
		t.Fatal("非法 rule id 应失败")
	}
}

// TestExplainDevelopmentModeRules 覆盖 0116 新增的开发模式/门禁规则 ID（CR-403）：
// 每条规则都必须能通过 truss explain 查到，并输出「规则 <ID>」标题与规则说明正文。
func TestExplainDevelopmentModeRules(t *testing.T) {
	ids := []string{
		"MODE-001", "MODE-002", "MODE-003",
		"ARCH-000", "ARCH-001", "ARCH-002",
		"SCHEMA-001", "SCHEMA-002", "DOC-001", "SIZE-001",
		"DEC-001", "DEC-002", "REV-001", "REV-002",
		"EMBED-001", "EMBED-002", "EMBED-003",
		"GOV-001", "GOV-002",
	}
	if len(ids) != 19 {
		t.Fatalf("应覆盖 19 条开发模式规则，实际 %d", len(ids))
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			out, code := captureStdoutCode(func() int { return runExplain([]string{id}) })
			if code != 0 {
				t.Fatalf("truss explain %s exit=%d; out=%q", id, code, out)
			}
			header := "规则 " + id
			if !strings.Contains(out, header) {
				t.Errorf("explain %s 输出缺少「%s」标题: %q", id, header, out)
			}
			if body := strings.TrimSpace(strings.TrimPrefix(out, header)); body == "" {
				t.Errorf("explain %s 只有标题、缺少规则说明正文: %q", id, out)
			}
		})
	}
}
