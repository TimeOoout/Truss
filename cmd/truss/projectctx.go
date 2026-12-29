// 本文件（projectctx.go）：CLI 侧项目上下文解析与项目 token 文件查找（M34 多项目）。
//
// 与 internal/app/projects.go 使用同一个 project id 算法：canonical truss.project 路径的 sha256 前 8 字节。
//
// truss: v2.7.4-alpha
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/platform/datadir"
	"github.com/TimeOoout/truss/twc/project"
)

func canonicalCLIProjectDir(pjDir string) string {
	abs, err := filepath.Abs(pjDir)
	if err == nil {
		pjDir = abs
	}
	if real, err := filepath.EvalSymlinks(pjDir); err == nil {
		pjDir = real
	}
	return filepath.Clean(pjDir)
}

func cliProjectContext(flagDir string) (root, pjDir string, err error) {
	start := strings.TrimSpace(flagDir)
	if start == "" {
		start = "."
	}
	pj, err := project.FindProjectRoot(start)
	if err != nil {
		return "", "", err
	}
	pj = canonicalCLIProjectDir(pj)
	return filepath.Dir(pj), pj, nil
}

func CLIProjectID(pjDir string) string {
	sum := sha256.Sum256([]byte(canonicalCLIProjectDir(pjDir)))
	return hex.EncodeToString(sum[:8])
}

func projectTokenFile(dataDir, pjDir string) string {
	return filepath.Join(dataDir, "projects", CLIProjectID(pjDir), "project.token")
}

func readProjectToken(dataDir, pjDir string) (string, error) {
	raw, err := os.ReadFile(projectTokenFile(dataDir, pjDir))
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", fmt.Errorf("项目 token 为空")
	}
	return tok, nil
}

// ensureCLIProjectToken 用 admin.token 调宿主级 ensure，签发/重建 project token 并落盘（0082 route B）。
func ensureCLIProjectToken(addr, dataDir, pjDir string) (string, error) {
	adminRaw, err := os.ReadFile(filepath.Join(dataDir, "admin.token"))
	if err != nil {
		return "", datadir.AddHint(fmt.Errorf("读取管理员令牌失败（先启动 truss？）: %w", err), dataDir)
	}
	body, _ := json.Marshal(map[string]string{"dir": pjDir})
	base := strings.TrimSpace(addr)
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	base = strings.TrimRight(base, "/")
	ctxClient := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodPost, base+"/v1/admin/projects/ensure", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", strings.TrimSpace(string(adminRaw)))
	resp, err := ctxClient.Do(req)
	if err != nil {
		return "", hostRequestError(addr, dataDir, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", datadir.AddHint(fmt.Errorf("ensure 项目 token 失败: %s", strings.TrimSpace(string(raw))), dataDir)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || strings.TrimSpace(out.Token) == "" {
		return "", fmt.Errorf("ensure 项目 token 响应非法")
	}
	token := strings.TrimSpace(out.Token)
	tf := projectTokenFile(dataDir, pjDir)
	if err := os.MkdirAll(filepath.Dir(tf), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "truss: 警告: 项目 token 已由宿主签发，但无法创建目录 %s: %v（这是数据目录/沙箱权限问题，不是项目不存在）；本次继续使用内存 token，后续调用会重新向宿主 ensure。\n", filepath.Dir(tf), err)
		return token, nil
	}
	if err := os.WriteFile(tf, []byte(token+"\n"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "truss: 警告: 项目 token 已由宿主签发，但无法写入 %s: %v（这是数据目录/沙箱权限问题，不是项目不存在）；本次继续使用内存 token，后续调用会重新向宿主 ensure。\n", tf, err)
		return token, nil
	}
	return token, nil
}
