// 本文件（config.go）：modecheck 的配置读取公共部分（project.json 有效模式、严格 JSON 解码）。
//
// project.json 采用宽松解析：只读取 developmentMode，忽略其他字段与未知字段（其他切片会继续扩展
// project.json；严格 schema 校验由 project-check 负责）。architecture.json / embed.json 的解析
// 分别在 governance.go / embedded.go，遵循各自严格程度。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// allowedModes 列出 developmentMode 的合法标准值（小写）。
var allowedModes = []string{ModeFramework, ModeEmbedded, ModeGovernance}

// modeFix 是 MODE-001 的统一修复建议。
const modeFix = `将 truss.project/project.json#developmentMode 改为 "framework" / "embedded" / "governance" 之一（或删除该字段，缺省为 governance）；可用 truss project mode <mode> 机械更新，并按 0116 补 accepted devnote 与独立 CR 记录`

// normalizeMode 按 0116 §1.1 对 developmentMode 做大小写与首尾空白规范化；空字符串返回空（由调用方按缺省处理）。
func normalizeMode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// isAllowedMode 报告规范化后的模式是否合法。
func isAllowedMode(mode string) bool {
	for _, m := range allowedModes {
		if mode == m {
			return true
		}
	}
	return false
}

// readDevelopmentMode 读取项目的有效 developmentMode。
//   - project.json 缺失：按旧项目/缺省兼容为 governance（项目完整性由 project-check 报告）。
//   - developmentMode 缺失/空字符串/null：有效模式为 governance（0116 §1.1）。
//   - 非法值：返回 MODE-001 违规（不静默回退，避免拼写错误绕过 embedded 检查）。
//   - JSON 语法/类型错误：返回 P-000 违规。
//
// 返回值 mode 在非法值时是规范化后的原值，用于报告展示；modeErr 仅表示文件读取失败等运行错误。
func readDevelopmentMode(root string) (mode string, findings []Violation, modeErr error) {
	path := filepath.Join(root, filepath.FromSlash(projectFileRel))
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultMode, nil, nil
		}
		return "", nil, fmt.Errorf("读取 %s 失败: %w", projectFileRel, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", []Violation{projectParseViolation("文件为空")}, nil
	}
	if trimmed[0] != '{' {
		return "", []Violation{projectParseViolation("顶层必须是 JSON 对象")}, nil
	}
	// 宽松解析：未知字段（其他切片新增的字段）与类型无关的字段一律忽略。
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if derr := dec.Decode(&fields); derr != nil {
		return "", []Violation{projectParseViolation("解析失败: " + derr.Error())}, nil
	}
	var extra any
	if derr := dec.Decode(&extra); derr != io.EOF {
		msg := "JSON 结尾有多余内容"
		if derr != nil {
			msg += ": " + derr.Error()
		}
		return "", []Violation{projectParseViolation(msg)}, nil
	}
	rawMode, ok := fields["developmentMode"]
	if !ok {
		return DefaultMode, nil, nil
	}
	modeText := bytes.TrimSpace(rawMode)
	if len(modeText) == 0 || bytes.Equal(modeText, []byte("null")) {
		return DefaultMode, nil, nil
	}
	var value string
	if uerr := json.Unmarshal(modeText, &value); uerr != nil {
		return "", []Violation{{
			RuleID:   RuleModeInvalid,
			Severity: SeverityError,
			Path:     projectFileRel + "#developmentMode",
			Message:  fmt.Sprintf("developmentMode 必须是字符串（framework / embedded / governance），实际 %s", previewJSON(string(modeText))),
			Fix:      modeFix,
		}}, nil
	}
	normalized := normalizeMode(value)
	if normalized == "" {
		return DefaultMode, nil, nil
	}
	if !isAllowedMode(normalized) {
		return normalized, []Violation{{
			RuleID:   RuleModeInvalid,
			Severity: SeverityError,
			Path:     projectFileRel + "#developmentMode",
			Message:  fmt.Sprintf("developmentMode=%q 非法：只能是 framework / embedded / governance（缺省/空字符串按 governance）", value),
			Fix:      modeFix,
		}}, nil
	}
	return normalized, nil, nil
}

// projectParseViolation 构造 project.json 解析失败的 P-000 诊断。
func projectParseViolation(detail string) Violation {
	return Violation{
		RuleID:   RuleProjectParse,
		Severity: SeverityError,
		Path:     projectFileRel,
		Message:  "project.json " + detail,
		Fix:      "修复 truss.project/project.json 的 JSON 语法后重跑；可运行 truss project check . 查看完整诊断",
	}
}

// strictDecodeJSON 严格解码 JSON：拒绝未知字段、顶层 null（调用方通常已先检查对象开头）、结尾多余内容。
// 用于 truss.project/embed.json v1；错误直接返回给调用方包装成 EMBED-002。
func strictDecodeJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("JSON 结尾有多余内容")
		}
		return fmt.Errorf("JSON 结尾有多余内容: %v", err)
	}
	return nil
}

// isJSONNull 报告已解码对象中的字段是否存在且显式为 JSON null。
// encoding/json 把 null 解到字符串/指针时不会报错，这里用于严格拒绝显式 null。
func isJSONNull(fields map[string]json.RawMessage, name string) bool {
	raw, ok := fields[name]
	if !ok {
		return false
	}
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// previewJSON 把配置片段压成单行并截断到约 80 个字符，便于在错误信息中展示实际值。
func previewJSON(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const maxRunes = 80
	r := []rune(s)
	if len(r) > maxRunes {
		return string(r[:maxRunes]) + "..."
	}
	return s
}

// linePrefix 返回 "第 N 行 "（行号未知时为空），用于在违规说明中给出 import 位置。
func linePrefix(line int) string {
	if line > 0 {
		return fmt.Sprintf("第 %d 行 ", line)
	}
	return ""
}
