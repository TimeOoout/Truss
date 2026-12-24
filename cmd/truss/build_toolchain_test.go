// 本文件（build_toolchain_test.go）：托管 Go 工具链目录跟随 Truss dataDir 的回归测试。
//
// truss: v2.6.1-alpha

package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildTargetNeedsGo(t *testing.T) {
	for _, target := range []string{"exec", "wasm", "python", ""} {
		want := target == "exec" || target == "wasm"
		if got := buildTargetNeedsGo(target); got != want {
			t.Fatalf("buildTargetNeedsGo(%q)=%v want %v", target, got, want)
		}
	}
}

func TestPythonBuildDoesNotResolveGoToolchain(t *testing.T) {
	dir := t.TempDir()
	meta := `{"name":"py-no-go","version":"1.0.0","publisher":"github.com/TimeOoout","tools":[{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.py"), []byte("print('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 故意把 dataDir 指向一个普通文件：如果 python 目标仍解析托管 Go，
	// managedGo 会失败并打印“托管工具链不可用”提示。
	badDataDir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(badDataDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	rc := runBuild([]string{"-target", "python", "-data", badDataDir, "-out", filepath.Join(t.TempDir(), "out"), dir})
	_ = w.Close()
	os.Stderr = oldStderr
	stderr, _ := io.ReadAll(r)
	_ = r.Close()

	if rc != 0 {
		t.Fatalf("python build failed: rc=%d stderr=%s", rc, stderr)
	}
	if strings.Contains(string(stderr), "托管工具链") {
		t.Fatalf("python build tried to resolve Go toolchain: %s", stderr)
	}
}

func TestManagedGoRootFollowsDataDir(t *testing.T) {
	t.Setenv("TRUSS_TOOLCHAIN_DIR", "")
	dataDir := t.TempDir()
	if got, want := managedGoRoot(dataDir), filepath.Join(dataDir, ".toolchain"); got != want {
		t.Fatalf("managedGoRoot(dataDir)=%q want %q", got, want)
	}
	custom := filepath.Join(t.TempDir(), "custom-toolchain")
	t.Setenv("TRUSS_TOOLCHAIN_DIR", custom)
	if got := managedGoRoot(dataDir); got != custom {
		t.Fatalf("explicit TRUSS_TOOLCHAIN_DIR not used: got %q want %q", got, custom)
	}
}

func TestREPLBuildForwardsDataDirWithoutAddr(t *testing.T) {
	got := hostFlagsForREPL("build", []string{"--target=wasm", "."}, "127.0.0.1:7777", "D:/data")
	want := []string{"-data", "D:/data", "--target=wasm", "."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("REPL build flags=%#v want %#v", got, want)
	}
}
