// 本文件（records_test.go）：ROADMAP 元数据解析与变更记录日期提取的直接单测。
//
// truss: v2.7.9-alpha

package records

import (
	"strings"
	"testing"
)

func TestParseRoadmapMetaAndLatestChangelogDate(t *testing.T) {
	text := "# ROADMAP — demo\n\n```truss-meta\n" + `{
  "schema": "truss.roadmap/v1",
  "updatedAt": "2026-12-30",
  "currentVersion": "v1.2.3-alpha",
  "latestRound": "2026-12-25",
  "latestCommit": "083e8f5"
}` + "\n```\n\n## 变更记录\n\n| 日期 | 变更 |\n|---|---|\n| 2026-12-25 | a |\n| 2026-12-30 | b |\n\n## 之后\n\n| 2099-01-01 | 不在变更记录内，应忽略 |\n"
	meta, err := ParseRoadmapMeta(text)
	if err != nil {
		t.Fatal(err)
	}
	if meta.CurrentVersion != "v1.2.3-alpha" || meta.LatestRound != "2026-12-25" || meta.LatestCommit != "083e8f5" {
		t.Fatalf("unexpected roadmap meta: %+v", meta)
	}
	if got := LatestChangelogDate(text); got != "2026-12-30" {
		t.Fatalf("LatestChangelogDate=%q, want 2026-12-30", got)
	}
}

func TestLatestChangelogDateNoRows(t *testing.T) {
	if got := LatestChangelogDate("## 变更记录\n\n| 日期 | 变更 |\n|---|---|\n"); got != "" {
		t.Fatalf("LatestChangelogDate=%q, want empty", got)
	}
}

func TestParseRoadmapMetaRejectsMissingOrInvalidMeta(t *testing.T) {
	if _, err := ParseRoadmapMeta("# ROADMAP\n\n- 当前版本：**v1.0.0-alpha**\n"); err == nil || !strings.Contains(err.Error(), "truss-meta") {
		t.Fatalf("missing truss-meta should fail, got %v", err)
	}
	if _, err := ParseRoadmapMeta("```truss-meta\n{\"schema\":\"truss.roadmap/v1\"}\n```\n"); err == nil || !strings.Contains(err.Error(), "currentVersion") {
		t.Fatalf("missing currentVersion should fail, got %v", err)
	}
}
