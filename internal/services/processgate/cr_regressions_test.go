// 本文件（cr_regressions_test.go）：CR-397（CR 提交哈希必须固定 SHA）、CR-398（glob 与 arch-check 对齐）、
// CR-401（decision-gate 校验最新 accepted CR 有效性）、CR-402（新增且已完成的里程碑计入完成触发）的回归测试。
//
// truss: v2.7.12-alpha

package processgate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
)

// newAcceptedCRFixture 建立一个含一次敏感提交 h1 的项目夹具，返回仓库、基线、h1 与当前分支名。
func newAcceptedCRFixture(t *testing.T) (r *gateRepo, base, head, branch string) {
	t.Helper()
	r = newGateRepo(t)
	base = r.baseline("")
	r.write("internal/feature.go", "package internal\n\nfunc Feature() {}\n")
	head = r.commit("feature")
	branch = r.git("symbolic-ref", "--short", "HEAD")
	return r, base, head, branch
}

// TestCR397SymbolicCommitHashesRejected 覆盖 HEAD、分支名、tag、rev 表达式作为 headCommit 均 REV-002；
// review-gate 与 decision-gate 共用同一严格口径。
func TestCR397SymbolicCommitHashesRejected(t *testing.T) {
	cases := []struct {
		name string
		spec func(r *gateRepo, branch, head string) string
	}{
		{"HEAD", func(_ *gateRepo, _, _ string) string { return "HEAD" }},
		{"branch name", func(_ *gateRepo, branch, _ string) string { return branch }},
		{"HEAD~0", func(_ *gateRepo, _, _ string) string { return "HEAD~0" }},
		{"HEAD parent expression", func(_ *gateRepo, _, _ string) string { return "HEAD~1" }},
		{"refs/heads path", func(_ *gateRepo, branch, _ string) string { return "refs/heads/" + branch }},
		{"tag", func(r *gateRepo, _, head string) string {
			r.git("tag", "reviewed-tag", head)
			return "reviewed-tag"
		}},
		{"hex-looking branch name", func(r *gateRepo, _, head string) string {
			name := "deadbee"
			if strings.HasPrefix(head, name) {
				name = "beef123"
			}
			r.git("branch", name, head)
			return name
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, base, head, branch := newAcceptedCRFixture(t)
			spec := tc.spec(r, branch, head)
			round := validRound("2027-01-02", "2027-01-02", base, head)
			round.HeadCommit = spec
			r.writeRound(round)

			rep, err := r.run(gateReview)
			requireRuleError(t, rep, err, ruleREV002,
				"2027-01-02", fmt.Sprintf("headCommit %q", spec), "固定提交哈希", "7–40 位 hex", "不接受 HEAD/分支/tag", "修复：")
			if rep.Baseline != "" {
				t.Fatalf("符号 headCommit 不应解析出基线: %+v", rep)
			}
			if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.RoundID != "2027-01-02" {
				t.Fatalf("失败报告仍应保留最新 accepted CR 摘要: %+v", rep.LatestAcceptedCR)
			}

			drep, derr := r.run(gateDecision)
			requireRuleError(t, drep, derr, ruleREV002,
				fmt.Sprintf("headCommit %q", spec), "固定提交哈希", "修复：")
		})
	}
}

// TestCR397SymbolicBaseCommitRejected 覆盖 baseCommit 为符号引用时 REV-002（两个门禁都校验 baseCommit）。
func TestCR397SymbolicBaseCommitRejected(t *testing.T) {
	cases := []struct {
		name string
		spec func(branch string) string
	}{
		{"HEAD", func(string) string { return "HEAD" }},
		{"branch name", func(branch string) string { return branch }},
		{"HEAD~0", func(string) string { return "HEAD~0" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, base, head, branch := newAcceptedCRFixture(t)
			spec := tc.spec(branch)
			round := validRound("2027-01-02", "2027-01-02", base, head)
			round.BaseCommit = spec
			r.writeRound(round)

			rep, err := r.run(gateReview)
			requireRuleError(t, rep, err, ruleREV002,
				"2027-01-02", fmt.Sprintf("baseCommit %q", spec), "固定提交哈希", "修复：")
			if rep.LatestAcceptedCR == nil {
				t.Fatalf("应保留最新 accepted CR 摘要: %+v", rep)
			}

			drep, derr := r.run(gateDecision)
			requireRuleError(t, drep, derr, ruleREV002,
				fmt.Sprintf("baseCommit %q", spec), "固定提交哈希")
		})
	}
}

