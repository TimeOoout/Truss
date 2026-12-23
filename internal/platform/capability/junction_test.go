package capability

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestJunctionEscapeRejected 验证 Windows junction 不能把路径带出数据目录（CR-042）。
//
// junction 不需要管理员权限（mklink /J），而且 Go 的 Lstat / EvalSymlinks
// 都识别不了它——必须靠 Win32 的重解析点属性。
func TestJunctionEscapeRejected(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junction 只在 Windows 上存在")
	}

	h, root := newTestHost(t, string(Read), string(Write), string(Stat), string(List))

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "link")
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, outside)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("无法创建 junction: %v (%s)", err, out)
	}

	if _, err := h.Read("a", "link/secret.txt"); err == nil {
		t.Fatal("经 junction 读取外部文件应被拒绝")
	}
	if _, err := h.Stat("a", "link/secret.txt"); err == nil {
		t.Fatal("经 junction Stat 外部文件应被拒绝")
	}
	if _, err := h.List("a", "link"); err == nil {
		t.Fatal("经 junction List 外部目录应被拒绝")
	}
	if err := h.Write("a", "link/newdir/x.txt", []byte("x")); err == nil {
		t.Fatal("经 junction 写到外部应被拒绝")
	}
	if _, err := os.Stat(filepath.Join(outside, "newdir")); err == nil {
		t.Fatal("外部目录不应被创建")
	}
}
