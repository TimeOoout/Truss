// 本文件（contractdocs_test.go）：内嵌 docs 专题读取、文件校验与错误路径的直接单测。
//
// truss: v2.7.9-alpha

package contractdocs

import (
	"strings"
	"testing"
)

func TestTopicsIncludeAgentHooksAndAreSorted(t *testing.T) {
	topics := Topics()
	found := false
	for i, topic := range topics {
		if i > 0 && topics[i-1].ID > topic.ID {
			t.Fatalf("topics not sorted: %s before %s", topics[i-1].ID, topic.ID)
		}
		if topic.ID == "agent-hooks" {
			found = true
			if len(topic.Files) != 1 || topic.Files[0] != "agent-hooks.md" {
				t.Fatalf("agent-hooks topic files=%v", topic.Files)
			}
		}
	}
	if !found {
		t.Fatal("agent-hooks topic missing")
	}
}

func TestReadTopicAndFile(t *testing.T) {
	text, err := ReadTopic("agent-hooks")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "<!-- docs/agent-hooks.md -->") || !strings.Contains(text, "五类事件") {
		t.Fatalf("embedded agent-hooks topic not returned as expected: %s", text[:min(len(text), 200)])
	}
	raw, err := ReadFile("agent-hooks.md")
	if err != nil || !strings.Contains(raw, "Truss") {
		t.Fatalf("ReadFile agent-hooks.md: err=%v len=%d", err, len(raw))
	}
}

func TestReadTopicUnknownAndBadFile(t *testing.T) {
	if _, err := ReadTopic("does-not-exist"); err == nil || !strings.Contains(err.Error(), "可用") {
		t.Fatalf("unknown topic should list available topics, got %v", err)
	}
	for _, name := range []string{"../agent-hooks.md", "agent-hooks.txt", ""} {
		if _, err := ReadFile(name); err == nil {
			t.Fatalf("ReadFile(%q) should fail", name)
		}
	}
}