// TestCR397CommitHashLengthBounds 验证只接受 7–40 位 hex：6 位、41 位与非 hex 均 REV-002。
func TestCR397CommitHashLengthBounds(t *testing.T) {
	r, base, head, _ := newAcceptedCRFixture(t)
	cases := []struct {
		name string
		spec string
	}{
		{"too short 6 hex", head[:6]},
		{"too long 41 hex", head + "a"},
		{"non hex", "zzzzzzz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			round := validRound("2027-01-02", "2027-01-02", base, head)
			round.HeadCommit = tc.spec
			r.writeRound(round)

			rep, err := r.run(gateReview)
			requireRuleError(t, rep, err, ruleREV002,
				fmt.Sprintf("headCommit %q", tc.spec), "固定提交哈希", "7–40 位 hex")
		})
	}
}

// TestCR397ShortSHAFixedBaselineDoesNotDrift 验证 7 位短 SHA 被解析为固定提交；HEAD 前进后基线仍是该提交，
// 不会像分支/tag 那样随 HEAD 漂移。
func TestCR397ShortSHAFixedBaselineDoesNotDrift(t *testing.T) {
	r, base, h1, _ := newAcceptedCRFixture(t)
	round := validRound("2027-01-02", "2027-01-02", base[:7], h1[:7])
	r.writeRound(round)

	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("短 SHA headCommit 应解析为完整提交 %s: baseline=%s source=%s", h1, rep.Baseline, rep.BaselineSource)
	}
	if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.HeadCommit != h1[:7] {
		t.Fatalf("latestAcceptedCR 应保留记录原始短 SHA: %+v", rep.LatestAcceptedCR)
	}

	// 分支继续前进（新增一个小而非敏感的提交 h2）；基线必须仍是固定 h1，不能漂移到 HEAD。
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")
	h2 := r.commit("advance branch")
	if h2 == h1 {
		t.Fatal("期望产生新的 HEAD 提交")
	}
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Head != h2 || rep.Baseline != h1 {
		t.Fatalf("HEAD 前进后基线应仍为固定 %s、HEAD 为 %s，实际 baseline=%s head=%s", h1, h2, rep.Baseline, rep.Head)
	}
	if rep.Triggered || rep.Counts.ReviewFiles != 1 || rep.Counts.ReviewLines != 1 {
		t.Fatalf("剩余改动应从固定基线 h1 计算（1 文件 1 行）: %+v", rep)
	}

	drep, derr := r.run(gateDecision)
	requirePass(t, drep, derr)
	if drep.Baseline != h1 || drep.Head != h2 || drep.Triggered {
		t.Fatalf("decision-gate 基线也应固定为 %s 且不随 HEAD 漂移: baseline=%s head=%s triggers=%+v", h1, drep.Baseline, drep.Head, drep.Triggers)
	}
}

