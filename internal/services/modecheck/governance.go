// 本文件（governance.go）：governance 模式的自定义规则检查（GOV-001 / GOV-002）。
//
// 语义（0116 §五、§六与 v2-27 任务）：
//   - 没有 truss.project/architecture.json：无自定义规则、未启用 forbidTrussRuntime，直接通过。
//   - GOV-001：architecture.json#importRules 命中非 internal 规则。internal 规则的 import 命中
//     由 arch-check（ARCH-001）/ embedded（EMBED-001）负责，mode-boundary 在 governance 不重复报告；
//     与 ARCH-001 一致，跳过 `_test.go`（测试可在同模块内使用被禁依赖做 e2e）。
//   - GOV-002：architecture.json#governance.forbidTrussRuntime=true 时，生产 Go 文件不得 import
//     Truss 公开运行时/SDK（github.com/TimeOoout/truss 的非 internal 路径）。internal 命中同样
//     交给 EMBED/ARCH；测试文件、testdata 与生成/缓存目录不算生产代码。
//   - governance 不启用 framework 的插件 schema、注释、文件大小、guards 规则；guards 由
//     decision-gate/review-gate 负责（opt-in）。
//
// architecture.json 在本包内宽松解析（只取 importRules 与 governance 字段；未知字段与严格 schema
// 校验由 arch-check/ARCH-000 负责）。若文件存在但无法解析为所需结构，按 ARCH-000 报错而不是静默
// 放行，避免 governance 配置被悄悄绕过。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// architectureConfig 是 modecheck 宽松解析 architecture.json 时关心的字段子集。
type architectureConfig struct {
	ImportRules []architectureImportRule `json:"importRules"`
	Governance  *architectureGovernance  `json:"governance"`
}

// architectureImportRule 与 0116 §4.1 的 importRules 条目兼容。
type architectureImportRule struct {
	From    []string `json:"from"`
	Forbid  []string `json:"forbid"`
	Message string   `json:"message"`
}

// architectureGovernance 与 0116 §4.1 的可选 governance 对象兼容。
type architectureGovernance struct {
	ForbidTrussRuntime bool `json:"forbidTrussRuntime"`
}

// forbidTrussRuntime 报告 architecture.json#governance.forbidTrussRuntime 是否开启。
func (a *architectureConfig) forbidTrussRuntime() bool {
	return a != nil && a.Governance != nil && a.Governance.ForbidTrussRuntime
}

// archParseViolation 构造 architecture.json 宽松解析失败的 ARCH-000 兜底诊断。
func archParseViolation(detail string) Violation {
	return Violation{
		RuleID:   RuleArchitectureParse,
		Severity: SeverityError,
		Path:     architectureFileRel,
		Message:  "architecture.json " + detail,
		Fix: "修复 truss.project/architecture.json 的 JSON 语法/字段类型（schema 见 0116 §4.1 与 docs/twc-schemas.md），" +
			"运行 truss project check . 或 truss run -workflow default . 查看 ARCH-000 详细诊断",
	}
}

