// 本文件（crrecords.go）：CR round 记录读取、最新 accepted CR 选择与记录有效性校验（REV-002）。
//
// 复用 internal/contract/records 的 truss.cr-round/v1 解析（records.ParseRound / records.Round），
// 不新造 CR 格式；选择“最新 accepted CR”按 date/roundId 排序，选中后再校验完整记录，
// 记录无效时不静默回退到更早轮次。baseCommit/headCommit 只接受 7–40 位 hex 的固定提交哈希
// （resolveFixedCommit；拒绝 HEAD/分支/tag/HEAD~0 等符号引用）。decision-gate 与 review-gate
// 都通过 validateLatestAcceptedCR 在选用该基线前完成同一口径的校验（CR-397/CR-401）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/records"
)

// crRecord 是一份 .codereview/<dir>/round.json；Round 是宽松 JSON 解析结果（用于选择基线），
// ParseErr 是 records.ParseRound 的完整记录契约校验结果（两个门禁校验最新 accepted CR 时都使用）。
type crRecord struct {
	Dir      string
	Path     string // 相对项目根：.codereview/<dir>/round.json
	Raw      []byte
	Round    records.Round
	ParseErr error
}

func (r *crRecord) displayID() string {
	if r == nil {
		return ""
	}
	if id := strings.TrimSpace(r.Round.RoundID); id != "" {
		return id
	}
	return r.Dir
}

// crRecordFixSteps 是 CR 记录内容无效时的统一修复步骤（独立 CR 流程）。
func crRecordFixSteps() []string {
	return []string{
		"按 cr 流程修复 .codereview/<round>/round.json：status=\"accepted\"、acceptance.outcome=\"accepted\" 且 date/evidence 非空、reviewer/verifier 非空",
		"P0–P2 findings 全部修复为 status=\"fixed\" 并补 disposition/evidence（P3 未修也需 disposition/evidence）",
		"baseCommit/headCommit 必须是 7–40 位 hex 的固定提交 SHA（短/完整 SHA 均可；不接受 HEAD/分支/tag/HEAD~0 等符号引用）；确认 baseCommit 是 headCommit 的祖先且 headCommit 是当前 HEAD 的祖先，评审提交合入/变基后更新 round.json 的提交号",
		"重新完成独立验收（有 .codereview/ledger.json 时更新并 render/check）",
		"重跑 truss run -workflow default .",
	}
}

// loadCRRecords 扫描 .codereview/<20*>/round.json。目录缺失视为没有 CR 记录；
// 无法解析的 round.json 直接 REV-002，因为无法可靠判断最新 accepted CR 的 headCommit。
func loadCRRecords(ctx context.Context, root string) ([]crRecord, error) {
	base := filepath.Join(root, ".codereview")
	ents, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     ".codereview",
			Message:  fmt.Sprintf("读取 .codereview 目录失败：%v", err),
			FixSteps: []string{"修复 .codereview 目录权限/结构（CR round 记录位于 .codereview/<round>/round.json）", "重跑 truss run -workflow default ."},
		}
	}
	out := make([]crRecord, 0)
	for _, e := range ents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "20") {
			continue
		}
		rel := ".codereview/" + e.Name() + "/round.json"
		raw, rerr := os.ReadFile(filepath.Join(base, e.Name(), "round.json"))
		if errors.Is(rerr, os.ErrNotExist) {
			continue
		}
		if rerr != nil {
			return nil, &gateError{
				RuleID:   ruleREV002,
				Path:     rel,
				Message:  fmt.Sprintf("读取 CR round 记录失败：%v", rerr),
				FixSteps: crRecordFixSteps(),
			}
		}
		var round records.Round
		if jerr := json.Unmarshal(raw, &round); jerr != nil {
			return nil, &gateError{
				RuleID:   ruleREV002,
				Path:     rel,
				Message:  fmt.Sprintf("CR round 记录不是合法 JSON，无法确定最新 accepted CR 基线：%v", jerr),
				FixSteps: crRecordFixSteps(),
			}
		}
		_, perr := records.ParseRound(raw)
		out = append(out, crRecord{Dir: e.Name(), Path: rel, Raw: raw, Round: round, ParseErr: perr})
	}
	return out, nil
}

