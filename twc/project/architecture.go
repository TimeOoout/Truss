// 本文件（architecture.go）：framework 模式 architecture.json v1 的数据模型、严格解析与静态规则。
//
// 0116 §4.1：truss.project/architecture.json 承载分层（layers/sourceRoots）、import 边界
// （importRules）、敏感/决策路径（sensitivePaths/decisionPaths）与门禁参数（guards）。
// 0116 §4.2：ARCH-000（解析/字段/glob 非法）、ARCH-001（Go import 命中 forbid）、
// ARCH-002（layer 重叠或 sourceRoots 文件无归属）；§1.3：MODE-002/003 由 framework 模式触发。
//
// 本文件不依赖 CLI 或 workflow 执行器：`project check`（check.go 的 CheckProjectDir）与
// internal/services/archcheck 的 `arch-check` builtin 共用 CheckArchitecture。
// 路径语义：相对项目根的 `/` 分隔 glob；`*` 匹配段内任意字符（不跨 `/`），`**` 匹配任意
// 深度（0 个或多个路径段），`?` 匹配单个字符；Windows `\` 先归一化为 `/`。
//
// truss: v2.7.12-alpha

package project

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	// ArchitectureFileName 是架构配置文件名（固定位于 truss.project/ 下）。
	ArchitectureFileName = "architecture.json"
	// ArchitectureRelPath 是相对项目根的架构配置路径；它必须留在 framework 的
	// sensitivePaths 与 decisionPaths 中（MODE-002），调参本身就会触发两道门禁。
	ArchitectureRelPath = DirName + "/" + ArchitectureFileName

	// DefaultReviewMaxFiles 与 DefaultReviewMaxChangedLines 是 guards.review 的默认大改阈值
	// （0116 §4.1/§4.8：超过 10 个文件或 500 行变更即触发独立 CR 门禁）。
	DefaultReviewMaxFiles        = 10
	DefaultReviewMaxChangedLines = 500

	// BuiltinArchCheck / BuiltinDecisionGate / BuiltinReviewGate 是 framework 的 default
	// workflow 必须包含的 builtin 节点名（MODE-003，0116 §4.9）。
	BuiltinArchCheck    = "arch-check"
	BuiltinDecisionGate = "decision-gate"
	BuiltinReviewGate   = "review-gate"
)

// requiredFrameworkBuiltins 是 framework default workflow 的必需 builtin 节点，顺序即诊断顺序。
var requiredFrameworkBuiltins = []string{BuiltinArchCheck, BuiltinDecisionGate, BuiltinReviewGate}

// defaultReviewExcludePaths 是 guards.review.excludePaths 省略时的默认排除集（0116 §4.1）。
// 只影响文件数/行数阈值统计，不豁免 sensitivePaths 触发（由 review-gate 保证）。
var defaultReviewExcludePaths = []string{
	".codereview/**", ".devnote/**", "docs/**", "ROADMAP.md", "README.md", "dist/**", ".truss/**",
}

// ArchitectureSpec 对应 truss.project/architecture.json（v1）。严格 JSON：未知字段拒绝。
// 字段固定为 0116 §4.1 所列；后续只做向后兼容扩展。
type ArchitectureSpec struct {
	SchemaVersion  string                   `json:"schemaVersion"`
	Mode           string                   `json:"mode,omitempty"` // 框架项目必须等于 project.json#developmentMode
	SourceRoots    []string                 `json:"sourceRoots,omitempty"`
	Layers         []ArchitectureLayer      `json:"layers,omitempty"`
	ImportRules    []ArchitectureImportRule `json:"importRules,omitempty"`
	SensitivePaths []string                 `json:"sensitivePaths,omitempty"`
	DecisionPaths  []string                 `json:"decisionPaths,omitempty"`
	Guards         *ArchitectureGuards      `json:"guards,omitempty"`
	Governance     *ArchitectureGovernance  `json:"governance,omitempty"`
}

// ArchitectureLayer 是一个架构层：id 唯一，paths 为该层拥有的路径 glob 列表。
type ArchitectureLayer struct {
	ID    string   `json:"id"`
	Paths []string `json:"paths"`
}

// ArchitectureImportRule 是一条 import 边界规则：from 命中的 Go 文件若 import 了 forbid
// 中的路径（前缀或 glob），报 ARCH-001；message 用于在违规信息中说明规则意图。
type ArchitectureImportRule struct {
	From    []string `json:"from"`
	Forbid  []string `json:"forbid"`
	Message string   `json:"message,omitempty"`
}

// ReviewGuard 是 guards.review 的原始配置。指针字段区分「省略」与「显式零值」：
// 省略时使用默认值（10 文件 / 500 行 / 默认排除集 / requireOnMilestone=true），显式非正
// 阈值是非法配置（ARCH-000；framework 下同时报 MODE-002）。excludePaths 显式写 `[]`
// 表示不排除任何路径，省略才使用默认排除集。
type ReviewGuard struct {
	BaselineRef        string   `json:"baselineRef,omitempty"` // 空 = 自动基线（最近 accepted CR 的 headCommit，否则根提交）
	MaxFiles           *int     `json:"maxFiles,omitempty"`
	MaxChangedLines    *int     `json:"maxChangedLines,omitempty"`
	ExcludePaths       []string `json:"excludePaths,omitempty"`
	RequireOnMilestone *bool    `json:"requireOnMilestone,omitempty"`
}

