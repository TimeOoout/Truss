// 本文件（architecture.go）：framework 门禁读取的 truss.project/architecture.json（默认值、glob 编译/匹配）。
//
// 字段与 .devnote/0116-development-modes.md §4.1 对齐；严格 schema/字段合法性由 arch-check 负责，
// 本包只读取门禁相关字段并应用默认值，未知字段忽略以保持向后兼容（不提供 enabled 之类的关闭开关）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMaxFiles        = 10
	defaultMaxChangedLines = 500
)

// defaultExcludePaths 是 guards.review.excludePaths 省略时的默认排除集（0116 §4.1）。
var defaultExcludePaths = []string{
	".codereview/**",
	".devnote/**",
	"docs/**",
	"ROADMAP.md",
	"README.md",
	"dist/**",
	".truss/**",
}

// architectureFile 是 truss.project/architecture.json 中门禁读取的字段（v1）。
type architectureFile struct {
	SchemaVersion  string              `json:"schemaVersion"`
	Mode           string              `json:"mode"`
	SensitivePaths []string            `json:"sensitivePaths"`
	DecisionPaths  []string            `json:"decisionPaths"`
	Guards         *architectureGuards `json:"guards,omitempty"`
}

type architectureGuards struct {
	Review   *architectureReviewGuard   `json:"review,omitempty"`
	Decision *architectureDecisionGuard `json:"decision,omitempty"`
}

type architectureReviewGuard struct {
	BaselineRef        string    `json:"baselineRef,omitempty"`
	MaxFiles           *int      `json:"maxFiles,omitempty"`
	MaxChangedLines    *int      `json:"maxChangedLines,omitempty"`
	ExcludePaths       *[]string `json:"excludePaths,omitempty"`
	RequireOnMilestone *bool     `json:"requireOnMilestone,omitempty"`
}

type architectureDecisionGuard struct {
	RequireOnMilestone *bool `json:"requireOnMilestone,omitempty"`
	RequireAccepted    *bool `json:"requireAccepted,omitempty"`
}

// compiledGlob 是规范化后的 glob 模式；匹配语义见 0116 §4.1：* 单段内任意字符，** 任意深度。
type compiledGlob struct {
	raw  string
	segs []string
}

// gateConfig 是应用默认值并编译 glob 后的门禁配置。
type gateConfig struct {
	sensitive                  []compiledGlob
	decision                   []compiledGlob
	exclude                    []compiledGlob
	maxFiles                   int
	maxChangedLines            int
	baselineRef                string
	reviewRequireOnMilestone   bool
	decisionRequireOnMilestone bool
}

// configError 构造 architecture.json 配置错误（REV-002，可操作）。
func configError(format string, args ...any) *gateError {
	return &gateError{
		RuleID:  ruleREV002,
		Path:    "truss.project/architecture.json",
		Message: fmt.Sprintf(format, args...),
		FixSteps: []string{
			"按 .devnote/0116-development-modes.md §4.1 创建或修复 truss.project/architecture.json（sensitivePaths、decisionPaths、guards.review、guards.decision）",
			"运行 truss project check . 确认 MODE-002/ARCH-000 通过",
			"重跑 truss run -workflow default .",
		},
	}
}

// loadGateConfig 读取并编译 truss.project/architecture.json；缺失或非法时返回 REV-002。
func loadGateConfig(root string) (*gateConfig, error) {
	path := filepath.Join(root, "truss.project", "architecture.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, configError("缺少 truss.project/architecture.json，framework 门禁无法读取 sensitivePaths/decisionPaths/guards")
		}
		return nil, configError("读取 truss.project/architecture.json 失败：%v", err)
	}
	var af architectureFile
	if err := json.Unmarshal(raw, &af); err != nil {
		return nil, configError("解析 truss.project/architecture.json 失败：%v", err)
	}
	cfg := &gateConfig{
		maxFiles:                   defaultMaxFiles,
		maxChangedLines:            defaultMaxChangedLines,
		reviewRequireOnMilestone:   true,
		decisionRequireOnMilestone: true,
	}
	var cerr error
	if cfg.sensitive, cerr = compileGlobs(af.SensitivePaths, "sensitivePaths"); cerr != nil {
		return nil, cerr
	}
	if cfg.decision, cerr = compileGlobs(af.DecisionPaths, "decisionPaths"); cerr != nil {
		return nil, cerr
	}
	excludes := defaultExcludePaths
	if af.Guards != nil && af.Guards.Review != nil {
		rg := af.Guards.Review
		cfg.baselineRef = strings.TrimSpace(rg.BaselineRef)
		if rg.MaxFiles != nil {
			if *rg.MaxFiles <= 0 {
				return nil, configError("guards.review.maxFiles=%d 非法：必须为正整数（或省略使用默认 %d）", *rg.MaxFiles, defaultMaxFiles)
			}
			cfg.maxFiles = *rg.MaxFiles
		}
		if rg.MaxChangedLines != nil {
			if *rg.MaxChangedLines <= 0 {
				return nil, configError("guards.review.maxChangedLines=%d 非法：必须为正整数（或省略使用默认 %d）", *rg.MaxChangedLines, defaultMaxChangedLines)
			}
			cfg.maxChangedLines = *rg.MaxChangedLines
		}
		if rg.ExcludePaths != nil {
			excludes = *rg.ExcludePaths
		}
		if rg.RequireOnMilestone != nil {
			cfg.reviewRequireOnMilestone = *rg.RequireOnMilestone
		}
	}
	if cfg.exclude, cerr = compileGlobs(excludes, "guards.review.excludePaths"); cerr != nil {
		return nil, cerr
	}
	if af.Guards != nil && af.Guards.Decision != nil {
		dg := af.Guards.Decision
		if dg.RequireAccepted != nil && !*dg.RequireAccepted {
			return nil, configError("guards.decision.requireAccepted 固定为 true，不能关闭")
		}
		if dg.RequireOnMilestone != nil {
			cfg.decisionRequireOnMilestone = *dg.RequireOnMilestone
		}
	}
	return cfg, nil
}

