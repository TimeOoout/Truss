// 本文件（plugin_detail.go）：GET /v1/plugins/{id}/manifest 清单原文查询。
//
// 技术路线：走注册表的 ManifestJSON（落盘的规范清单），不重新解析。
//
// truss: v1.0.9-rc.3

package httpapi

import (
	"errors"
	"net/http"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

// manifestStore 是可选的扩展接口：能读出已安装插件的清单原文。
//
// 用类型断言而不是扩大 PluginStore：老实现（测试里的 fake）不用跟着改。
type manifestStore interface {
	ManifestJSON(id string) ([]byte, error)
}

// handlePluginManifest 返回某个插件安装时的 manifest.json 原文。
//
// 只读；页面用它展示"装进来的到底是什么"。
func handlePluginManifest(store PluginStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "注册表未接入"})
			return
		}
		ms, ok := store.(manifestStore)
		if !ok {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "该存储不支持读取清单"})
			return
		}
		id := r.PathValue("id")
		raw, err := ms.ManifestJSON(id)
		if err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, registry.ErrNotFound) {
				code = http.StatusNotFound
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(raw)
	}
}
