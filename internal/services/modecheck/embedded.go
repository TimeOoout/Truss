// 本文件（embedded.go）：embedded 模式的静态边界检查（EMBED-001 / EMBED-002）。
//
// EMBED-001：宿主 Go 代码不得 import Truss internal/（0116 §五）；宿主只能通过公开
// CLI/HTTP/MCP/SDK 使用 Truss。静态检查只覆盖 Go import，不尝试证明"未复制内部实现"。
// 测试文件（_test.go）也属于宿主 Go 代码，同样纳入扫描（防止测试绑定 Truss 内部实现）。
//
// EMBED-002：truss.project/embed.json v1 严格校验。v1 字段：
//
//	schemaVersion  "twc/v1"（必填）
//	trussVersion   非空版本 pin（必填）
//	runtimeVariant "" | "cli-only" | "full"（可省略/空，默认 cli-only；full 显式开启）
//	dataDir        非空字符串（必填；内嵌运行时数据目录归属）
//	port           0..65535 整数（必填；0=自动分配）
//	lifecycle      可选对象或字符串（启停生命周期配置）
//
// 顶层严格 JSON：拒绝未知字段、显式 null、错误类型与结尾多余内容。
//
// EMBED-003（embed smoke / 生命周期 smoke）依赖 0100 的嵌入运行时与便携导出能力，0100 落地前
// 不启用；本文件不伪造运行期验收。embedded 不启用 framework 的插件 schema、注释、文件大小规则。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// embedConfig 是 truss.project/embed.json v1 的严格解析目标。
// 字符串/端口指针用于区分"省略"与"显式值"；显式 null 由 isJSONNull 单独拒绝。
type embedConfig struct {
	SchemaVersion  *string         `json:"schemaVersion"`
	TrussVersion   *string         `json:"trussVersion"`
	RuntimeVariant *string         `json:"runtimeVariant"`
	DataDir        *string         `json:"dataDir"`
	Port           *int            `json:"port"`
	Lifecycle      json.RawMessage `json:"lifecycle"`
}

// embedCreateFix 是 embed.json 缺失/无法解析时的修复建议。
const embedCreateFix = `创建/修正 truss.project/embed.json（v1）：{"schemaVersion":"twc/v1","trussVersion":"<版本 pin>","runtimeVariant":"cli-only","dataDir":"<dataDir>","port":0}；lifecycle 可选；详见 docs/development-modes.md`

// embedViolation 构造 EMBED-002 诊断。
func embedViolation(message, fix string) Violation {
	return Violation{
		RuleID:   RuleEmbedConfig,
		Severity: SeverityError,
		Path:     embedFileRel,
		Message:  message,
		Fix:      fix,
	}
}

// checkEmbedded 执行 embedded 模式检查：EMBED-001 + EMBED-002。
// 先校验配置（便宜且与 Go 扫描独立），即使 Go 解析失败也把配置问题一并报出。
func checkEmbedded(ctx context.Context, root string) ([]Violation, scanStats, error) {
	stats := scanStats{}
	var findings []Violation
	findings = append(findings, validateEmbedConfig(root)...)

	scan, err := scanGoImports(ctx, root, scanOptions{IncludeTests: true})
	if err != nil {
		return findings, stats, err
	}
	stats.goFiles = scan.FileCount
	stats.imports = scan.ImportCount

	for _, f := range scan.Files {
		seen := map[string]bool{}
		for _, imp := range f.Imports {
			p := cleanImportPath(imp.Path)
			if !isTrussInternalImport(p) || seen[p] {
				continue
			}
			seen[p] = true
			findings = append(findings, Violation{
				RuleID:   RuleEmbedInternalImport,
				Severity: SeverityError,
				Path:     f.RelPath,
				Message: fmt.Sprintf("%simport %q 命中 Truss internal 边界：embedded 宿主只能通过公开 CLI/HTTP/MCP/SDK 使用 Truss，不能 import Truss internal/ 或依赖其内部实现",
					linePrefix(imp.Line), p),
				Fix: "移除该 import，改用公开边界（CLI/HTTP/MCP/SDK，如 github.com/TimeOoout/truss/sdk）；" +
					"不要复制或绕过 Truss internal/ 内部实现；宿主与内嵌 Truss 版本的适配改动分开评审",
			})
		}
	}
	return findings, stats, nil
}