// DecisionGuard 是 guards.decision 的原始配置。requireAccepted 固定为 true，不提供关闭项
// （写入该字段会被严格解析当作未知字段报 ARCH-000）。
type DecisionGuard struct {
	RequireOnMilestone *bool `json:"requireOnMilestone,omitempty"`
}

// ArchitectureGuards 对应 architecture.json#guards；framework 必须同时配置 review 与 decision。
type ArchitectureGuards struct {
	Review   *ReviewGuard   `json:"review,omitempty"`
	Decision *DecisionGuard `json:"decision,omitempty"`
}

// ArchitectureGovernance 是可选的项目治理开关（v2-27 的 GOV-002 使用）。
type ArchitectureGovernance struct {
	ForbidTrussRuntime bool `json:"forbidTrussRuntime,omitempty"`
}

// ReviewConfig 是 guards.review 应用默认值后的有效配置，供门禁服务直接读取。
type ReviewConfig struct {
	BaselineRef        string
	MaxFiles           int
	MaxChangedLines    int
	ExcludePaths       []string
	RequireOnMilestone bool
}

// Excludes 报告 path 是否命中 excludePaths（项目根相对路径 glob）。
func (c ReviewConfig) Excludes(path string) bool {
	return MatchAnyGlob(c.ExcludePaths, path)
}

// RequiredFrameworkBuiltins 返回 framework default workflow 必需的 builtin 节点名副本。
func RequiredFrameworkBuiltins() []string {
	return append([]string(nil), requiredFrameworkBuiltins...)
}

// DefaultReviewExcludePaths 返回默认排除集的副本（调用方可自由修改）。
func DefaultReviewExcludePaths() []string {
	return append([]string(nil), defaultReviewExcludePaths...)
}

// EffectiveMaxFiles 返回生效的 maxFiles：省略或非法（<=0）时回退默认 10。
func (g *ReviewGuard) EffectiveMaxFiles() int {
	if g != nil && g.MaxFiles != nil && *g.MaxFiles > 0 {
		return *g.MaxFiles
	}
	return DefaultReviewMaxFiles
}

// EffectiveMaxChangedLines 返回生效的 maxChangedLines：省略或非法（<=0）时回退默认 500。
func (g *ReviewGuard) EffectiveMaxChangedLines() int {
	if g != nil && g.MaxChangedLines != nil && *g.MaxChangedLines > 0 {
		return *g.MaxChangedLines
	}
	return DefaultReviewMaxChangedLines
}

// EffectiveExcludePaths 返回生效的排除集：excludePaths 省略时用默认集，显式 `[]` 表示不排除。
// 显式空数组返回非 nil 的空切片，调用方可据此区分「不排除」与「使用默认集」。
func (g *ReviewGuard) EffectiveExcludePaths() []string {
	if g == nil || g.ExcludePaths == nil {
		return DefaultReviewExcludePaths()
	}
	out := make([]string, len(g.ExcludePaths))
	copy(out, g.ExcludePaths)
	return out
}

// RequireOnMilestoneEnabled 返回 review 的 requireOnMilestone：省略时默认 true。
func (g *ReviewGuard) RequireOnMilestoneEnabled() bool {
	if g == nil || g.RequireOnMilestone == nil {
		return true
	}
	return *g.RequireOnMilestone
}

// RequireOnMilestoneEnabled 返回 decision 的 requireOnMilestone：省略时默认 true。
func (g *DecisionGuard) RequireOnMilestoneEnabled() bool {
	if g == nil || g.RequireOnMilestone == nil {
		return true
	}
	return *g.RequireOnMilestone
}

// Effective 返回应用默认值后的 review 配置；nil guard 返回全默认值（阈值 10/500 等）。
func (g *ReviewGuard) Effective() ReviewConfig {
	if g == nil {
		return ReviewConfig{
			MaxFiles:           DefaultReviewMaxFiles,
			MaxChangedLines:    DefaultReviewMaxChangedLines,
			ExcludePaths:       DefaultReviewExcludePaths(),
			RequireOnMilestone: true,
		}
	}
	return ReviewConfig{
		BaselineRef:        strings.TrimSpace(g.BaselineRef),
		MaxFiles:           g.EffectiveMaxFiles(),
		MaxChangedLines:    g.EffectiveMaxChangedLines(),
		ExcludePaths:       g.EffectiveExcludePaths(),
		RequireOnMilestone: g.RequireOnMilestoneEnabled(),
	}
}

// EffectiveReview 返回 architecture.json 的生效 review 配置；nil spec/guards 返回默认值。
func (s *ArchitectureSpec) EffectiveReview() ReviewConfig {
	if s == nil || s.Guards == nil {
		return (*ReviewGuard)(nil).Effective()
	}
	return s.Guards.Review.Effective()
}

// ReviewRequiresOnMilestone 返回 review 的 requireOnMilestone（默认 true）。
func (s *ArchitectureSpec) ReviewRequiresOnMilestone() bool {
	if s == nil || s.Guards == nil {
		return true
	}
	return s.Guards.Review.RequireOnMilestoneEnabled()
}

