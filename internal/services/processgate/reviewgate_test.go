// 本文件（reviewgate_test.go）：review-gate 测试——小改通过、敏感/阈值/里程碑/模式触发、accepted CR 覆盖、
// CR 记录无效（P0–P2 未修/缺验收/提交关系无效）、未跟踪文件/excludePaths、重命名与上下文取消。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/twc/workflow"
)

func TestBuiltinsRegistered(t *testing.T) {
	b := Builtins()
	for _, name := range []string{gateDecision, gateReview} {
		if b[name] == nil {
			t.Fatalf("Builtins() 缺少 %q", name)
		}
	}
}

func TestReviewGateSmallChangePasses(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small change\n")

	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Triggered {
		t.Fatalf("小改不应触发 review-gate: %+v", rep)
	}
	if len(rep.Triggers) != 0 {
		t.Fatalf("未触发时 triggers 应为空: %+v", rep.Triggers)
	}
	if rep.Baseline != base || rep.BaselineSource != baselineSourceRootCommit {
		t.Fatalf("基线应为根提交 %s（rootCommit），实际 %s（%s）", base, rep.Baseline, rep.BaselineSource)
	}
	if rep.Head != base {
		t.Fatalf("HEAD 应为 %s，实际 %s", base, rep.Head)
	}
	if rep.LatestAcceptedCR != nil {
		t.Fatalf("没有 accepted CR 时 latestAcceptedCR 应为 null: %+v", rep.LatestAcceptedCR)
	}
	if rep.Counts.UnreviewedFiles != 1 || rep.Counts.ReviewFiles != 1 || rep.Counts.ReviewLines != 1 {
		t.Fatalf("改动计数不符: %+v", rep.Counts)
	}
	if rep.Counts.MaxFiles != 10 || rep.Counts.MaxChangedLines != 500 {
		t.Fatalf("默认阈值应为 10/500: %+v", rep.Counts)
	}
}

func TestReviewGateSensitivePathREV001(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/foo.go", "package internal\n\nfunc Foo() {}\n")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001,
		"internal/foo.go", "internal/**", "无 accepted CR", "REV-001", "修复：", "独立", "cr 流程", "P0–P2", "default")
	if !rep.Triggered {
		t.Fatalf("应标记 triggered=true")
	}
	if !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("应包含 sensitivePath 触发: %+v", rep.Triggers)
	}
	if rep.Baseline != base {
		t.Fatalf("无 accepted CR 时基线应为根提交 %s，实际 %s", base, rep.Baseline)
	}
	if rep.Counts.UnreviewedFiles != 1 || rep.Counts.ReviewFiles != 1 || rep.Counts.ReviewLines != 3 {
		t.Fatalf("计数不符: %+v", rep.Counts)
	}

	// internal/foo.go 不在 decisionPaths 中，decision-gate 不应触发。
	drep, derr := r.run(gateDecision)
	requirePass(t, drep, derr)
	if drep.Triggered {
		t.Fatalf("internal/foo.go 不应触发 decision-gate: %+v", drep.Triggers)
	}
}

