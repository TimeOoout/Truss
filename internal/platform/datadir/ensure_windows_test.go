//go:build windows

// 本文件（ensure_windows_test.go）：012 回归——新建 dataDir 带保护 DACL/Low 标签，已有目录可审计修复。
//
// truss: v2.7.4-alpha

package datadir

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// TestEnsureCreatesProtectedDir 验证新目录创建即带保护 DACL、必要主体与 Low 完整性标签。
func TestEnsureCreatesProtectedDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".truss")
	repaired, err := Ensure(dir)
	if err != nil {
		t.Fatalf("Ensure 新建目录失败: %v", err)
	}
	if repaired {
		t.Fatal("新建目录不应报告为“修复已有目录”")
	}
	issue, aerr := auditWindowsDataDir(dir)
	if aerr != nil {
		t.Fatalf("审计新建目录失败: %v", aerr)
	}
	if issue.why != "" {
		sd, _ := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION)
		sddl := ""
		if sd != nil {
			sddl = sd.String()
		}
		t.Fatalf("新建 dataDir 的 ACL 审计未通过（%s）；SDDL=%s", issue.why, sddl)
	}
	// 再次 Ensure 应完全通过且不再修复。
	repaired, err = Ensure(dir)
	if err != nil {
		t.Fatalf("第二次 Ensure 失败: %v", err)
	}
	if repaired {
		t.Fatal("已干净的目录不应再次修复")
	}
}

// TestEnsureExistingDirBestEffort 验证已有目录：可修则修好；受沙箱限制修不了时必须清晰报错。
func TestEnsureExistingDirBestEffort(t *testing.T) {
	dir := t.TempDir()
	repaired, err := Ensure(dir)
	if err != nil {
		if !IsPermissionDenied(err) {
			t.Fatalf("不可修复时应返回权限类错误: %v", err)
		}
		// 目录本身仍可用时不应阻塞普通使用；但拒绝 ACE 未被修掉必须明确告知。
		if perr := probe(dir); perr != nil {
			t.Fatalf("目录应仍可写可删: %v", perr)
		}
		if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
			t.Fatalf("目录应仍存在: %v", serr)
		}
		return
	}
	if repaired {
		issue, aerr := auditWindowsDataDir(dir)
		if aerr != nil {
			t.Fatalf("修复后审计失败: %v", aerr)
		}
		if issue.why != "" {
			t.Fatalf("报告已修复但审计仍不通过: %s", issue.why)
		}
	}
	// 无论是否修复成功，目录应仍可写可删。
	if err := probe(dir); err != nil {
		t.Fatalf("Ensure 后目录应可写可删: %v", err)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("目录应仍存在: %v", err)
	}
}

// TestEnsureRefusesProjectRoot 验证不会把带项目/工作区标记的目录当 dataDir 重写 ACL。
func TestEnsureRefusesProjectRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(dir); err == nil {
		t.Fatal("项目根目录不应被当作 dataDir 修改 ACL")
	}
}