// TestCR397BranchHeadCommitDoesNotDriftAfterAdvance 验证 headCommit 写成分支名时：推进分支/HEAD 前后都 REV-002，
// 不会因为分支前进而变成“基线=当前 HEAD”的永久放行。
func TestCR397BranchHeadCommitDoesNotDriftAfterAdvance(t *testing.T) {
	r, base, h1, branch := newAcceptedCRFixture(t)
	round := validRound("2027-01-02", "2027-01-02", base, h1)
	round.HeadCommit = branch
	r.writeRound(round)

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, fmt.Sprintf("headCommit %q", branch), "固定提交哈希")

	// 分支前进并新增敏感改动；仍必须 REV-002，而不是把基线漂移到新 HEAD 后放行。
	r.write("internal/after.go", "package internal\n\nfunc After() {}\n")
	r.commit("advance branch")
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, fmt.Sprintf("headCommit %q", branch), "固定提交哈希", "不静默回退")
	if rep.Triggered || rep.Baseline != "" {
		t.Fatalf("分支名 headCommit 不应产生基线或进入触发判断: %+v", rep)
	}
	drep, derr := r.run(gateDecision)
	requireRuleError(t, drep, derr, ruleREV002, fmt.Sprintf("headCommit %q", branch), "固定提交哈希")
}

// TestCR397BaselineRefStillAcceptsBranchRef 验证 guards.review.baselineRef 仍可使用分支等引用（不是固定 SHA 限制对象）。
func TestCR397BaselineRefStillAcceptsBranchRef(t *testing.T) {
	r := newGateRepo(t)
	arch := baselineTestArch(t, nil)
	base := r.baseline(arch)
	r.git("branch", "baseline-branch", base)
	r.write("internal/change.go", "package internal\n")
	r.write("truss.project/architecture.json", baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = "baseline-branch"
	}))
	r.commit("branch baselineRef")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/change.go", "REV-001")
	if rep.Baseline != base || rep.BaselineSource != baselineSourceBaselineRef || rep.BaselineRef != "baseline-branch" {
		t.Fatalf("baselineRef 分支引用应解析到 %s: baseline=%s source=%s ref=%s", base, rep.Baseline, rep.BaselineSource, rep.BaselineRef)
	}
}

// TestCR398GlobFieldsAligned 验证 sensitivePaths / decisionPaths / excludePaths 都使用与 arch-check 一致的
// glob 语义：? 单 rune、// 与尾 / 清理、** 零段。
func TestCR398GlobFieldsAligned(t *testing.T) {
	arch := archJSON(t, func(m map[string]any) {
		m["sensitivePaths"] = []any{"truss.project/architecture.json", "./internal//?.go/"}
		m["decisionPaths"] = []any{"truss.project/architecture.json", "sdk//./?.go/"}
		reviewGuardMap(m)["excludePaths"] = []any{"docs//**/"}
	})
	r := newGateRepo(t)
	r.baseline(arch)

	// excludePaths：docs//**/ 归一化为 docs/**，未跟踪 docs 文件超过 500 行仍被排除出阈值。
	r.write("docs/huge.md", repeatLines(501, "doc"))
	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Counts.UnreviewedLines != 501 || rep.Counts.ReviewFiles != 0 || rep.Counts.ReviewLines != 0 || rep.Counts.ExcludedFiles != 1 {
		t.Fatalf("excludePaths 的 // 与尾 / 清理后应排除 docs/**: %+v", rep.Counts)
	}

	// sensitivePaths：./internal//?.go/ 归一化为 internal/?.go，命中 internal/a.go。
	r.write("internal/a.go", "package internal\n")
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/a.go", "internal/?.go", "REV-001")
	if !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("? 应命中 internal/a.go 的 sensitivePath: %+v", rep.Triggers)
	}
	drep, derr := r.run(gateDecision)
	requirePass(t, drep, derr)
	if drep.Triggered {
		t.Fatalf("internal/a.go 不在 decisionPaths（sdk/?.go）中，不应触发 decision-gate: %+v", drep.Triggers)
	}

	// ? 只匹配单个 rune：internal/ab.go 不命中 internal/?.go。
	r.remove("docs/huge.md")
	r.remove("internal/a.go")
	r.write("internal/ab.go", "package internal\n")
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Triggered || rep.Counts.ReviewFiles != 1 {
		t.Fatalf("? 不应匹配两个字符的 internal/ab.go: %+v", rep)
	}

	// decisionPaths：sdk//./?.go/ 归一化为 sdk/?.go，命中 sdk/a.go → DEC-001。
	r.remove("internal/ab.go")
	r.write("sdk/a.go", "package sdk\n")
	drep, derr = r.run(gateDecision)
	requireRuleError(t, drep, derr, ruleDEC001, "sdk/a.go", "sdk/?.go", "decisionPaths", "DEC-001")
	if !hasTrigger(drep, "decisionPath") {
		t.Fatalf("? 应命中 sdk/a.go 的 decisionPath: %+v", drep.Triggers)
	}

	// sdk/ab.go 不命中单字符 ? → decision-gate 不触发。
	r.remove("sdk/a.go")
	r.write("sdk/ab.go", "package sdk\n")
	drep, derr = r.run(gateDecision)
	requirePass(t, drep, derr)
	if drep.Triggered {
		t.Fatalf("? 不应匹配两个字符的 sdk/ab.go: %+v", drep.Triggers)
	}
}