func TestReviewGateThresholdBoundaries(t *testing.T) {
	t.Run("files", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		for i := 1; i <= 10; i++ {
			r.write("src/u"+pad2(i)+".go", "package src\n")
		}
		rep, err := r.run(gateReview)
		requirePass(t, rep, err)
		if rep.Triggered || rep.Counts.ReviewFiles != 10 || rep.Counts.ThresholdExceeded {
			t.Fatalf("10 个文件不应触发（阈值 > 10）: %+v", rep)
		}
		r.write("src/u11.go", "package src\n")
		rep, err = r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "maxFiles 10", "11 个", "REV-001", "修复：")
		if !hasTrigger(rep, "maxFiles") || hasTrigger(rep, "maxChangedLines") {
			t.Fatalf("应只触发 maxFiles: %+v", rep.Triggers)
		}
		if rep.Counts.ReviewFiles != 11 || rep.Counts.ReviewLines != 11 || !rep.Counts.ThresholdExceeded {
			t.Fatalf("计数不符: %+v", rep.Counts)
		}
	})

	t.Run("lines", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("src/big.txt", repeatLines(500, "line"))
		rep, err := r.run(gateReview)
		requirePass(t, rep, err)
		if rep.Triggered || rep.Counts.ReviewLines != 500 || rep.Counts.ThresholdExceeded {
			t.Fatalf("500 行不应触发（阈值 > 500）: %+v", rep)
		}
		r.write("src/big.txt", repeatLines(501, "line"))
		rep, err = r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "maxChangedLines 500", "501", "REV-001")
		if !hasTrigger(rep, "maxChangedLines") || hasTrigger(rep, "maxFiles") {
			t.Fatalf("应只触发 maxChangedLines: %+v", rep.Triggers)
		}
		if rep.Counts.ReviewLines != 501 {
			t.Fatalf("行数应为 501: %+v", rep.Counts)
		}
	})
}

func TestReviewGateDefaultGuardsApplied(t *testing.T) {
	// 省略 guards：默认 maxFiles=10、maxChangedLines=500、默认 excludePaths（docs/** 等被排除）。
	arch := simpleArchJSON([]string{"internal/**"}, []string{"sdk/**"})
	r := newGateRepo(t)
	r.baseline(arch)
	r.write("docs/huge.md", repeatLines(600, "doc"))
	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Counts.MaxFiles != 10 || rep.Counts.MaxChangedLines != 500 {
		t.Fatalf("应应用默认阈值 10/500: %+v", rep.Counts)
	}
	if rep.Counts.UnreviewedFiles != 1 || rep.Counts.UnreviewedLines != 600 || rep.Counts.ReviewFiles != 0 || rep.Counts.ReviewLines != 0 || rep.Counts.ExcludedFiles != 1 {
		t.Fatalf("默认排除 docs/** 后计数不符: %+v", rep.Counts)
	}

	// 显式 excludePaths=[] 时 docs 计入阈值。
	noExcludeArch := archJSON(t, func(m map[string]any) {
		reviewGuardMap(m)["excludePaths"] = []any{}
	})
	r2 := newGateRepo(t)
	r2.baseline(noExcludeArch)
	r2.write("docs/huge.md", repeatLines(501, "doc"))
	rep, err = r2.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "maxChangedLines 500", "501")
	if !hasTrigger(rep, "maxChangedLines") {
		t.Fatalf("显式空 excludePaths 时 docs 应计入阈值: %+v", rep.Triggers)
	}
	if rep.Counts.ReviewFiles != 1 || rep.Counts.ReviewLines != 501 || rep.Counts.ExcludedFiles != 0 {
		t.Fatalf("计数不符: %+v", rep.Counts)
	}

	// 默认阈值同样适用于文件数：11 个未排除文件触发 maxFiles。
	r.write("src/v1.go", "package src\n")
	for i := 1; i <= 9; i++ {
		r.write("src/v"+pad2(i+1)+".go", "package src\n")
	}
	rep, err = r.run(gateReview)
	requirePass(t, rep, err) // 仍只有 docs（排除）与 10 个 src 文件
	r.write("src/v11.go", "package src\n")
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "maxFiles 10")
	if !hasTrigger(rep, "maxFiles") {
		t.Fatalf("默认 maxFiles=10 应生效: %+v", rep.Triggers)
	}
}

