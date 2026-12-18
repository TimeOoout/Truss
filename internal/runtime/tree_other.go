//go:build !windows

// 本文件（tree_other.go）：非 Windows 上的进程树终止（B6）。
//
// 技术路线：启动时让子进程成为新进程组的组长（Setpgid），kill 时向 -pgid 发 SIGKILL，
// 一次结束父进程与它派生的所有子进程。Unix 上文件删除不依赖句柄释放，但孤儿进程
// 仍会占着端口和资源，所以同样按树清理。
//
// truss: v2.0.0-alpha

package runtime

import (
	"os/exec"
	"syscall"
)

type procTree struct {
	pgid int
}

func (t *procTree) prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (t *procTree) attach(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		t.pgid = cmd.Process.Pid
	}
}

func (t *procTree) kill(pid int) bool {
	if t.pgid > 0 {
		return syscall.Kill(-t.pgid, syscall.SIGKILL) == nil
	}
	return false
}

func (t *procTree) close() {}
