// 本文件（baseline_test.go）：共享基线算法测试——baselineRef 旧/新行为、标签解析、
// 最新 accepted CR 选择、无效/非祖先引用、无 git/空仓库/多根/子目录/坏 round.json。
//
// truss: v2.7.12-alpha

package processgate

import (
	"path/filepath"
	"strings"
	"testing"
)

// baselineTestArch 返回测试基线算法用的架构配置：architecture.json 本身不在 sensitive/decision 路径中，
// 这样测试可以在工作树里单独调整 baselineRef 而不引入额外触发。
func baselineTestArch(t *testing.T, mutate func(m map[string]any)) string {
	t.Helper()
	return archJSON(t, func(m map[string]any) {
		m["sensitivePaths"] = []any{"internal/**"}
		m["decisionPaths"] = []any{"internal/contract/**"}
		if mutate != nil {
			mutate(m)
		}
	})
}

func TestBaselineRefOlderThanAcceptedCRAdvances(t *testing.T) {
	r := newGateRepo(t)
	arch := baselineTestArch(t, nil)
	base := r.baseline(arch)
	r.write("internal/change.go", "package internal\n\nfunc Change() {}\n")
	r.write("truss.project/architecture.json", baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = base
	}))
	h1 := r.commit("sensitive change with old baselineRef")
	r.writeRound(validRound("2027-01-02", "2027-01-02", base, h1))

	// baselineRef(R0) 旧于 accepted CR head(H1)：选较新的 H1，已评审改动不再触发。
	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR || rep.BaselineRef != base {
		t.Fatalf("旧 baselineRef 应让位给更新的 accepted CR head %s，实际 baseline=%s source=%s ref=%s", h1, rep.Baseline, rep.BaselineSource, rep.BaselineRef)
	}
	if rep.Triggered || len(rep.Triggers) != 0 {
		t.Fatalf("旧 baselineRef 不应让已评审改动重新触发: %+v", rep.Triggers)
	}
	if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.HeadCommit != h1 {
		t.Fatalf("latestAcceptedCR 应为 head=%s: %+v", h1, rep.LatestAcceptedCR)
	}
}

func TestBaselineMissingProjectJSONAndRoadmap(t *testing.T) {
	r := newGateRepo(t)
	r.write("truss.project/architecture.json", archJSON(t, nil))
	r.write("truss.project/workflows/default.json", defaultWorkflowJSON)
	r.write("src/app.go", "package src\n")
	base := r.commit("baseline without project.json or ROADMAP")

	// 基线缺少 project.json → 按 governance；补上 framework 即发生模式变化。
	// 基线没有 ROADMAP → 当前新增且已完成的里程碑按“新增即完成”计入 milestone 触发（CR-402）。
	r.write("truss.project/project.json", defaultProjectJSON)
	r.write("ROADMAP.md", roadmapMarkdown(map[string]string{"v2-25": "已完成"}))

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "developmentMode", "governance → framework", "REV-001")
	if rep.Baseline != base || rep.BaselineSource != baselineSourceRootCommit {
		t.Fatalf("基线应仍为根提交 %s: %s (%s)", base, rep.Baseline, rep.BaselineSource)
	}
	if !hasTrigger(rep, "developmentModeChanged") || !hasTrigger(rep, "sensitivePath") {
		t.Fatalf("应触发模式变化与 project.json 敏感路径: %+v", rep.Triggers)
	}
	if !hasTrigger(rep, "milestoneCompleted") {
		t.Fatalf("基线缺少 ROADMAP 时当前已完成的里程碑应视为新增完成并触发: %+v", rep.Triggers)
	}
	details := triggerDetails(rep, "milestoneCompleted")
	if len(details) != 1 || !strings.Contains(details[0], "v2-25") || !strings.Contains(details[0], "新增") {
		t.Fatalf("新增完成里程碑明细应指向 v2-25 且标明新增: %+v", details)
	}
}

func TestModeConfigErrors(t *testing.T) {
	t.Run("current project.json invalid", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.write("truss.project/project.json", "{not json\n")

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "project.json", "解析", "developmentMode", "修复：")
	})

	t.Run("baseline project.json invalid", func(t *testing.T) {
		r := newGateRepo(t)
		r.baselineWith("", "{not json\n", "")
		r.write("truss.project/project.json", defaultProjectJSON)

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "project.json", "解析基线", "developmentMode", "修复：")
	})
}

