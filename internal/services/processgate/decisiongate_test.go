// 本文件（decisiongate_test.go）：decision-gate 测试——小改通过、决策路径 DEC-001、active round/改动关联的
// accepted devnote 通过、draft/四节非法/里程碑未覆盖 DEC-002、模式变化、CR 后基线前移与配置边界。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDecisionGateSmallChangePasses(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")

	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if rep.Triggered || len(rep.Triggers) != 0 {
		t.Fatalf("小改不应触发 decision-gate: %+v", rep)
	}
	if rep.Baseline != base || rep.BaselineSource != baselineSourceRootCommit {
		t.Fatalf("基线应为根提交 %s: %s (%s)", base, rep.Baseline, rep.BaselineSource)
	}
	if rep.ActiveRoundID != "" {
		t.Fatalf("没有 active round 时应为空: %q", rep.ActiveRoundID)
	}
	if len(rep.CandidateDevnotes) != 0 {
		t.Fatalf("未触发时不应有候选 devnote: %+v", rep.CandidateDevnotes)
	}
}

func TestDecisionGateDecisionPathDEC001(t *testing.T) {
	t.Run("no active round", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")

		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001,
			"sdk/api.go", "decisionPaths", "sdk/**", "没有 active write round", "缺失", "_TEMPLATE", "index-build", "truss run -workflow default .", "accepted")
		if !rep.Triggered || !hasTrigger(rep, "decisionPath") {
			t.Fatalf("应触发 decisionPath: %+v", rep.Triggers)
		}
		if len(rep.CandidateDevnotes) != 0 {
			t.Fatalf("无 devnote 时候选应为空: %+v", rep.CandidateDevnotes)
		}
		if rep.Baseline != base {
			t.Fatalf("基线应为根提交 %s，实际 %s", base, rep.Baseline)
		}
		if !strings.Contains(err.Error(), shortSHA(base)) {
			t.Fatalf("DEC-001 错误应包含基线提交 %s: %s", shortSHA(base), err)
		}
	})

	t.Run("active round without devnote", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		roundID := r.startRound()
		r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")

		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001, roundID, "active write round", "sdk/api.go", "DEC-001")
		if rep.ActiveRoundID != roundID {
			t.Fatalf("activeRoundId 应为 %s，实际 %q", roundID, rep.ActiveRoundID)
		}
		if !hasTrigger(rep, "decisionPath") {
			t.Fatalf("应触发 decisionPath: %+v", rep.Triggers)
		}
		if rep.Baseline != base {
			t.Fatalf("基线应为根提交 %s", base)
		}
	})
}

func TestDecisionGateAcceptedDevnoteWithActiveRoundPasses(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	roundID := r.startRound()
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, Milestones: []string{"v2-25"}})

	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if !rep.Triggered || !hasTrigger(rep, "decisionPath") {
		t.Fatalf("应触发并因 devnote 通过: %+v", rep)
	}
	if rep.Baseline != base || rep.ActiveRoundID != roundID {
		t.Fatalf("基线/activeRoundId 不符: baseline=%s activeRoundId=%s", rep.Baseline, rep.ActiveRoundID)
	}
	if len(rep.CandidateDevnotes) != 1 {
		t.Fatalf("应有一个候选 devnote: %+v", rep.CandidateDevnotes)
	}
	c := rep.CandidateDevnotes[0]
	if c.File != file || c.Status != "accepted" || c.RoundID != roundID || !c.Accepted || !c.Associated || c.Problem != "" {
		t.Fatalf("候选 devnote 明细不符: %+v", c)
	}
	if len(c.Milestones) != 1 || c.Milestones[0] != "v2-25" {
		t.Fatalf("候选 milestones 不符: %+v", c.Milestones)
	}
}

func TestDecisionGateAcceptedDevnoteInChangedFilesPasses(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	// 没有 active write round，也没有 roundId；devnote 文件作为本次改动的一部分出现即可关联。
	file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: ""})

	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if rep.ActiveRoundID != "" {
		t.Fatalf("没有 active round 时 activeRoundId 应为空: %q", rep.ActiveRoundID)
	}
	if len(rep.CandidateDevnotes) != 1 || rep.CandidateDevnotes[0].File != file || !rep.CandidateDevnotes[0].Accepted {
		t.Fatalf("随改动提交的 accepted devnote 应成为候选: %+v", rep.CandidateDevnotes)
	}
}

func TestDecisionGateDraftDevnoteDEC002(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	roundID := r.startRound()
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	file := r.writeDevnote(devnoteSpec{Status: "draft", RoundID: roundID})

	rep, err := r.run(gateDecision)
	requireRuleError(t, rep, err, ruleDEC002, "DEC-002", file, `status="draft"`, "未 accepted", "修复：", "index-build", "truss run -workflow default .")
	if len(rep.CandidateDevnotes) != 1 {
		t.Fatalf("应列出关联的 draft devnote: %+v", rep.CandidateDevnotes)
	}
	c := rep.CandidateDevnotes[0]
	if c.Accepted || c.Problem == "" || !strings.Contains(c.Problem, "draft") {
		t.Fatalf("draft 候选应标记未 accepted 并给出原因: %+v", c)
	}
	if len(rep.Problems) == 0 || !strings.Contains(rep.Problems[0], "draft") {
		t.Fatalf("problems 应包含 draft 问题: %+v", rep.Problems)
	}
}

