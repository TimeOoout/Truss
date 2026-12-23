package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSessionCreatesFiles 验证会话目录与三份文件。
func TestSessionCreatesFiles(t *testing.T) {
	root := t.TempDir()
	l, err := Open(root, map[string]any{"version": "test"})
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	for _, name := range []string{"meta.json", "events.jsonl", "framework.log"} {
		if _, err := os.Stat(filepath.Join(l.Dir(), name)); err != nil {
			t.Fatalf("缺少 %s: %v", name, err)
		}
	}
	if !strings.HasPrefix(filepath.Base(l.Dir()), "20") {
		t.Fatalf("会话目录应以时间命名: %s", l.Dir())
	}
}

// TestLogWritesImmediately 验证事件立即落盘（不依赖 Close）。
func TestLogWritesImmediately(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	l.Info("plugin.install", map[string]any{"name": "a"})

	raw, err := os.ReadFile(filepath.Join(l.Dir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("读取事件文件失败: %v", err)
	}
	if !strings.Contains(string(raw), "plugin.install") {
		t.Fatalf("事件未落盘: %s", raw)
	}
	if got := l.Recent(10); len(got) != 1 || got[0].Name != "plugin.install" {
		t.Fatalf("Recent 结果不对: %+v", got)
	}
}

// TestCrashDump 验证崩溃现场包含 panic 值、栈与最近事件。
func TestCrashDump(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	l.Info("before.crash", nil)
	if err := l.Crash("boom", []byte("goroutine 1 [running]")); err != nil {
		t.Fatalf("Crash 失败: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(l.Dir(), "crash-*.json"))
	if len(matches) != 1 {
		t.Fatalf("应生成 1 个崩溃文件，实际 %d", len(matches))
	}
	raw, _ := os.ReadFile(matches[0])
	for _, want := range []string{"boom", "goroutine 1", "before.crash"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("崩溃现场缺少 %q: %s", want, raw)
		}
	}
}

// TestCloseIdempotent 验证重复关闭不报错。
func TestCloseIdempotent(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("重复 Close 应幂等: %v", err)
	}
	// 关闭后写入不应 panic
	l.Info("after.close", nil)
}
