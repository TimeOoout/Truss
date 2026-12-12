package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/TimeOoout/truss/internal/registry"
)

// maxUpload 是安装包上传上限。
//
// 与 registry 内部的上限保持一致：这里挡在入口，避免把超大请求整个读进内存。
const maxUpload = 64 << 20

// PluginStore 是插件安装/卸载的存储接口。
//
// 用接口而不是直接依赖 *registry.Registry：handler 只关心这四个动作，
// 测试里可以塞一个假实现，不必真的读写磁盘。
type PluginStore interface {
	List() []registry.Record
	InstallZip(raw []byte) ([]registry.Record, error)
	Uninstall(id string) error
}

// handleInstall 安装一个插件包（zip）。
func handleInstall(store PluginStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error": "注册表未接入，无法安装",
			})
			return
		}

		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "读取安装包失败: " + err.Error(),
			})
			return
		}

		recs, err := store.InstallZip(raw)
		if err != nil {
			// 分类映射：请求问题 400、状态冲突 409、其余 500。
			// 这决定了调用方能不能自动重试，必须分清楚。
			code := http.StatusInternalServerError
			switch {
			case errors.Is(err, registry.ErrBadPackage),
				errors.Is(err, registry.ErrInvalidEntry),
				errors.Is(err, registry.ErrHashMismatch):
				code = http.StatusBadRequest
			case errors.Is(err, registry.ErrAlreadyInstalled),
				errors.Is(err, registry.ErrNotFound):
				code = http.StatusConflict
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{"installed": toEntries(recs)})
	}
}

// handleUninstall 卸载指定 ID 的插件。
func handleUninstall(store PluginStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error": "注册表未接入，无法卸载",
			})
			return
		}

		id := r.PathValue("id")
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少插件 ID"})
			return
		}

		if err := store.Uninstall(id); err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, registry.ErrNotFound) {
				code = http.StatusNotFound
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{"removed": id})
	}
}

// toEntries 把安装记录转成对外结构，避免把整份清单塞进响应。
func toEntries(recs []registry.Record) []pluginEntry {
	out := make([]pluginEntry, 0, len(recs))
	for _, rec := range recs {
		out = append(out, pluginEntry{
			ID:          rec.ID,
			Name:        rec.Name,
			Version:     rec.Version,
			Publisher:   rec.Publisher,
			Hash:        rec.Hash,
			InstalledAt: rec.InstalledAt,
		})
	}
	return out
}