func TestReviewGateUntrackedIgnoredAndExcluded(t *testing.T) {
	r := newGateRepo(t)
	r.write(".gitignore", "ignored/**\n")
	r.baseline("")

	// 被 .gitignore 忽略的未跟踪文件不算未评审改动。
	r.write("ignored/big.txt", repeatLines(600, "ignored"))
	r.write("ignored/secret.go", "package ignored\n")
	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Triggered || rep.Counts.UnreviewedFiles != 0 || rep.Counts.ReviewFiles != 0 {
		t.Fatalf("被忽略的文件不应计入: %+v", rep)
	}

	// 未跟踪的 docs 文件计入未评审改动，但按 excludePaths 排除出阈值。
	r.write("docs/huge.md", repeatLines(600, "doc"))
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Counts.UnreviewedFiles != 1 || rep.Counts.UnreviewedLines != 600 || rep.Counts.ReviewFiles != 0 || rep.Counts.ExcludedFiles != 1 {
		t.Fatalf("未跟踪 docs 文件应被排除出阈值: %+v", rep.Counts)
	}

	// 未跟踪的敏感文件触发 sensitivePath（即使未 git add）。
	r.write("internal/secret.go", "package internal\n\nfunc Secret() {}\n")
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/secret.go", "sensitivePaths", "REV-001")
	if !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("未跟踪敏感文件应触发: %+v", rep.Triggers)
	}
	if rep.Counts.UnreviewedFiles != 2 || rep.Counts.ReviewFiles != 1 || rep.Counts.ExcludedFiles != 1 {
		t.Fatalf("计数不符: %+v", rep.Counts)
	}
}

func TestReviewGateRenameKeepsOldAndNewPaths(t *testing.T) {
	t.Run("old path keeps decision trigger", func(t *testing.T) {
		r := newGateRepo(t)
		r.write("internal/contract/old.go", "package contract\n\nfunc Old() {}\n")
		r.baseline("")
		r.git("mv", "internal/contract/old.go", "internal/new.go")

		// 决策触发来自旧路径 internal/contract/**（新路径 internal/new.go 不在 decisionPaths）。
		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001, "internal/contract/old.go", "decisionPaths")
		if !hasTrigger(rep, "decisionPath") {
			t.Fatalf("重命名的旧路径应保留用于 decisionPaths 检测: %+v", rep.Triggers)
		}
		// review-gate 也因敏感路径触发。
		rr, rerr := r.run(gateReview)
		requireRuleError(t, rr, rerr, ruleREV001, "internal/contract/old.go", "REV-001")
	})

	t.Run("new path keeps sensitive trigger", func(t *testing.T) {
		r := newGateRepo(t)
		r.write("docs/note.md", "# note\n")
		r.write("internal/keep.txt", "keep\n")
		r.baseline("")
		r.git("mv", "docs/note.md", "internal/note.go")

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "internal/note.go", "sensitivePaths", "REV-001")
		if !hasTrigger(rep, "sensitivePath") {
			t.Fatalf("重命名的新路径应触发 sensitivePath: %+v", rep.Triggers)
		}
		// 旧路径 docs/note.md 被排除，新路径 internal/note.go 计入审核范围。
		if rep.Counts.UnreviewedFiles != 2 || rep.Counts.ReviewFiles != 1 || rep.Counts.ExcludedFiles != 1 {
			t.Fatalf("重命名计数不符（旧/新路径都应保留）: %+v", rep.Counts)
		}
	})
}

