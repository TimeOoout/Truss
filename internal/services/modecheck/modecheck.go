// 本文件（modecheck.go）：mode-boundary builtin 的入口、报告结构与模式分派。
//
// 0116 §五、§六、§七（v2-27）中可离线验证的边界：
//   - embedded：EMBED-001（宿主 Go 代码不得 import Truss internal/）、EMBED-002
//     （truss.project/embed.json v1 严格校验）。不启用 framework 的插件 schema、注释、文件大小规则。
//   - governance：GOV-001（architecture.json importRules 命中非 internal 规则）、GOV-002
//     （governance.forbidTrussRuntime=true 时生产 Go 代码不得 import Truss 公开运行时/SDK）。
//     没有 architecture.json 时无配置、直接通过。
//   - framework：本 builtin 跳过且不报错；arch-check、plugin-check、decision-gate、review-gate 负责。
//
// EMBED-003（embed smoke/生命周期 smoke）依赖 0100 的嵌入运行时与便携导出能力，0100 落地前
// 不启用；本包不伪造运行期验收，只做静态边界与配置检查。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

const (
	// BuiltinName 是宿主内置任务名（由 devbuiltins 接线）。
	BuiltinName = "mode-boundary"

	// ModeFramework / ModeEmbedded / ModeGovernance 是 developmentMode 的三个合法值。
	ModeFramework  = "framework"
	ModeEmbedded   = "embedded"
	ModeGovernance = "governance"
	// DefaultMode 是 developmentMode 缺省/空字符串时的有效模式（0116 §1.1）。
	DefaultMode = ModeGovernance

	// RuleModeInvalid 是 developmentMode 非法（MODE-001；与 project check 同规则）。
	RuleModeInvalid = "MODE-001"
	// RuleEmbedInternalImport 是宿主 import Truss internal/（EMBED-001）。
	RuleEmbedInternalImport = "EMBED-001"
	// RuleEmbedConfig 是 truss.project/embed.json 缺失或非法（EMBED-002）。
	RuleEmbedConfig = "EMBED-002"
	// RuleGovArchImport 是命中 governance 自定义 importRules 的非 internal 规则（GOV-001）。
	RuleGovArchImport = "GOV-001"
	// RuleGovTrussRuntime 是 forbidTrussRuntime 开启时生产代码 import Truss 运行时/SDK（GOV-002）。
	RuleGovTrussRuntime = "GOV-002"
	// RuleProjectParse 复用 TWC L1 的 P-000（project.json 读取/JSON 解析失败）。
	RuleProjectParse = "P-000"
	// RuleArchitectureParse 复用 ARCH-000 作为 architecture.json 无法宽松解析时的兜底诊断；
	// 严格 schema/字段校验仍由 arch-check 与 project check 负责。
	RuleArchitectureParse = "ARCH-000"

	// SeverityError 是违规级别；mode-boundary 当前只产出 error。
	SeverityError = "error"

	// StatusOK / StatusSkipped / StatusFailed 是 Report.Status 的取值。
	StatusOK      = "ok"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"

	// TrussModulePath 是 Truss 的 Go 模块路径。
	TrussModulePath = "github.com/TimeOoout/truss"
	// TrussInternalPath 是 Truss 编译器私有命名空间前缀。
	TrussInternalPath = TrussModulePath + "/internal"

	// projectSchemaVersion 是 project/embed/architecture 配置共用的 twc/v1 schema 版本。
	projectSchemaVersion = "twc/v1"
	// projectDirName 是项目自描述目录名。
	projectDirName = "truss.project"
	// projectFileRel / architectureFileRel / embedFileRel 是相对项目根的配置路径（`/` 分隔）。
	projectFileRel      = projectDirName + "/project.json"
	architectureFileRel = projectDirName + "/architecture.json"
	embedFileRel        = projectDirName + "/embed.json"
)

