// 本文件（pluginconfig.go）：插件有效配置的计算（M23）。
//
// 职责：按优先级合并插件配置——插件默认（manifest.declared.config 的 default）→
// 项目 project.json 的 plugins.<id>.config；产出 JSON 对象。
// 在全局：app 的 stack 在启动插件前调用，结果通过 TRUSS_PLUGIN_CONFIG 环境变量传给插件，
// 插件用 sdk.Config() 读取。
//
// 技术路线：只做顶层键的浅合并（后一层覆盖前一层）；值保持原始 JSON，不在 SDK 层做类型转换；
// 合并结果按 manifest.declared.config 校验声明类型与 required（project check 只校验对象/密钥字段）；
// 对象合法性 / 密钥字段由 project / workspace 的 schema 校验拦截（M23：密钥不进项目配置）。
// 工作区配置已按 devnote 0082 解绑；schema 中的 workspace pluginDefaults 不再参与运行时（CR-360）。
//
// truss: v2.7.10-alpha

package pluginconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/twc/project"
)

// PluginID 返回插件在项目配置里使用的 id（publisher/name；publisher 为空时用 name）。
func PluginID(m *manifest.Manifest) string {
	return manifest.PluginID(m)
}

// Resolve 计算某个插件的有效配置，返回 JSON 对象（即使无任何配置也是 "{}"）。
// 0082/CR-360：workspace runtime 已解绑，只合并插件默认值与项目配置。
// 合并后按 manifest.declared.config 校验声明类型（string/number/boolean/object/array，
// number 必须是 JSON 数字）与 required（无 default 且未提供时报错）。
func Resolve(m *manifest.Manifest, proj *project.ProjectSpec) (json.RawMessage, error) {
	if m == nil {
		return nil, errors.New("pluginconfig: 清单为空")
	}
	merged := map[string]json.RawMessage{}

	// 1) 插件默认值（manifest.declared.config.*.default）
	for name, param := range m.Declared.Config {
		if name == "" || len(param.Default) == 0 {
			continue
		}
		merged[name] = append(json.RawMessage(nil), param.Default...)
	}

	id := PluginID(m)
	// 2) 项目 plugins.<id>.config（最高优先级，大小写不敏感）
	if proj != nil {
		for k, ref := range proj.Plugins {
			if strings.EqualFold(strings.TrimSpace(k), id) {
				if err := mergeObject(&merged, ref.Config, "项目 plugins."+k+".config"); err != nil {
					return nil, err
				}
				break
			}
		}
	}

	// 3) 运行时校验：项目覆盖值 / 默认值必须匹配声明，required 且未提供时报错。
	if err := validateMerged(id, merged, m.Declared.Config); err != nil {
		return nil, err
	}

	out, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("pluginconfig: 序列化失败: %w", err)
	}
	return out, nil
}

// validateMerged 校验合并后的配置值是否匹配 manifest.declared.config 的声明。
//
// 只检查已声明的配置项；未声明的额外 key 保持透传（不在此拒绝）。required 仅在合并
// 结果里缺键时触发——即既没有 default，也没有从项目配置提供。错误信息带插件 id 与
// 配置名，便于定位。
func validateMerged(pluginID string, merged map[string]json.RawMessage, spec manifest.ConfigSpec) error {
	names := make([]string, 0, len(spec))
	for name := range spec {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		param := spec[name]
		raw, ok := merged[name]
		if !ok {
			if param.Required {
				return fmt.Errorf("pluginconfig: 插件 %s 的配置项 %q 必填（manifest 声明 required=true，且既无默认值也未在项目中提供）", pluginID, name)
			}
			continue
		}
		if !configValueMatches(raw, param.Type) {
			return fmt.Errorf("pluginconfig: 插件 %s 的配置项 %q 类型不符（声明为 %s，实际为 %s）", pluginID, name, param.Type, jsonTypeName(raw))
		}
	}
	return nil
}

// configValueMatches 判断 JSON 值是否与声明的配置类型一致；number 只接受 JSON 数字
// （字符串 "8080" 不算），object/array 按 JSON 结构判定。
func configValueMatches(raw json.RawMessage, typ string) bool {
	v, ok := decodeConfigValue(raw)
	if !ok {
		return false
	}
	return configValueType(v) == typ
}

// decodeConfigValue 用 UseNumber 解码单个完整 JSON 值，保留 number 与 string 的区别。
func decodeConfigValue(raw json.RawMessage) (any, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, false
	}
	return v, true
}

// jsonTypeName 返回原始 JSON 值的类型名，用于错误信息（非法 JSON 单独标注）。
func jsonTypeName(raw json.RawMessage) string {
	v, ok := decodeConfigValue(raw)
	if !ok {
		return "非法 JSON"
	}
	return configValueType(v)
}

func configValueType(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case nil:
		return "null"
	}
	return "未知类型"
}

// mergeObject 把 raw（必须是 JSON 对象，可为空）的顶层键合并进 dst。
func mergeObject(dst *map[string]json.RawMessage, raw json.RawMessage, source string) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return fmt.Errorf("pluginconfig: %s 不是 JSON 对象", source)
	}
	for k, v := range obj {
		(*dst)[k] = v
	}
	return nil
}