func TestReviewGateAcceptedCRCoversChanges(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
	h1 := r.commit("feature")
	round := validRound("2027-01-02", "2027-01-02", base, h1)
	round.Findings = []records.Finding{{
		ID: "CR-1", Severity: "P2", Title: "fixed finding", Status: "fixed",
		Disposition: "已修", Evidence: "acceptance.md",
	}}
	r.writeRound(round)

	// accepted CR 的 headCommit 成为最新基线；只剩排除路径（.codereview）→ 通过。
	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Triggered || len(rep.Triggers) != 0 {
		t.Fatalf("accepted CR 覆盖后不应触发: %+v", rep)
	}
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("基线应为 CR head %s（latestAcceptedCR），实际 %s（%s）", h1, rep.Baseline, rep.BaselineSource)
	}
	if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.RoundID != "2027-01-02" || rep.LatestAcceptedCR.HeadCommit != h1 {
		t.Fatalf("latestAcceptedCR 摘要不符: %+v", rep.LatestAcceptedCR)
	}
	if rep.Counts.UnreviewedFiles != 1 || rep.Counts.ReviewFiles != 0 || rep.Counts.ExcludedFiles != 1 {
		t.Fatalf("只剩 .codereview 记录时计数不符: %+v", rep.Counts)
	}

	// 基线后的小改（非敏感、低于阈值）仍通过。
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// follow-up\n")
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Triggered || rep.Counts.ReviewFiles != 1 || rep.Counts.ReviewLines != 1 {
		t.Fatalf("CR 后的小改应通过: %+v", rep)
	}

	// 把 accepted CR 记录提交：HEAD 前移到 h2，基线仍是 CR head h1。
	h2 := r.commit("record accepted CR")
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Head != h2 || rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("提交 CR 记录后基线应仍为 %s、HEAD 为 %s，实际 baseline=%s head=%s", h1, h2, rep.Baseline, rep.Head)
	}

	// 基线之后再次触及敏感路径 → REV-001（列出最近 accepted CR 与其 headCommit）。
	r.write("internal/extra.go", "package internal\n\nfunc Extra() {}\n")
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "2027-01-02", "headCommit "+shortSHA(h1), "internal/extra.go", "REV-001", "修复：")
	if !rep.Triggered || !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("CR 后新的敏感改动应触发: %+v", rep.Triggers)
	}
	if rep.Baseline != h1 || rep.Head != h2 || rep.LatestAcceptedCR == nil {
		t.Fatalf("基线/HEAD/最近 CR 不符: baseline=%s head=%s cr=%+v", rep.Baseline, rep.Head, rep.LatestAcceptedCR)
	}
	if rep.Counts.ReviewFiles != 2 {
		t.Fatalf("剩余审核范围应为 src/app.go 与 internal/extra.go: %+v", rep.Counts)
	}
}

func TestReviewGateP3DeferredAllowed(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
	h1 := r.commit("feature")
	round := validRound("2027-01-02", "2027-01-02", base, h1)
	round.Findings = []records.Finding{{
		ID: "CR-2", Severity: "P3", Title: "backlog item", Status: "deferred",
		Disposition: "backlog", Evidence: "BACKLOG.md",
	}}
	r.writeRound(round)

	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.LatestAcceptedCR == nil {
		t.Fatalf("P3 deferred 不应阻塞 accepted CR: %+v", rep)
	}
}

func TestReviewGateShortCommitHashesAccepted(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
	h1 := r.commit("feature")
	// 真实 CR round 记录使用短 SHA（如 083e8f5 / 43afcb4）；baseCommit/headCommit 需能解析。
	round := validRound("2027-01-02", "2027-01-02", base[:7], h1[:7])
	r.writeRound(round)

	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("短 SHA 的 CR head 应解析为完整提交 %s: %s (%s)", h1, rep.Baseline, rep.BaselineSource)
	}
}

func TestReviewGateMalformedRoadmapREV002(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	r.write("ROADMAP.md", "# ROADMAP\n\n## 里程碑\n\n| 里程碑 | 归属 | 状态 |\n|---|---|---|\n| v2-25 | v2 | 未开始 |\n| v2-25 | v2 | 已完成 |\n")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, "ROADMAP.md", "里程碑", "重复", "修复：")
}

func TestReviewGateNoAcceptedCRREV001(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	open := validRound("2027-01-02", "2027-01-02", base, base)
	open.Status = "open"
	open.Acceptance = nil
	r.writeRound(open)
	r.write("internal/foo.go", "package internal\n\nfunc Foo() {}\n")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "无 accepted CR", "REV-001", "修复：", "基线", "当前 HEAD")
	if rep.LatestAcceptedCR != nil {
		t.Fatalf("open round 不应被当作 accepted CR: %+v", rep.LatestAcceptedCR)
	}
	if rep.Baseline != base || rep.BaselineSource != baselineSourceRootCommit {
		t.Fatalf("应回退到根提交基线: %s (%s)", rep.Baseline, rep.BaselineSource)
	}
	if !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("应触发 sensitivePath: %+v", rep.Triggers)
	}
}

