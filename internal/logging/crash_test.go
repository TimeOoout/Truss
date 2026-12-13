package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCrashFilesDoNotOverwrite 验证同一秒内的两次崩溃不会互相覆盖（CR-087）。
func TestCrashFilesDoNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	lg, err := Open(dir, map[string]any{})
	if err != nil {
		t.Fatalf("打开日志失败: %v", err)
	}
	defer func() { _ = lg.Close() }()

	for i := 0; i < 2; i++ {
		if err := lg.Crash("boom", []byte("stack")); err != nil {
			t.Fatalf("写崩溃现场失败: %v", err)
		}
	}

	crashes := 0
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, "crash-") && strings.HasSuffix(name, ".json") {
			crashes++
			t.Logf("崩溃文件: %s", path)
		}
		return nil
	})
	if crashes != 2 {
		t.Fatalf("两次崩溃应产生两个文件，实际 %d", crashes)
	}
}