// Violation 是一条模式边界违规；字段与 project.Violation 同形，并追加可操作修复建议 fix。
type Violation struct {
	RuleID   string `json:"ruleId"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Message  string `json:"message"`
	Fix      string `json:"fix,omitempty"`
}

// String 返回 0116 §4.10 风格的单行诊断：<severity> <ruleId> <path>: <message>；修复：<fix>。
func (v Violation) String() string {
	s := fmt.Sprintf("%s %s %s: %s", v.Severity, v.RuleID, v.Path, v.Message)
	if strings.TrimSpace(v.Fix) != "" {
		s += "；修复：" + v.Fix
	}
	return s
}

// Report 是 mode-boundary 的结构化结果；成功时作为 builtin 的 JSON 摘要输出。
type Report struct {
	OK                 bool        `json:"ok"`
	Builtin            string      `json:"builtin"`
	Mode               string      `json:"mode"`   // 有效 developmentMode：framework/embedded/governance
	Status             string      `json:"status"` // ok | skipped | failed
	Skipped            bool        `json:"skipped,omitempty"`
	Reason             string      `json:"reason,omitempty"`
	Rules              []string    `json:"rules,omitempty"` // 本次实际执行的规则 ID
	GoFiles            int         `json:"goFiles,omitempty"`
	Imports            int         `json:"imports,omitempty"`
	ImportRules        int         `json:"importRules,omitempty"`
	ForbidTrussRuntime bool        `json:"forbidTrussRuntime,omitempty"`
	Violations         []Violation `json:"violations,omitempty"`
	Error              string      `json:"error,omitempty"`
}

// ErrorText 把报告渲染为 builtin/CLI 可读的错误文本；每条违规含规则 ID、文件、说明与修复建议。
func (r Report) ErrorText() string {
	lines := make([]string, 0, len(r.Violations)+1)
	for _, v := range r.Violations {
		lines = append(lines, v.String())
	}
	if strings.TrimSpace(r.Error) != "" {
		lines = append(lines, "检查错误: "+r.Error)
	}
	if len(lines) == 0 {
		return "mode-boundary 检查失败（无详细信息）"
	}
	header := fmt.Sprintf("mode-boundary 检查失败（mode=%s", r.Mode)
	if len(r.Violations) > 0 {
		header += fmt.Sprintf("，%d 条违规", len(r.Violations))
	}
	header += "）:"
	return header + "\n" + strings.Join(lines, "\n")
}

// Builtins 返回本包拥有的宿主内置任务；lead 在 devbuiltins 中合并接线。
func Builtins() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{
		BuiltinName: func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return RunModeBoundaryContext(ctx, env.ProjectRoot)
		},
	}
}

// RunModeBoundary 对 projectRoot 执行 mode-boundary 检查（后台上下文）；供测试与其他 Go 调用方使用。
func RunModeBoundary(projectRoot string) (json.RawMessage, error) {
	return RunModeBoundaryContext(context.Background(), projectRoot)
}

// RunModeBoundaryContext 执行 mode-boundary 检查：成功返回 JSON 摘要；失败返回含规则 ID、
// 文件/说明与修复建议的错误。
func RunModeBoundaryContext(ctx context.Context, projectRoot string) (json.RawMessage, error) {
	rep := CheckContext(ctx, projectRoot)
	if !rep.OK {
		return nil, errors.New(rep.ErrorText())
	}
	out, err := json.Marshal(rep)
	if err != nil {
		return nil, fmt.Errorf("mode-boundary: 编码检查结果失败: %w", err)
	}
	return out, nil
}

// Check 对 projectRoot 执行模式边界检查并返回完整报告（不因违规返回 error；运转型错误写入 Error）。
func Check(projectRoot string) Report {
	return CheckContext(context.Background(), projectRoot)
}

// CheckContext 是 Check 的可取消版本；规则结果在 Violations 中，运行/扫描错误在 Error 中。
func CheckContext(ctx context.Context, projectRoot string) Report {
	rep := Report{Builtin: BuiltinName, Status: StatusFailed}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		rep.Error = "检查被取消: " + err.Error()
		return rep
	}
	root := strings.TrimSpace(projectRoot)
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		rep.Error = fmt.Sprintf("解析项目根 %q 失败: %v", projectRoot, err)
		return rep
	}
	if info, statErr := os.Stat(absRoot); statErr != nil {
		rep.Error = fmt.Sprintf("读取项目根 %s 失败: %v", absRoot, statErr)
		return rep
	} else if !info.IsDir() {
		rep.Error = fmt.Sprintf("项目根 %s 不是目录", absRoot)
		return rep
	}

	mode, modeFindings, modeErr := readDevelopmentMode(absRoot)
	rep.Mode = mode
	if modeErr != nil {
		rep.Error = modeErr.Error()
		return rep
	}
	if len(modeFindings) > 0 {
		rep.Violations = sortViolations(modeFindings)
		return rep
	}

	switch mode {
	case ModeFramework:
		// framework 的架构、插件/注释/schema 与决策/CR 门禁由其他 builtin 负责；本 builtin 不报错。
		rep.OK = true
		rep.Status = StatusSkipped
		rep.Skipped = true
		rep.Reason = "framework 模式跳过 mode-boundary：架构、插件/注释/schema 与决策/CR 门禁由 arch-check、plugin-check、decision-gate、review-gate 负责"
		return rep
	case ModeEmbedded:
		rep.Rules = []string{RuleEmbedInternalImport, RuleEmbedConfig}
		findings, stats, err := checkEmbedded(ctx, absRoot)
		return finishCheck(rep, findings, stats, err)
	case ModeGovernance:
		findings, stats, rules, reason, err := checkGovernance(ctx, absRoot)
		rep.Rules = rules
		rep.Reason = reason
		return finishCheck(rep, findings, stats, err)
	default:
		// readDevelopmentMode 已校验合法值；这里只做防御性兜底。
		rep.Violations = []Violation{{
			RuleID:   RuleModeInvalid,
			Severity: SeverityError,
			Path:     projectFileRel,
			Message:  fmt.Sprintf("developmentMode=%q 非法：只能是 framework / embedded / governance", mode),
			Fix:      modeFix,
		}}
		return rep
	}
}

// finishCheck 汇总检查结果、扫描统计与运行错误。
func finishCheck(rep Report, findings []Violation, stats scanStats, err error) Report {
	rep.Violations = sortViolations(findings)
	rep.GoFiles = stats.goFiles
	rep.Imports = stats.imports
	rep.ImportRules = stats.importRules
	rep.ForbidTrussRuntime = stats.forbidTrussRuntime
	if err != nil {
		rep.OK = false
		rep.Status = StatusFailed
		rep.Error = err.Error()
		return rep
	}
	if len(findings) > 0 {
		rep.OK = false
		rep.Status = StatusFailed
		return rep
	}
	rep.OK = true
	rep.Status = StatusOK
	return rep
}

// sortViolations 按规则 ID、文件、说明排序并去除完全重复项，保证输出稳定可复现。
func sortViolations(vs []Violation) []Violation {
	if len(vs) == 0 {
		return nil
	}
	out := append([]Violation(nil), vs...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RuleID != out[j].RuleID {
			return out[i].RuleID < out[j].RuleID
		}
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Message < out[j].Message
	})
	deduped := out[:0]
	for i, v := range out {
		if i > 0 && v.RuleID == out[i-1].RuleID && v.Path == out[i-1].Path && v.Message == out[i-1].Message {
			continue
		}
		deduped = append(deduped, v)
	}
	return deduped
}

// scanStats 是本次检查的扫描摘要（写入 Report）。
type scanStats struct {
	goFiles            int
	imports            int
	importRules        int
	forbidTrussRuntime bool
}
