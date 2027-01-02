// 本文件（manifest.go）：plugin.json 的 SCHEMA-001 检查（tool description、input/output schema
// 顶层结构、properties 字段 description/type 与 required 合法性）。
//
// 只做「清单与 schema 描述完整性」的轻量结构化检查：不解析完整 JSON Schema，不依赖构建产物。
// 规则语义见 0116 §4.6：tool 必须有非空 description；inputSchema/outputSchema 必须是
// {"type":"object"}；properties 里的字段必须有非空 description 与合法 type；required 必须引用
// 已声明的属性。项目级 config 覆盖值类型由 config.go 的 SCHEMA-002 负责。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// allowedFieldTypes 是字段 schema 允许的 type 取值（明确的 JSON Schema 子集）。
var allowedFieldTypes = map[string]bool{
	"string": true, "number": true, "integer": true, "boolean": true, "object": true, "array": true,
}

const (
	fixManifestParse = "修复 plugin.json 的 JSON 语法（顶层必须是对象；键名与逗号合法）；可用 `python -m json.tool plugin.json` 或 `jq . plugin.json` 校验"
	fixSchemaShape   = "把 schema 写成 JSON object，至少包含 {\"type\": \"object\"}；有参数时同时声明 properties 与 required，每个字段都写 type 与 description"
	fixFieldType     = "把字段 type 设为 string / number / integer / boolean / object / array 之一"
)

// manifestScanner 累积单个 plugin.json 的违规，并统一生成「文件#JSON 路径」形式的 Path。
type manifestScanner struct {
	file string
	out  []Violation
}

func (s *manifestScanner) add(rule string, sev Severity, jsonPath, message, fix string) {
	path := s.file
	if jsonPath != "" {
		path += "#" + jsonPath
	}
	s.out = append(s.out, Violation{RuleID: rule, Severity: sev, Path: path, Message: message, Fix: fix})
}

// scanManifestFile 读取并检查一个 plugin.json；读取失败也归入 SCHEMA-001，让错误可操作。
// 返回从清单声明的身份与 config（供 SCHEMA-002 使用）；无法解析时返回 nil。
func scanManifestFile(absRoot, absPath string, rep *Report) *declaredPlugin {
	rel := relPath(absRoot, absPath)
	raw, err := os.ReadFile(absPath)
	if err != nil {
		rep.Violations = append(rep.Violations, Violation{
			RuleID:   RuleSchema,
			Severity: SeverityError,
			Path:     rel,
			Message:  fmt.Sprintf("读取 plugin.json 失败: %v", err),
			Fix:      "确认 plugin.json 可读且不是目录；修复文件权限后重跑 plugin-check",
		})
		return nil
	}
	return scanManifestBytes(rel, raw, &rep.Violations)
}

// scanManifestBytes 检查一份 plugin.json 的内容（顶层对象 → tools[] → 两个 schema），
// 并提取清单声明的身份与 config（提取是 best-effort：声明本身不合法由 manifest M-* 负责）。
func scanManifestBytes(file string, raw []byte, out *[]Violation) *declaredPlugin {
	s := &manifestScanner{file: file}
	defer func() { *out = append(*out, s.out...) }()

	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) // 与 build 一致：容忍 UTF-8 BOM
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		s.add(RuleSchema, SeverityError, "", "plugin.json 为空，无法解析清单", fixManifestParse)
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil || top == nil {
		msg := "plugin.json 必须是合法的 JSON object"
		if err != nil {
			msg += "：" + err.Error()
		}
		s.add(RuleSchema, SeverityError, "", msg, fixManifestParse)
		return nil
	}
	decl := declaredFromTop(file, top)

	rawTools, ok := top["tools"]
	if !ok || isJSONNull(rawTools) {
		return decl // 没有 tools 的清单不在本规则范围（manifest 结构规则另有 M-* 负责）
	}
	var tools []json.RawMessage
	if err := json.Unmarshal(rawTools, &tools); err != nil {
		s.add(RuleSchema, SeverityError, "tools", "tools 必须是对象数组",
			"把 tools 写成数组，每个元素包含 name、description、inputSchema 与 outputSchema")
		return decl
	}
	for i, toolRaw := range tools {
		base := fmt.Sprintf("tools[%d]", i)
		var tool map[string]json.RawMessage
		if err := json.Unmarshal(toolRaw, &tool); err != nil || tool == nil {
			s.add(RuleSchema, SeverityError, base, "工具定义必须是 JSON object",
				"把 tools[i] 写成对象，至少包含 name、description、inputSchema 与 outputSchema")
			continue
		}
		label := base
		if name := rawString(tool["name"]); name != "" {
			label = fmt.Sprintf("%s (%q)", base, name)
		}
		if _, ok := rawNonEmptyString(tool["description"]); !ok {
			s.add(RuleSchema, SeverityError, base+".description",
				fmt.Sprintf("工具 %s 缺少非空 description", label),
				fmt.Sprintf("在 %s.description 写明该工具做什么、成功/失败返回、权限/能力要求与副作用；调用方靠它选择工具", base))
		}
		for _, field := range []string{"inputSchema", "outputSchema"} {
			schemaPath := base + "." + field
			schema, ok := parseSchemaObject(tool[field])
			if !ok {
				actual := "缺失"
				switch {
				case len(bytes.TrimSpace(tool[field])) == 0:
					actual = "缺失"
				case isJSONNull(tool[field]):
					actual = "为 null"
				default:
					actual = "不是 JSON object"
				}
				s.add(RuleSchema, SeverityError, schemaPath,
					fmt.Sprintf("工具 %s 的 %s %s", label, field, actual), fixSchemaShape)
				continue
			}
			if typeRaw, has := schema["type"]; !has || rawString(typeRaw) != "object" {
				actual := "缺失"
				if has {
					if t := rawString(typeRaw); t != "" {
						actual = fmt.Sprintf("是 %q", t)
					} else {
						actual = "不是字符串"
					}
				}
				s.add(RuleSchema, SeverityError, schemaPath+".type",
					fmt.Sprintf("工具 %s 的 %s.type 必须是 \"object\"，实际%s", label, field, actual),
					fmt.Sprintf("把 %s.type 设为 \"object\"", schemaPath))
			}
			checkSchemaFields(s, schema, schemaPath)
		}
	}
	return decl
}

