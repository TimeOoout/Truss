// 本文件（triggers.go）：门禁触发条件计算——里程碑完成、developmentMode 变化、敏感/决策路径与大改阈值。
//
// 触发口径（0116 §4.7/§4.8）：
//   - decision-gate：decisionPaths 命中、ROADMAP 里程碑由非“已完成”变为“已完成”或本次新增且当前为
//     “已完成”（requireOnMilestone）、project.json#developmentMode 相对基线变化；
//   - review-gate：sensitivePaths 命中、排除 excludePaths 后文件数 > maxFiles 或行数 > maxChangedLines、
//     里程碑完成（含新增即完成；requireOnMilestone）、developmentMode 变化。
// 敏感/决策路径与里程碑/模式检测使用完整未评审改动列表；阈值只统计排除 excludePaths 后的范围。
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
)

// completedMilestone 描述本窗口内完成/视为完成的里程碑：既有行由非“已完成”变为“已完成”，
// 或基线中不存在、当前新增且状态为“已完成”（From 为空）。两种都需被 accepted 候选 devnote 的
// milestones 覆盖（CR-402）。
type completedMilestone struct {
	ID   string
	From string
	To   string
}

// splitTableRow 把 Markdown 表格行拆成去空白的单元格（忽略首尾竖线）。
func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// isTableSeparator 判断表格分隔行（如 |---|---|）。
func isTableSeparator(cells []string) bool {
	hasDash := false
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		c = strings.TrimPrefix(c, ":")
		c = strings.TrimSuffix(c, ":")
		if c == "" || strings.Trim(c, "-") != "" || !strings.Contains(c, "-") {
			return false
		}
		hasDash = true
	}
	return hasDash
}

// parseMilestoneStatuses 解析 ROADMAP 里程碑表（里程碑/状态 或 id/status 表头）为 里程碑 → 状态。
// 兼容仓库 ROADMAP 的中文表（| 里程碑 | 归属 | 状态 | ... |）与模板的英文表（| id | title | status | ... |）；
// 英文表只认“里程碑”章节下的表格，避免误读决策索引等其他表。
func parseMilestoneStatuses(text string) (map[string]string, error) {
	out := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	section := ""
	for i := 0; i < len(lines); {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			i++
			continue
		}
		if !strings.HasPrefix(line, "|") {
			i++
			continue
		}
		start := i
		for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			i++
		}
		block := lines[start:i]
		if len(block) < 2 {
			continue
		}
		header := splitTableRow(block[0])
		idIdx, statusIdx := -1, -1
		for idx, cell := range header {
			h := strings.TrimSpace(cell)
			if idIdx < 0 && (h == "里程碑" || strings.EqualFold(h, "id")) {
				idIdx = idx
			}
			if statusIdx < 0 && (h == "状态" || strings.EqualFold(h, "status")) {
				statusIdx = idx
			}
		}
		if idIdx < 0 || statusIdx < 0 || idIdx == statusIdx {
			continue
		}
		englishTable := header[idIdx] != "里程碑"
		if englishTable && !strings.Contains(section, "里程碑") && !strings.Contains(strings.ToLower(section), "milestone") {
			continue
		}
		for _, row := range block[1:] {
			cells := splitTableRow(row)
			if isTableSeparator(cells) {
				continue
			}
			if idIdx >= len(cells) || statusIdx >= len(cells) {
				continue
			}
			id := strings.TrimSpace(cells[idIdx])
			status := strings.TrimSpace(cells[statusIdx])
			if id == "" || id == "里程碑" || strings.EqualFold(id, "id") {
				continue
			}
			if prev, ok := out[id]; ok && prev != status {
				return nil, fmt.Errorf("里程碑 %s 在表格中重复且状态冲突（%q 与 %q）", id, prev, status)
			}
			out[id] = status
		}
	}
	return out, nil
}

// isMilestoneCompleted 判断里程碑状态是否为“已完成”（容忍模板的英文 done/completed）。
func isMilestoneCompleted(status string) bool {
	s := strings.TrimSpace(strings.Trim(status, "`"))
	switch s {
	case "已完成", "完成":
		return true
	}
	switch strings.ToLower(s) {
	case "done", "complete", "completed":
		return true
	}
	return false
}

// roadmapParseError 构造 ROADMAP 里程碑表解析失败的 REV-002。
func roadmapParseError(prefix string, err error) *gateError {
	return &gateError{
		RuleID:  ruleREV002,
		Path:    "ROADMAP.md",
		Message: fmt.Sprintf("%s ROADMAP 里程碑表失败：%v", prefix, err),
		FixSteps: []string{
			"修复 ROADMAP.md 的里程碑表（表头包含 里程碑/id 与 状态/status 列，每个里程碑唯一一行）",
			"重跑 truss run -workflow default .",
		},
	}
}

