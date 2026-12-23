package registry

import (
	"errors"
	"runtime"
	"testing"
)

// TestUnsupportedEnvironmentRejected 验证环境不匹配时拒绝安装。
func TestUnsupportedEnvironmentRejected(t *testing.T) {
	// 构造一个"肯定不支持当前平台"的标签。
	other := "plan9"
	if runtime.GOOS == "plan9" {
		other = "windows"
	}

	m := mk("a", "1.0.0")
	m.Declared.Environments = []string{other}

	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}}); !errors.Is(err, ErrUnsupportedEnv) {
		t.Fatalf("应返回 ErrUnsupportedEnv，实际: %v", err)
	}
	if len(r.List()) != 0 {
		t.Fatal("拒绝安装后不应留下记录")
	}
}

// TestSupportedEnvironmentAccepted 验证匹配当前平台时正常安装。
func TestSupportedEnvironmentAccepted(t *testing.T) {
	m := mk("a", "1.0.0")
	m.Declared.Environments = []string{runtime.GOOS, runtime.GOOS + "/" + runtime.GOARCH}

	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}}); err != nil {
		t.Fatalf("应允许安装: %v", err)
	}
}
