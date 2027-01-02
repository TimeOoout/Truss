// 本文件（decisiongate.go）：decision-gate（DEC-001/DEC-002）的评估流程、active write round 读取与 devnote 候选判定。
//
// 触发后读取 .devnote（复用 internal/contract/records.LoadDevnotes 与 records.ParseDevnote 的记录契约）：
//   - “关联” = devnote 文件出现在本次未评审改动列表，或 truss-meta.roundId 等于当前 active write round ID；
//   - 候选 = 关联 + status=accepted + meta/四节合法；
//   - 无任何关联 devnote → DEC-001；有关联但未 accepted/meta 非法/候选未覆盖本次完成的里程碑 → DEC-002。
// active write round 通过 twc/round.OpenStore(root, env.DataDir).State().Round 读取；dataDir 为空视为没有。
// 选用最新 accepted CR 的 headCommit 作为基线前，与 review-gate 同口径校验该记录；无效则 REV-002（CR-401）。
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
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/records"
	twcround "github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

// devnoteEntry 是一份 .devnote/<file>.md 的解析结果；Valid=false 时 Problem 给出不合法原因，Meta 可能来自宽松回退。
type devnoteEntry struct {
	File    string // 相对项目根：.devnote/<name>
	Meta    records.DevnoteMeta
	Valid   bool
	Problem string
}

// activeWriteRoundID 读取当前 active write round ID；dataDir 为空或没有 active round 时返回 ""。
func activeWriteRoundID(ctx context.Context, root, dataDir string) (string, error) {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return "", nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	store, err := twcround.OpenStore(root, dataDir)
	if err != nil {
		return "", &gateError{
			RuleID:  ruleDEC002,
			Path:    ".devnote",
			Message: fmt.Sprintf("读取 active write round 失败：%v", err),
			FixSteps: []string{
				"检查 dataDir 与 round 状态（rounds.json / lease）；round 尚未 start 时按 truss twc round start -workflow <id> -node <node> 开启",
				"重跑 truss run -workflow default .",
			},
		}
	}
	st, err := store.State()
	if err != nil {
		return "", &gateError{
			RuleID:  ruleDEC002,
			Path:    ".devnote",
			Message: fmt.Sprintf("读取 round 状态失败：%v", err),
			FixSteps: []string{
				"检查 dataDir 下的 rounds.json 是否损坏；修复后重试或重新 start round",
				"重跑 truss run -workflow default .",
			},
		}
	}
	if st.Round != nil && st.Round.Status == "started" && st.Round.IsWrite() {
		return st.Round.ID, nil
	}
	return "", nil
}

// loadDevnoteEntries 读取 .devnote 下的 devnote 记录。
// 优先调用 records.LoadDevnotes 取已校验记录；它遇到第一条非法记录即失败且不返回文件名，
// 因此失败时回退到逐文件 records.ParseDevnote，保留文件名与错误供 DEC-002 精确定位。
func loadDevnoteEntries(ctx context.Context, root string) ([]devnoteEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	metas, lerr := records.LoadDevnotes(root)
	if lerr == nil {
		entries, err := devnoteEntriesFromMetas(root, metas)
		if err != nil {
			return nil, devnoteLoadError(err)
		}
		return entries, nil
	}
	if errors.Is(lerr, os.ErrNotExist) {
		return nil, nil
	}
	entries, serr := scanDevnoteFiles(ctx, root)
	if serr != nil {
		return nil, devnoteLoadError(serr)
	}
	return entries, nil
}

// devnoteEntriesFromMetas 把 LoadDevnotes 的元数据按文件名前缀 <id>- 关联回源文件。
func devnoteEntriesFromMetas(root string, metas []records.DevnoteMeta) ([]devnoteEntry, error) {
	dir := filepath.Join(root, ".devnote")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]devnoteEntry, 0, len(metas))
	for _, m := range metas {
		matched := ""
		for _, n := range names {
			if strings.HasPrefix(n, m.ID+"-") {
				if matched != "" {
					return nil, fmt.Errorf("devnote %s 匹配到多个文件（%s、%s）", m.ID, matched, n)
				}
				matched = n
			}
		}
		if matched == "" {
			return nil, fmt.Errorf("devnote %s 没有对应文件", m.ID)
		}
		out = append(out, devnoteEntry{File: ".devnote/" + matched, Meta: m, Valid: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out, nil
}

// scanDevnoteFiles 逐文件复用 records.ParseDevnote 解析 .devnote/*.md（与 LoadDevnotes 相同的文件筛选）。
func scanDevnoteFiles(ctx context.Context, root string) ([]devnoteEntry, error) {
	dir := filepath.Join(root, ".devnote")
	ents, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]devnoteEntry, 0)
	for _, e := range ents {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		file := ".devnote/" + e.Name()
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			out = append(out, devnoteEntry{File: file, Valid: false, Problem: fmt.Sprintf("读取失败：%v", rerr)})
			continue
		}
		meta, perr := records.ParseDevnote(e.Name(), string(raw))
		if perr == nil {
			out = append(out, devnoteEntry{File: file, Meta: meta, Valid: true})
			continue
		}
		out = append(out, devnoteEntry{File: file, Meta: lenientDevnoteMeta(raw), Valid: false, Problem: perr.Error()})
	}
	return out, nil
}

