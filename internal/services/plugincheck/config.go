// 本文件（config.go）：SCHEMA-002 —— 项目级 config 覆盖值类型与插件声明不符（0116 §4.6 原规格）。
//
// 插件在 plugin.json#config 声明 {键: {type, default, required, description}}；项目在
// truss.project/project.json#plugins.<id>.config 覆盖顶层键。本检查只对「清单已声明且项目已覆盖」
// 的键做 JSON 类型比对（string/number/boolean/object/array；number 只接受 JSON 数字，字符串 "8080"
// 不算），不符报 SCHEMA-002；未声明键、无 manifest 的插件、无 project.json 时跳过——config 对象形状、
// 未声明键透传与 required 的兜底仍由 project check / pluginconfig.Resolve 负责。
//
// 插件身份按 publisher/name（publisher 为空时 name）或裸 name 匹配项目 plugins 键，大小写不敏感；
// 错误路径沿用项目文件里实际写的键：truss.project/project.json#plugins.<id>.config.<key>。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// projectSpecRelPath 是项目规格相对项目根的固定位置（twc/project.DirName + project.json）。
const projectSpecRelPath = "truss.project/project.json"

// allowedConfigTypes 与 manifest M-023 / pluginconfig 的配置声明类型集合一致。
var allowedConfigTypes = map[string]bool{
	"string": true, "number": true, "boolean": true, "object": true, "array": true,
}

// declaredPlugin 是从 plugin.json 提取的 SCHEMA-002 所需声明：身份与 config 类型表。
// 提取是 best-effort：声明结构本身的合法性由 manifest M-023 校验；非法/未知类型不参与比对。
type declaredPlugin struct {
	File      string
	Name      string
	Publisher string
	Config    map[string]string // 配置键 → 声明类型（只收合法类型）
}

// displayID 返回用于错误消息的插件标识（publisher/name，publisher 缺失时退化为 name）。
func (d *declaredPlugin) displayID() string {
	name := strings.TrimSpace(d.Name)
	publisher := strings.TrimSpace(d.Publisher)
	switch {
	case name == "" && publisher == "":
		return "?"
	case publisher == "":
		return name
	case name == "":
		return publisher
	default:
		return publisher + "/" + name
	}
}

// declaredFromTop 从已解析的 plugin.json 顶层对象提取身份与 config 声明。
func declaredFromTop(file string, top map[string]json.RawMessage) *declaredPlugin {
	d := &declaredPlugin{File: file}
	if top == nil {
		return d
	}
	d.Name = strings.TrimSpace(rawString(top["name"]))
	d.Publisher = strings.TrimSpace(rawString(top["publisher"]))
	rawConfig, ok := top["config"]
	if !ok || isJSONNull(rawConfig) {
		return d
	}
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(rawConfig, &cfg); err != nil || cfg == nil {
		return d
	}
	for name, rawParam := range cfg {
		var param struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(rawParam, &param); err != nil {
			continue
		}
		typ := strings.TrimSpace(param.Type)
		if !allowedConfigTypes[typ] {
			continue
		}
		if d.Config == nil {
			d.Config = map[string]string{}
		}
		d.Config[name] = typ
	}
	return d
}

