// 本文件（token.go）：Host 管理员/项目 token 生成（crypto/rand）。
//
// truss: v2.5.8-alpha
package host

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// newToken 生成宿主令牌。
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// fail-closed（审计 B1）：令牌可预测等于没有鉴权，
		// 宁可启动失败，也不发一个弱令牌出去。
		return "", fmt.Errorf("读取系统随机源失败: %w", err)
	}
	return hex.EncodeToString(b), nil
}