// DecisionRequiresOnMilestone 返回 decision 的 requireOnMilestone（默认 true）。
func (s *ArchitectureSpec) DecisionRequiresOnMilestone() bool {
	if s == nil || s.Guards == nil {
		return true
	}
	return s.Guards.Decision.RequireOnMilestoneEnabled()
}

// ForbidTrussRuntime 报告 governance.forbidTrussRuntime 是否开启（用于 GOV-002）。
func (s *ArchitectureSpec) ForbidTrussRuntime() bool {
	return s != nil && s.Governance != nil && s.Governance.ForbidTrussRuntime
}

// MatchesSensitivePath 报告 path 是否命中 sensitivePaths（大改 CR 门禁触发路径）。
func (s *ArchitectureSpec) MatchesSensitivePath(path string) bool {
	return s != nil && MatchAnyGlob(s.SensitivePaths, path)
}

// MatchesDecisionPath 报告 path 是否命中 decisionPaths（决策记录门禁触发路径）。
func (s *ArchitectureSpec) MatchesDecisionPath(path string) bool {
	return s != nil && MatchAnyGlob(s.DecisionPaths, path)
}

// MatchesSourceRoot 报告 path 是否命中 sourceRoots（声明后其下文件必须归属某个 layer）。
func (s *ArchitectureSpec) MatchesSourceRoot(path string) bool {
	return s != nil && MatchAnyGlob(s.SourceRoots, path)
}

// LayerIDsForPath 返回命中 path 的全部 layer id（按 layers 声明顺序；无归属返回 nil）。
func (s *ArchitectureSpec) LayerIDsForPath(path string) []string {
	if s == nil {
		return nil
	}
	var ids []string
	for _, layer := range s.Layers {
		if MatchAnyGlob(layer.Paths, path) {
			ids = append(ids, layer.ID)
		}
	}
	return ids
}

// ValidateArchPattern 校验并归一化一个 architecture 路径模式。
// 返回的错误说明模式为何非法（空、绝对路径/盘符、包含 .. 段）。
func ValidateArchPattern(pattern string) (string, error) {
	return normalizeArchPattern(pattern)
}

// normalizeArchPattern 归一化路径 glob：去空白、`\`→`/`、清理空段与 `.` 段；拒绝空模式、
// 以 `/` 开头的绝对路径、Windows 盘符与 `..` 段（避免越出项目根）。
func normalizeArchPattern(pattern string) (string, error) {
	p := strings.TrimSpace(pattern)
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" {
		return "", errors.New("路径模式为空")
	}
	if strings.HasPrefix(p, "/") {
		return "", errors.New("路径模式必须相对于项目根，不能以 / 开头")
	}
	if hasWindowsDrivePrefix(p) {
		return "", errors.New("路径模式必须相对于项目根，不能带盘符")
	}
	segs := strings.Split(p, "/")
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", errors.New("路径模式不能包含 .. 段")
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", errors.New("路径模式为空")
	}
	return strings.Join(out, "/"), nil
}

// normalizeArchPath 归一化一个候选的项目相对路径；空、绝对路径、盘符或 `..` 越界返回 false。
func normalizeArchPath(path string) (string, bool) {
	p := strings.ReplaceAll(path, "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") || hasWindowsDrivePrefix(p) {
		return "", false
	}
	segs := strings.Split(p, "/")
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", false
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, "/"), true
}

func hasWindowsDrivePrefix(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}

// MatchGlob 报告项目根相对路径 path 是否命中 glob 模式 pattern。
// 语义（0116 §4.1）：`/` 分隔；`*` 匹配段内任意字符（不跨 `/`）；`**` 匹配任意深度
// （0 个或多个路径段）；`?` 匹配单个字符；Windows `\` 先归一化为 `/`；`./` 段会被清理。
// pattern 非法或 path 为空/越界（`..`、绝对路径）时返回 false。
func MatchGlob(pattern, path string) bool {
	pat, err := normalizeArchPattern(pattern)
	if err != nil {
		return false
	}
	return matchNormalizedGlob(pat, path)
}

// MatchAnyGlob 报告 path 是否命中 patterns 中任一模式；空列表返回 false。
func MatchAnyGlob(patterns []string, path string) bool {
	for _, p := range patterns {
		if MatchGlob(p, path) {
			return true
		}
	}
	return false
}

// matchNormalizedGlob 在已归一化的 pattern 上匹配候选路径。
func matchNormalizedGlob(pat, path string) bool {
	p, ok := normalizeArchPath(path)
	if !ok {
		return false
	}
	patSegs := collapseDoubleStar(strings.Split(pat, "/"))
	pathSegs := strings.Split(p, "/")
	type state struct{ i, j int }
	memo := map[state]bool{}
	var rec func(i, j int) bool
	rec = func(i, j int) bool {
		key := state{i, j}
		if v, seen := memo[key]; seen {
			return v
		}
		var res bool
		switch {
		case i == len(patSegs):
			res = j == len(pathSegs)
		case patSegs[i] == "**":
			// `**` 匹配 0 个或多个路径段。
			for k := j; k <= len(pathSegs); k++ {
				if rec(i+1, k) {
					res = true
					break
				}
			}
		case j == len(pathSegs):
			res = false
		default:
			if matchGlobSegment(patSegs[i], pathSegs[j]) {
				res = rec(i+1, j+1)
			}
		}
		memo[key] = res
		return res
	}
	return rec(0, 0)
}