// validateEmbedConfig 校验 truss.project/embed.json v1，返回 EMBED-002 违规列表。
func validateEmbedConfig(root string) []Violation {
	abs := filepath.Join(root, filepath.FromSlash(embedFileRel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Violation{embedViolation(
				"embedded 模式缺少 truss.project/embed.json：需要记录 Truss 版本 pin、运行时变体、dataDir 归属、端口与生命周期配置",
				embedCreateFix)}
		}
		return []Violation{embedViolation(fmt.Sprintf("读取 truss.project/embed.json 失败: %v", err), embedCreateFix)}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []Violation{embedViolation("truss.project/embed.json 为空，无法解析", embedCreateFix)}
	}
	if trimmed[0] != '{' {
		return []Violation{embedViolation("embed.json 解析失败: 顶层必须是 JSON 对象（embedded v1 配置）", embedCreateFix)}
	}
	var cfg embedConfig
	if derr := strictDecodeJSON(raw, &cfg); derr != nil {
		return []Violation{embedViolation(
			fmt.Sprintf("embed.json 解析失败（严格 JSON：拒绝未知字段、错误类型与结尾多余内容）: %v", derr), embedCreateFix)}
	}
	var fields map[string]json.RawMessage
	if uerr := json.Unmarshal(raw, &fields); uerr != nil {
		return []Violation{embedViolation(fmt.Sprintf("embed.json 解析失败: %v", uerr), embedCreateFix)}
	}

	var vs []Violation
	add := func(message, fix string) {
		vs = append(vs, embedViolation(message, fix))
	}

	// schemaVersion
	if isJSONNull(fields, "schemaVersion") {
		add(`schemaVersion 不能为 null：必须为 "twc/v1"`, `将 schemaVersion 改为 "twc/v1"`)
	} else if cfg.SchemaVersion == nil || *cfg.SchemaVersion == "" {
		add(`缺少 schemaVersion：embed.json v1 必须声明 schemaVersion`, `补充 "schemaVersion": "twc/v1"`)
	} else if *cfg.SchemaVersion != projectSchemaVersion {
		add(fmt.Sprintf("schemaVersion 必须是 %q，实际 %q", projectSchemaVersion, *cfg.SchemaVersion), `将 schemaVersion 改为 "twc/v1"`)
	}

	// trussVersion
	if isJSONNull(fields, "trussVersion") {
		add("trussVersion 不能为 null", "写入内嵌 Truss 的固定版本 pin（非空字符串）")
	} else if cfg.TrussVersion == nil || strings.TrimSpace(*cfg.TrussVersion) == "" {
		add("trussVersion 必填且不能为空：必须固定内嵌 Truss 的版本 pin", `写入内嵌 Truss 的固定版本 pin（例如 "v2.7.12-alpha" 或对应的发行标识）`)
	}

	// runtimeVariant：省略/空 = 默认 cli-only；full 需显式开启。
	if isJSONNull(fields, "runtimeVariant") {
		add(`runtimeVariant 不能为 null：可省略/空（默认 cli-only），或写 "cli-only" / "full"`, `省略 runtimeVariant，或设为 "cli-only"（默认）或 "full"（显式开启）`)
	} else if cfg.RuntimeVariant != nil &&
		*cfg.RuntimeVariant != "" && *cfg.RuntimeVariant != "cli-only" && *cfg.RuntimeVariant != "full" {
		add(fmt.Sprintf("runtimeVariant=%q 非法：只能是 \"\"（默认 cli-only）、\"cli-only\" 或 \"full\"（v1 不默认带工作台）", *cfg.RuntimeVariant),
			`将 runtimeVariant 改为 "cli-only"（默认，不带工作台）或 "full"（显式开启），或省略该字段`)
	}

	// dataDir
	if isJSONNull(fields, "dataDir") {
		add("dataDir 不能为 null", "写入宿主内嵌运行时专用的数据目录路径（非空字符串）")
	} else if cfg.DataDir == nil || strings.TrimSpace(*cfg.DataDir) == "" {
		add("dataDir 必填且不能为空：需要明确内嵌运行时的数据目录归属", `写入宿主内嵌运行时专用的数据目录路径（非空字符串，例如 ".truss-embed-data"）`)
	}

	// port：必须写明端口分配；0=自动。
	if isJSONNull(fields, "port") {
		add("port 不能为 null：必须是 0..65535 的整数（0=自动分配）", "将 port 改为 0（自动分配）或 1..65535 的固定端口")
	} else if cfg.Port == nil {
		add("缺少 port：必须写明端口分配（0 表示自动分配）", `补充 "port": 0（自动分配）或 1..65535 的固定端口`)
	} else if *cfg.Port < 0 || *cfg.Port > 65535 {
		add(fmt.Sprintf("port=%d 非法：必须是 0..65535 的整数（0 表示自动分配）", *cfg.Port), "将 port 改为 0（自动分配）或 1..65535 的固定端口")
	}

	// lifecycle：可选；填写时必须是 JSON 对象或字符串。
	if isJSONNull(fields, "lifecycle") {
		add("lifecycle 不能为 null：lifecycle 可选，若填写必须是 JSON 对象或字符串", "省略 lifecycle，或写成 JSON 对象/字符串描述启停方式")
	} else if len(cfg.Lifecycle) > 0 {
		t := strings.TrimSpace(string(cfg.Lifecycle))
		if t != "" && t[0] != '{' && t[0] != '"' {
			add(fmt.Sprintf("lifecycle 必须是 JSON 对象或字符串（可选），实际 %s", previewJSON(t)), "省略 lifecycle，或写成 JSON 对象/字符串描述启停方式")
		}
	}

	return vs
}
