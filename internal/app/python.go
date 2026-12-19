// 本文件（python.go）：app 层 Python 解释器解析（TRUSS_PYTHON > 托管 toolchain > PATH > 自动下载）。
//
// truss: v2.1.0-alpha
package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/internal/toolchain"
)

// pythonInterpreter 返回启动 mode=python 插件应使用的解释器路径。
// 顺序：TRUSS_PYTHON > <toolchainRoot>/python/<pinned>/python.exe > PATH 的 python3/python > 下载托管 Python。
func (s *stack) pythonInterpreter(ctx context.Context) (string, error) {
	if v := strings.TrimSpace(os.Getenv("TRUSS_PYTHON")); v != "" {
		return v, nil
	}
	if s.toolchainRoot != "" {
		if p := toolchain.PythonBinary(s.toolchainRoot, toolchain.PinnedPythonVersion); fileExists(p) {
			return p, nil
		}
	}
	if p, err := runtime.PythonOnPath(); err == nil && strings.TrimSpace(p) != "" {
		return p, nil
	}
	if p, err := exec.LookPath("py"); err == nil {
		return p, nil // py 启动器；runtime 会追加 -3
	}
	goos, goarch := toolchain.HostOSArch()
	a, err := toolchain.PythonPinned(goos, goarch)
	if err != nil {
		return "", fmt.Errorf("没有可用的 Python 解释器：%v；可设置 TRUSS_PYTHON 或安装 python 后重试", err)
	}
	root := s.toolchainRoot
	if root == "" {
		root = filepath.Join(".", ".truss", ".toolchain")
	}
	p, err := toolchain.EnsurePython(ctx, root, a, nil)
	if err != nil {
		return "", fmt.Errorf("自动下载 Python 解释器失败: %w（可设置 TRUSS_PYTHON 或安装 python 后重试）", err)
	}
	return p, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