func TestBaselineRefNewerThanAcceptedCRWins(t *testing.T) {
	r := newGateRepo(t)
	arch := baselineTestArch(t, nil)
	base := r.baseline(arch)
	r.write("internal/change.go", "package internal\n\nfunc Change() {}\n")
	h1 := r.commit("sensitive change")

	// 1) 无 CR、无 baselineRef → 根提交基线；internal/change.go 触发。
	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/change.go", "REV-001")
	if rep.Baseline != base || rep.BaselineSource != baselineSourceRootCommit {
		t.Fatalf("无 CR 时应以根提交为基线: %s (%s)", rep.Baseline, rep.BaselineSource)
	}

	// 2) 存在 accepted CR（head=base，旧于 H1）→ 基线为该 CR head，剩余敏感改动仍触发。
	r.writeRound(validRound("2027-01-02", "2027-01-02", base, base))
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/change.go", "2027-01-02")
	if rep.Baseline != base || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("accepted CR head 应作为基线: %s (%s)", rep.Baseline, rep.BaselineSource)
	}

	// 3) baselineRef=H1（新于 accepted CR head）→ 选 baselineRef，H1 的敏感改动不再计入。
	r.write("truss.project/architecture.json", baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = h1
	}))
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n// small\n")
	rep, err = r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceBaselineRef || rep.BaselineRef != h1 {
		t.Fatalf("新 baselineRef=H1 应成为基线: %s (%s) ref=%s", rep.Baseline, rep.BaselineSource, rep.BaselineRef)
	}
	if rep.Triggered {
		t.Fatalf("baselineRef 之后仅剩小改，不应触发: %+v", rep.Triggers)
	}
	if rep.LatestAcceptedCR == nil {
		t.Fatalf("latestAcceptedCR 摘要仍应保留: %+v", rep)
	}
}

func TestBaselineRefTagResolution(t *testing.T) {
	r := newGateRepo(t)
	arch := baselineTestArch(t, nil)
	base := r.baseline(arch)
	r.git("tag", "baseline-tag", base)
	r.write("internal/change.go", "package internal\n")
	r.write("truss.project/architecture.json", baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = "baseline-tag"
	}))
	r.commit("change with tag baselineRef")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/change.go")
	if rep.Baseline != base || rep.BaselineSource != baselineSourceBaselineRef || rep.BaselineRef != "baseline-tag" {
		t.Fatalf("baselineRef 标签应解析到 %s: baseline=%s source=%s ref=%s", base, rep.Baseline, rep.BaselineSource, rep.BaselineRef)
	}
}

func TestBaselineRefInvalidAndNonAncestor(t *testing.T) {
	r := newGateRepo(t)
	r.baseline(baselineTestArch(t, nil))
	archPath := "truss.project/architecture.json"

	r.write(archPath, baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = "does-not-exist"
	}))
	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, "baselineRef", "does-not-exist", "无法解析", "修复：")
	if rep.Baseline != "" {
		t.Fatalf("基线解析失败时 baseline 应为空: %+v", rep)
	}

	side := r.sideCommit()
	r.write(archPath, baselineTestArch(t, func(m map[string]any) {
		reviewGuardMap(m)["baselineRef"] = side
	}))
	rep, err = r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, "baselineRef", "不是当前 HEAD 的祖先", "修复：")

	// decision-gate 共用基线算法，同样 REV-002。
	drep, derr := r.run(gateDecision)
	requireRuleError(t, drep, derr, ruleREV002, "baselineRef", "不是当前 HEAD 的祖先")
}

func TestBaselineLatestAcceptedCRSelection(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/change.go", "package internal\n\nfunc Change() {}\n")
	h1 := r.commit("change")
	// 同一天两轮：按 roundId 排序，02 比 01 新；01 的 headCommit 为根提交，02 为 H1。
	r.writeRound(validRound("2027-01-02-01", "2027-01-02", base, base))
	r.writeRound(validRound("2027-01-02-02", "2027-01-02", base, h1))

	rep, err := r.run(gateReview)
	requirePass(t, rep, err)
	if rep.Baseline != h1 || rep.BaselineSource != baselineSourceLatestAcceptedCR {
		t.Fatalf("应选最新 accepted CR 2027-01-02-02 的 head %s，实际 %s (%s)", h1, rep.Baseline, rep.BaselineSource)
	}
	if rep.LatestAcceptedCR == nil || rep.LatestAcceptedCR.RoundID != "2027-01-02-02" {
		t.Fatalf("latestAcceptedCR 应为 2027-01-02-02: %+v", rep.LatestAcceptedCR)
	}
}

