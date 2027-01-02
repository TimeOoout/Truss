// 本文件（processgate.go）：framework 决策记录门禁（decision-gate）与大改独立 CR 门禁（review-gate）的入口、结构化输出与错误格式。
//
// 规则（.devnote/0116-development-modes.md §4.7/§4.8）：
//   - DEC-001：触发决策条件但缺少与当前 active write round 或本次未评审改动关联的 accepted devnote；
//   - DEC-002：存在关联 devnote 但未 accepted、meta/四节非法或未覆盖本次完成的里程碑；
//   - REV-001：未评审改动触发敏感路径/大改阈值/里程碑完成/模式切换，缺少覆盖它的 accepted CR；
//   - REV-002：git 基线、architecture.json、CR round/acceptance/P0–P2 记录或关联无效。
//
// 失败时 builtin 返回结构化 JSON 摘要和包含规则 ID、触发原因、修复步骤的 error；
// 成功时返回 JSON 摘要（triggered/baseline/triggers/counts/latestAcceptedCR/candidateDevnotes）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

const (
	gateDecision = "decision-gate"
	gateReview   = "review-gate"

	ruleDEC001 = "DEC-001"
	ruleDEC002 = "DEC-002"
	ruleREV001 = "REV-001"
	ruleREV002 = "REV-002"

	// baselineSourceBaselineRef 表示基线来自 guards.review.baselineRef。
	baselineSourceBaselineRef = "baselineRef"
	// baselineSourceLatestAcceptedCR 表示基线来自最新 accepted CR 的 headCommit。
	baselineSourceLatestAcceptedCR = "latestAcceptedCR"
	// baselineSourceRootCommit 表示基线回退到 git 根提交。
	baselineSourceRootCommit = "rootCommit"
)

// Builtins 返回 processgate 暴露给 workflow 的宿主内置任务：decision-gate 与 review-gate。
// 宿主（devbuiltins）把它合并进 Builtins 表，再接入 default workflow；本包不修改其他文件。
func Builtins() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{
		gateDecision: runDecisionGate,
		gateReview:   runReviewGate,
	}
}

// gateError 是带规则 ID 与修复步骤的可操作错误；Error() 渲染为
// `error <ruleId> <path>: <message>；修复：<steps>`（0116 §4.10）。
type gateError struct {
	RuleID   string
	Path     string
	Message  string
	FixSteps []string
}

func (e *gateError) Error() string {
	if len(e.FixSteps) == 0 {
		return fmt.Sprintf("error %s %s: %s", e.RuleID, e.Path, e.Message)
	}
	return fmt.Sprintf("error %s %s: %s；修复：%s", e.RuleID, e.Path, e.Message, strings.Join(e.FixSteps, "；"))
}

// trigger 是单个触发原因：Kind 是稳定的机读类别，Detail 是给人读的明细。
type trigger struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// gateCounts 是未评审改动与阈值统计。Unreviewed* 含 excludePaths 之外的记录/文档文件；
// Review* 才是大改阈值使用的范围（排除 guards.review.excludePaths 之后）。
type gateCounts struct {
	UnreviewedFiles   int  `json:"unreviewedFiles"`
	UnreviewedLines   int  `json:"unreviewedLines"`
	ReviewFiles       int  `json:"reviewFiles"`
	ReviewLines       int  `json:"reviewLines"`
	ExcludedFiles     int  `json:"excludedFiles"`
	MaxFiles          int  `json:"maxFiles"`
	MaxChangedLines   int  `json:"maxChangedLines"`
	ThresholdExceeded bool `json:"thresholdExceeded"`
}

// crSummary 是输出中的最新 accepted CR 摘要（记录无效时也尽量填充原始字段）。
type crSummary struct {
	RoundID           string `json:"roundId"`
	Date              string `json:"date"`
	Status            string `json:"status"`
	BaseCommit        string `json:"baseCommit"`
	HeadCommit        string `json:"headCommit"`
	Path              string `json:"path"`
	AcceptanceOutcome string `json:"acceptanceOutcome,omitempty"`
}

// devnoteCandidate 是 decision-gate 关联到本次改动或当前 round 的候选 devnote 明细。
type devnoteCandidate struct {
	File       string   `json:"file"`
	ID         string   `json:"id,omitempty"`
	Status     string   `json:"status,omitempty"`
	RoundID    string   `json:"roundId,omitempty"`
	Milestones []string `json:"milestones,omitempty"`
	Accepted   bool     `json:"accepted"`
	Associated bool     `json:"associated"`
	Problem    string   `json:"problem,omitempty"`
}

// modeChange 记录 project.json#developmentMode 相对基线的变化。
type modeChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// gateReport 是两个门禁共同的结构化输出；成功与失败都尽量填充已知信息。
type gateReport struct {
	OK                  bool               `json:"ok"`
	Gate                string             `json:"gate"`
	RuleID              string             `json:"ruleId,omitempty"`
	Triggered           bool               `json:"triggered"`
	Baseline            string             `json:"baseline"`
	BaselineSource      string             `json:"baselineSource,omitempty"`
	BaselineRef         string             `json:"baselineRef,omitempty"`
	Head                string             `json:"head,omitempty"`
	Triggers            []trigger          `json:"triggers"`
	Counts              gateCounts         `json:"counts"`
	LatestAcceptedCR    *crSummary         `json:"latestAcceptedCR"`
	CandidateDevnotes   []devnoteCandidate `json:"candidateDevnotes"`
	ActiveRoundID       string             `json:"activeRoundId"`
	CompletedMilestones []string           `json:"completedMilestones,omitempty"`
	ModeChange          *modeChange        `json:"modeChange,omitempty"`
	Problems            []string           `json:"problems,omitempty"`
	FixSteps            []string           `json:"fixSteps,omitempty"`
}

