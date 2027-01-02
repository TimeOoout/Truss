// 本文件（reviewgate.go）：review-gate（REV-001/REV-002）的评估流程与可操作错误。
//
// 流程：解析 architecture.json → 解析共享基线 → 校验最新 accepted CR 记录 → 采集未评审改动 →
// 检测里程碑/模式变化 → 计算触发原因 → 无触发直接通过；有触发但改动未被 accepted CR 覆盖则 REV-001。
// 最新 accepted CR 记录无效（缺验收、P0–P2 未修、提交关系无效等）始终 REV-002，即使剩余改动未触发阈值。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

// reviewFixSteps 是 REV-001 的修复步骤（独立 CR 流程闭环）。
func reviewFixSteps() []string {
	return []string{
		"提交评审基线：git add -A && git commit -m \"<评审变更>\"",
		"另起独立 review 会话按 cr 流程评审，写入 .codereview/<round>/round.json、README.md、RESULT.md；修复所有 P0–P2 findings 为 fixed 并记录 disposition/evidence",
		"完成人工验收：round.json 的 status=\"accepted\"、acceptance.outcome=\"accepted\"（date/evidence 非空）、reviewer/verifier 非空，baseCommit 为 headCommit 祖先且 headCommit 为当前 HEAD 祖先",
		"有 .codereview/ledger.json 时按 cr-ledger 流程 render/check 同步台账",
		"重跑 truss run -workflow default .",
	}
}

// reviewGateTriggeredError 构造 REV-001：列出基线、HEAD、改动文件数/行数、触发原因、最近 accepted CR 及 headCommit。
func reviewGateTriggeredError(rep *gateReport, base *baselineInfo, scope *changeScope, cfg *gateConfig) *gateError {
	latest := "无 accepted CR"
	if base.LatestAcceptedCR != nil {
		latest = fmt.Sprintf("最近 accepted CR %s（headCommit %s）", base.LatestAcceptedCR.displayID(), displayCommit(base.LatestAcceptedCR.Round.HeadCommit))
	}
	msg := fmt.Sprintf("未评审改动未被 accepted CR 覆盖：共 %d 个文件 / %d 行，排除 excludePaths 后 %d 个文件 / %d 行（阈值：> %d 文件或 > %d 行），触发原因：%s；当前 HEAD %s，基线 %s（来源 %s），%s",
		len(scope.allPaths), scope.totalLines, rep.Counts.ReviewFiles, rep.Counts.ReviewLines,
		cfg.maxFiles, cfg.maxChangedLines, summarizeTriggers(rep.Triggers, 10),
		shortSHA(base.Head), shortSHA(base.Commit), base.Source, latest)
	return &gateError{RuleID: ruleREV001, Path: ".codereview", Message: msg, FixSteps: reviewFixSteps()}
}

// evaluateReviewGate 执行一次 review-gate 评估。
func evaluateReviewGate(ctx context.Context, env workflow.Env) (*gateReport, error) {
	rep := newGateReport(gateReview)
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	root, err := resolveProjectRoot(env)
	if err != nil {
		return rep, err
	}
	cfg, err := loadGateConfig(root)
	if err != nil {
		return rep, err
	}
	base, err := resolveBaseline(ctx, root, cfg)
	if err != nil {
		if base != nil {
			rep = newGateReportWithBaseline(gateReview, base)
		}
		return rep, err
	}
	rep = newGateReportWithBaseline(gateReview, base)

	// 最新 accepted CR 记录本身必须有效：即使剩余改动未触发阈值，缺验收/未修 P0–P2 也应 REV-002。
	if base.LatestAcceptedCR != nil {
		problems, verr := validateAcceptedCR(ctx, root, base.Head, base.LatestAcceptedCR)
		if verr != nil {
			return rep, verr
		}
		if len(problems) > 0 {
			rep.Problems = problems
			rec := base.LatestAcceptedCR
			return rep, &gateError{
				RuleID:   ruleREV002,
				Path:     rec.Path,
				Message:  fmt.Sprintf("最新 accepted CR %s 的记录无效：%s；当前 HEAD %s，基线 %s（来源 %s）", rec.displayID(), strings.Join(problems, "；"), shortSHA(base.Head), shortSHA(base.Commit), base.Source),
				FixSteps: crRecordFixSteps(),
			}
		}
	}

	scope, err := collectChanges(ctx, root, base.Commit)
	if err != nil {
		return rep, err
	}
	scope.applyExcludes(cfg.exclude)
	milestones, err := detectCompletedMilestones(ctx, root, base)
	if err != nil {
		return rep, err
	}
	mc, err := detectModeChange(ctx, root, base)
	if err != nil {
		return rep, err
	}
	rep.Counts = buildCounts(scope, cfg)
	rep.CompletedMilestones = milestoneIDs(milestones)
	rep.ModeChange = mc
	rep.Triggers = reviewTriggers(scope, cfg, milestones, mc)
	if len(rep.Triggers) == 0 {
		rep.Triggered = false
		return rep, nil
	}
	rep.Triggered = true
	return rep, reviewGateTriggeredError(rep, base, scope, cfg)
}
