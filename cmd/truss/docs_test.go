package main

import "testing"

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
