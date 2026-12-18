// 本文件（config.go）：插件读取宿主按优先级合并后的配置（M23）。
//
// 职责：读取宿主注入的 TRUSS_PLUGIN_CONFIG；无配置时返回 {}。
// 在全局：M23 的插件侧接口——宿主合并顺序为 插件默认 < 工作区 pluginDefaults < 项目 plugins.<id>.config。
//
// 技术路线：环境变量承载紧凑 JSON；插件用 sdk.Config() 取原始 JSON（由插件自己解码），
// 不在 SDK 里强制类型转换，保持最低假设。
//
// truss: v2.0.0-alpha

package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config 返回宿主合并后的插件配置（JSON 对象）；未配置时返回 "{}"。
func Config() (json.RawMessage, error) {
	raw := os.Getenv("TRUSS_PLUGIN_CONFIG")
	if strings.TrimSpace(raw) == "" {
		return json.RawMessage("{}"), nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || obj == nil {
		return nil, errors.New("sdk: TRUSS_PLUGIN_CONFIG 必须是 JSON 对象")
	}
	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("sdk: TRUSS_PLUGIN_CONFIG 不是合法 JSON")
	}
	return json.RawMessage(raw), nil
}