func TestDecisionGateDraftAlongsideAcceptedPasses(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	roundID := r.startRound()
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	draft := r.writeDevnote(devnoteSpec{ID: "0121", Status: "draft", RoundID: roundID})
	accepted := r.writeDevnote(devnoteSpec{ID: "0120", Status: "accepted", RoundID: roundID})

	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if len(rep.CandidateDevnotes) != 2 {
		t.Fatalf("应列出两条关联 devnote: %+v", rep.CandidateDevnotes)
	}
	byFile := map[string]devnoteCandidate{}
	for _, c := range rep.CandidateDevnotes {
		byFile[c.File] = c
	}
	if c := byFile[draft]; c.Accepted || c.Problem == "" {
		t.Fatalf("draft devnote 应标记未 accepted: %+v", c)
	}
	if c := byFile[accepted]; !c.Accepted || c.Problem != "" {
		t.Fatalf("accepted devnote 应成为候选: %+v", c)
	}
}

func TestDecisionGateInvalidDevnoteDEC002(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	roundID := r.startRound()
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, OmitSection: "后果"})

	rep, err := r.run(gateDecision)
	requireRuleError(t, rep, err, ruleDEC002, "DEC-002", file, "meta/四节不合法", "后果", "修复：", "index-build")
	if len(rep.CandidateDevnotes) != 1 {
		t.Fatalf("应列出关联的非法 devnote: %+v", rep.CandidateDevnotes)
	}
	c := rep.CandidateDevnotes[0]
	if c.Accepted || !strings.Contains(c.Problem, "meta/四节不合法") || !strings.Contains(c.Problem, "后果") {
		t.Fatalf("非法 devnote 候选应标记问题: %+v", c)
	}
}

func TestDecisionGateUnassociatedDevnoteDEC001(t *testing.T) {
	build := func(t *testing.T, withActiveRound bool, devnoteRoundID string) (*gateRepo, string) {
		t.Helper()
		r := newGateRepo(t)
		r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: devnoteRoundID})
		r.baseline("")
		roundID := ""
		if withActiveRound {
			roundID = r.startRound()
		}
		r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
		return r, roundID
	}

	t.Run("committed accepted devnote without association", func(t *testing.T) {
		r, _ := build(t, false, "20270101T000000-aaaaaaaa")
		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001, "sdk/api.go", "没有 active write round", "缺失", "修复：")
		if len(rep.CandidateDevnotes) != 0 {
			t.Fatalf("未关联 round 且文件未改动的 devnote 不应成为候选: %+v", rep.CandidateDevnotes)
		}
	})

	t.Run("roundId mismatch with active round", func(t *testing.T) {
		r, roundID := build(t, true, "20270101T000000-aaaaaaaa")
		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001, roundID, "active write round", "缺失")
		if len(rep.CandidateDevnotes) != 0 {
			t.Fatalf("roundId 不匹配且文件未改动的 devnote 不应成为候选: %+v", rep.CandidateDevnotes)
		}
	})
}

func TestDecisionGateMilestoneCoverage(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	roundID := r.startRound()
	r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "已完成", "v2-26": "未开始"}))
	// 先写一条 accepted 但只覆盖 v2-24 的 devnote：v2-25 变为已完成未被覆盖 → DEC-002。
	file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, Milestones: []string{"v2-24"}})

	rep, err := r.run(gateDecision)
	requireRuleError(t, rep, err, ruleDEC002, "DEC-002", "v2-25", "milestones", file, "修复：", "index-build")
	if !hasTrigger(rep, "milestoneCompleted") {
		t.Fatalf("应触发 milestoneCompleted: %+v", rep.Triggers)
	}
	if len(rep.CompletedMilestones) != 1 || rep.CompletedMilestones[0] != "v2-25" {
		t.Fatalf("completedMilestones 应为 [v2-25]: %+v", rep.CompletedMilestones)
	}
	if len(rep.CandidateDevnotes) != 1 || !rep.CandidateDevnotes[0].Accepted {
		t.Fatalf("accepted devnote 应仍是候选: %+v", rep.CandidateDevnotes)
	}
	if len(rep.Problems) == 0 || !strings.Contains(rep.Problems[0], "v2-25") {
		t.Fatalf("problems 应指出未覆盖的 v2-25: %+v", rep.Problems)
	}

	// 补上 v2-25 后通过。
	r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID, Milestones: []string{"v2-24", "v2-25"}})
	rep, err = r.run(gateDecision)
	requirePass(t, rep, err)
	if !rep.Triggered || !hasTrigger(rep, "milestoneCompleted") {
		t.Fatalf("补覆盖后应触发且通过: %+v", rep)
	}
	if len(rep.CandidateDevnotes) != 1 || !rep.CandidateDevnotes[0].Accepted {
		t.Fatalf("candidateDevnotes 应包含 accepted 候选: %+v", rep.CandidateDevnotes)
	}
}