// collapseDoubleStar 合并相邻的 `**` 段，减少匹配回溯。
func collapseDoubleStar(segs []string) []string {
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg == "**" && len(out) > 0 && out[len(out)-1] == "**" {
			continue
		}
		out = append(out, seg)
	}
	return out
}

// matchGlobSegment 在单个路径段内匹配：`*` 任意字符序列，`?` 单个字符，其余按字面量。
func matchGlobSegment(pattern, seg string) bool {
	pat := []rune(pattern)
	s := []rune(seg)
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(pat) && pat[pi] == '*':
			star = pi
			mark = si
			pi++
		case pi < len(pat) && (pat[pi] == '?' || pat[pi] == s[si]):
			pi++
			si++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(pat) && pat[pi] == '*' {
		pi++
	}
	return pi == len(pat)
}

// ParseArchitectureSpec 严格解析并校验 architecture.json v1；规则 ARCH-000。
// 解析成功即返回 spec 与全部字段级诊断（不提前返回），便于一次修完。
func ParseArchitectureSpec(raw []byte) (*ArchitectureSpec, []Violation) {
	var spec ArchitectureSpec
	if err := strictDecode(raw, &spec); err != nil {
		return nil, []Violation{{
			RuleID:   "ARCH-000",
			Severity: SeverityError,
			Path:     ArchitectureRelPath,
			Message: "解析失败: " + err.Error() + "；修复：按 architecture.json v1 字段表修正（未知字段与错误类型会被拒绝；" +
				"字段见 docs/twc-schemas.md 与 0116 §4.1）",
		}}
	}
	return &spec, validateArchitectureSpec(&spec)
}

func arch000(field, msg string) Violation {
	path := ArchitectureRelPath
	if field != "" {
		path += "#" + field
	}
	return errV("ARCH-000", path, msg)
}

// validatePatterns 校验字段下的全部路径模式，返回 ARCH-000 诊断。
func validatePatterns(field string, patterns []string) []Violation {
	var vs []Violation
	for i, p := range patterns {
		if _, err := normalizeArchPattern(p); err != nil {
			vs = append(vs, arch000(fmt.Sprintf("%s[%d]", field, i),
				fmt.Sprintf("非法路径模式 %q: %v；修复：使用相对项目根的 / 分隔 glob（* 段内任意字符、** 任意深度），例如 \"cmd/**\"", p, err)))
		}
	}
	return vs
}

// validateArchitectureSpec 校验 architecture.json 的字段与 glob（ARCH-000）。
// framework 相关的必需项（mode 一致、必需路径、guards、阈值正值）由 checkFrameworkArchitecture 报 MODE-002；
// 显式非正阈值同时在两处报错（ARCH-000 字段非法 + MODE-002 门禁要求）。
func validateArchitectureSpec(s *ArchitectureSpec) []Violation {
	var vs []Violation
	if s.SchemaVersion != SchemaVersion {
		vs = append(vs, arch000("schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q；修复：改为 \"%s\"（architecture.json v1 只支持该版本）", SchemaVersion, s.SchemaVersion, SchemaVersion)))
	}
	switch s.Mode {
	case "", string(DevelopmentModeFramework), string(DevelopmentModeEmbedded), string(DevelopmentModeGovernance):
	default:
		vs = append(vs, arch000("mode",
			fmt.Sprintf("mode 只能是 framework / embedded / governance（或留空），实际 %q；修复：改为合法模式名（framework 项目必须为 \"framework\"）", s.Mode)))
	}

	vs = append(vs, validatePatterns("sourceRoots", s.SourceRoots)...)

	seenLayer := map[string]int{}
	for i, layer := range s.Layers {
		id := strings.TrimSpace(layer.ID)
		if id == "" || strings.ContainsAny(id, " \t\r\n") {
			vs = append(vs, arch000(fmt.Sprintf("layers[%d].id", i),
				"layer id 必填且不能包含空白；修复：为每个 layer 填写唯一 id（如 core / sdk / plugins）"))
		} else if first, dup := seenLayer[id]; dup {
			vs = append(vs, arch000(fmt.Sprintf("layers[%d].id", i),
				fmt.Sprintf("layer id %q 重复（layers[%d] 已使用）；修复：为每个 layer 使用唯一 id，同一 layer 的多个路径写在同一层的 paths 里", id, first)))
		} else {
			seenLayer[id] = i
		}
		if len(layer.Paths) == 0 {
			vs = append(vs, arch000(fmt.Sprintf("layers[%d].paths", i),
				fmt.Sprintf("layer %q 的 paths 至少需要一个路径模式；修复：填写该层包含的路径 glob（如 \"cmd/**\"）", layer.ID)))
			continue
		}
		vs = append(vs, validatePatterns(fmt.Sprintf("layers[%d].paths", i), layer.Paths)...)
	}

	for i, rule := range s.ImportRules {
		if len(rule.From) == 0 {
			vs = append(vs, arch000(fmt.Sprintf("importRules[%d].from", i),
				"importRules.from 至少需要一个文件路径模式；修复：填写规则适用的源文件 glob（如 \"plugins/**\"）"))
		}
		vs = append(vs, validatePatterns(fmt.Sprintf("importRules[%d].from", i), rule.From)...)
		if len(rule.Forbid) == 0 {
			vs = append(vs, arch000(fmt.Sprintf("importRules[%d].forbid", i),
				"importRules.forbid 至少需要一个禁止的 import 前缀/通配模式；修复：填写禁止的 import（如 \"github.com/TimeOoout/truss/internal/**\"）"))
		}
		vs = append(vs, validatePatterns(fmt.Sprintf("importRules[%d].forbid", i), rule.Forbid)...)
	}

	vs = append(vs, validatePatterns("sensitivePaths", s.SensitivePaths)...)
	vs = append(vs, validatePatterns("decisionPaths", s.DecisionPaths)...)

	if s.Guards != nil && s.Guards.Review != nil {
		review := s.Guards.Review
		if review.MaxFiles != nil && *review.MaxFiles <= 0 {
			vs = append(vs, arch000("guards.review.maxFiles",
				fmt.Sprintf("maxFiles 必须是正整数（>0），实际 %d；修复：改为正整数（默认 %d）", *review.MaxFiles, DefaultReviewMaxFiles)))
		}
		if review.MaxChangedLines != nil && *review.MaxChangedLines <= 0 {
			vs = append(vs, arch000("guards.review.maxChangedLines",
				fmt.Sprintf("maxChangedLines 必须是正整数（>0），实际 %d；修复：改为正整数（默认 %d）", *review.MaxChangedLines, DefaultReviewMaxChangedLines)))
		}
		if review.ExcludePaths != nil {
			vs = append(vs, validatePatterns("guards.review.excludePaths", review.ExcludePaths)...)
		}
	}
	return vs
}

