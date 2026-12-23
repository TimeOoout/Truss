package capability

import (
	"errors"
	"testing"
)

// CR-199 回归：ResetUsage 清零读写总量但保留并发句柄计数。
func TestResetUsageClearsReadWriteAndKeepsOpenHandles(t *testing.T) {
	h, _ := newTestHost(t, string(Read), string(Write))
	h.quotaMu.Lock()
	u := h.usageLocked("a")
	u.readBytes = MaxReadBytesPerPlugin
	u.writeBytes = MaxWriteBytesPerPlugin
	u.openHandles = 1
	h.quotaMu.Unlock()

	if err := h.chargeRead("a", 1); !errors.Is(err, ErrQuota) {
		t.Fatalf("限额内应读取失败，实际 %v", err)
	}
	h.ResetUsage("a")
	if err := h.chargeRead("a", 1); err != nil {
		t.Fatalf("ResetUsage 后读取应恢复: %v", err)
	}
	h.quotaMu.Lock()
	got := h.usage["a"].openHandles
	h.quotaMu.Unlock()
	if got != 1 {
		t.Fatalf("ResetUsage 不应清零 openHandles: %d", got)
	}
}
