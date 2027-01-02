package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// recentWindowSeq 从事件字段取 seq（JSON 反序列化后是 float64，内存里是 int）。
func recentWindowSeq(t *testing.T, ev Event) int {
	t.Helper()
	switch v := ev.Fields["seq"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	default:
		t.Fatalf("事件 %s 缺少 seq 字段: %#v", ev.Name, ev.Fields)
		return 0
	}
}

// TestRecentWindowKeepsMoreThan200InOrder 验证内存窗口不再被 200 截断，且 Recent 保持旧→新顺序。
func TestRecentWindowKeepsMoreThan200InOrder(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	const total = 260 // 超过旧的 200 条上限
	for i := 0; i < total; i++ {
		l.Info("evt.order", map[string]any{"seq": i})
	}

	got := l.Recent(1000)
	if len(got) != total {
		t.Fatalf("Recent(1000) 应返回全部 %d 条，实际 %d", total, len(got))
	}
	for i, ev := range got {
		if ev.Name != "evt.order" || recentWindowSeq(t, ev) != i {
			t.Fatalf("Recent 顺序不对：第 %d 条 = %+v", i, ev)
		}
	}

	tail := l.Recent(10)
	if len(tail) != 10 || recentWindowSeq(t, tail[0]) != total-10 || recentWindowSeq(t, tail[len(tail)-1]) != total-1 {
		t.Fatalf("Recent(10) 应返回最新 10 条: %+v", tail)
	}
	if all := l.Recent(0); len(all) != total {
		t.Fatalf("Recent(0) 应返回窗口内全部事件，实际 %d", len(all))
	}
}

// TestRecentWindowIsBounded 验证保留窗口有上限：超过上限后只保留最新的 recentCap 条。
func TestRecentWindowIsBounded(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	total := recentCap + 17
	for i := 0; i < total; i++ {
		l.Info("evt.window", map[string]any{"seq": i})
	}

	got := l.Recent(recentCap + 100)
	if len(got) != recentCap {
		t.Fatalf("窗口应截断到 %d 条，实际 %d", recentCap, len(got))
	}
	if first := recentWindowSeq(t, got[0]); first != total-recentCap {
		t.Fatalf("窗口第一条应为 seq=%d，实际 %d", total-recentCap, first)
	}
	for i := 1; i < len(got); i++ {
		if prev, cur := recentWindowSeq(t, got[i-1]), recentWindowSeq(t, got[i]); cur != prev+1 {
			t.Fatalf("窗口内顺序不连续：第 %d 条 seq=%d，前一条 seq=%d", i, cur, prev)
		}
	}
	if last := recentWindowSeq(t, got[len(got)-1]); last != total-1 {
		t.Fatalf("窗口最后一条应为最新事件 seq=%d，实际 %d", total-1, last)
	}
	if all := l.Recent(0); len(all) != recentCap {
		t.Fatalf("Recent(0) 也不应超过窗口上限 %d，实际 %d", recentCap, len(all))
	}
}

// TestCrashRecentSnapshotLimitedTo200 验证崩溃现场只写最近 200 条，不随内存窗口膨胀。
func TestCrashRecentSnapshotLimitedTo200(t *testing.T) {
	l, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	defer l.Close()

	const total = 260
	for i := 0; i < total; i++ {
		l.Info("evt.crash", map[string]any{"seq": i})
	}
	if err := l.Crash("boom", []byte("goroutine 1 [running]")); err != nil {
		t.Fatalf("Crash 失败: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(l.Dir(), "crash-*.json"))
	if len(matches) != 1 {
		t.Fatalf("应生成 1 个崩溃文件，实际 %d", len(matches))
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("读取崩溃文件失败: %v", err)
	}
	var snap struct {
		Recent []Event `json:"recent"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("解析崩溃文件失败: %v", err)
	}
	if len(snap.Recent) != crashRecentCap {
		t.Fatalf("崩溃现场 recent 应截断到 %d 条，实际 %d", crashRecentCap, len(snap.Recent))
	}
	if crashRecentCap > recentCap {
		t.Fatalf("崩溃现场保留数 %d 不应超过内存窗口 %d", crashRecentCap, recentCap)
	}
	if first := recentWindowSeq(t, snap.Recent[0]); first != total-crashRecentCap {
		t.Fatalf("崩溃现场第一条应为 seq=%d，实际 %d", total-crashRecentCap, first)
	}
	if last := recentWindowSeq(t, snap.Recent[len(snap.Recent)-1]); last != total-1 {
		t.Fatalf("崩溃现场最后一条应为最新事件 seq=%d，实际 %d", total-1, last)
	}
}