var roundDatePrefixRE = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})`)

// crSortKey 生成 (date, roundId) 排序键：roundId 以 YYYY-MM-DD 开头时取该日期，否则取 date 字段；
// 同一天再按完整 roundId 排序（如 2027-01-02-02 晚于 2027-01-02-01），最后按目录名兜底。
func crSortKey(rec *crRecord) string {
	dateKey := strings.TrimSpace(rec.Round.Date)
	if m := roundDatePrefixRE.FindString(strings.TrimSpace(rec.Round.RoundID)); m != "" {
		dateKey = m
	}
	if dateKey == "" {
		dateKey = rec.Dir
	}
	id := strings.TrimSpace(rec.Round.RoundID)
	if id == "" {
		id = rec.Dir
	}
	return dateKey + "\x00" + id + "\x00" + rec.Dir
}

// latestAcceptedCR 返回 status=accepted 的记录中按 date/roundId 最新的一条（可能记录本身无效）。
func latestAcceptedCR(recs []crRecord) *crRecord {
	var best *crRecord
	for i := range recs {
		if strings.TrimSpace(recs[i].Round.Status) != "accepted" {
			continue
		}
		if best == nil || crSortKey(&recs[i]) > crSortKey(best) {
			best = &recs[i]
		}
	}
	return best
}

// crSummaryFromRecord 把记录转换成输出摘要（nil 时返回 nil，JSON 为 null）。
func crSummaryFromRecord(rec *crRecord) *crSummary {
	if rec == nil {
		return nil
	}
	s := &crSummary{
		RoundID:    rec.Round.RoundID,
		Date:       rec.Round.Date,
		Status:     rec.Round.Status,
		BaseCommit: rec.Round.BaseCommit,
		HeadCommit: rec.Round.HeadCommit,
		Path:       rec.Path,
	}
	if strings.TrimSpace(s.RoundID) == "" {
		s.RoundID = rec.Dir
	}
	if rec.Round.Acceptance != nil {
		s.AcceptanceOutcome = rec.Round.Acceptance.Outcome
	}
	return s
}

// validateAcceptedCR 校验最新 accepted CR 的完整记录与提交关系（0116 §4.8）：
// status=accepted、acceptance 非空且 outcome=accepted、date/evidence 非空、reviewer/verifier 非空、
// baseCommit/headCommit 是 7–40 位 hex 的固定提交哈希且 base 是 head 祖先、head 是当前 HEAD 祖先、
// P0–P2 findings 全部 fixed。返回的问题列表为空表示通过；error 仅用于 git 基础设施失败或上下文取消。
func validateAcceptedCR(ctx context.Context, root, head string, rec *crRecord) ([]string, error) {
	var problems []string
	r := rec.Round
	if rec.ParseErr != nil {
		problems = append(problems, "不满足 truss.cr-round/v1 记录契约："+rec.ParseErr.Error())
	}
	if strings.TrimSpace(r.RoundID) == "" {
		problems = append(problems, "roundId 为空")
	} else if r.RoundID != rec.Dir {
		problems = append(problems, fmt.Sprintf("roundId=%q 与目录 %q 不一致", r.RoundID, rec.Dir))
	}
	if strings.TrimSpace(r.Status) != "accepted" {
		problems = append(problems, fmt.Sprintf("status=%q 必须为 accepted", r.Status))
	}
	if r.Acceptance == nil {
		problems = append(problems, "acceptance 为空（要求 outcome=accepted 且 date/evidence 非空）")
	} else {
		if strings.TrimSpace(r.Acceptance.Outcome) != "accepted" {
			problems = append(problems, fmt.Sprintf("acceptance.outcome=%q 必须为 accepted", r.Acceptance.Outcome))
		}
		if strings.TrimSpace(r.Acceptance.Date) == "" {
			problems = append(problems, "acceptance.date 为空")
		}
		if strings.TrimSpace(r.Acceptance.Evidence) == "" {
			problems = append(problems, "acceptance.evidence 为空")
		}
	}
	if strings.TrimSpace(r.Reviewer) == "" {
		problems = append(problems, "reviewer 为空（需要独立评审者）")
	}
	if strings.TrimSpace(r.Verifier) == "" {
		problems = append(problems, "verifier 为空（需要验收者）")
	}

	baseRaw := strings.TrimSpace(r.BaseCommit)
	headRaw := strings.TrimSpace(r.HeadCommit)
	baseSHA, headSHA := "", ""
	if baseRaw == "" {
		problems = append(problems, "baseCommit 为空")
	} else {
		sha, reason, err := resolveFixedCommit(ctx, root, baseRaw)
		if err != nil {
			return nil, err
		}
		if sha == "" {
			problems = append(problems, fmt.Sprintf("baseCommit %q %s", baseRaw, reason))
		} else {
			baseSHA = sha
		}
	}
	if headRaw == "" {
		problems = append(problems, "headCommit 为空")
	} else {
		sha, reason, err := resolveFixedCommit(ctx, root, headRaw)
		if err != nil {
			return nil, err
		}
		if sha == "" {
			problems = append(problems, fmt.Sprintf("headCommit %q %s", headRaw, reason))
		} else {
			headSHA = sha
			anc, aerr := isAncestor(ctx, root, sha, head)
			if aerr != nil {
				return nil, aerr
			}
			if !anc {
				problems = append(problems, fmt.Sprintf("headCommit %q（%s）不是当前 HEAD 的祖先（HEAD %s）", headRaw, shortSHA(sha), shortSHA(head)))
			}
		}
	}
	if baseSHA != "" && headSHA != "" {
		anc, aerr := isAncestor(ctx, root, baseSHA, headSHA)
		if aerr != nil {
			return nil, aerr
		}
		if !anc {
			problems = append(problems, fmt.Sprintf("baseCommit %q（%s）不是 headCommit 的祖先（headCommit %q/%s）", baseRaw, shortSHA(baseSHA), headRaw, shortSHA(headSHA)))
		}
	}
	for _, f := range r.Findings {
		sev := strings.ToUpper(strings.TrimSpace(f.Severity))
		if sev != "P0" && sev != "P1" && sev != "P2" {
			continue
		}
		if strings.TrimSpace(f.Status) != "fixed" {
			problems = append(problems, fmt.Sprintf("finding %s（%s）status=%q 未修复，P0–P2 必须全部为 fixed", f.ID, sev, f.Status))
		}
	}
	return problems, nil
}

// validateLatestAcceptedCR 是 decision-gate 与 review-gate 共用的“最新 accepted CR 有效性”校验入口：
// 只要存在最新 accepted CR（它会被用于基线），就按 validateAcceptedCR 的同一口径校验；无效时填充
// rep.Problems 并返回 REV-002（不静默使用无效记录，也不回退到更早轮次）。没有 accepted CR 时直接通过。
func validateLatestAcceptedCR(ctx context.Context, root string, base *baselineInfo, rep *gateReport) error {
	if base == nil || base.LatestAcceptedCR == nil {
		return nil
	}
	problems, err := validateAcceptedCR(ctx, root, base.Head, base.LatestAcceptedCR)
	if err != nil {
		return err
	}
	if len(problems) == 0 {
		return nil
	}
	rec := base.LatestAcceptedCR
	if rep != nil {
		rep.Problems = problems
	}
	return &gateError{
		RuleID:   ruleREV002,
		Path:     rec.Path,
		Message:  fmt.Sprintf("最新 accepted CR %s 的记录无效：%s；当前 HEAD %s，基线 %s（来源 %s）", rec.displayID(), strings.Join(problems, "；"), shortSHA(base.Head), shortSHA(base.Commit), base.Source),
		FixSteps: crRecordFixSteps(),
	}
}
