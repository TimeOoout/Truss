// 本文件（journal_validate_test.go）：RoundJournal 结构校验的失败用例（0088 收尾）。
//
// truss: v2.7.9-alpha

package round

import (
	"strings"
	"testing"
)

func validJournalForValidation() Journal {
	return Journal{
		Schema:      "truss.round-journal/v1",
		RoundID:     "20261222T040108-9255f865",
		Workflow:    "cr",
		Node:        "review",
		Actor:       "agent",
		BaseVersion: 3,
		StartedAt:   "2026-12-22T04:00:00Z",
		FinishedAt:  "2026-12-22T04:30:00Z",
		Outcome:     "ok",
		RunIDs:      []string{"r1"},
		Decisions: []JournalDecision{{
			ID: "D1", Source: "decision-node", Node: "ask", RunID: "r1", Actor: "agent",
			Question: "本轮修哪些 finding？", Options: []string{"P0-P2", "全部"}, Choice: "P0-P2",
			At: "2026-12-22T04:10:00Z",
		}},
		Actions: []JournalAction{
			{ID: "A1", Kind: "run", Ref: "r1", Result: "ok", At: "2026-12-22T04:20:00Z"},
			{ID: "A2", Kind: "decision", Ref: "D1", Result: "ok", At: "2026-12-22T04:10:00Z"},
			{ID: "A3", Kind: "check", Ref: "C1", Result: "ok", At: "2026-12-22T04:18:00Z"},
		},
		Artifacts: []JournalArtifact{{Path: "evidence/result.txt", Kind: "evidence"}},
		Checks: []JournalCheck{{
			ID: "C1", Kind: "project-check", Passed: true, Violations: 0,
			Evidence: "ok", RunID: "r1", At: "2026-12-22T04:18:00Z",
		}},
		Handoff: &JournalHandoff{Summary: "done", Next: []string{"next"}, OpenQuestions: []string{"q?"}},
	}
}

