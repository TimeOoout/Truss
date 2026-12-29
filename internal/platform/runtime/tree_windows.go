//go:build windows

// 本文件（tree_windows.go）：Windows 上的进程树终止（B6）。
//
// 技术路线：Start 后把子进程挂到带 JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE 的 Job Object，
// kill 时用 TerminateJobObject 一次性结束整棵树（父进程 + 它派生的所有子进程）。
// 如果挂 Job 失败（例如宿主自身被限制在不允许嵌套的 Job 里），退回 taskkill /PID /T /F。
//
// 为什么不用 Process.Kill：它只结束直接子进程。插件派生的子进程会成为孤儿，
// 在 Windows 上继续占着产物 exe 的句柄，导致卸载 / 升级删不掉目录。
//
// truss: v2.7.4-alpha

package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
)

const (
	processSetQuota  = 0x0100
	processTerminate = 0x0001

	jobObjectExtendedLimitInformation = 9
	// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE：最后一个 Job 句柄关闭时结束所有关联进程。
	jobObjectLimitKillOnJobClose = 0x2000
)

// procTree 保存子进程所属的 Job Object。
type procTree struct {
	job uintptr
}

// prepare：Start 前隐藏控制台窗口（013）；Job 在 attach 成功后挂载。
func (t *procTree) prepare(cmd *exec.Cmd) { HideConsole(cmd) }

// attach 在 cmd.Start 成功后调用：创建 Job 并挂载子进程。
//
// 失败时不报错（保持原行为可用）——kill 时会退回 taskkill /T。
// 注意 attach 与子进程首次派生子进程之间存在极小的竞态窗口：在挂上 Job 之前
// 派生的孙进程不会进入 Job；这是 os/exec 不提供 CREATE_SUSPENDED 的已知代价。
func (t *procTree) attach(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	job, err := createJob()
	if err != nil {
		return
	}
	proc, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		closeHandle(job)
		return
	}
	r, _, _ := procAssignProcessToJobObject.Call(job, uintptr(proc))
	closeHandle(uintptr(proc))
	if r == 0 {
		closeHandle(job)
		return
	}
	t.job = job
}

// kill 终止整棵进程树，返回是否已经由树机制完成终止。
// 返回 true 时调用方不应再对根进程调 Process.Kill（已被 Job 结束的进程
// 再 TerminateProcess 可能返回 Access is denied）。
func (t *procTree) kill(pid int) bool {
	if t.job != 0 {
		r, _, _ := procTerminateJobObject.Call(t.job, 1)
		if r != 0 {
			return true
		}
	}
	return taskkillTree(pid)
}

// close 释放 Job 句柄（KILL_ON_JOB_CLOSE 保证残留进程也被结束）。
func (t *procTree) close() {
	if t.job != 0 {
		procCloseHandle.Call(t.job)
		t.job = 0
	}
}

func closeHandle(h uintptr) {
	if h != 0 {
		procCloseHandle.Call(h)
	}
}

// createJob 创建 Job 并设置 KILL_ON_JOB_CLOSE。
func createJob() (uintptr, error) {
	h, _, callErr := procCreateJobObjectW.Call(0, 0)
	if h == 0 {
		return 0, callErr
	}
	info := jobExtendedLimitInfo{}
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r, _, callErr := procSetInformationJobObject.Call(
		h, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info),
	)
	if r == 0 {
		closeHandle(h)
		return 0, callErr
	}
	return h, nil
}

// taskkillTree 是 Job 挂载失败时的兜底：taskkill /PID <pid> /T /F。
func taskkillTree(pid int) bool {
	exe := "taskkill.exe"
	if root := os.Getenv("SystemRoot"); root != "" {
		p := filepath.Join(root, "System32", "taskkill.exe")
		if _, err := os.Stat(p); err == nil {
			exe = p
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "/PID", strconv.Itoa(pid), "/T", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run() == nil
}

// jobExtendedLimitInfo 对应 JOBOBJECT_EXTENDED_LIMIT_INFORMATION（Windows amd64，144 字节）。
type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	_                       uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	_                       uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobExtendedLimitInfo struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}
