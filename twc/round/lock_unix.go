//go:build !windows

// 本文件（lock_unix.go）：round state 的 OS 文件锁（进程退出自动释放，CR-157）。
//
// truss: v2.6.2-alpha
package round

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func acquireRoundLock(stateDir string) (func(), error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(stateDir, "rounds.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, fmt.Errorf("round state 被其它会话锁定（%s），稍后重试", path)
		}
		time.Sleep(15 * time.Millisecond)
	}
}
