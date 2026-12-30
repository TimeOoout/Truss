// 本文件（roadmap_meta_test.go）：ROADMAP truss-meta 与 README/ledger/变更记录/git 的一致性校验测试。
//
// truss: v2.7.9-alpha

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
)

func writeRoadmapMetaFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func roadmapMetaErrsContain(errs []string, want string) bool {
	for _, e := range errs {
		if strings.Contains(e, want) {
			return true
		}
	}
	return false
}

func minimalRoadmapForMeta(updatedAt, version string) string {
	return "# ROADMAP — demo\n\n```truss-meta\n" + `{
  "schema": "truss.roadmap/v1",
  "updatedAt": "` + updatedAt + `",
  "currentVersion": "` + version + `",
  "latestRound": "",
  "latestCommit": ""
}` + "\n```\n\n> 本文件是项目状态的唯一事实来源。\n\n- 当前版本：**" + version + "**\n- 阶段：**alpha**\n- 当前目标：demo\n\n## 里程碑\n\n## Workflows\n\n## 决策\n\n## CR / 验收\n\n## 变更记录\n\n| 日期 | 变更 |\n|---|---|\n| 2026-12-30 | demo |\n"
}

func TestCheckRoadmapDirRejectsUpdatedAtBeforeLatestChangelog(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "ROADMAP.md")
	writeRoadmapMetaFile(t, path, minimalRoadmapForMeta("2026-12-25", "v1.2.3-alpha"))
	errs := checkRoadmapDir(root)
	if !roadmapMetaErrsContain(errs, "早于最新变更记录日期") {
		t.Fatalf("stale updatedAt should be rejected, got %v", errs)
	}
	writeRoadmapMetaFile(t, path, minimalRoadmapForMeta("2026-12-30", "v1.2.3-alpha"))
	if errs := checkRoadmapDir(root); len(errs) != 0 {
		t.Fatalf("updated ROADMAP should pass: %v", errs)
	}
}

func TestCheckRoadmapMetaVersionsRoundsAndCommit(t *testing.T) {
	root := t.TempDir()
	writeRoadmapMetaFile(t, filepath.Join(root, "README.md"),
		"<!-- BEGIN CR-LEDGER:README-VERSION -->\n[![Version](https://img.shields.io/badge/version-v1.2.3--alpha-orange?style=flat)](ROADMAP.md)\n<!-- END CR-LEDGER:README-VERSION -->\n")
	writeRoadmapMetaFile(t, filepath.Join(root, ".codereview", "ledger.json"),
		`{"project":{"version":"v1.2.3-alpha"},"rounds":[{"id":"2026-12-25"},{"id":"2026-12-24"}]}`)
	meta := records.RoadmapMeta{
		UpdatedAt:      "2026-12-30",
		CurrentVersion: "v9.9.9-alpha",
		LatestRound:    "2026-12-25",
		LatestCommit:   "083e8f5",
	}
	errs := checkRoadmapMeta(root, "## 变更记录\n\n| 2026-12-30 | demo |\n", meta)
	if !roadmapMetaErrsContain(errs, "README CR-LEDGER:README-VERSION=v1.2.3-alpha") {
		t.Fatalf("README version mismatch not reported: %v", errs)
	}
	if !roadmapMetaErrsContain(errs, "ledger.json project.version=v1.2.3-alpha") {
		t.Fatalf("ledger version mismatch not reported: %v", errs)
	}
	if roadmapMetaErrsContain(errs, "latestRound") || roadmapMetaErrsContain(errs, "latestCommit") {
		t.Fatalf("valid latestRound/latestCommit should not be rejected: %v", errs)
	}

	meta.CurrentVersion = "v1.2.3-alpha"
	meta.LatestRound = "2099-01-01"
	meta.LatestCommit = "not-a-commit"
	errs = checkRoadmapMeta(root, "## 变更记录\n\n| 2026-12-30 | demo |\n", meta)
	if !roadmapMetaErrsContain(errs, "latestRound") {
		t.Fatalf("dangling latestRound not reported: %v", errs)
	}
	if !roadmapMetaErrsContain(errs, "7–40 位十六进制") {
		t.Fatalf("invalid latestCommit format not reported: %v", errs)
	}

	meta.CurrentVersion = "v1.2.3-alpha"
	meta.LatestRound = "2026-12-25"
	meta.LatestCommit = "083e8f5"
	if errs := checkRoadmapMeta(root, "## 变更记录\n\n| 2026-12-30 | demo |\n", meta); len(errs) != 0 {
		t.Fatalf("matching metadata should pass: %v", errs)
	}
}
