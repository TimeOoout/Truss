// 本文件（build.go）：POST /v1/build 页面构建入口。
//
// 技术路线：粘贴文件落到 <data>/src/<publisher>/<name>/（publisher 缺省 unknown）后调用自身 truss build；
// 产物在 <data>/.temp/<publisher>/<name>/，安装成功后只清本次构建目录。
// 页面构建串行执行（buildMu），避免同一插件的 src/out 互相删除。
//
// truss: v2.7.9-alpha

package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
//   - Files：把粘贴的文件落到 <data>/src/<publisher>/<name>/ 再编译。
type BuildRequest struct {
	Dir     string       `json:"dir,omitempty"`
	Files   []SourceFile `json:"files,omitempty"`
	Install bool         `json:"install,omitempty"`
}

// BuildResult 是构建/安装的结果。
type BuildResult struct {
	Zip     string `json:"zip,omitempty"`
	OutDir  string `json:"outDir,omitempty"`
	SrcDir  string `json:"srcDir,omitempty"`
	Install string `json:"install,omitempty"`
	// TempCleaned 表示安装成功后已删除 .temp 下的产物（源码保留在 <data>/src/）。
	TempCleaned bool   `json:"tempCleaned,omitempty"`
	Error       string `json:"error,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

// buildMu 串行化页面构建：同一插件的 src/out 目录是固定的，
// 两个并发构建会互相删对方的源码目录。
var buildMu sync.Mutex

// handleBuild 调用自身的 `truss build` 子命令完成编译，可选地直接安装。
//
// 产物落在 <data>/.temp/<publisher>/<插件名>/：构建是临时的，
// 装进 .plugin/ 之后整个 .temp 可以删。
func handleBuild(store PluginStore, token string, insecure bool, dataDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		// 冷启动编译可能超过 Server.WriteTimeout(60s)：与 project_run/twc_plan 一样清掉本请求写 deadline。
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

		buildMu.Lock()
		defer buildMu.Unlock()

		// 粘贴源码的请求体也要有上限（CR-109）：16 MiB 对源码足够，避免无界的 Files[].content。
		r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
		var req BuildRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON"})
			return
		}

		srcDir := req.Dir
		var name, publisher string

		if len(req.Files) > 0 {
			n, p, err := identityFromFiles(req.Files)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			name, publisher = n, p
			if publisher == "" {
				publisher = "unknown"
			}
			// publisher 会进目录名：必须在 RemoveAll/写文件之前校验，避免路径穿越先删后报错（CR-361）。
			if err := checkPublisherPath(publisher); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			// 源码留在 <data>/src/<publisher>/<name>/：按 publisher 隔离，避免同名插件互相覆盖。
			srcDir, err = sourceDirFor(dataDir, publisher, name)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			if err := os.RemoveAll(srcDir); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "清理旧源码失败: " + err.Error()})
				return
			}
			if err := writeSourceFiles(srcDir, req.Files); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		} else if srcDir != "" {
			name, publisher = identityFromDir(srcDir)
		}

		if srcDir == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 dir 或 files"})
			return
		}
		if name == "" {
			name = filepath.Base(filepath.Clean(srcDir))
		}
		if publisher == "" {
			publisher = "unknown"
		}
		// publisher 会进目录名：允许反向域名（带 /），但不允许 .. 或绝对路径。
		if err := checkPublisherPath(publisher); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}

		outDir := filepath.Join(dataDir, ".temp", publisher, name)
		workDir := filepath.Join(dataDir, ".temp", ".work")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "创建输出目录失败: " + err.Error()})
			return
		}

		exe, err := os.Executable()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "无法定位自身可执行文件"})
			return
		}

		cmd := exec.Command(exe, "build",
			"--target=exec", "--out", outDir, "--work", workDir, srcDir)
		combined, err := cmd.CombinedOutput()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":  "构建失败",
				"detail": string(combined),
			})
			return
		}

		res := BuildResult{
			Zip:    filepath.Join(outDir, filepath.Base(filepath.Clean(srcDir))+"-exec.zip"),
			OutDir: outDir,
			SrcDir: filepath.Join(filepath.Dir(srcDir), filepath.Base(filepath.Clean(srcDir))),
		}

		if raw, readErr := os.ReadFile(res.Zip); readErr == nil {
			if req.Install && store != nil {
				if _, instErr, _, _ := installSerialized(store, raw); instErr != nil {
					res.Install = "failed: " + instErr.Error()
				} else {
					res.Install = "ok"
					// 只删这次构建的产物目录，再回收空的父目录；
					// 不能删整个 .temp——别的构建可能正在用。
					if rmErr := os.RemoveAll(outDir); rmErr == nil {
						pruneEmptyParents(outDir, filepath.Join(dataDir, ".temp"))
						res.TempCleaned = true
					}
				}
			}
		} else {
			res.Error = "构建成功但读不到产物: " + readErr.Error()
		}

		writeJSON(w, http.StatusOK, res)
	}
}

// checkPublisherPath 允许 github.com/foo 这类反向域名，禁止路径穿越。
func checkPublisherPath(p string) error {
	if p == "" || strings.Contains(p, "..") || strings.ContainsAny(p, `\\`) || strings.HasPrefix(p, "/") || filepath.IsAbs(p) || filepath.VolumeName(p) != "" {
		return fmt.Errorf("publisher 含非法字符: %q", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." {
			return fmt.Errorf("publisher 含空段: %q", p)
		}
	}
	return nil
}

// sourceDirFor 构造粘贴源码目录并断言结果仍在 <data>/src 内。
func sourceDirFor(dataDir, publisher, name string) (string, error) {
	srcRoot := filepath.Join(dataDir, "src")
	dir := filepath.Join(srcRoot, filepath.FromSlash(publisher), name)
	rel, err := filepath.Rel(srcRoot, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("publisher 路径越界: %q", publisher)
	}
	return dir, nil
}

// pruneEmptyParents 从 dir 向上删除空目录，直到 stop（不含）为止。
func pruneEmptyParents(dir, stop string) {
	stop = filepath.Clean(stop)
	cur := filepath.Clean(filepath.Dir(dir))
	for {
		if cur == stop || !strings.HasPrefix(cur, stop+string(os.PathSeparator)) {
			return
		}
		if err := os.Remove(cur); err != nil {
			return // 非空，停止
		}
		cur = filepath.Dir(cur)
	}
}

// identityFromFiles 从粘贴的 plugin.json 里取 name 与 publisher。
func identityFromFiles(files []SourceFile) (string, string, error) {
	for _, f := range files {
		if strings.EqualFold(filepath.Base(f.Name), "plugin.json") {
			return parseIdentity([]byte(f.Content))
		}
	}
	return "", "", fmt.Errorf("粘贴的文件里没有 plugin.json")
}

// identityFromDir 从源码目录的 plugin.json 里取 name 与 publisher（取不到就留空）。
func identityFromDir(dir string) (string, string) {
	raw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return "", ""
	}
	name, publisher, parseErr := parseIdentity(raw)
	if parseErr != nil {
		return "", ""
	}
	return name, publisher
}

func parseIdentity(raw []byte) (string, string, error) {
	var meta struct {
		Name      string `json:"name"`
		Publisher string `json:"publisher"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return "", "", fmt.Errorf("plugin.json 不是合法 JSON: %v", err)
	}
	if meta.Name == "" {
		return "", "", fmt.Errorf("plugin.json 缺少 name")
	}
	if meta.Name == "." || strings.ContainsAny(meta.Name, `/\`) || strings.Contains(meta.Name, "..") {
		return "", "", fmt.Errorf("插件名不能含路径字符: %q", meta.Name)
	}
	return meta.Name, strings.ToLower(strings.TrimSpace(meta.Publisher)), nil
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
