package app

import (
	"github.com/TimeOoout/truss/internal/host"
	"net"
	"testing"
)

// TestListenWithFallbackSkipsBusyPort 验证端口被占用时会顺延（而不是启动失败）。
func TestListenWithFallbackSkipsBusyPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占用端口失败: %v", err)
	}
	defer func() { _ = busy.Close() }()

	ln, addr, err := host.ListenWithFallback(busy.Addr().String())
	if err != nil {
		t.Fatalf("应顺延成功，实际 %v", err)
	}
	defer func() { _ = ln.Close() }()

	if addr == busy.Addr().String() {
		t.Fatalf("应换一个端口，实际仍是 %s", addr)
	}
}

// TestLockDataDirRejectsSecondInstance 验证同一数据目录只能有一个实例。
func TestLockDataDirRejectsSecondInstance(t *testing.T) {
	dir := t.TempDir()

	unlock, err := host.LockDataDir(dir)
	if err != nil {
		t.Fatalf("第一次加锁失败: %v", err)
	}
	if _, err := host.LockDataDir(dir); err == nil {
		t.Fatal("第二个实例应被拒绝")
	}

	unlock()
	if _, err := host.LockDataDir(dir); err != nil {
		t.Fatalf("释放后应能重新加锁: %v", err)
	}
}
