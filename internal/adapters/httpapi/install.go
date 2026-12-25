// 本文件（install.go）：安装与卸载端点。
//
// 变更类操作必须校验令牌，否则本机任意页面都能跨站装插件；Gate 拒绝时返回 400 + 结构化 violations，供调用方自修。
//
// truss: v1.0.9-beta

package httpapi

import (
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"sync"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

// maxUpload 是安装包上传上限。
//
// 与 registry 内部的上限保持一致：这里挡在入口，避免把超大请求整个读进内存。
const maxUpload = 64 << 20

// pluginActivationMu 串行化“安装/卸载 → reload 写激活结果 → 读取激活结果”。
// LoggedStore 的 LastActivation 是实例级共享值；必须让读取属于同一次调用（CR-368）。
var pluginActivationMu sync.Mutex

// installSerialized installs raw and, while still holding the activation lock,
// reads the store's activation result for this call.
func installSerialized(store PluginStore, raw []byte) (recs []registry.Record, installErr, activationErr error, reported bool) {
	pluginActivationMu.Lock()
	defer pluginActivationMu.Unlock()
	recs, installErr = store.InstallZip(raw)
	if installErr != nil {
		return nil, installErr, nil, false
	}
	if rp, ok := store.(interface{ LastActivation() error }); ok {
		return recs, nil, rp.LastActivation(), true
	}
	return recs, nil, nil, false
}

func uninstallSerialized(store PluginStore, id string, purge bool) error {
	pluginActivationMu.Lock()
	defer pluginActivationMu.Unlock()
	if purge {
		if ps, ok := store.(interface{ UninstallPurge(string) error }); ok {
			return ps.UninstallPurge(id)
		}
	}
	return store.Uninstall(id)
}

// PluginStore 是插件安装/卸载的存储接口。
type PluginStore interface {
	List() []registry.Record
	InstallZip(raw []byte) ([]registry.Record, error)
	Uninstall(id string) error
}

// authorized 校验请求是否来自框架自己。
//
// 默认是"拒绝"：token 为空说明配置缺失，此时放行等于静默全开（CR-046）。
// 只有显式开启 Insecure（测试/本地调试）才跳过校验。
func authorized(r *http.Request, token string, insecure bool) bool {
	if insecure {
		return true
	}
	if token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Truss-Token")), []byte(token)) == 1
}

// handleInstall 安装一个插件包（zip）。
func handleInstall(store PluginStore, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 变更类端点必须校验令牌：否则本机任意页面都能跨站安装插件，
		// 而装进去的插件下次启动就会运行。
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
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

		writeInstallZipResponse(w, store, raw)
	}
}

// writeInstallZipResponse 安装 zip 并返回与 /v1/plugins/install 相同的响应；
// 工作台 builtin 安装也复用这条路径，保证激活状态与 Gate 错误处理一致。
func writeInstallZipResponse(w http.ResponseWriter, store PluginStore, raw []byte) {
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "注册表未接入，无法安装"})
		return
	}
	recs, err, activationErr, reportsActivation := installSerialized(store, raw)
	if err != nil { // Gate 拒绝：400 + 结构化诊断，调用方可以按规则 ID 自修。
		var rejected *registry.RejectedError
		if errors.As(err, &rejected) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":      err.Error(),
				"violations": nonNil(rejected.Violations),
			})
			return
		}
		// 解析类错误没有 violations，但仍然是"输入有问题"，不是服务器故障。
		if errors.Is(err, registry.ErrRejected) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}

		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, registry.ErrBadPackage),
			errors.Is(err, registry.ErrInvalidEntry),
			errors.Is(err, registry.ErrHashMismatch),
			errors.Is(err, registry.ErrUnsupportedEnv):
			code = http.StatusBadRequest
		case errors.Is(err, registry.ErrAlreadyInstalled),
			errors.Is(err, registry.ErrNameConflict),
			errors.Is(err, registry.ErrNotFound):
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}

	resp := map[string]any{"installed": toEntries(recs)}
	// 安装成功不等于插件起来了：激活失败要随响应返回（CR-071）。
	if reportsActivation {
		if activationErr != nil {
			resp["activated"] = false
			resp["activationError"] = activationErr.Error()
		} else {
			resp["activated"] = true
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleUninstall 卸载指定 ID 的插件。
func handleUninstall(store PluginStore, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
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

		// 显式 purge：连数据目录一起删。必须在卸载之前决定——
		// 先 Uninstall 会让记录消失，purge 就找不到数据目录了。
		err := uninstallSerialized(store, id, r.URL.Query().Get("purge") == "1")
		if err != nil {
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
