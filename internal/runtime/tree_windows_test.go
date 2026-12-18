//go:build windows

// 本文件（tree_windows_test.go）：B6 回归测试——Stop 必须结束整棵进程树。
//
// 测试构造：宿主启动父假插件 → 父假插件派生一个永久阻塞的孙进程。
// 旧实现只 Process.Kill 父进程，孙进程会留下来；修复后 Stop 应把孙进程也结束。
//
// truss: v2.0.0-alpha

package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

var (
	testKernel32    = syscall.NewLazyDLL("kernel32.dll")
	testOpenProcess = testKernel32.NewProc("OpenProcess")
	testCloseHandle = testKernel32.NewProc("CloseHandle")
)

// testPIDAlive 判断进程是否还活着（OpenProcess 拿得到句柄即活着）。
func testPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, _, _ := testOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return false
	}
	_, _, _ = testCloseHandle.Call(h)
	return true
}

// TestExecStopKillsProcessTree 验证 Stop 会结束父进程派生的子孙进程。
func TestExecStopKillsProcessTree(t *testing.T) {
	ctx := context.Background()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	e, err := NewExec(os.Args[0], []string{"-test.run=^$"},
		WithEnv("TRUSS_TEST_PLUGIN=1",
			"TRUSS_TEST_SPAWN_CHILD=1",
			"TRUSS_TEST_CHILD_PID_FILE="+pidFile))
	if err != nil {
		t.Fatalf("NewExec: %v", err)
	}
	if err := e.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	childPid := waitPidFile(t, pidFile)
	// 测试失败时不要把孤儿留在机器上。
	t.Cleanup(func() {
		if testPIDAlive(childPid) {
			_ = exec.Command("taskkill", "/PID", strconv.Itoa(childPid), "/T", "/F").Run()
		}
	})

	if !testPIDAlive(childPid) {
		t.Fatalf("孙进程 %d 应该在运行", childPid)
	}

	if err := e.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !testPIDAlive(childPid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("B6 回归：Stop 之后孙进程 %d 仍存活（只杀了直接子进程）", childPid)
}

// waitPidFile 等子进程写出自己的 PID（最多 10 秒）。
func waitPidFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil {
			if pid, pErr := strconv.Atoi(strings.TrimSpace(string(raw))); pErr == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待孙进程 PID 文件超时: %s", path)
	return 0
}
