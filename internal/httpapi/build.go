package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
)

// BuildRequest 是 POST /v1/build 的请求体。
type BuildRequest struct {
	// Dir 是插件源码目录（含 plugin.json 与 .go 文件）。
	Dir string `json:"dir"`
	// Out 是产物目录；为空时用 <dir> 同级的 .truss/.bundle。
	Out string `json:"out,omitempty"`
	// Install 为 true 时构建成功后立即安装。
	Install bool `json:"install,omitempty"`
}

// BuildResult 是构建/安装的结果。
type BuildResult struct {
	Zip     string `json:"zip"`
	Hash    string `json:"hash,omitempty"`
	Install string `json:"install,omitempty"`
	Error   string `json:"error,omitempty"`
}

// handleBuild 调用自身的 `truss build` 子命令完成编译，可选地直接安装。
//
// 为什么起子进程而不是复用 internal/build：CLI 已经处理了托管工具链、
// 参数校验与输出路径，页面只需要"给我编译一下"这一个动作。
//
// 入口：本地演示页；需要管理员令牌。它能执行编译，所以只应在本机启用。
func handleBuild(store PluginStore, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}

		var req BuildRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON"})
			return
		}
		if req.Dir == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 dir"})
			return
		}

		exe, err := os.Executable()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "无法定位自身可执行文件"})
			return
		}

		out := req.Out
		if out == "" {
			out = filepath.Join(filepath.Dir(req.Dir), ".bundle")
		}

		cmd := exec.Command(exe, "build", "--target=exec", "--out", out, req.Dir)
		combined, err := cmd.CombinedOutput()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":  "构建失败",
				"detail": string(combined),
			})
			return
		}

		// 产物名由 CLI 决定：<dir 名>-exec.zip。
		zipPath := filepath.Join(out, filepath.Base(filepath.Clean(req.Dir))+"-exec.zip")
		res := BuildResult{Zip: zipPath}
		if raw, readErr := os.ReadFile(zipPath); readErr == nil {
			if req.Install && store != nil {
				if _, instErr := store.InstallZip(raw); instErr != nil {
					res.Install = "failed: " + instErr.Error()
				} else {
					res.Install = "ok"
				}
			}
		} else {
			res.Error = "构建成功但读不到产物: " + readErr.Error()
		}

		writeJSON(w, http.StatusOK, res)
	}
}