// loadArchitecture 宽松读取 architecture.json：不存在返回 exists=false；存在但无法解析返回 ARCH-000。
func loadArchitecture(root string) (arch *architectureConfig, exists bool, findings []Violation, loadErr error) {
	abs := filepath.Join(root, filepath.FromSlash(architectureFileRel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil, nil
		}
		return nil, false, nil, fmt.Errorf("读取 %s 失败: %w", architectureFileRel, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, true, []Violation{archParseViolation("为空，无法解析")}, nil
	}
	if trimmed[0] != '{' {
		return nil, true, []Violation{archParseViolation("解析失败: 顶层必须是 JSON 对象")}, nil
	}
	var cfg architectureConfig
	// 不启用 DisallowUnknownFields：architecture 的严格 schema 由 arch-check 负责，这里只需读出
	// importRules 与 governance.forbidTrussRuntime；其他字段（layers/guards 等）忽略。
	dec := json.NewDecoder(bytes.NewReader(raw))
	if derr := dec.Decode(&cfg); derr != nil {
		return nil, true, []Violation{archParseViolation("解析失败: " + derr.Error())}, nil
	}
	var extra any
	if derr := dec.Decode(&extra); derr != io.EOF {
		msg := "JSON 结尾有多余内容"
		if derr != nil {
			msg += ": " + derr.Error()
		}
		return nil, true, []Violation{archParseViolation("解析失败: " + msg)}, nil
	}
	return &cfg, true, nil, nil
}

// checkGovernance 执行 governance 模式检查，返回违规、扫描统计、实际执行的规则 ID、无配置说明与运行错误。
func checkGovernance(ctx context.Context, root string) (findings []Violation, stats scanStats, rules []string, reason string, err error) {
	arch, exists, parseFindings, loadErr := loadArchitecture(root)
	if loadErr != nil {
		return nil, stats, nil, "", loadErr
	}
	if len(parseFindings) > 0 {
		return parseFindings, stats, nil, "", nil
	}
	if !exists {
		return nil, stats, nil, "governance 模式未配置 truss.project/architecture.json：没有自定义 importRules，未启用 forbidTrussRuntime；按无配置通过", nil
	}

	stats.importRules = len(arch.ImportRules)
	forbidRuntime := arch.forbidTrussRuntime()
	stats.forbidTrussRuntime = forbidRuntime
	if len(arch.ImportRules) == 0 && !forbidRuntime {
		return nil, stats, nil, "governance 的 architecture.json 未配置 importRules，也未开启 governance.forbidTrussRuntime；没有需要执行的 governance 规则", nil
	}
	if len(arch.ImportRules) > 0 {
		rules = append(rules, RuleGovArchImport)
	}
	if forbidRuntime {
		rules = append(rules, RuleGovTrussRuntime)
	}

	// GOV-001 与 ARCH-001 一致跳过 _test.go；GOV-002 只扫描生产 Go 文件（同样跳过 _test.go）。
	scan, scanErr := scanGoImports(ctx, root, scanOptions{IncludeTests: false})
	if scanErr != nil {
		return nil, stats, rules, "", scanErr
	}
	stats.goFiles = scan.FileCount
	stats.imports = scan.ImportCount

	if len(arch.ImportRules) > 0 {
		findings = append(findings, checkGovernanceImportRules(scan, arch)...)
	}
	if forbidRuntime {
		findings = append(findings, checkGovernanceForbiddenRuntime(scan)...)
	}
	return findings, stats, rules, "", nil
}

// checkGovernanceImportRules 执行 GOV-001：按 importRules 的 from/forbid 检查 Go 文件 import。
// internal 命名空间的命中由 EMBED/ARCH 负责，不在这里报 GOV-001。
func checkGovernanceImportRules(scan scanResult, arch *architectureConfig) []Violation {
	var vs []Violation
	for _, f := range scan.Files {
		for ruleIdx, rule := range arch.ImportRules {
			// 与 ARCH-001 一致：from 为空/无命中不适用该规则（严格 schema 由 arch-check 报 ARCH-000）。
			if !matchAnyGlob(rule.From, f.RelPath) {
				continue
			}
			type importHit struct {
				importPath string
				line       int
				forbids    []string
			}
			var hits []*importHit
			byImport := map[string]*importHit{}
			for _, imp := range f.Imports {
				p := cleanImportPath(imp.Path)
				if p == "" || isTrussInternalImport(p) {
					continue // internal 由 arch-check/ARCH-001 与 embedded/EMBED-001 负责
				}
				for _, forbid := range rule.Forbid {
					if !importPathForbidden(forbid, p) {
						continue
					}
					h := byImport[p]
					if h == nil {
						h = &importHit{importPath: p, line: imp.Line}
						byImport[p] = h
						hits = append(hits, h)
					}
					h.forbids = append(h.forbids, displayPattern(forbid))
				}
			}
			for _, h := range hits {
				msg := fmt.Sprintf("%simport %q 命中 governance architecture.json#importRules[%d] 的禁止项 %q",
					linePrefix(h.line), h.importPath, ruleIdx, strings.Join(uniqueStrings(h.forbids), "、"))
				if from := strings.Join(displayPatterns(rule.From), "、"); from != "" {
					msg += "（from: " + from + "）"
				}
				if rm := strings.TrimSpace(rule.Message); rm != "" {
					msg += "；规则说明: " + rm
				}
				vs = append(vs, Violation{
					RuleID:   RuleGovArchImport,
					Severity: SeverityError,
					Path:     f.RelPath,
					Message:  msg,
					Fix: "移除该 import 或改用 architecture.json 允许的依赖；如规则需要调整，由维护者修改 truss.project/architecture.json" +
						"（改动会触发决策记录与 CR 门禁）后重跑 truss run -workflow default .",
				})
			}
		}
	}
	return vs
}

// checkGovernanceForbiddenRuntime 执行 GOV-002：forbidTrussRuntime 开启时生产代码不得 import Truss
// 公开运行时/SDK。internal 命名空间命中交给 EMBED/ARCH（不在 GOV-002 重复报告）。
func checkGovernanceForbiddenRuntime(scan scanResult) []Violation {
	var vs []Violation
	for _, f := range scan.Files {
		seen := map[string]bool{}
		for _, imp := range f.Imports {
			p := cleanImportPath(imp.Path)
			if !isTrussModuleImport(p) || isTrussInternalImport(p) || seen[p] {
				continue
			}
			seen[p] = true
			vs = append(vs, Violation{
				RuleID:   RuleGovTrussRuntime,
				Severity: SeverityError,
				Path:     f.RelPath,
				Message: fmt.Sprintf("%simport %q 在 governance 模式引入 Truss 运行时/SDK（architecture.json#governance.forbidTrussRuntime=true）",
					linePrefix(imp.Line), p),
				Fix: "从生产代码移除该 import；governance 下 Truss 只用于开发/CI 治理。" +
					"若该能力必须进入生产运行时，请按 0116 把 developmentMode 迁到 framework 或 embedded（写 accepted devnote 并完成独立 CR），" +
					"或由维护者调整 architecture.json#governance.forbidTrussRuntime（同步决策/CR 记录）后重跑 truss run -workflow default .",
			})
		}
	}
	return vs
}