func TestValidateJournalFailureCases(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Journal)
		want   string
	}{
		{"valid", nil, ""},
		{"bad schema", func(j *Journal) { j.Schema = "truss.round-journal/v2" }, "schema"},
		{"missing identity", func(j *Journal) { j.Workflow = "" }, "缺少 roundId/workflow/node"},
		{"unsafe roundId", func(j *Journal) { j.RoundID = "bad/id" }, "roundId 非法"},
		{"negative baseVersion", func(j *Journal) { j.BaseVersion = -1 }, "baseVersion"},
		{"bad startedAt", func(j *Journal) { j.StartedAt = "not-time" }, "startedAt"},
		{"finishedAt on active", func(j *Journal) { j.Outcome = ""; j.Handoff = nil }, "不应设置 finishedAt"},
		{"bad outcome", func(j *Journal) { j.Outcome = "maybe" }, "outcome"},
		{"outcome without finishedAt", func(j *Journal) { j.FinishedAt = "" }, "finishedAt 必填"},
		{"bad finishedAt", func(j *Journal) { j.FinishedAt = "not-time" }, "finishedAt 非法"},
		{"finishedAt before startedAt", func(j *Journal) { j.FinishedAt = "2026-12-22T03:59:00Z" }, "早于 startedAt"},
		{"bad actor", func(j *Journal) { j.Actor = "robot" }, "actor"},
		{"ok without handoff", func(j *Journal) { j.Handoff = nil }, "handoff.summary"},
		{"blank handoff summary", func(j *Journal) { j.Handoff.Summary = "   " }, "handoff.summary"},
		{"blank handoff next", func(j *Journal) { j.Handoff.Next = []string{"ok", " "} }, "handoff.next"},
		{"blank open question", func(j *Journal) { j.Handoff.OpenQuestions = []string{""} }, "handoff.openQuestions"},
		{"empty runId", func(j *Journal) { j.RunIDs = append(j.RunIDs, "") }, "runIds"},
		{"duplicate runId", func(j *Journal) { j.RunIDs = append(j.RunIDs, "r1") }, "runIds"},
		{"bad decision id", func(j *Journal) { j.Decisions[0].ID = "D0" }, "decision id"},
		{"duplicate decision id", func(j *Journal) { j.Decisions = append(j.Decisions, j.Decisions[0]) }, "重复"},
		{"bad decision source", func(j *Journal) { j.Decisions[0].Source = "plugin" }, "source"},
		{"blank decision question", func(j *Journal) { j.Decisions[0].Question = "  " }, "question/choice"},
		{"blank decision choice", func(j *Journal) { j.Decisions[0].Choice = "  " }, "question/choice"},
		{"blank decision option", func(j *Journal) { j.Decisions[0].Options = []string{"P0-P2", " "} }, "options"},
		{"bad decision actor", func(j *Journal) { j.Decisions[0].Actor = "robot" }, "decision D1 actor"},
		{"blank decision rationale", func(j *Journal) { j.Decisions[0].Rationale = "  " }, "rationale"},
		{"bad decision at", func(j *Journal) { j.Decisions[0].At = "not-time" }, "decision D1 at"},
		{"decision before start", func(j *Journal) { j.Decisions[0].At = "2026-12-22T03:59:00Z" }, "时间范围"},
		{"decision-node without node", func(j *Journal) { j.Decisions[0].Node = "" }, "decision-node"},
		{"decision-node without runId", func(j *Journal) { j.Decisions[0].RunID = "" }, "decision-node"},
		{"decision-node unregistered runId", func(j *Journal) { j.Decisions[0].RunID = "r9" }, "decision-node"},
		{"bad check id", func(j *Journal) { j.Checks[0].ID = "C0" }, "check id"},
		{"duplicate check id", func(j *Journal) { j.Checks = append(j.Checks, j.Checks[0]) }, "重复"},
		{"bad check kind", func(j *Journal) { j.Checks[0].Kind = "lint" }, "kind"},
		{"negative check violations", func(j *Journal) { j.Checks[0].Passed = false; j.Checks[0].Violations = -1 }, "violations"},
		{"passed check with violations", func(j *Journal) { j.Checks[0].Violations = 1 }, "passed=true"},
		{"blank check evidence", func(j *Journal) { j.Checks[0].Evidence = "  " }, "evidence/at"},
		{"bad check at", func(j *Journal) { j.Checks[0].At = "not-time" }, "check C1 at"},
		{"check after finish", func(j *Journal) { j.Checks[0].At = "2026-12-22T04:31:00Z" }, "时间范围"},
		{"check unregistered runId", func(j *Journal) { j.Checks[0].RunID = "r9" }, "runId"},
		{"bad action id", func(j *Journal) { j.Actions[0].ID = "A0" }, "action id"},
		{"duplicate action id", func(j *Journal) { j.Actions = append(j.Actions, j.Actions[0]) }, "重复"},
		{"duplicate action pair", func(j *Journal) {
			j.Actions = append(j.Actions, JournalAction{ID: "A4", Kind: "run", Ref: "r1", Result: "ok", At: "2026-12-22T04:21:00Z"})
		}, "重复"},
		{"bad action kind", func(j *Journal) { j.Actions[0].Kind = "edit" }, "kind"},
		{"action unregistered run", func(j *Journal) { j.Actions[0].Ref = "r9" }, "引用未登记"},
		{"action unregistered decision", func(j *Journal) { j.Actions[1].Ref = "D9" }, "引用未登记"},
		{"action unregistered check", func(j *Journal) { j.Actions[2].Ref = "C9" }, "引用未登记"},
		{"bad action result", func(j *Journal) { j.Actions[0].Result = "maybe" }, "result"},
		{"bad action at", func(j *Journal) { j.Actions[0].At = "not-time" }, "action A1 at"},
		{"action after finish", func(j *Journal) { j.Actions[0].At = "2026-12-22T04:31:00Z" }, "时间范围"},
		{"decision action failed", func(j *Journal) { j.Actions[1].Result = "failed" }, "result 必须为 ok"},
		{"check action mismatch", func(j *Journal) { j.Actions[2].Result = "failed" }, "不一致"},
		{"terminal run missing action", func(j *Journal) { j.RunIDs = append(j.RunIDs, "r2") }, "终态缺少 run action"},
		{"empty artifact path", func(j *Journal) { j.Artifacts = append(j.Artifacts, JournalArtifact{Path: "", Kind: "evidence"}) }, "artifact"},
		{"duplicate artifact path", func(j *Journal) { j.Artifacts = append(j.Artifacts, j.Artifacts[0]) }, "artifact"},
		{"absolute artifact path", func(j *Journal) { j.Artifacts = []JournalArtifact{{Path: "/etc/passwd", Kind: "evidence"}} }, "POSIX"},
		{"escaping artifact path", func(j *Journal) { j.Artifacts = []JournalArtifact{{Path: "../x", Kind: "evidence"}} }, "POSIX"},
		{"backslash artifact path", func(j *Journal) { j.Artifacts = []JournalArtifact{{Path: `a\b.txt`, Kind: "evidence"}} }, "POSIX"},
		{"bad artifact kind", func(j *Journal) { j.Artifacts = []JournalArtifact{{Path: "a.txt", Kind: "video"}} }, "kind"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			j := validJournalForValidation()
			if tc.mutate != nil {
				tc.mutate(&j)
			}
			err := ValidateJournal(j)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("合法 journal 被拒绝: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误=%v，期望包含 %q", err, tc.want)
			}
		})
	}
}