// ArchitectureCheckResult 是静态架构检查的结构化结果（CheckArchitecture 的返回值，
// 也是 arch-check builtin 的 JSON 输出）。
type ArchitectureCheckResult struct {
	OK                  bool        `json:"ok"`
	Mode                string      `json:"mode,omitempty"` // 有效开发模式（缺省按 governance）
	ArchitecturePresent bool        `json:"architecturePresent"`
	FilesScanned        int         `json:"filesScanned,omitempty"` // 参与 ARCH-001/002 的项目文件数
	Violations          []Violation `json:"violations,omitempty"`
}

// effectiveArchitectureMode 返回项目规格的有效开发模式；nil 或非法值时按 governance 兜底
// （非法值本身由 MODE-001 在 project.json 校验中报出）。
func effectiveArchitectureMode(spec *ProjectSpec) string {
	if spec == nil {
		return string(DevelopmentModeGovernance)
	}
	m := string(spec.EffectiveDevelopmentMode())
	switch m {
	case string(DevelopmentModeFramework), string(DevelopmentModeEmbedded), string(DevelopmentModeGovernance):
		return m
	}
	return string(DevelopmentModeGovernance)
}

// CheckArchitecture 执行共享的静态架构检查：ARCH-000/001/002，以及 framework 模式的
// MODE-002/003。workspaceRoot 是项目根（truss.project 的父目录）；projectDir 为
// workspaceRoot/truss.project。spec 通常是 CheckProjectDir 已解析的 project.json：
// 传 nil 时从 truss.project/project.json 重新加载（缺失/非法按 governance 处理，不重复报
// MODE-001）；dags 是 workflow id → 已解析 DAG，nil 时在 framework 模式下重新加载
// workflows/*.json。无论哪种模式，只要 architecture.json 存在就校验其 schema 与静态规则；
// 只有 framework 才要求 architecture.json（缺失报 MODE-002）与 default workflow 门禁节点
// （MODE-003）。
func CheckArchitecture(workspaceRoot string, spec *ProjectSpec, dags map[string]*WorkflowDAG) ArchitectureCheckResult {
	projectDir := filepath.Join(workspaceRoot, DirName)
	if spec == nil {
		if raw, err := os.ReadFile(filepath.Join(projectDir, "project.json")); err == nil {
			if loaded, _ := ParseProjectSpec(raw); loaded != nil {
				spec = loaded
			}
		}
	}
	mode := effectiveArchitectureMode(spec)
	res := ArchitectureCheckResult{Mode: mode}

	raw, err := os.ReadFile(filepath.Join(projectDir, ArchitectureFileName))
	switch {
	case err == nil:
		res.ArchitecturePresent = true
	case errors.Is(err, os.ErrNotExist):
		// 非 framework 模式 architecture.json 可选；framework 在下方报 MODE-002。
	default:
		res.Violations = append(res.Violations, errV("ARCH-000", ArchitectureRelPath,
			"读取失败: "+err.Error()+"；修复：确认 truss.project/architecture.json 可读且为 UTF-8 JSON 后重跑"))
	}

	if res.ArchitecturePresent {
		arch, vs := ParseArchitectureSpec(raw)
		res.Violations = append(res.Violations, vs...)
		if arch != nil {
			// 即使字段级 ARCH-000 已报，仍尽量执行文件级规则，一次给出全部问题。
			fileVs, scanned := checkArchitectureFiles(workspaceRoot, arch)
			res.Violations = append(res.Violations, fileVs...)
			res.FilesScanned = scanned
			if mode == string(DevelopmentModeFramework) {
				res.Violations = append(res.Violations, checkFrameworkArchitecture(arch)...)
			}
		}
	} else if mode == string(DevelopmentModeFramework) && errors.Is(err, os.ErrNotExist) {
		res.Violations = append(res.Violations, errV("MODE-002", ArchitectureRelPath,
			"framework 模式必须提供 truss.project/architecture.json；修复：运行 truss project init -mode framework 生成架构预设"+
				"（或参考 docs/development-modes.md 手工创建，包含 layers/importRules/sensitivePaths/decisionPaths/guards），然后重跑 truss project check"))
	}

	if mode == string(DevelopmentModeFramework) {
		res.Violations = append(res.Violations, checkFrameworkDefaultWorkflow(workspaceRoot, dags)...)
	}

	res.OK = true
	for _, v := range res.Violations {
		if v.Severity == SeverityError {
			res.OK = false
			break
		}
	}
	return res
}