func newGateReport(gate string) *gateReport {
	return &gateReport{
		Gate:              gate,
		Triggers:          []trigger{},
		CandidateDevnotes: []devnoteCandidate{},
	}
}

func newGateReportWithBaseline(gate string, base *baselineInfo) *gateReport {
	rep := newGateReport(gate)
	if base == nil {
		return rep
	}
	rep.Baseline = base.Commit
	rep.BaselineSource = base.Source
	rep.BaselineRef = base.Ref
	rep.Head = base.Head
	rep.LatestAcceptedCR = crSummaryFromRecord(base.LatestAcceptedCR)
	return rep
}

// runDecisionGate 是 workflow builtin "decision-gate"：返回 JSON 摘要；失败时同时返回带规则 ID 的错误。
func runDecisionGate(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	rep, gerr := evaluateDecisionGate(ctx, env)
	if rep == nil {
		rep = newGateReport(gateDecision)
	}
	return finishGate(rep, gerr)
}

// runReviewGate 是 workflow builtin "review-gate"：返回 JSON 摘要；失败时同时返回带规则 ID 的错误。
func runReviewGate(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	rep, gerr := evaluateReviewGate(ctx, env)
	if rep == nil {
		rep = newGateReport(gateReview)
	}
	return finishGate(rep, gerr)
}

// finishGate 统一填充规则的 OK/RuleID/FixSteps/Problems 并序列化。
// 上下文取消/超时直接返回 context 错误（不包装为 REV-002）；其余失败仍附带结构化 JSON。
func finishGate(rep *gateReport, gerr error) (json.RawMessage, error) {
	if gerr != nil {
		rep.OK = false
		if isContextError(gerr) {
			return nil, gerr
		}
		var ge *gateError
		if errors.As(gerr, &ge) {
			rep.RuleID = ge.RuleID
			rep.FixSteps = ge.FixSteps
			if len(rep.Problems) == 0 {
				rep.Problems = []string{ge.Message}
			}
		} else {
			rep.Problems = append(rep.Problems, gerr.Error())
		}
		raw, err := json.Marshal(rep)
		if err != nil {
			return nil, gerr
		}
		return raw, gerr
	}
	rep.OK = true
	raw, err := json.Marshal(rep)
	if err != nil {
		return nil, fmt.Errorf("processgate: 序列化门禁输出失败: %w", err)
	}
	return raw, nil
}

func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// resolveProjectRoot 把 workflow Env 的项目根解析为绝对路径。
func resolveProjectRoot(env workflow.Env) (string, error) {
	root := strings.TrimSpace(env.ProjectRoot)
	if root == "" {
		return "", &gateError{
			RuleID:  ruleREV002,
			Path:    ".",
			Message: "workflow Env.ProjectRoot 为空，无法定位项目根与 git 仓库",
			FixSteps: []string{
				"确认宿主向 builtin 传入已解析的项目根（workflow.Env.ProjectRoot）",
				"重跑 truss run -workflow default .",
			},
		}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", &gateError{
			RuleID:  ruleREV002,
			Path:    ".",
			Message: fmt.Sprintf("解析项目根 %q 失败：%v", root, err),
			FixSteps: []string{
				"确认项目根存在且可访问",
				"重跑 truss run -workflow default .",
			},
		}
	}
	return abs, nil
}

func shortSHA(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "（空）"
	}
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

func displayCommit(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "（空）"
	}
	return shortSHA(raw)
}

// gitFixSteps 是 git 前置缺失时的统一修复步骤（0116 §4.9）。
func gitFixSteps() []string {
	return []string{
		"确认 git 已安装且项目根就是 git 仓库根：尚未初始化时在项目根执行 git init",
		"提交基线：git add -A && git commit -m \"baseline\"（framework 门禁依赖 git 历史；quickstart 不自动 init/commit）",
		"framework 门禁依赖本地 git；如确需显式基线，可在 truss.project/architecture.json 设置 guards.review.baselineRef 指向已有 commit/tag（仍需 git 历史）",
		"重跑 truss run -workflow default .",
	}
}

// baselineRefFixSteps 是 baselineRef 无效/非祖先/分叉时的修复步骤。
func baselineRefFixSteps() []string {
	return []string{
		"修正 truss.project/architecture.json 的 guards.review.baselineRef：填存在的 commit/tag（git rev-parse --verify <ref>^{commit} 可解析），或留空使用自动基线（最新 accepted CR headCommit / 根提交）",
		"baselineRef 必须是当前 HEAD 的祖先；确保它在当前分支历史内",
		"重跑 truss run -workflow default .",
	}
}

// crHeadFixSteps 是最新 accepted CR 的 headCommit 不是固定 SHA/无法解析/不是 HEAD 祖先（且不静默回退）时的修复步骤。
func crHeadFixSteps() []string {
	return []string{
		"修正最新 accepted CR 的 .codereview/<round>/round.json：headCommit 填实际评审通过的固定提交 SHA（7–40 位 hex 短/完整 SHA，不接受 HEAD/分支/tag/HEAD~0 等符号引用；git rev-parse --verify <sha>^{commit} 可解析且是当前 HEAD 的祖先）",
		"如评审提交尚未合入：先合入/变基到当前分支后再验收；门禁不会静默回退到更早的 accepted CR",
		"重跑 truss run -workflow default .",
	}
}
