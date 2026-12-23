// 本文件（pluginconfig.go）：插件有效配置的计算（M23）。
//
// 职责：按优先级合并插件配置——插件默认（manifest.declared.config 的 default）→
// 工作区 pluginDefaults → 项目 project.json 的 plugins.<id>.config；产出 JSON 对象。
// 在全局：app 的 stack 在启动插件前调用，结果通过 TRUSS_PLUGIN_CONFIG 环境变量传给插件，
// 插件用 sdk.Config() 读取。
//
// 技术路线：只做顶层键的浅合并（后一层覆盖前一层）；值保持原始 JSON，不在 SDK 层做类型转换；
// 对象合法性 / 密钥字段由 project / workspace 的 schema 校验拦截（M23：密钥不进项目配置）。
//
// truss: v2.0.0-alpha

package pluginconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

// PluginID 返回插件在项目 / 工作区配置里使用的 id（publisher/name；publisher 为空时用 name）。
func PluginID(m *manifest.Manifest) string {
	if m == nil {
		return ""
	}
	publisher := strings.ToLower(strings.TrimSpace(m.Declared.Publisher))
	if publisher == "" {
		return m.Declared.Name
	}
	return publisher + "/" + m.Declared.Name
}

// Resolve 计算某个插件的有效配置，返回 JSON 对象（即使无任何配置也是 "{}"）。
func Resolve(m *manifest.Manifest, ws *workspace.Workspace, proj *project.ProjectSpec) (json.RawMessage, error) {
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
	// 2) 工作区 pluginDefaults（键按大小写不敏感匹配，兼容手写 Id）
	if ws != nil {
		for k, def := range ws.PluginDefaults {
			if strings.EqualFold(strings.TrimSpace(k), id) {
				if err := mergeObject(&merged, def.Config, "工作区 pluginDefaults."+k); err != nil {
					return nil, err
				}
				break
			}
		}
	}
	// 3) 项目 plugins.<id>.config（最高优先级，同样大小写不敏感）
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

	out, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("pluginconfig: 序列化失败: %w", err)
	}
	return out, nil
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
