package sdk

import (
	"os"
	"testing"
)

// TestMain 把测试环境标记为"不设防"：
// /call 的鉴权默认是关闭即拒绝（CR-046），测试里显式打开不安全模式。
func TestMain(m *testing.M) {
	_ = os.Setenv("TRUSS_INSECURE", "1")
	os.Exit(m.Run())
}