func TestDecisionGateMilestoneDisabled(t *testing.T) {
	arch := archJSON(t, func(m map[string]any) {
		decisionGuardMap(m)["requireOnMilestone"] = false
	})
	r := newGateRepo(t)
	r.baseline(arch)
	r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "已完成", "v2-26": "未开始"}))

	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if rep.Triggered || len(rep.Triggers) != 0 {
		t.Fatalf("guards.decision.requireOnMilestone=false 时里程碑不应触发: %+v", rep)
	}
}

func TestDecisionGateModeChangeRequiresDevnote(t *testing.T) {
	governanceProject := strings.Replace(defaultProjectJSON, `"developmentMode": "framework"`, `"developmentMode": "governance"`, 1)

	t.Run("with active round and accepted devnote passes", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		roundID := r.startRound()
		r.write("truss.project/project.json", governanceProject)
		file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: roundID})

		rep, err := r.run(gateDecision)
		requirePass(t, rep, err)
		if !hasTrigger(rep, "developmentModeChanged") {
			t.Fatalf("应触发 developmentModeChanged: %+v", rep.Triggers)
		}
		details := triggerDetails(rep, "developmentModeChanged")
		if len(details) != 1 || !strings.Contains(details[0], "framework → governance") {
			t.Fatalf("模式变化明细不符: %+v", details)
		}
		if rep.ModeChange == nil || rep.ModeChange.From != "framework" || rep.ModeChange.To != "governance" {
			t.Fatalf("modeChange 不符: %+v", rep.ModeChange)
		}
		if len(rep.CandidateDevnotes) != 1 || rep.CandidateDevnotes[0].File != file || !rep.CandidateDevnotes[0].Accepted {
			t.Fatalf("模式切换的 accepted devnote 应成为候选: %+v", rep.CandidateDevnotes)
		}
	})

	t.Run("without devnote DEC-001", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		roundID := r.startRound()
		r.write("truss.project/project.json", governanceProject)

		rep, err := r.run(gateDecision)
		requireRuleError(t, rep, err, ruleDEC001, "developmentMode", "framework → governance", roundID, "缺失", "修复：")
		if !hasTrigger(rep, "developmentModeChanged") {
			t.Fatalf("应触发 developmentModeChanged: %+v", rep.Triggers)
		}
	})

	t.Run("changed devnote file associates even when roundId does not match", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("truss.project/project.json", governanceProject)
		// 没有 active round；devnote 随本次改动新增（roundId 是旧值），仍满足模式变化的“本次窗口内记录”要求。
		file := r.writeDevnote(devnoteSpec{Status: "accepted", RoundID: "20270101T000000-aaaaaaaa"})

		rep, err := r.run(gateDecision)
		requirePass(t, rep, err)
		if len(rep.CandidateDevnotes) != 1 || rep.CandidateDevnotes[0].File != file || !rep.CandidateDevnotes[0].Accepted {
			t.Fatalf("随改动新增的 accepted devnote 应成为候选: %+v", rep.CandidateDevnotes)
		}
	})
}

func TestDecisionGateBaselineAdvancesWithAcceptedCR(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("sdk/api.go", "package sdk\n\nfunc API() {}\n")
	h1 := r.commit("decision-path change")
	r.writeRound(validRound("2027-01-02", "2027-01-02", base, h1))

	// review-gate 与 decision-gate 共用基线：accepted CR 后基线前移到 H1，decision-gate 不再看到已评审改动。
	rep, err := r.run(gateDecision)
	requirePass(t, rep, err)
	if rep.Triggered || len(rep.Triggers) != 0 {
		t.Fatalf("accepted CR 覆盖后 decision-gate 不应再触发: %+v", rep)
	}
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("基线应前移到 CR head %s: %s (%s)", h1, rep.Baseline, rep.BaselineSource)
	}
}

func TestDecisionGateRequireAcceptedCannotBeDisabled(t *testing.T) {
	arch := archJSON(t, func(m map[string]any) {
		decisionGuardMap(m)["requireAccepted"] = false
	})
	r := newGateRepo(t)
	r.baseline(arch)

	rep, err := r.run(gateDecision)
	requireRuleError(t, rep, err, ruleREV002, "requireAccepted", "固定为 true", "不能关闭", "修复：")
}

func TestDecisionGateContextCancellation(t *testing.T) {
	r := newGateRepo(t)
	r.baseline("")
	r.write("sdk/api.go", "package sdk\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := runGateCtx(t, ctx, gateDecision, r.root, r.dataDir)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的 context 应返回 context.Canceled，实际 err=%v rep=%+v", err, rep)
	}
}
