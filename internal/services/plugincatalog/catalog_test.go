// 本文件（catalog_test.go）：016 插件发现模型（摘要/详情/选择器解析）单测。
//
// truss: v2.7.6-alpha

package plugincatalog

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

const demoCatalogManifest = `{
  "apiVersion": "truss/v1",
  "declared": {
    "name": "demo",
    "version": "1.2.3",
    "publisher": "acme.test",
    "mode": "python",
    "sdk": true,
    "tools": [
      {
        "name": "home_snapshot",
        "description": "读取小窝快照",
        "inputSchema": {"type":"object","properties":{"root":{"type":"string"}},"required":["root"]},
        "outputSchema": {"type":"object"},
        "capabilities": ["project.read"]
      },
      {
        "name": "__truss_event",
        "description": "内部事件工具，不可直接调用",
        "inputSchema": {"type":"object"}
      }
    ],
    "runtime": {"command": "plugin.py", "health": {}},
    "metadata": {}
  }
}`

func demoCatalogRecord() registry.Record {
	return registry.Record{
		ID: "rec-demo", Name: "demo", Version: "1.2.3", Publisher: "acme.test",
		Hash: "hash-demo", InstalledAt: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC),
		Manifest: json.RawMessage(demoCatalogManifest),
	}
}

func TestPluginCatalogSummariesIncludeToolsAndStatus(t *testing.T) {
	rec := demoCatalogRecord()
	statuses := map[string]PluginRuntimeStatus{
		"acme.test/demo@1.2.3": {State: "running", Layer: 1, Note: "ready"},
	}
	got := PluginCatalogSummaries([]registry.Record{rec}, statuses)
	if len(got) != 1 {
		t.Fatalf("摘要数量=%d，want 1", len(got))
	}
	s := got[0]
	if s.ID != "rec-demo" || s.Name != "demo" || s.Publisher != "acme.test" ||
		s.Plugin != "acme.test/demo" || s.NodeID != "acme.test/demo@1.2.3" ||
		s.Version != "1.2.3" || s.Mode != "python" {
		t.Fatalf("身份字段不对: %+v", s)
	}
	if s.Status.State != "running" || s.Status.Layer != 1 || s.Status.Note != "ready" {
		t.Fatalf("运行状态不对: %+v", s.Status)
	}
	if len(s.Tools) != 1 || s.Tools[0].Name != "home_snapshot" || s.Tools[0].Description != "读取小窝快照" {
		t.Fatalf("列表工具摘要不对（应排除 __truss_event）: %+v", s.Tools)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "inputSchema") {
		t.Fatalf("列表摘要不应内嵌完整 inputSchema: %s", raw)
	}
}

func TestPluginCatalogDetailIncludesSchemas(t *testing.T) {
	rec := demoCatalogRecord()
	statuses := map[string]PluginRuntimeStatus{"acme.test/demo@1.2.3": {State: "pending"}}
	d, err := PluginCatalogDetail(rec, statuses)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status.State != "pending" || len(d.Tools) != 1 {
		t.Fatalf("详情不对: %+v", d)
	}
	tool := d.Tools[0]
	if tool.Name != "home_snapshot" || tool.Description != "读取小窝快照" ||
		!strings.Contains(string(tool.InputSchema), `"root"`) ||
		!strings.Contains(string(tool.OutputSchema), `"object"`) ||
		len(tool.Capabilities) != 1 || tool.Capabilities[0] != "project.read" {
		t.Fatalf("工具 schema 不对: %+v", tool)
	}
	if raw, _ := json.Marshal(d); strings.Contains(string(raw), "__truss_event") {
		t.Fatalf("详情不应暴露 __truss_event: %s", raw)
	}
}

func TestPluginCatalogMalformedManifest(t *testing.T) {
	bad := registry.Record{ID: "bad", Name: "broken", Version: "0.1.0", Manifest: json.RawMessage(`{not json`)}
	summaries := PluginCatalogSummaries([]registry.Record{bad}, nil)
	if len(summaries) != 1 || summaries[0].Plugin != "broken" || summaries[0].Status.State != "unknown" || len(summaries[0].Tools) != 0 {
		t.Fatalf("损坏清单仍应出现在列表（无工具/状态 unknown）: %+v", summaries)
	}
	if _, err := PluginCatalogDetail(bad, nil); err == nil || !strings.Contains(err.Error(), "清单") {
		t.Fatalf("详情应拒绝损坏清单: %v", err)
	}
}

func TestResolvePluginRecordSelectors(t *testing.T) {
	rec := demoCatalogRecord()
	records := []registry.Record{rec}
	for _, selector := range []string{"rec-demo", "acme.test/demo", "acme.test/demo@1.2.3", "demo", "DEMO@1.2.3"} {
		got, m, err := ResolvePluginRecord(records, selector)
		if err != nil || got.ID != rec.ID || m == nil {
			t.Fatalf("选择器 %q 应命中 rec-demo: id=%q err=%v", selector, got.ID, err)
		}
	}
	if _, _, err := ResolvePluginRecord(records, "demo@9.9.9"); !errors.Is(err, ErrPluginNotFound) {
		t.Fatalf("错误版本应 NotFound: %v", err)
	}
	if _, _, err := ResolvePluginRecord(records, "missing"); !errors.Is(err, ErrPluginNotFound) {
		t.Fatalf("未知插件应 NotFound: %v", err)
	}
	if _, _, err := ResolvePluginRecord(records, "  "); !errors.Is(err, ErrPluginNotFound) {
		t.Fatalf("空选择器应 NotFound: %v", err)
	}
}

func TestResolvePluginRecordAmbiguousShortName(t *testing.T) {
	a := demoCatalogRecord()
	b := demoCatalogRecord()
	b.ID = "rec-other"
	b.Publisher = "other.test"
	if _, _, err := ResolvePluginRecord([]registry.Record{a, b}, "demo"); !errors.Is(err, ErrPluginSelectorAmbiguous) || !strings.Contains(err.Error(), "acme.test/demo@1.2.3") {
		t.Fatalf("同名短名应报歧义并列出候选: %v", err)
	}
	got, _, err := ResolvePluginRecord([]registry.Record{a, b}, "other.test/demo")
	if err != nil || got.ID != "rec-other" {
		t.Fatalf("publisher/name 应精确命中: id=%q err=%v", got.ID, err)
	}
}