// lenientDevnoteMeta 尽量从非法 devnote 中提取 truss-meta，仅用于判断它是否与当前 round 关联。
func lenientDevnoteMeta(raw []byte) records.DevnoteMeta {
	var m records.DevnoteMeta
	body, err := records.ExtractMeta(string(raw))
	if err != nil {
		return records.DevnoteMeta{}
	}
	if json.Unmarshal(body, &m) != nil {
		return records.DevnoteMeta{}
	}
	return m
}

// devnoteLoadError 把读取/解析 .devnote 的失败包装为 DEC-002（上下文错误原样返回）。
func devnoteLoadError(err error) error {
	if err == nil {
		return nil
	}
	if isContextError(err) {
		return err
	}
	var ge *gateError
	if errors.As(err, &ge) {
		return err
	}
	return &gateError{
		RuleID:   ruleDEC002,
		Path:     ".devnote",
		Message:  fmt.Sprintf("读取/解析 .devnote 记录失败：%v", err),
		FixSteps: decisionFixSteps("", nil, nil),
	}
}

// milestoneHint 生成修复步骤里的 milestones 提示。
func milestoneHint(missing []string) string {
	if len(missing) > 0 {
		return fmt.Sprintf("、milestones 至少包含 %s（覆盖本次完成的里程碑）", strings.Join(missing, "、"))
	}
	return "、milestones 填好本次涉及/完成的里程碑"
}

// decisionFixSteps 生成 DEC-001/DEC-002 的修复路径：按 _TEMPLATE 补 devnote → status/roundId/milestones →
// index-build → 重跑 default workflow。
func decisionFixSteps(activeRoundID string, files []string, missingMilestones []string) []string {
	steps := make([]string, 0, 5)
	if len(files) == 0 {
		steps = append(steps, "按 .devnote/_TEMPLATE.md 新建 .devnote/<id>-*.md（写清背景/备选方案/决策/后果四节）")
	} else {
		steps = append(steps, fmt.Sprintf("更新 %s（按 .devnote/_TEMPLATE.md 补齐 meta 与背景/备选方案/决策/后果四节）", strings.Join(files, "、")))
	}
	roundHint := "当前 active write round 的 ID（没有 active round 时让该 devnote 随本次改动一起新增/修改）"
	if activeRoundID != "" {
		roundHint = fmt.Sprintf("当前 active write round %s", activeRoundID)
	}
	steps = append(steps, fmt.Sprintf("把 truss-meta 的 status 设为 \"accepted\"、roundId 设为 %s%s", roundHint, milestoneHint(missingMilestones)))
	steps = append(steps, "运行 truss run -workflow devnote . 或 index-build 更新 .devnote/README.md 与 ROADMAP 索引")
	steps = append(steps, "重跑 truss run -workflow default .")
	return steps
}

// describeRound 生成错误文本里的当前 round 描述。
func describeRound(activeRoundID string) string {
	if strings.TrimSpace(activeRoundID) == "" {
		return "当前没有 active write round"
	}
	return "当前 active write round 为 " + activeRoundID
}

func candidateFiles(cands []devnoteCandidate) []string {
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.File)
	}
	return out
}

