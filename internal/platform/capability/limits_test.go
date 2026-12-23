package capability

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWriteTooLarge 验证单次写入上限（CR-034）。
func TestWriteTooLarge(t *testing.T) {
	h, _ := newTestHost(t, string(Write), string(Read))

	big := make([]byte, maxIOSize+1)
	if err := h.Write("a", "big.bin", big); err == nil {
		t.Fatal("超过上限的写入应被拒绝")
	}
}

// TestSymlinkEscapeRejected 验证符号链接不能把路径带出数据目录（CR-034）。
func TestSymlinkEscapeRejected(t *testing.T) {
	h, root := newTestHost(t, string(Write), string(Read))

	outside := t.TempDir()
	target := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("当前环境不允许创建符号链接: %v", err)
	}

	if _, err := h.Read("a", "link.txt"); err == nil {
		t.Fatal("经符号链接读取外部文件应被拒绝")
	}
}
