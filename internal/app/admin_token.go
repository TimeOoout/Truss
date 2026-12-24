// 本文件（admin_token.go）：管理员令牌跨重启持久化（CR-372）。
//
// 已有非空 admin.token 时复用，使工作台持久化会话的 admin token 指纹在重启后仍匹配；
// 只有首次缺失、空文件或用户显式替换/删除后重启才会轮换，旧会话随之失效。
//
// truss: v2.7.0-alpha

package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/TimeOoout/truss/internal/host"
)

func ensureAdminToken(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		if token := strings.TrimSpace(string(raw)); token != "" {
			// 复用同一 token 值（工作台 session 指纹保持匹配），但每次启动仍重写
			// 文件刷新 mtime：CLI/MCP 的 project.token 陈旧判断依赖
			// admin.token.ModTime > project.token.ModTime，由此触发对新宿主重新 ensure。
			if werr := os.WriteFile(path, []byte(token), 0o600); werr != nil {
				return "", fmt.Errorf("写管理员令牌失败: %w", werr)
			}
			if cerr := os.Chmod(path, 0o600); cerr != nil {
				return "", fmt.Errorf("设置管理员令牌权限失败: %w", cerr)
			}
			return token, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("读取管理员令牌失败: %w", err)
	}
	token, err := host.NewToken()
	if err != nil {
		return "", fmt.Errorf("生成管理员令牌失败: %w", err)
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		return "", fmt.Errorf("写管理员令牌失败: %w", err)
	}
	// WriteFile 不会收紧已存在文件的权限，旧文件可能是 0644（CR-052）。
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("设置管理员令牌权限失败: %w", err)
	}
	return token, nil
}