// checkFrameworkArchitecture 校验 framework 模式的 MODE-002 静态一致性：
// mode 一致、architecture.json 自身留在敏感/决策路径中、guards 完整、阈值非正失败。
func checkFrameworkArchitecture(spec *ArchitectureSpec) []Violation {
	var vs []Violation
	switch spec.Mode {
	case string(DevelopmentModeFramework):
	case "":
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#mode",
			"framework 的 architecture.json 必须声明 \"mode\": \"framework\"（当前缺失）；修复：在 truss.project/architecture.json 顶层加 "+
				"\"mode\": \"framework\"（须与 project.json#developmentMode 一致）"))
	default:
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#mode",
			fmt.Sprintf("architecture.json#mode=%q 与 project.json#developmentMode=%q 不一致；修复：把 architecture.json#mode 改为 \"framework\"，"+
				"或将 project.json#developmentMode 与架构配置对齐（模式迁移需按 0116 写 accepted devnote 并走 CR）", spec.Mode, string(DevelopmentModeFramework))))
	}

	if !MatchAnyGlob(spec.SensitivePaths, ArchitectureRelPath) {
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#sensitivePaths",
			"framework 的 sensitivePaths 必须覆盖 "+ArchitectureRelPath+"（当前未命中任何模式）；修复：把 \""+ArchitectureRelPath+
				"\" 加入 sensitivePaths，防止调参绕过 review-gate"))
	}
	if !MatchAnyGlob(spec.DecisionPaths, ArchitectureRelPath) {
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#decisionPaths",
			"framework 的 decisionPaths 必须覆盖 "+ArchitectureRelPath+"（当前未命中任何模式）；修复：把 \""+ArchitectureRelPath+
				"\" 加入 decisionPaths，防止调参绕过 decision-gate"))
	}

	if spec.Guards == nil {
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#guards",
			"framework 必须配置 guards.review 与 guards.decision（门禁不可关闭）；修复：在 architecture.json 加入 "+
				"guards.review{baselineRef,maxFiles,maxChangedLines,excludePaths,requireOnMilestone} 与 guards.decision{requireOnMilestone}"))
		return vs
	}
	if spec.Guards.Review == nil {
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#guards.review",
			"framework 必须配置 guards.review；修复：在 architecture.json 的 guards 下加入 "+
				"review{baselineRef,maxFiles,maxChangedLines,excludePaths,requireOnMilestone}"))
	} else {
		review := spec.Guards.Review
		if review.MaxFiles != nil && *review.MaxFiles <= 0 {
			vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#guards.review.maxFiles",
				fmt.Sprintf("guards.review.maxFiles 必须是正整数（>0），实际 %d；修复：改为正整数（默认 %d）；门禁不能通过非正阈值关闭",
					*review.MaxFiles, DefaultReviewMaxFiles)))
		}
		if review.MaxChangedLines != nil && *review.MaxChangedLines <= 0 {
			vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#guards.review.maxChangedLines",
				fmt.Sprintf("guards.review.maxChangedLines 必须是正整数（>0），实际 %d；修复：改为正整数（默认 %d）；门禁不能通过非正阈值关闭",
					*review.MaxChangedLines, DefaultReviewMaxChangedLines)))
		}
	}
	if spec.Guards.Decision == nil {
		vs = append(vs, errV("MODE-002", ArchitectureRelPath+"#guards.decision",
			"framework 必须配置 guards.decision；修复：在 architecture.json 的 guards 下加入 decision{requireOnMilestone}（requireAccepted 固定为 true，不可配置关闭）"))
	}
	return vs
}

