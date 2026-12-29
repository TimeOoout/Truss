// 本文件（datadir.go）：Truss 自有数据目录的可写/可删预检与权限错误提示（010/012）。
//
// 边界：只处理 Truss 自己的 dataDir（默认 exe 同级 .truss，或 -data/TRUSS_DATA 指定），
// 不修改 exe 安装目录、项目源码目录或工作区根 ACL。权限错误统一补上可读提示，
// 避免把 Windows 低完整性/沙箱拒绝误报成“项目 token 不可用/项目损坏”。
//
// truss: v2.7.4-alpha

package datadir

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const hintMarker = "数据目录权限提示："

// IsPermissionDenied 判断错误是否像文件系统权限/完整性级别拒绝。
func IsPermissionDenied(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"access is denied", "permission denied", "拒绝访问", "权限不足",
		"read-only file system", "error 5", "error 1314",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// Hint 返回给用户的权限排查提示（按平台给出不同检查方式）。
func Hint(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = ".truss"
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("%sTruss 需要可写、可删除的自有数据目录（当前 %s）。这不是项目损坏或 token 本身的问题：请确认宿主与 CLI 使用同一个 -data/TRUSS_DATA；在普通终端启动 Truss 可让它自检并修复自有 dataDir 的 ACL/Low 标签（不要手工 /inheritance:r 清空 capability SID），检查权限可用 icacls \"%s\"；或改用可写 -data 目录后重试。Truss 不会修改 exe 安装目录、项目源码目录或工作区根 ACL。", hintMarker, dir, dir)
	}
	return fmt.Sprintf("%sTruss 需要可写、可删除的自有数据目录（当前 %s）。这不是项目损坏或 token 本身的问题：请确认宿主与 CLI 使用同一个 -data/TRUSS_DATA；检查目录属主与权限（如 ls -ld、chmod u+rwx），或改用可写 -data 目录后重试。", hintMarker, dir)
}

// AddHint 在权限类错误后追加排查提示；非权限错误原样返回，已带提示的不重复追加。
func AddHint(err error, dataDir string) error {
	if err == nil || !IsPermissionDenied(err) {
		return err
	}
	if strings.Contains(err.Error(), hintMarker) {
		return err
	}
	return fmt.Errorf("%w\n%s", err, Hint(dataDir))
}

// Preflight 在宿主拿锁/监听前验证数据目录可创建、可写入、可删除。
func Preflight(dataDir string) error {
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("数据目录不能为空")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return AddHint(fmt.Errorf("数据目录不可用（%s）：%w", dataDir, err), dataDir)
	}
	if err := probe(dataDir); err != nil {
		return AddHint(fmt.Errorf("数据目录不可用（%s）：%w", dataDir, err), dataDir)
	}
	return nil
}

// Ensure 确保数据目录存在并尽量自保权限；返回是否实际修复过已有目录权限。
//
// Windows 上创建目录时直接带保护 DACL/Low 标签；已有目录做只读审计，仅发现问题时才修复。
// 检测到拒绝 ACE 且当前令牌无法修复、或目录不可写/可删时，返回带排查提示的错误（不静默成功）；
// 其余可 best-effort 回退的问题仅在目录仍可用时继续。
func Ensure(dataDir string) (repaired bool, err error) {
	if strings.TrimSpace(dataDir) == "" {
		return false, errors.New("数据目录不能为空")
	}
	// Windows 必须在创建目录时就带上保护 DACL / Low 标签（低权限令牌事后无法修旧 ACL）；
	// 平台实现负责创建、审计和 best-effort 修复，返回 handled=true。
	if handled, rep, perr := ensureForOS(dataDir); handled {
		if perr != nil {
			return rep, AddHint(perr, dataDir)
		}
		if err := probe(dataDir); err != nil {
			return rep, AddHint(fmt.Errorf("数据目录不可写/可删（%s）：%w", dataDir, err), dataDir)
		}
		return rep, nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return false, AddHint(fmt.Errorf("准备数据目录失败（%s）：%w", dataDir, err), dataDir)
	}
	if err := probe(dataDir); err != nil {
		return repaired, AddHint(fmt.Errorf("数据目录不可写/可删（%s）：%w", dataDir, err), dataDir)
	}
	return false, nil
}

// probe 创建/写入/删除测试文件与子目录，覆盖“可写”和“可删子项”两件事。
func probe(dir string) error {
	base := fmt.Sprintf(".truss-probe-%d-%d", os.Getpid(), time.Now().UnixNano())
	file := filepath.Join(dir, base)
	if err := os.WriteFile(file, []byte("ok"), 0o600); err != nil {
		return fmt.Errorf("无法写入测试文件：%w", err)
	}
	if err := os.Remove(file); err != nil {
		_ = os.Remove(file)
		return fmt.Errorf("无法删除测试文件（删除被拒绝）：%w", err)
	}
	sub := filepath.Join(dir, base+"-dir")
	if err := os.Mkdir(sub, 0o700); err != nil {
		return fmt.Errorf("无法创建测试子目录：%w", err)
	}
	child := filepath.Join(sub, "child")
	if err := os.WriteFile(child, []byte("ok"), 0o600); err != nil {
		_ = os.RemoveAll(sub)
		return fmt.Errorf("无法在子目录写入：%w", err)
	}
	if err := os.RemoveAll(sub); err != nil {
		_ = os.RemoveAll(sub)
		return fmt.Errorf("无法删除测试子目录（删除被拒绝）：%w", err)
	}
	return nil
}