func TestLatestAcceptedCRInvalidHeadNoFallback(t *testing.T) {
	r := newGateRepo(t)
	base := r.baseline("")
	r.write("internal/change.go", "package internal\n\nfunc Change() {}\n")
	r.commit("change")
	r.writeRound(validRound("2027-01-02-01", "2027-01-02", base, base))
	r.writeRound(validRound("2027-01-02-02", "2027-01-02", base, "deadbeefdeadbeef"))

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV002, "2027-01-02-02", "deadbeefdeadbeef", "无法解析为提交", "不静默回退", "修复：")
	if rep.Baseline != "" {
		t.Fatalf("最新 accepted CR head 无效时不应回退到更早轮次: %+v", rep)
	}
}

func TestBaselineGitErrors(t *testing.T) {
	t.Run("not a git repo", func(t *testing.T) {
		r := &gateRepo{t: t, root: t.TempDir(), dataDir: t.TempDir()}
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(r.root))
		r.write("truss.project/project.json", defaultProjectJSON)
		r.write("truss.project/architecture.json", archJSON(t, nil))
		r.write("truss.project/workflows/default.json", defaultWorkflowJSON)
		r.write("ROADMAP.md", defaultRoadmap())

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "git", "不是 git 仓库", "git init", "修复：")
		drep, derr := r.run(gateDecision)
		requireRuleError(t, drep, derr, ruleREV002, "git", "不是 git 仓库")
	})

	t.Run("empty repository without HEAD", func(t *testing.T) {
		r := newGateRepo(t)
		r.write("truss.project/project.json", defaultProjectJSON)
		r.write("truss.project/architecture.json", archJSON(t, nil))
		r.write("truss.project/workflows/default.json", defaultWorkflowJSON)
		r.write("ROADMAP.md", defaultRoadmap())
		r.write("src/app.go", "package src\n")

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "还没有任何提交", "HEAD", "commit", "修复：")
	})

	t.Run("multiple root commits", func(t *testing.T) {
		r := newGateRepo(t)
		base := r.baseline("")
		tree := r.git("rev-parse", "HEAD^{tree}")
		root2 := r.git("commit-tree", tree, "-m", "second root")
		merge := r.git("commit-tree", tree, "-p", base, "-p", root2, "-m", "merge roots")
		r.git("update-ref", "HEAD", merge)

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "多个根提交", "baselineRef", "修复：")
	})

	t.Run("project root is not the git repository root", func(t *testing.T) {
		r := newGateRepo(t)
		r.write("project/truss.project/project.json", defaultProjectJSON)
		r.write("project/truss.project/architecture.json", archJSON(t, nil))
		r.write("project/truss.project/workflows/default.json", defaultWorkflowJSON)
		r.write("project/ROADMAP.md", defaultRoadmap())
		r.write("project/src/app.go", "package src\n")
		r.commit("parent baseline")
		projRoot := filepath.Join(r.root, "project")

		rep, err := runGate(t, gateReview, projRoot, r.dataDir)
		requireRuleError(t, rep, err, ruleREV002, "不是 git 仓库根", "修复：")
		drep, derr := runGate(t, gateDecision, projRoot, r.dataDir)
		requireRuleError(t, drep, derr, ruleREV002, "不是 git 仓库根")
	})

	t.Run("malformed round.json blocks baseline selection", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		r.writeRoundRaw("2027-01-02", "{not valid json\n")

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "不是合法 JSON", ".codereview/2027-01-02/round.json", "修复：")
	})

	t.Run("git binary unavailable", func(t *testing.T) {
		r := newGateRepo(t)
		r.baseline("")
		t.Setenv("PATH", "")

		rep, err := r.run(gateReview)
		requireRuleError(t, rep, err, ruleREV002, "无法执行 git", "修复：")
	})
}