// checkProjectConfigOverrides 读取根下 truss.project/project.json，对扫描到的 manifest 声明与
// 项目 plugins.<id>.config 覆盖值做类型比对，追加 SCHEMA-002 error。
//
// 缺失/不可读/非法的 project.json 直接跳过：项目规格本身由 project check（P-000 等）报告，
// 本规则只负责已能读到的覆盖值类型；无 manifest 的插件条目同样跳过。
func checkProjectConfigOverrides(absRoot string, declared []*declaredPlugin, rep *Report) {
	hasDeclaredConfig := false
	for _, d := range declared {
		if d != nil && len(d.Config) > 0 {
			hasDeclaredConfig = true
			break
		}
	}
	if !hasDeclaredConfig {
		return // 没有任何插件声明 config：无需读取项目规格
	}
	raw, err := os.ReadFile(filepath.Join(absRoot, filepath.FromSlash(projectSpecRelPath)))
	if err != nil {
		return
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var project struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &project); err != nil || len(project.Plugins) == 0 {
		return
	}
	pluginKeys := make([]string, 0, len(project.Plugins))
	for key := range project.Plugins {
		pluginKeys = append(pluginKeys, key)
	}
	sort.Strings(pluginKeys)

	for _, d := range declared {
		if d == nil || len(d.Config) == 0 {
			continue
		}
		for _, key := range pluginKeys {
			if !pluginKeyMatches(key, d) {
				continue
			}
			var ref struct {
				Config json.RawMessage `json:"config"`
			}
			if err := json.Unmarshal(project.Plugins[key], &ref); err != nil {
				continue
			}
			overrides, ok := decodeConfigObject(ref.Config)
			if !ok {
				continue
			}
			names := make([]string, 0, len(overrides))
			for name := range overrides {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				declaredType, ok := d.Config[name]
				if !ok {
					continue // 未声明键跳过：运行时 pluginconfig 保持透传
				}
				rawVal := overrides[name]
				actualType, actualOK := configValueType(rawVal)
				if actualOK && actualType == declaredType {
					continue
				}
				rep.Violations = append(rep.Violations, Violation{
					RuleID:   RuleConfigOverride,
					Severity: SeverityError,
					Path:     fmt.Sprintf("%s#plugins.%s.config.%s", projectSpecRelPath, key, name),
					Message: fmt.Sprintf("插件 %s 的项目配置项 %q 类型不符：插件声明为 %s，项目覆盖值为 %s（值 %s）",
						d.displayID(), name, declaredType, actualType, previewConfigValue(rawVal)),
					Fix: fmt.Sprintf("把 %s#plugins.%s.config.%s 改成 %s 类型的 JSON 值（number 不能写成字符串，例如 8080 而不是 \"8080\"；boolean 用 true/false；object/array 用对应结构），或调整 plugin.json#config.%s.type 声明；运行时 pluginconfig 也会拒绝该类型",
						projectSpecRelPath, key, name, declaredType, name),
				})
			}
		}
	}
}

// pluginKeyMatches 判断项目 plugins 的键是否指向该 manifest：
// 含 "/" 的键按 publisher/name 全名匹配；不含 "/" 的键按插件 name 匹配。两者都大小写不敏感。
func pluginKeyMatches(projectKey string, d *declaredPlugin) bool {
	key := strings.ToLower(strings.TrimSpace(projectKey))
	if key == "" {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(d.Name))
	publisher := strings.ToLower(strings.TrimSpace(d.Publisher))
	if strings.Contains(key, "/") {
		if name == "" {
			return false
		}
		full := name
		if publisher != "" {
			full = publisher + "/" + name
		}
		return key == full
	}
	return name != "" && key == name
}

// decodeConfigObject 解析 plugins.<id>.config 覆盖值：必须是 JSON 对象；缺失/null/非对象返回 false
// （形状问题由 project check / pluginconfig 报告，本规则只校验已声明的顶层键）。
func decodeConfigObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// configValueType 判断原始 JSON 值的配置类型（string/number/boolean/object/array/null）。
// 用 UseNumber 解码单个完整值，保证 number 与 string 严格区分；非法 JSON 或尾随内容返回 false。
func configValueType(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "空值", false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "非法 JSON", false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return "非法 JSON", false
	}
	switch v.(type) {
	case string:
		return "string", true
	case json.Number:
		return "number", true
	case bool:
		return "boolean", true
	case map[string]any:
		return "object", true
	case []any:
		return "array", true
	case nil:
		return "null", true
	}
	return "未知类型", false
}

// previewConfigValue 把覆盖值截断成错误消息里的短预览（保留 JSON 字面量，便于看出 "8080" 与 8080 的差别）。
func previewConfigValue(raw json.RawMessage) string {
	s := string(bytes.TrimSpace(raw))
	const maxRunes = 60
	r := []rune(s)
	if len(r) > maxRunes {
		return string(r[:maxRunes]) + "..."
	}
	return s
}