// checkFrameworkDefaultWorkflow 校验 MODE-003：framework 的 default workflow 必须含
// arch-check / decision-gate / review-gate 三个 builtin 节点（按节点 builtin 字段匹配，
// 只看节点 id 或改成 plugin+tool 都不算）。
func checkFrameworkDefaultWorkflow(workspaceRoot string, dags map[string]*WorkflowDAG) []Violation {
	var dag *WorkflowDAG
	if dags != nil {
		dag = dags["default"]
	} else {
		raw, err := os.ReadFile(filepath.Join(workspaceRoot, DirName, "workflows", "default.json"))
		if err == nil {
			if parsed, _ := ParseWorkflowDAG(raw); parsed != nil {
				dag = parsed
			}
		}
	}

	present := map[string]bool{}
	if dag != nil {
		for _, n := range dag.Nodes {
			if b := strings.TrimSpace(n.Builtin); b != "" {
				present[b] = true
			}
		}
	}

	var vs []Violation
	for _, name := range requiredFrameworkBuiltins {
		if present[name] {
			continue
		}
		if dag == nil {
			vs = append(vs, errV("MODE-003", "workflows/default.json",
				fmt.Sprintf("framework 的 default workflow（workflows/default.json）缺失或无法解析，缺少必需 builtin 节点 %q；"+
					"修复：创建/修复 truss.project/workflows/default.json，按 0116 §4.9 加入 arch-check、decision-gate、review-gate 等 builtin 节点；"+
					"不要删除或替换门禁节点", name)))
			continue
		}
		vs = append(vs, errV("MODE-003", "workflows/default.json",
			fmt.Sprintf("framework 的 default workflow 缺少必需 builtin 节点 %q；修复：在 truss.project/workflows/default.json 增加 "+
				"{\"id\":%q,\"builtin\":%q}（按 project-check → arch-check → ... 顺序放置，见 0116 §4.9）；不要删除或替换门禁节点",
				name, name, name)))
	}
	return vs
}

// architectureScanFile 是参与 ARCH-001/002 扫描的项目文件（相对项目根、`/` 分隔）。
type architectureScanFile struct {
	rel string
	abs string
}

// scanArchitectureFiles 枚举项目根下参与静态架构检查的普通文件（按相对路径排序）：
// 跳过隐藏目录（含 .git/.truss/.cache 等，与 0116 一致）、vendor、node_modules，不跟随符号链接。
func scanArchitectureFiles(workspaceRoot string) ([]architectureScanFile, error) {
	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, err
	}
	var out []architectureScanFile
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		out = append(out, architectureScanFile{rel: filepath.ToSlash(rel), abs: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, nil
}

// checkArchitectureFiles 对已扫描文件执行 ARCH-001（import 边界）与 ARCH-002（layer 归属）。
// 返回诊断与扫描文件总数。
func checkArchitectureFiles(workspaceRoot string, spec *ArchitectureSpec) ([]Violation, int) {
	files, err := scanArchitectureFiles(workspaceRoot)
	if err != nil {
		return []Violation{arch000("", "扫描项目文件失败: "+err.Error()+"；修复：检查项目根目录权限后重跑 truss project check")}, 0
	}
	var vs []Violation
	vs = append(vs, checkArchitectureImportsInFiles(files, spec)...)
	vs = append(vs, checkArchitectureLayersInFiles(files, spec)...)
	return vs, len(files)
}

// CheckArchitectureImports 执行 ARCH-001：扫描项目 Go 源码的 import，命中 importRules 的
// forbid 时报错。v1 只覆盖 Go；`_test.go` 测试文件不参与扫描（与 repocheck 的依赖门禁一致，
// 测试可在同模块内使用 internal 做 e2e）。扫描跳过隐藏目录/.truss/.cache/vendor/node_modules。
func CheckArchitectureImports(workspaceRoot string, spec *ArchitectureSpec) []Violation {
	if spec == nil || len(spec.ImportRules) == 0 {
		return nil
	}
	files, err := scanArchitectureFiles(workspaceRoot)
	if err != nil {
		return []Violation{arch000("", "扫描项目文件失败: "+err.Error()+"；修复：检查项目根目录权限后重跑 truss project check")}
	}
	return checkArchitectureImportsInFiles(files, spec)
}

func checkArchitectureImportsInFiles(files []architectureScanFile, spec *ArchitectureSpec) []Violation {
	if spec == nil || len(spec.ImportRules) == 0 {
		return nil
	}
	var vs []Violation
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.rel), ".go") || strings.HasSuffix(f.rel, "_test.go") {
			continue
		}
		var matching []int
		for i, rule := range spec.ImportRules {
			if MatchAnyGlob(rule.From, f.rel) {
				matching = append(matching, i)
			}
		}
		if len(matching) == 0 {
			continue
		}
		imports, err := readGoImports(f.abs)
		if err != nil {
			// 读取失败已由文件系统问题导致；不吞掉，按 ARCH-000 报告并继续其他文件。
			vs = append(vs, arch000("", fmt.Sprintf("读取 Go 文件 %s 失败: %v；修复：检查文件权限后重跑 truss project check", f.rel, err)))
			continue
		}
		for _, ruleIdx := range matching {
			rule := spec.ImportRules[ruleIdx]
			for _, imp := range imports {
				for _, forbid := range rule.Forbid {
					if !importPathForbidden(forbid, imp) {
						continue
					}
					msg := fmt.Sprintf("Go import %q 命中 importRules[%d] 禁止项 %q（from: %s）",
						imp, ruleIdx, forbid, strings.Join(rule.From, "、"))
					if strings.TrimSpace(rule.Message) != "" {
						msg += "；规则说明: " + strings.TrimSpace(rule.Message)
					}
					msg += "；修复：改为依赖公开契约（sdk/ 或公开 API），不要 import 被禁止的内部实现；" +
						"如规则确有误，修改 truss.project/architecture.json 的 importRules（改动本身会触发决策记录与 CR 门禁）"
					vs = append(vs, errV("ARCH-001", f.rel, msg))
				}
			}
		}
	}
	return vs
}