func TestReviewGateCRValidationREV002(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *gateRepo, base, head string, round *records.Round)
		want   []string
	}{
		{
			name: "p0_unfixed",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Findings = []records.Finding{{ID: "CR-1", Severity: "P0", Title: "p0", Status: "deferred", Disposition: "deferred", Evidence: "x"}}
			},
			want: []string{"P0", "CR-1", "未修复"},
		},
		{
			name: "p1_unfixed",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Findings = []records.Finding{{ID: "CR-2", Severity: "P1", Title: "p1", Status: "deferred", Disposition: "deferred", Evidence: "x"}}
			},
			want: []string{"P1", "CR-2", "未修复"},
		},
		{
			name: "p2_unfixed",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Findings = []records.Finding{{ID: "CR-3", Severity: "P2", Title: "p2", Status: "accepted", Disposition: "accepted-risk", Evidence: "x"}}
			},
			want: []string{"P2", "CR-3", "未修复"},
		},
		{
			name:   "acceptance_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.Acceptance = nil },
			want:   []string{"acceptance"},
		},
		{
			name: "outcome_not_accepted",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Acceptance.Outcome = "rejected"
			},
			want: []string{"acceptance.outcome", "rejected"},
		},
		{
			name: "acceptance_date_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Acceptance.Date = ""
			},
			want: []string{"acceptance.date"},
		},
		{
			name: "acceptance_evidence_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Acceptance.Evidence = ""
			},
			want: []string{"evidence"},
		},
		{
			name:   "reviewer_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.Reviewer = "" },
			want:   []string{"reviewer"},
		},
		{
			name:   "verifier_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.Verifier = "" },
			want:   []string{"verifier"},
		},
		{
			name:   "base_commit_invalid",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.BaseCommit = "deadbeefdeadbeef" },
			want:   []string{"baseCommit", "无法解析"},
		},
		{
			name: "base_not_ancestor_of_head",
			mutate: func(r *gateRepo, _, _ string, round *records.Round) {
				round.BaseCommit = r.sideCommit()
			},
			want: []string{"baseCommit", "不是 headCommit", "祖先"},
		},
		{
			name:   "head_commit_empty",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.HeadCommit = "" },
			want:   []string{"headCommit 为空"},
		},
		{
			name:   "head_commit_invalid",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.HeadCommit = "deadbeefdeadbeef" },
			want:   []string{"headCommit", "无法解析为提交", "不静默回退"},
		},
		{
			name: "head_not_ancestor_of_HEAD",
			mutate: func(r *gateRepo, _, _ string, round *records.Round) {
				round.HeadCommit = r.sideCommit()
			},
			want: []string{"headCommit", "不是当前 HEAD", "祖先"},
		},
		{
			name:   "schema_invalid",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) { round.Schema = "trwc/v0" },
			want:   []string{"schema"},
		},
		{
			name: "finding_disposition_missing",
			mutate: func(_ *gateRepo, _, _ string, round *records.Round) {
				round.Findings = []records.Finding{{ID: "CR-4", Severity: "P2", Title: "missing evidence", Status: "fixed"}}
			},
			want: []string{"disposition"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newGateRepo(t)
			base := r.baseline("")
			r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
			h1 := r.commit("feature")
			round := validRound("2027-01-02", "2027-01-02", base, h1)
			tc.mutate(r, base, h1, &round)
			r.writeRound(round)

			rep, err := r.run(gateReview)
			want := append([]string{"2027-01-02", "修复："}, tc.want...)
			requireRuleError(t, rep, err, ruleREV002, want...)
			if len(rep.Problems) == 0 {
				t.Fatalf("REV-002 应给出具体问题列表: %+v", rep)
			}
			if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.RoundID != "2027-01-02" {
				t.Fatalf("应报告最新 accepted CR 摘要: %+v", rep.LatestAcceptedCR)
			}
		})
	}
}

