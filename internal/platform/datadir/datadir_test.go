// 本文件（datadir_test.go）：010 权限提示/预检回归。
//
// truss: v2.7.4-alpha

package datadir

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddHintOnlyForPermissionErrors(t *testing.T) {
	other := errors.New("some other failure")
	if got := AddHint(other, `C:\data`); got != other {
		t.Fatalf("非权限错误不应改写: %v", got)
	}
	perm := errors.New("open test: Access is denied.")
	got := AddHint(perm, `C:\data`)
	if got == nil || !strings.Contains(got.Error(), hintMarker) || !strings.Contains(got.Error(), `C:\data`) {
		t.Fatalf("权限错误应带提示: %v", got)
	}
	if again := AddHint(got, `C:\data`); again != got {
		t.Fatal("已带提示的错误不应重复追加")
	}
}

func TestPreflightWritableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".truss")
	if err := Preflight(dir); err != nil {
		t.Fatalf("可写目录应通过预检: %v", err)
	}
	// 预检不应留下测试文件/目录。
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("预检后目录应为空: %v", ents)
	}
}

func TestEnsureWritableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".truss")
	repaired, err := Ensure(dir)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if repaired {
		t.Fatal("正常目录不应触发修复")
	}
}
