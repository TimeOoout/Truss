// 本文件（plugin_identity.go）：app 层按短名或 publisher/name 查询插件的共享匹配。
//
// truss: v2.7.1-alpha

package app

import (
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// pluginQueryMatches 让旧的短名查询继续工作，同时允许 publisher/name 精确选择同名插件。
func pluginQueryMatches(m *manifest.Manifest, query string) bool {
	if m == nil {
		return false
	}
	query = strings.TrimSpace(query)
	return strings.EqualFold(m.Declared.Name, query) || strings.EqualFold(manifest.PluginID(m), query)
}
