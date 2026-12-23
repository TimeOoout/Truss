package capability

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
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

// TestWorkspaceLogicalRoot 验证 workspace: 逻辑根的授权、隔离与不可用逻辑根。
func TestWorkspaceLogicalRoot(t *testing.T) {
	pluginRoot := t.TempDir()
	wsRoot := t.TempDir()
	p := NewPolicy([]*manifest.Manifest{
		testManifest("ws", string(Read), string(Write), string(WorkspaceRead), string(WorkspaceWrite)),
		testManifest("no-ws", string(Read), string(Write)),
	})
	h := NewHost(p, func(plugin string) (string, error) { return pluginRoot, nil }, WithWorkspaceRoot(wsRoot))

	// 有 workspace.write：写到共享区，而不是插件数据目录。
	if err := h.Write("ws", "workspace:note.txt", []byte("hello")); err != nil {
		t.Fatalf("写 workspace: 失败: %v", err)
	}
	got, err := h.Read("ws", "workspace:note.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("读 workspace: 失败: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(wsRoot, "note.txt")); err != nil {
		t.Fatalf("文件应落在工作区共享区: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "note.txt")); err == nil {
		t.Fatal("workspace: 文件不应落到插件数据目录")
	}

	// 前缀缺省仍是 plugin:（已有的 fs.* 能力）。
	if err := h.Write("ws", "local.txt", []byte("x")); err != nil {
		t.Fatalf("缺省 plugin: 写入失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "local.txt")); err != nil {
		t.Fatalf("缺省 plugin: 应写到插件数据目录: %v", err)
	}

	// 只有 fs.* 的插件不能访问 workspace:。
	if _, err := h.Read("no-ws", "workspace:note.txt"); !errors.Is(err, ErrDenied) {
		t.Fatalf("未声明 workspace.read 应 ErrDenied，实际: %v", err)
	}
	if err := h.Write("no-ws", "workspace:x.txt", []byte("x")); !errors.Is(err, ErrDenied) {
		t.Fatalf("未声明 workspace.write 应 ErrDenied，实际: %v", err)
	}

	// 路径逃逸仍然被拒绝。
	if _, err := h.Read("ws", "workspace:../escape.txt"); err == nil {
		t.Fatal("workspace: 路径逃逸应被拒绝")
	}
	// 尚未提供的逻辑根返回错误（不是放行）。
	if _, err := h.Read("ws", "run:x"); err == nil {
		t.Fatal("run: 逻辑根尚未提供，应报错")
	}
}

// TestWorkspaceRootUnconfigured 验证未配置工作区时 workspace: 明确报错。
func TestWorkspaceRootUnconfigured(t *testing.T) {
	p := NewPolicy([]*manifest.Manifest{testManifest("ws", string(WorkspaceRead))})
	h := NewHost(p, func(string) (string, error) { return t.TempDir(), nil })
	if _, err := h.Read("ws", "workspace:x"); err == nil {
		t.Fatal("未配置工作区时 workspace: 应报错")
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

// TestProjectAndRunLogicalRoots 验证 project:/run: 逻辑根各自的能力、物理映射与未配置/无活动运行时报错。
func TestProjectAndRunLogicalRoots(t *testing.T) {
	pluginRoot, projectRoot, runRoot := t.TempDir(), t.TempDir(), t.TempDir()
	p := NewPolicy([]*manifest.Manifest{
		testManifest("full", string(Read), string(Write), string(ProjectRead), string(ProjectWrite), string(RunRead), string(RunWrite)),
		testManifest("plain", string(Read), string(Write)),
	})
	h := NewHost(p, func(string) (string, error) { return pluginRoot, nil },
		WithProjectRoot(projectRoot), WithRunRoot(runRoot))

	if err := h.Write("full", "project:a.txt", []byte("p")); err != nil {
		t.Fatalf("project: 写失败: %v", err)
	}
	if _, err := h.Read("full", "project:a.txt"); err != nil {
		t.Fatalf("project: 读失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectRoot, "a.txt")); err != nil {
		t.Fatalf("project: 应落到项目根: %v", err)
	}
	h.SetRunRoot(runRoot)
	if err := h.Write("full", "run:out.txt", []byte("r")); err != nil {
		t.Fatalf("run: 写失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runRoot, "out.txt")); err != nil {
		t.Fatalf("run: 应落到运行目录: %v", err)
	}
	if _, err := h.Read("plain", "project:a.txt"); !errors.Is(err, ErrDenied) {
		t.Fatalf("无 project.read 应 ErrDenied，实际 %v", err)
	}
	if _, err := h.Read("plain", "run:out.txt"); !errors.Is(err, ErrDenied) {
		t.Fatalf("无 run.read 应 ErrDenied，实际 %v", err)
	}
	if _, err := h.Read("full", "project:../x"); err == nil {
		t.Fatal("project: 逃逸应拒绝")
	}
	h.SetRunRoot("")
	if _, err := h.Read("full", "run:out.txt"); err == nil {
		t.Fatal("没有活动运行时 run: 应报错")
	}
	empty := NewHost(p, func(string) (string, error) { return pluginRoot, nil })
	if err := empty.Write("full", "project:x", []byte("x")); err == nil {
		t.Fatal("未配置项目根时 project: 应报错")
	}
}

// TestPolicyAllowlist 验证 permissions 白名单在声明能力之上再做一次拒绝；nil 白名单不限制。
func TestPolicyAllowlist(t *testing.T) {
	p := NewPolicy([]*manifest.Manifest{testManifest("a", string(Read), string(Write))},
		WithAllowlist([]string{string(Read)}))
	if err := p.Allow("a", Read); err != nil {
		t.Fatalf("白名单内的 Read 应允许: %v", err)
	}
	if err := p.Allow("a", Write); !errors.Is(err, ErrDenied) {
		t.Fatalf("白名单外的 Write 应 ErrDenied: %v", err)
	}
	open := NewPolicy([]*manifest.Manifest{testManifest("a", string(Read), string(Write))})
	if err := open.Allow("a", Write); err != nil {
		t.Fatalf("无白名单时声明即可用: %v", err)
	}
}

func TestEmptyAllowlistDeniesAll(t *testing.T) {
	p := NewPolicy([]*manifest.Manifest{testManifest("a", string(Read))}, WithAllowlist([]string{}))
	if err := p.Allow("a", Read); !errors.Is(err, ErrDenied) {
		t.Fatalf("显式空 permissions 应全拒绝: %v", err)
	}
}