func TestReviewGateRoundIDDirMismatchREV002(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
	h1 := r.commit("feature")
	round := validRound("2027-01-02-01", "2027-01-02", base, h1)
	raw, err := json.MarshalIndent(round, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	r.writeRoundRaw("2027-01-02-02", string(raw)+"\n")

	rep, rerr := r.run(gateReview)
	requireRuleError(t, rep, rerr, ruleREV002, "roundId", "不一致", "2027-01-02-01", "2027-01-02-02")
}

func TestReviewGateMilestoneAndModeTriggers(t *testing.T) {
	t.Run("milestone completed triggers even though ROADMAP excluded", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "已完成", "v2-26": "未开始"}))

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "v2-25", "里程碑", "REV-001", "修复：")
		if !hasTrigger(rep, "milestoneCompleted") {
			t.Fatalf("应触发 milestoneCompleted: %+v", rep.Triggers)
		}
		if rep.Counts.ReviewFiles != 0 {
			t.Fatalf("ROADMAP 应被排除出阈值统计: %+v", rep.Counts)
		}
		if len(rep.CompletedMilestones) != 1 || rep.CompletedMilestones[0] != "v2-25" {
			t.Fatalf("completedMilestones 应为 [v2-25]: %+v", rep.CompletedMilestones)
		}
	})

	t.Run("milestone covered by accepted CR", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "已完成", "v2-26": "未开始"}))
		r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
		h1 := r.commit("complete v2-25")
		r.writeRound(validRound("2027-01-02", "2027-01-02", base, h1))

		rep, err := r.run(gateReview)
		requirePass(t, rep, err)
		if rep.Triggered || rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
			t.Fatalf("accepted CR 应覆盖里程碑完成: %+v", rep)
		}
	})

	t.Run("review requireOnMilestone=false disables milestone trigger", func(t *testing.T) {
		arch := archJSON(t, func(m map[string]any) {
			reviewGuardMap(m)["requireOnMilestone"] = false
		})
		r := newGateRepo(t)
		r.baseline(arch)
		r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "已完成", "v2-26": "未开始"}))

		rep, err := r.run(gateReview)
		requirePass(t, rep, err)
		if rep.Triggered || len(rep.Triggers) != 0 {
			t.Fatalf("requireOnMilestone=false 时里程碑不应触发 review-gate: %+v", rep)
		}
	})

	t.Run("developmentMode change triggers", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("truss.project/project.json", strings.Replace(defaultProjectJSON, `"developmentMode": "framework"`, `"developmentMode": "governance"`, 1))

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "developmentMode", "framework → governance", "REV-001", "修复：")
		if !hasTrigger(rep, "developmentModeChanged") || !hasTrigger(rep, "sensitivePath") {
			t.Fatalf("应同时触发模式变化与 project.json 敏感路径: %+v", rep.Triggers)
		}
	})

	t.Run("missing developmentMode defaults to governance", func(t *testing.T) {
		noModeProject := `{
  "schemaVersion": "twc/v1",
  "name": "gate-test",
  "description": "process gate test project",
  "acceptance": ["go test ./..."]
}
`
		r := newGateRepo(t)
		r.baselineWith("", noModeProject, "")
		r.write("truss.project/project.json", defaultProjectJSON) // 显式 framework

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "developmentMode", "governance → framework")
		details := triggerDetails(rep, "developmentModeChanged")
		if len(details) != 1 || !strings.Contains(details[0], "governance → framework") {
			t.Fatalf("缺失 developmentMode 应视为 governance: %+v", rep.Triggers)
		}

		// 两边都缺失 → 不算模式变化（其它改动不触发）。
		r2 := newGateRepo(t)
		r2.baselineWith("", noModeProject, "")
		r2.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")
		rep2, err2 := r2.run(gateReview)
		requirePass(t, rep2, err2)
		if rep2.Triggered {
			t.Fatalf("两边均为 governance（缺失）时不应触发模式变化: %+v", rep2.Triggers)
		}
	})
}

