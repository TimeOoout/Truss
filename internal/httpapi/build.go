package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SourceFile 是页面粘贴进来的一个源文件。
type SourceFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// BuildRequest 是 POST /v1/build 的请求体。
//
// 两种模式：
//   - Dir：编译本机已存在的源码目录；
//   - Files：把粘贴的文件落到 <data>/build/<插件名>/src/ 再编译。
type BuildRequest struct {
	Dir     string       `json:"dir,omitempty"`
	Files   []SourceFile `json:"files,omitempty"`
	Out     string       `json:"out,omitempty"`
	Install bool         `json:"install,omitempty"`
}

// BuildResult 是构建/安装的结果。
type BuildResult struct {
	Zip      string   `json:"zip,omitempty"`
	CaseDir  string   `json:"caseDir,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Install  string   `json:"install,omitempty"`
	Error    string   `json:"error,omitempty"`
	Detail   string   `json:"detail,omitempty"`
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

		dir := req.Dir
		caseName := ""
		var warnings []string

		if len(req.Files) > 0 {
			name, err := pluginNameFromFiles(req.Files)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			caseName = name
			// 源码落在 .temp/build/src/<插件名>/：目录名就是插件名，
			// 这样 CLI 产出的包名自然是 <插件名>-exec.zip。
			dir = filepath.Join(".temp", "build", "src", caseName)
			if err := os.RemoveAll(dir); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "清理旧源码失败: " + err.Error()})
				return
			}
			if err := writeSourceFiles(dir, req.Files); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		}

		if dir == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 dir 或 files"})
			return
		}

		exe, err := os.Executable()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "无法定位自身可执行文件"})
			return
		}

		out := req.Out
		if out == "" {
			if caseName != "" {
				out = filepath.Join(".temp", "build", "out", caseName)
			} else {
				out = filepath.Join(".temp", "build", "out", filepath.Base(filepath.Clean(dir)))
			}
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "创建输出目录失败: " + err.Error()})
			return
		}

		cmd := exec.Command(exe, "build", "--target=exec", "--out", out, dir)
		combined, err := cmd.CombinedOutput()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":  "构建失败",
				"detail": string(combined),
			})
			return
		}

		caseDir := filepath.Dir(dir)
		if caseName != "" {
			caseDir = filepath.Join(".temp", "build", "out", caseName)
		}
		res := BuildResult{CaseDir: caseDir, Warnings: warnings}
		// 产物名由 CLI 决定：<源码目录名>-exec.zip。
		res.Zip = filepath.Join(out, filepath.Base(filepath.Clean(dir))+"-exec.zip")

		if raw, readErr := os.ReadFile(res.Zip); readErr == nil {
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

// pluginNameFromFiles 从粘贴的文件里找 plugin.json，取出插件名作为目录名。
func pluginNameFromFiles(files []SourceFile) (string, error) {
	for _, f := range files {
		if strings.EqualFold(filepath.Base(f.Name), "plugin.json") {
			var meta struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal([]byte(f.Content), &meta); err != nil {
				return "", fmt.Errorf("plugin.json 不是合法 JSON: %v", err)
			}
			if meta.Name == "" {
				return "", fmt.Errorf("plugin.json 缺少 name")
			}
			if strings.ContainsAny(meta.Name, `/\..`) {
				return "", fmt.Errorf("插件名不能含路径字符: %q", meta.Name)
			}
			return meta.Name, nil
		}
	}
	return "", fmt.Errorf("粘贴的文件里没有 plugin.json")
}

// writeSourceFiles 把粘贴内容写到 dir，只允许相对路径且禁止 .. 逃逸。
func writeSourceFiles(dir string, files []SourceFile) error {
	base := filepath.Clean(dir)
	for _, f := range files {
		name := filepath.Clean(f.Name)
		if name == "." || filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return fmt.Errorf("非法文件名: %q", f.Name)
		}
		full := filepath.Join(base, name)
		if !strings.HasPrefix(full, base+string(os.PathSeparator)) {
			return fmt.Errorf("文件逃出构建目录: %q", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fmt.Errorf("创建目录失败: %v", err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			return fmt.Errorf("写文件失败: %v", err)
		}
	}
	return nil
}

// buildStamp 只在日志里用：给一次构建一个可读的时间戳。
func buildStamp() string { return time.Now().Format("20060102-150405") }