// importPathForbidden 报告 Go import 路径是否命中一条 forbid 规则：含 `*`/`?` 时按 glob
// 匹配；否则按前缀匹配（等于该路径或位于其子路径下）。`github.com/x/internal/` 与
// `github.com/x/internal` 等价，且不会误伤 `github.com/x/internals`。
func importPathForbidden(pattern, importPath string) bool {
	pat, err := normalizeArchPattern(pattern)
	if err != nil {
		return false
	}
	imp := strings.TrimSpace(importPath)
	imp = strings.ReplaceAll(imp, "\\", "/")
	if imp == "" || strings.HasPrefix(imp, "/") {
		return false
	}
	if strings.ContainsAny(pat, "*?") {
		return matchNormalizedGlob(pat, imp)
	}
	pat = strings.TrimSuffix(pat, "/")
	return imp == pat || strings.HasPrefix(imp, pat+"/")
}

// readGoImports 读取 Go 文件的全部 import 路径（去掉引号）。
func readGoImports(path string) ([]string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return extractGoImports(path, src), nil
}

// extractGoImports 用 go/parser（ImportsOnly）解析 import 并去掉引号；语法损坏时退化为
// 轻量逐行扫描，尽量不因单文件语法问题漏掉违规 import。
func extractGoImports(filename string, src []byte) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ImportsOnly)
	if err == nil {
		out := make([]string, 0, len(f.Imports))
		for _, imp := range f.Imports {
			p, uerr := strconv.Unquote(imp.Path.Value)
			if uerr != nil {
				p = strings.Trim(imp.Path.Value, "\"`")
			}
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return scanGoImportsFallback(src)
}

// scanGoImportsFallback 在 parser 失败时识别单行 `import "x"`、`import alias "x"` 与
// `import (...)` 块中的引号路径（尽力而为，供 ARCH-001 兜底）。
func scanGoImportsFallback(src []byte) []string {
	var out []string
	inBlock := false
	for _, rawLine := range strings.Split(string(src), "\n") {
		line := rawLine
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if inBlock {
			if strings.HasPrefix(line, ")") {
				inBlock = false
				continue
			}
			if p, ok := importPathOnLine(line); ok {
				out = append(out, p)
			}
			continue
		}
		if !strings.HasPrefix(line, "import") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "import"))
		if strings.HasPrefix(rest, "(") {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "("))
			if idx := strings.Index(rest, ")"); idx >= 0 {
				for _, part := range strings.Split(rest[:idx], ";") {
					if p, ok := importPathOnLine(part); ok {
						out = append(out, p)
					}
				}
				continue
			}
			inBlock = true
			if p, ok := importPathOnLine(rest); ok {
				out = append(out, p)
			}
			continue
		}
		if p, ok := importPathOnLine(rest); ok {
			out = append(out, p)
		}
	}
	return out
}

// importPathOnLine 从一行 import 声明中取第一个带引号的路径。
func importPathOnLine(line string) (string, bool) {
	for _, q := range []byte{'"', '`'} {
		start := strings.IndexByte(line, q)
		if start < 0 {
			continue
		}
		end := strings.IndexByte(line[start+1:], q)
		if end < 0 {
			continue
		}
		literal := line[start : start+1+end+1]
		if p, err := strconv.Unquote(literal); err == nil && p != "" {
			return p, true
		}
	}
	return "", false
}

// CheckArchitectureLayers 执行 ARCH-002 的文件归属检查：同一文件命中多个 layer 报重叠；
// sourceRoots 命中的文件不属于任何 layer 报未归属。sourceRoots 中不存在的目录不报错
// （只看实际存在的文件）。
func CheckArchitectureLayers(workspaceRoot string, spec *ArchitectureSpec) []Violation {
	if spec == nil {
		return nil
	}
	files, err := scanArchitectureFiles(workspaceRoot)
	if err != nil {
		return []Violation{arch000("", "扫描项目文件失败: "+err.Error()+"；修复：检查项目根目录权限后重跑 truss project check")}
	}
	return checkArchitectureLayersInFiles(files, spec)
}

func checkArchitectureLayersInFiles(files []architectureScanFile, spec *ArchitectureSpec) []Violation {
	if spec == nil {
		return nil
	}
	var vs []Violation
	for _, f := range files {
		ids := spec.LayerIDsForPath(f.rel)
		if len(ids) > 1 {
			vs = append(vs, errV("ARCH-002", f.rel,
				fmt.Sprintf("文件同时命中多个 layer（%s）：同一文件只能归属一个 layer；修复：调整 truss.project/architecture.json 的 layers[].paths，"+
					"使该文件只匹配一个 layer 后重跑 truss project check", strings.Join(ids, "、"))))
			continue
		}
		if len(ids) == 0 && spec.MatchesSourceRoot(f.rel) {
			vs = append(vs, errV("ARCH-002", f.rel,
				"文件命中 sourceRoots 但未归属任何 layer；修复：在 truss.project/architecture.json 的 layers[].paths 中为该文件指定一个 layer"+
					"（或从 sourceRoots 移除对应模式），然后重跑 truss project check"))
		}
	}
	return vs
}