func compileGlobs(patterns []string, field string) ([]compiledGlob, error) {
	out := make([]compiledGlob, 0, len(patterns))
	for i, p := range patterns {
		g, err := compileGlob(p)
		if err != nil {
			return nil, configError("%s[%d]=%q 非法 glob：%v", field, i, p, err)
		}
		out = append(out, g)
	}
	return out, nil
}

// compileGlob 规范化并校验一个相对项目根的 glob 模式：
//   - Windows 反斜杠先归一化为 /；清理 ./ 前缀与 . 段；
//   - 必须是相对路径、不能为空、不能含 .. 段或空路径段（//、结尾 /）；
//   - * 匹配单段内任意字符，** 作为完整段匹配任意深度（可零段）。
func compileGlob(pattern string) (compiledGlob, error) {
	raw := strings.TrimSpace(pattern)
	if raw == "" {
		return compiledGlob{}, errors.New("glob 不能为空")
	}
	s := strings.ReplaceAll(raw, "\\", "/")
	if strings.ContainsRune(s, 0) {
		return compiledGlob{}, errors.New("glob 不能包含 NUL 字符")
	}
	if strings.HasPrefix(s, "/") {
		return compiledGlob{}, errors.New("glob 必须是相对项目根的路径，不能以 / 开头")
	}
	parts := strings.Split(s, "/")
	segs := make([]string, 0, len(parts))
	for _, p := range parts {
		switch p {
		case "":
			return compiledGlob{}, errors.New("glob 不能包含空路径段（// 或以 / 结尾）")
		case ".":
			continue
		case "..":
			return compiledGlob{}, errors.New("glob 不能包含 .. 路径段")
		default:
			segs = append(segs, p)
		}
	}
	if len(segs) == 0 {
		return compiledGlob{}, errors.New("glob 不能为空")
	}
	return compiledGlob{raw: raw, segs: segs}, nil
}

// matches 报告相对路径（/ 分隔）是否命中该 glob。
func (g compiledGlob) matches(relPath string) bool {
	rel := normalizeRepoPath(relPath)
	if rel == "" {
		return false
	}
	return matchGlobSegments(g.segs, strings.Split(rel, "/"))
}

// matchGlobSegments 以段为单位匹配 glob：** 可吃掉零个或多个路径段，其余段用 * 通配。
func matchGlobSegments(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(name); i++ {
			if matchGlobSegments(pattern[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	if !matchGlobSegment(pattern[0], name[0]) {
		return false
	}
	return matchGlobSegments(pattern[1:], name[1:])
}

// matchGlobSegment 在单个路径段内做 * 通配匹配（不跨 /）。
func matchGlobSegment(pattern, name string) bool {
	pi, ni := 0, 0
	star, mark := -1, 0
	for ni < len(name) {
		if pi < len(pattern) && pattern[pi] == name[ni] {
			pi++
			ni++
			continue
		}
		if pi < len(pattern) && pattern[pi] == '*' {
			star = pi
			mark = ni
			pi++
			continue
		}
		if star >= 0 {
			pi = star + 1
			mark++
			ni = mark
			continue
		}
		return false
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// matchesAny 返回第一个命中的 glob；路径为相对项目根的 / 分隔路径。
func matchesAny(globs []compiledGlob, relPath string) (compiledGlob, bool) {
	for _, g := range globs {
		if g.matches(relPath) {
			return g, true
		}
	}
	return compiledGlob{}, false
}