// detectCompletedMilestones 比较 baseline 的 ROADMAP（git show <base>:ROADMAP.md）与工作树 ROADMAP.md，
// 返回本轮完成/视为完成的里程碑（按 ID 排序）：既有行由非“已完成”变为“已完成”，以及基线中不存在、
// 当前新增且状态为“已完成”的行（From=""；基线缺 ROADMAP 时当前所有已完成行都按新增完成计）。
func detectCompletedMilestones(ctx context.Context, root string, base *baselineInfo) ([]completedMilestone, error) {
	baseStatuses := map[string]string{}
	baseRaw, exists, err := gitShowFile(ctx, root, base.Commit, "ROADMAP.md")
	if err != nil {
		return nil, err
	}
	if exists {
		baseStatuses, err = parseMilestoneStatuses(string(baseRaw))
		if err != nil {
			return nil, roadmapParseError(fmt.Sprintf("解析基线 %s 的", shortSHA(base.Commit)), err)
		}
	}
	curStatuses := map[string]string{}
	curRaw, rerr := os.ReadFile(filepath.Join(root, "ROADMAP.md"))
	if rerr == nil {
		curStatuses, err = parseMilestoneStatuses(string(curRaw))
		if err != nil {
			return nil, roadmapParseError("解析工作树", err)
		}
	} else if !errors.Is(rerr, os.ErrNotExist) {
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     "ROADMAP.md",
			Message:  fmt.Sprintf("读取 ROADMAP.md 失败：%v", rerr),
			FixSteps: []string{"确认 ROADMAP.md 可读后重跑 truss run -workflow default ."},
		}
	}
	completed := make([]completedMilestone, 0)
	for id, curStatus := range curStatuses {
		if !isMilestoneCompleted(curStatus) {
			continue
		}
		baseStatus, existed := baseStatuses[id]
		if existed && isMilestoneCompleted(baseStatus) {
			continue
		}
		from := baseStatus
		if !existed {
			from = "" // 基线中不存在的行：新增且当前已完成
		}
		completed = append(completed, completedMilestone{ID: id, From: from, To: curStatus})
	}
	sort.Slice(completed, func(i, j int) bool { return completed[i].ID < completed[j].ID })
	return completed, nil
}

func milestoneIDs(list []completedMilestone) []string {
	out := make([]string, 0, len(list))
	for _, m := range list {
		out = append(out, m.ID)
	}
	return out
}