// checkSchemaFields 检查一个 schema object 的 properties/required，并递归检查嵌套的 properties。
// 字段 type 校验只覆盖 properties 声明；items/additionalProperties 不递归。
func checkSchemaFields(s *manifestScanner, schema map[string]json.RawMessage, path string) {
	propsPath := path + ".properties"
	propsRaw, hasProps := schema["properties"]
	var props map[string]json.RawMessage
	propsValid := false
	if hasProps && !isJSONNull(propsRaw) {
		if err := json.Unmarshal(propsRaw, &props); err != nil || props == nil {
			s.add(RuleSchema, SeverityError, propsPath,
				"properties 必须是 JSON object（字段名 → 字段 schema）",
				"把 properties 写成对象：{\"字段名\": {\"type\": \"string\", \"description\": \"...\"}}")
		} else {
			propsValid = true
		}
	} else if hasProps && isJSONNull(propsRaw) {
		s.add(RuleSchema, SeverityError, propsPath,
			"properties 不能是 null；没有字段时省略 properties 或写成 {}",
			"把 properties 写成对象：{\"字段名\": {\"type\": \"string\", \"description\": \"...\"}}")
	}

	if propsValid {
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fieldPath := propsPath + "." + name
			var field map[string]json.RawMessage
			if err := json.Unmarshal(props[name], &field); err != nil || field == nil {
				s.add(RuleSchema, SeverityError, fieldPath,
					fmt.Sprintf("字段 %q 的 schema 必须是 JSON object", name),
					fmt.Sprintf("把 %s 写成 {\"type\": \"string\", \"description\": \"...\"}", fieldPath))
				continue
			}
			if _, ok := rawNonEmptyString(field["description"]); !ok {
				s.add(RuleSchema, SeverityError, fieldPath+".description",
					fmt.Sprintf("字段 %q 缺少非空 description", name),
					fmt.Sprintf("在 %s.description 填写字段语义、输入约束与示例；调用方靠它理解参数", fieldPath))
			}
			typePath := fieldPath + ".type"
			typeRaw, hasType := field["type"]
			switch {
			case !hasType || isJSONNull(typeRaw):
				s.add(RuleSchema, SeverityError, typePath,
					fmt.Sprintf("字段 %q 缺少 type", name), fixFieldType)
			default:
				if t := rawString(typeRaw); !allowedFieldTypes[t] {
					actual := "不是字符串"
					if t != "" {
						actual = fmt.Sprintf("%q", t)
					}
					s.add(RuleSchema, SeverityError, typePath,
						fmt.Sprintf("字段 %q 的 type 非法（%s）", name, actual), fixFieldType)
				}
			}
			// 嵌套对象 schema 的 properties/required 递归检查；items 不递归。
			checkSchemaFields(s, field, fieldPath)
		}
	}

	reqRaw, hasReq := schema["required"]
	if !hasReq || isJSONNull(reqRaw) {
		return
	}
	var required []string
	if err := json.Unmarshal(reqRaw, &required); err != nil {
		s.add(RuleSchema, SeverityError, path+".required",
			"required 必须是字符串数组（例如 [\"message\"]）",
			"把 required 写成 JSON 字符串数组，且每个名字都在同一层 properties 中声明")
		return
	}
	for _, name := range required {
		if _, ok := props[name]; ok {
			continue
		}
		if hasProps && !propsValid {
			continue // properties 本身非法已经报错，避免级联噪声
		}
		s.add(RuleSchema, SeverityError, path+".required",
			fmt.Sprintf("required 引用了不存在的属性 %q", name),
			fmt.Sprintf("在 %s.properties 中声明 %q，或从 required 中移除它", path, name))
	}
}

// parseSchemaObject 把 schema 原始 JSON 解析为对象；缺失/null/数组/标量都返回 false。
func parseSchemaObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || !bytes.HasPrefix(trimmed, []byte("{")) {
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// isJSONNull 判断原始 JSON 是否为 null（缺失时 len==0 返回 false）。
func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// rawString 尽力把原始 JSON 解析为字符串；不是字符串（或缺失）时返回空串。
func rawString(raw json.RawMessage) string {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

// rawNonEmptyString 返回去空白后仍非空的字符串；缺失、null、非字符串或纯空白都返回 false。
func rawNonEmptyString(raw json.RawMessage) (string, bool) {
	s := rawString(raw)
	if strings.TrimSpace(s) == "" {
		return "", false
	}
	return s, true
}