func TestReviewGateContextCancellation(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	r.write("internal/foo.go", "package internal\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := runGateCtx(t, ctx, gateReview, r.root, r.dataDir)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的 context 应返回 context.Canceled，实际 err=%v rep=%+v", err, rep)
	}
}

func TestGateJSONShape(t *testing.T) {
	t.Run("review not triggered", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")
		raw, err := Builtins()[gateReview](context.Background(), workflow.Env{ProjectRoot: r.root, DataDir: r.dataDir})
		if err != nil {
			t.Fatalf("期望通过: %v", err)
		}
		var m map[string]any
		if jerr := json.Unmarshal(raw, &m); jerr != nil {
			t.Fatalf("输出不是 JSON 对象: %v\n%s", jerr, raw)
		}
		for _, key := range []string{"ok", "gate", "triggered", "baseline", "baselineSource", "head", "triggers", "counts", "latestAcceptedCR", "candidateDevnotes", "activeRoundId"} {
			if _, ok := m[key]; !ok {
				t.Fatalf("JSON 输出缺少字段 %q: %s", key, raw)
			}
		}
		if m["ok"] != true || m["gate"] != gateReview || m["triggered"] != false || m["baseline"] != base {
			t.Fatalf("JSON 基本字段不符: %s", raw)
		}
		triggers, ok := m["triggers"].([]any)
		if !ok || len(triggers) != 0 {
			t.Fatalf("triggers 应为空数组: %s", raw)
		}
		if m["latestAcceptedCR"] != nil {
			t.Fatalf("latestAcceptedCR 应为 null: %s", raw)
		}
		cands, ok := m["candidateDevnotes"].([]any)
		if !ok || len(cands) != 0 {
			t.Fatalf("candidateDevnotes 应为空数组: %s", raw)
		}
		counts, ok := m["counts"].(map[string]any)
		if !ok {
			t.Fatalf("counts 应为对象: %s", raw)
		}
		for _, key := range []string{"unreviewedFiles", "unreviewedLines", "reviewFiles", "reviewLines", "excludedFiles", "maxFiles", "maxChangedLines", "thresholdExceeded"} {
			if _, ok := counts[key]; !ok {
				t.Fatalf("counts 缺少字段 %q: %s", key, raw)
			}
		}
		if counts["unreviewedFiles"] != float64(1) || counts["reviewFiles"] != float64(1) || counts["maxFiles"] != float64(10) {
			t.Fatalf("counts 值不符: %s", raw)
		}
	})

	t.Run("decision not triggered", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")
		raw, err := Builtins()[gateDecision](context.Background(), workflow.Env{ProjectRoot: r.root, DataDir: r.dataDir})
		if err != nil {
			t.Fatalf("期望通过: %v", err)
		}
		var m map[string]any
		if jerr := json.Unmarshal(raw, &m); jerr != nil {
			t.Fatalf("输出不是 JSON 对象: %v\n%s", jerr, raw)
		}
		for _, key := range []string{"ok", "gate", "triggered", "baseline", "triggers", "counts", "latestAcceptedCR", "candidateDevnotes"} {
			if _, ok := m[key]; !ok {
				t.Fatalf("JSON 输出缺少字段 %q: %s", key, raw)
			}
		}
		if m["ok"] != true || m["gate"] != gateDecision || m["triggered"] != false || m["baseline"] != base {
			t.Fatalf("JSON 基本字段不符: %s", raw)
		}
		if triggers, ok := m["triggers"].([]any); !ok || len(triggers) != 0 {
			t.Fatalf("triggers 应为空数组: %s", raw)
		}
		if cands, ok := m["candidateDevnotes"].([]any); !ok || len(cands) != 0 {
			t.Fatalf("candidateDevnotes 应为空数组: %s", raw)
		}
	})
}

// pad2 把 1..99 格式化为两位字符串，便于生成稳定的测试文件名。
func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