// evaluateDecisionGate 执行一次 decision-gate 评估。
func evaluateDecisionGate(ctx context.Context, env workflow.Env) (*gateReport, error) {
	rep := newGateReport(gateDecision)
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
			rep = newGateReportWithBaseline(gateDecision, base)
		}
		return rep, err
	}
	rep = newGateReportWithBaseline(gateDecision, base)
	// 与 review-gate 同口径：最新 accepted CR 会前移基线，使用前必须校验其记录有效；无效 → REV-002，不静默使用/回退。
	if verr := validateLatestAcceptedCR(ctx, root, base, rep); verr != nil {
		return rep, verr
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
	rep.Triggers = decisionTriggers(scope, cfg, milestones, mc)
	if len(rep.Triggers) == 0 {
		rep.Triggered = false
		return rep, nil
	}
	rep.Triggered = true

	activeRoundID, err := activeWriteRoundID(ctx, root, env.DataDir)
	if err != nil {
		return rep, err
	}
	rep.ActiveRoundID = activeRoundID
	entries, err := loadDevnoteEntries(ctx, root)
	if err != nil {
		return rep, err
	}

	accepted := make([]devnoteEntry, 0, len(entries))
	for _, e := range entries {
		fileChanged := scope.allPathSet[e.File]
		roundMatched := activeRoundID != "" && strings.TrimSpace(e.Meta.RoundID) == activeRoundID
		if !fileChanged && !roundMatched {
			continue
		}
		cand := devnoteCandidate{
			File:       e.File,
			ID:         e.Meta.ID,
			Status:     e.Meta.Status,
			RoundID:    e.Meta.RoundID,
			Milestones: append([]string(nil), e.Meta.Milestones...),
			Associated: true,
		}
		switch {
		case !e.Valid:
			cand.Problem = "meta/四节不合法：" + e.Problem
		case strings.TrimSpace(e.Meta.Status) != "accepted":
			cand.Problem = fmt.Sprintf("status=%q 未 accepted", e.Meta.Status)
		default:
			cand.Accepted = true
		}
		rep.CandidateDevnotes = append(rep.CandidateDevnotes, cand)
		if cand.Accepted {
			accepted = append(accepted, e)
		}
	}

	reasons := summarizeTriggers(rep.Triggers, 10)
	if len(accepted) == 0 {
		if len(rep.CandidateDevnotes) == 0 {
			msg := fmt.Sprintf("未评审改动触发了决策记录条件（%s），但%s，且本次未评审改动中没有随改动新增/修改的 accepted devnote（缺失：与当前 round 或本次改动关联的 status=accepted 且 meta/四节合法的 .devnote 记录）；当前 HEAD %s，基线 %s（来源 %s）",
				reasons, describeRound(activeRoundID), shortSHA(base.Head), shortSHA(base.Commit), base.Source)
			return rep, &gateError{RuleID: ruleDEC001, Path: ".devnote", Message: msg, FixSteps: decisionFixSteps(activeRoundID, nil, nil)}
		}
		probs := make([]string, 0, len(rep.CandidateDevnotes))
		for _, c := range rep.CandidateDevnotes {
			probs = append(probs, fmt.Sprintf("%s（%s）", c.File, c.Problem))
		}
		rep.Problems = probs
		msg := fmt.Sprintf("未评审改动触发了决策记录条件（%s），但关联本次改动的 devnote 都没有 accepted 候选：%s；%s，当前 HEAD %s，基线 %s（来源 %s）",
			reasons, strings.Join(probs, "；"), describeRound(activeRoundID), shortSHA(base.Head), shortSHA(base.Commit), base.Source)
		return rep, &gateError{RuleID: ruleDEC002, Path: ".devnote", Message: msg, FixSteps: decisionFixSteps(activeRoundID, candidateFiles(rep.CandidateDevnotes), nil)}
	}

	// 本次变为已完成的每个里程碑都必须被至少一条 accepted 候选 devnote 的 milestones 覆盖。
	missing := make([]string, 0)
	for _, m := range milestones {
		covered := false
		for _, e := range accepted {
			for _, dm := range e.Meta.Milestones {
				if strings.TrimSpace(dm) == m.ID {
					covered = true
					break
				}
			}
			if covered {
				break
			}
		}
		if !covered {
			missing = append(missing, m.ID)
		}
	}
	if len(missing) > 0 {
		candDesc := make([]string, 0, len(accepted))
		for _, e := range accepted {
			candDesc = append(candDesc, fmt.Sprintf("%s（milestones=%v）", e.File, e.Meta.Milestones))
		}
		probs := []string{fmt.Sprintf("accepted 候选 devnote 未覆盖本次完成的里程碑：%s（候选：%s）", strings.Join(missing, "、"), strings.Join(candDesc, "；"))}
		rep.Problems = probs
		msg := fmt.Sprintf("未评审改动触发了决策记录条件（%s），但 accepted 候选 devnote 未覆盖本次完成的里程碑：%s；候选：%s；%s，当前 HEAD %s，基线 %s（来源 %s）",
			reasons, strings.Join(missing, "、"), strings.Join(candDesc, "；"), describeRound(activeRoundID), shortSHA(base.Head), shortSHA(base.Commit), base.Source)
		return rep, &gateError{RuleID: ruleDEC002, Path: ".devnote", Message: msg, FixSteps: decisionFixSteps(activeRoundID, candidateFiles(rep.CandidateDevnotes), missing)}
	}
	return rep, nil
}