// effectiveModeFromJSON 读取 project.json 的 effective developmentMode（缺失/空 → governance）。
func effectiveModeFromJSON(raw []byte) (string, error) {
	var spec struct {
		DevelopmentMode string `json:"developmentMode"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return "", err
	}
	mode := strings.ToLower(strings.TrimSpace(spec.DevelopmentMode))
	if mode == "" {
		mode = "governance"
	}
	return mode, nil
}

// detectModeChange 比较工作树与基线（git show <base>:truss.project/project.json）的 effective
// developmentMode；任一文件缺失按 governance 处理。返回 nil 表示未变化。
func detectModeChange(ctx context.Context, root string, base *baselineInfo) (*modeChange, error) {
	curRaw, err := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
	curMode := "governance"
	switch {
	case err == nil:
		curMode, err = effectiveModeFromJSON(curRaw)
		if err != nil {
			return nil, &gateError{
				RuleID:   ruleREV002,
				Path:     "truss.project/project.json",
				Message:  fmt.Sprintf("解析 truss.project/project.json 失败，无法确定 developmentMode：%v", err),
				FixSteps: []string{"修复 truss.project/project.json（合法 JSON；developmentMode 为空按 governance）", "重跑 truss run -workflow default ."},
			}
		}
	case errors.Is(err, os.ErrNotExist):
		curMode = "governance"
	default:
		return nil, &gateError{
			RuleID:   ruleREV002,
			Path:     "truss.project/project.json",
			Message:  fmt.Sprintf("读取 truss.project/project.json 失败：%v", err),
			FixSteps: []string{"确认 truss.project/project.json 可读后重跑 truss run -workflow default ."},
		}
	}
	baseMode := "governance"
	baseRaw, exists, gerr := gitShowFile(ctx, root, base.Commit, "truss.project/project.json")
	if gerr != nil {
		return nil, gerr
	}
	if exists {
		baseMode, err = effectiveModeFromJSON(baseRaw)
		if err != nil {
			return nil, &gateError{
				RuleID:   ruleREV002,
				Path:     "truss.project/project.json",
				Message:  fmt.Sprintf("解析基线 %s 的 truss.project/project.json 失败，无法确定 developmentMode：%v", shortSHA(base.Commit), err),
				FixSteps: []string{"修复基线提交中的 truss.project/project.json，或在当前提交修正 developmentMode 后重跑 truss run -workflow default ."},
			}
		}
	}
	if curMode == baseMode {
		return nil, nil
	}
	return &modeChange{From: baseMode, To: curMode}, nil
}

// buildCounts 把未评审改动与阈值配置汇总为输出统计。
func buildCounts(scope *changeScope, cfg *gateConfig) gateCounts {
	return gateCounts{
		UnreviewedFiles:   len(scope.allPaths),
		UnreviewedLines:   scope.totalLines,
		ReviewFiles:       len(scope.reviewPaths),
		ReviewLines:       scope.reviewLines,
		ExcludedFiles:     len(scope.excludedPaths),
		MaxFiles:          cfg.maxFiles,
		MaxChangedLines:   cfg.maxChangedLines,
		ThresholdExceeded: len(scope.reviewPaths) > cfg.maxFiles || scope.reviewLines > cfg.maxChangedLines,
	}
}

// pathTriggers 为每个命中 glob 的路径生成一个 trigger（按路径排序，每个路径只报第一条命中的规则）。
func pathTriggers(paths []string, globs []compiledGlob, kind, field string) []trigger {
	out := make([]trigger, 0)
	for _, p := range paths {
		if g, ok := matchesAny(globs, p); ok {
			out = append(out, trigger{Kind: kind, Detail: fmt.Sprintf("%s 命中 %s 规则 %s", p, field, g.raw)})
		}
	}
	return out
}

func milestoneTriggers(list []completedMilestone) []trigger {
	out := make([]trigger, 0, len(list))
	for _, m := range list {
		detail := fmt.Sprintf("里程碑 %s：%s → %s", m.ID, m.From, m.To)
		if strings.TrimSpace(m.From) == "" {
			detail = fmt.Sprintf("里程碑 %s：本次新增 → %s", m.ID, m.To)
		}
		out = append(out, trigger{Kind: "milestoneCompleted", Detail: detail})
	}
	return out
}

func modeTrigger(m *modeChange) trigger {
	return trigger{Kind: "developmentModeChanged", Detail: fmt.Sprintf("project.json#developmentMode：%s → %s", m.From, m.To)}
}

// reviewTriggers 计算 review-gate 触发原因（顺序：敏感路径、大改阈值、里程碑、模式变化）。
func reviewTriggers(scope *changeScope, cfg *gateConfig, milestones []completedMilestone, mc *modeChange) []trigger {
	triggers := pathTriggers(scope.allPaths, cfg.sensitive, "sensitivePath", "sensitivePaths")
	if len(scope.reviewPaths) > cfg.maxFiles {
		triggers = append(triggers, trigger{Kind: "maxFiles", Detail: fmt.Sprintf("排除 excludePaths 后变更文件 %d 个 > maxFiles %d", len(scope.reviewPaths), cfg.maxFiles)})
	}
	if scope.reviewLines > cfg.maxChangedLines {
		triggers = append(triggers, trigger{Kind: "maxChangedLines", Detail: fmt.Sprintf("排除 excludePaths 后变更行数 %d > maxChangedLines %d", scope.reviewLines, cfg.maxChangedLines)})
	}
	if cfg.reviewRequireOnMilestone {
		triggers = append(triggers, milestoneTriggers(milestones)...)
	}
	if mc != nil {
		triggers = append(triggers, modeTrigger(mc))
	}
	return triggers
}

// decisionTriggers 计算 decision-gate 触发原因（顺序：决策路径、里程碑、模式变化）。
func decisionTriggers(scope *changeScope, cfg *gateConfig, milestones []completedMilestone, mc *modeChange) []trigger {
	triggers := pathTriggers(scope.allPaths, cfg.decision, "decisionPath", "decisionPaths")
	if cfg.decisionRequireOnMilestone {
		triggers = append(triggers, milestoneTriggers(milestones)...)
	}
	if mc != nil {
		triggers = append(triggers, modeTrigger(mc))
	}
	return triggers
}

// summarizeTriggers 生成错误文本里的触发原因摘要（最多 limit 项，超出用“等共 N 项”）。
func summarizeTriggers(triggers []trigger, limit int) string {
	if len(triggers) == 0 {
		return "无"
	}
	n := len(triggers)
	if limit > 0 && n > limit {
		n = limit
	}
	parts := make([]string, 0, n+1)
	for _, t := range triggers[:n] {
		parts = append(parts, t.Detail)
	}
	s := strings.Join(parts, "，")
	if n < len(triggers) {
		s += fmt.Sprintf(" 等共 %d 项", len(triggers))
	}
	return s
}
