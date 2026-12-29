//go:build windows

// 本文件（console_windows_test.go）：013 回归——插件子进程隐藏控制台窗口。
//
// truss: v2.7.4-alpha

package runtime

import (
	"os/exec"
	"syscall"
	"testing"
)

// TestProcTreePrepareHidesConsole 验证 procTree.prepare 设置隐藏窗口标志，且不覆盖已有标志。
func TestProcTreePrepareHidesConsole(t *testing.T) {
	cmd := exec.Command("cmd.exe")
	const existing = 0x00000008 // DETACHED_PROCESS，模拟调用方已有标志
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: existing}

	var tree procTree
	tree.prepare(cmd)

	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatal("prepare 必须设置 SysProcAttr.HideWindow")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("prepare 必须设置 CREATE_NO_WINDOW，实际 flags=0x%X", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&existing == 0 {
		t.Fatalf("prepare 不应清掉调用方已有标志，实际 flags=0x%X", cmd.SysProcAttr.CreationFlags)
	}
}