// TestCR401DecisionGateRejectsInvalidAcceptedCR 验证 decision-gate 在使用最新 accepted CR 基线前按
// review-gate 同口径校验记录；记录无效即 REV-002（即使当前没有 decision 触发条件）。
func TestCR401DecisionGateRejectsInvalidAcceptedCR(t *testing.T) {
	t.Run("valid accepted CR passes", func(t *testing.T) {
		r, base, head, _ := newAcceptedCRFixture(t)
		r.writeRound(validRound("2027-01-02", "2027-01-02", base, head))

		rep, err := r.run(gateDecision)
		requirePass(t, rep, err)
		if rep.Baseline != head || rep.BaselineSource != baselineSourceLatestAcceptedCR {
			t.Fatalf("有效 accepted CR 应前移基线: %s (%s)", rep.Baseline, rep.BaselineSource)
		}
	})

	cases := []struct {
		name   string
		mutate func(base, head string, round *records.Round)
		want   []string
	}{
		{
			name:   "acceptance null",
			mutate: func(_, _ string, round *records.Round) { round.Acceptance = nil },
			want:   []string{"acceptance"},
		},
		{
			name: "outcome rejected",
			mutate: func(_, _ string, round *records.Round) {
				round.Acceptance.Outcome = "rejected"
			},
			want: []string{"acceptance.outcome", "rejected"},
		},
		{
			name: "p1 unfixed",
			mutate: func(_, _ string, round *records.Round) {
				round.Findings = []records.Finding{{
					ID: "CR-9", Severity: "P1", Title: "p1", Status: "deferred", Disposition: "deferred", Evidence: "x",
				}}
			},
			want: []string{"P1", "CR-9", "未修复"},
		},
		{
			name: "headCommit symbolic",
			mutate: func(_, _ string, round *records.Round) {
				round.HeadCommit = "HEAD"
			},
			want: []string{`headCommit "HEAD"`, "固定提交哈希"},
		},
		{
			name: "baseCommit symbolic",
			mutate: func(_, _ string, round *records.Round) {
				round.BaseCommit = "HEAD~0"
			},
			want: []string{`baseCommit "HEAD~0"`, "固定提交哈希"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, base, head, _ := newAcceptedCRFixture(t)
			round := validRound("2027-01-02", "2027-01-02", base, head)
			tc.mutate(base, head, &round)
			r.writeRound(round)

			// 当前窗口没有触发 decision-gate 的改动（只剩被 excludePaths 排除的 .codereview 记录）；
			// 但最新 accepted CR 会被用作基线，因此必须在使用前校验并 REV-002。
			rep, err := r.run(gateDecision)
			wants := append([]string{"2027-01-02", "修复："}, tc.want...)
			requireRuleError(t, rep, err, ruleREV002, wants...)
			if rep.Triggered {
				t.Fatalf("无效 accepted CR 应在触发判断前 REV-002: %+v", rep)
			}
			if len(rep.Problems) == 0 {
				t.Fatalf("应给出具体问题列表: %+v", rep)
			}
			if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.RoundID != "2027-01-02" {
				t.Fatalf("应报告最新 accepted CR 摘要: %+v", rep.LatestAcceptedCR)
			}
		})
	}
}

