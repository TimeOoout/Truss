// 本文件（status_note_test.go）：011 回归——pending 状态带有按需启动说明，而不是像卡死。
//
// truss: v2.7.4-alpha

package scheduler

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func TestPendingStatusHasNote(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{mk("a")}, factoryOf(r))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	list := s.Status()
	if len(list) != 1 || list[0].State != StatePending {
		t.Fatalf("未打开前应为 pending: %+v", list)
	}
	if list[0].Note == "" || list[0].Error != "" {
		t.Fatalf("pending 应有说明且不是错误: %+v", list[0])
	}
}
