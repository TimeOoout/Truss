// 本文件（records_fixture_test.go）：app 侧 journal 回归共用的标准项目 fixture。
//
// truss: v2.5.8-alpha

package app

import (
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
)

func writeStandardProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := records.GovernanceFiles("p", "2026-12-22")
	files["ROADMAP.md"] = records.RoadmapTemplate("p", "2026-12-22")
	for rel, raw := range files {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(rel)), string(raw))
	}
	writeTestFile(t, filepath.Join(root, ".devnote", "0088-test.md"), `# 0088 测试决策

`+"```truss-meta"+`
{"schema":"truss.devnote/v1","id":"0088","title":"测试决策","date":"2026-12-22","status":"accepted","milestones":["M0"],"roundId":"2026-12-22-01","crIds":["CR-001"],"supersedes":[],"supersededBy":[]}
`+"```"+`

## 背景

test.

## 备选方案

test.

## 决策

test.

## 后果

test.
`)
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "round.json"), `{
  "schema": "truss.cr-round/v1", "roundId": "2026-12-22-01", "date": "2026-12-22",
  "baseCommit": "abc", "headCommit": "def", "status": "accepted",
  "reviewer": "reviewer", "verifier": "verifier", "notesFile": "README.md",
  "findings": [{"id":"CR-001","severity":"P1","title":"测试 finding","files":["x.go"],"status":"fixed","disposition":"fixed","evidence":"run-1","devnoteId":"0088","milestone":"M0"}],
  "acceptance": {"acceptedByRole":"verifier","outcome":"accepted","evidence":"acceptance.md","date":"2026-12-22"}
}`)
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "README.md"), "# CR 2026-12-22-01\n\nCR-001 测试 finding.\n")
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "RESULT.md"), "# CR RESULT 2026-12-22-01\n\nCR-001 fixed.\n")
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "acceptance.md"), "# 验收\n\n通过.\n")
	return root
}
