package capability

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
)

func testManifest(name string, caps ...string) *manifest.Manifest {
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:         name,
			Version:      "1.0.0",
			Mode:         manifest.ModeWasm,
			Capabilities: manifest.Capabilities{Requires: caps},
		},
	}
}

func newTestHost(t *testing.T, caps ...string) (*Host, string) {
	t.Helper()
	root := t.TempDir()
	p := NewPolicy([]*manifest.Manifest{testManifest("a", caps...)})
	h := NewHost(p, func(string) (string, error) { return root, nil })
	return h, root
}

// TestDeniedWhenNotDeclared 验证未声明的能力被拒绝。
func TestDeniedWhenNotDeclared(t *testing.T) {
	h, _ := newTestHost(t)

	if _, err := h.Read("a", "x.txt"); !errors.Is(err, ErrDenied) {
		t.Fatalf("应拒绝未声明能力，实际: %v", err)
	}
}

// TestReadWriteInsideRoot 验证声明后可在数据目录内读写。
func TestReadWriteInsideRoot(t *testing.T) {
	h, root := newTestHost(t, string(Read), string(Write))

	if err := h.Write("a", "sub/x.txt", []byte("hello")); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	got, err := h.Read("a", "sub/x.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("读取失败: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "sub", "x.txt")); err != nil {
		t.Fatalf("文件不在数据目录内: %v", err)
	}
}

// TestTraversalRejected 验证路径穿越与绝对路径被拒绝。
//
// 平台差异（审计 A1）：`..\x` 在 Windows 是上跳路径，在 Unix 只是合法文件名。
// 之前把它无条件放进 bad 列表，导致 Linux 上 `go test` 失败。
func TestTraversalRejected(t *testing.T) {
	h, _ := newTestHost(t, string(Read), string(Write))

	bad := []string{"../escape.txt", "a/../../x", "/etc/passwd"}
	if runtime.GOOS == "windows" {
		bad = append(bad, `..\x`)
	}
	for _, p := range bad {
		if _, err := h.Read("a", p); err == nil {
			t.Fatalf("%q 应被拒绝", p)
		}
		if err := h.Write("a", p, []byte("x")); err == nil {
			t.Fatalf("写入 %q 应被拒绝", p)
		}
	}

	if runtime.GOOS != "windows" {
		// 反证：Unix 上它应当被当作普通文件名接受。
		if err := h.Write("a", `..\x`, []byte("ok")); err != nil {
			t.Fatalf("Unix 上 `..\\x` 是合法文件名，不应被拒绝: %v", err)
		}
	}
}
