// 本文件（build_toolchain_test.go）：托管 Go 工具链目录跟随 Truss dataDir 的回归测试。
//
// truss: v2.6.1-alpha

package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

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