// TestCR402NewlyAddedCompletedMilestone 验证基线中不存在的里程碑、当前新增且已完成时也计入完成触发，
// 并同样受 requireOnMilestone 控制、需要 accepted devnote 的 milestones 覆盖。
func TestCR402NewlyAddedCompletedMilestone(t *testing.T) {
	newRoadmap := func() string {
		return roadmapMarkdown(map[string]string{
			"v2-24": "已完成", "v2-25": "未开始", "v2-26": "未开始", "v2-27": "已完成",
		})
	}

	t.Run("review-gate triggers", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("ROADMAP.md", newRoadmap())

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV001, "v2-27", "里程碑", "新增", "已完成", "REV-001", "修复：")
		if !hasTrigger(rep, "milestoneCompleted") {
			t.Fatalf("新增且已完成的 v2-27 应触发 milestoneCompleted: %+v", rep.Triggers)
		}
		if len(rep.CompletedMilestones) != 1 || rep.CompletedMilestones[0] != "v2-27" {
			t.Fatalf("completedMilestones 应只含新增完成的 v2-27: %+v", rep.CompletedMilestones)
		}
		details := triggerDetails(rep, "milestoneCompleted")
		if len(details) != 1 || !strings.Contains(details[0], "v2-27") || !strings.Contains(details[0], "新增") {
			t.Fatalf("新增完成里程碑的触发明细不符: %+v", details)
		}
	})

	t.Run("decision-gate requires devnote coverage", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		roundID := r.startRound()
		r.write("ROADMAP.md", newRoadmap())
		r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, Milestones: []string{"v2-24"}})

		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC002, "v2-27", "milestones", "DEC-002", "修复：", "index-build")
		if !hasTrigger(rep, "milestoneCompleted") {
			t.Fatalf("新增且已完成的 v2-27 应触发 milestoneCompleted: %+v", rep.Triggers)
		}
		if len(rep.CompletedMilestones) != 1 || rep.CompletedMilestones[0] != "v2-27" {
			t.Fatalf("completedMilestones 应只含 v2-27: %+v", rep.CompletedMilestones)
		}

		// 候选 devnote 的 milestones 覆盖 v2-27 后通过。
		r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, Milestones: []string{"v2-24", "v2-27"}})
		rep, err = r.run(gateDecision)
		requirePass(t, rep, err)
		if !rep.Triggered || !hasTrigger(rep, "milestoneCompleted") {
			t.Fatalf("覆盖后应触发且通过: %+v", rep)
		}
	})

	t.Run("requireOnMilestone=false disables new completed milestone", func(t *testing.T) {
		arch := archJSON(t, func(m map[string]any) {
			reviewGuardMap(m)["requireOnMilestone"] = false
			decisionGuardMap(m)["requireOnMilestone"] = false
		})
		r := newGateRepo(t)
		r.baseline(arch)
		r.write("ROADMAP.md", newRoadmap())

		rep, err := r.run(gateReview)
		requirePass(t, rep, err)
		if rep.Triggered || len(rep.Triggers) != 0 {
			t.Fatalf("review requireOnMilestone=false 时新增完成里程碑不应触发: %+v", rep)
		}
		drep, derr := r.run(gateDecision)
		requirePass(t, drep, derr)
		if drep.Triggered || len(drep.Triggers) != 0 {
			t.Fatalf("decision requireOnMilestone=false 时新增完成里程碑不应触发: %+v", drep)
		}
	})
}
