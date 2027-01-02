// 本文件（workbench_logs_test.go）：0117 工作台专用日志源采样口径回归。
//
// 覆盖：http.request 洪水下真实事件仍保留、非 HTTP/HTTP 各自上限、
// 原始时间顺序、空/null 源安全、并发读与写日志无数据竞争。
//
// truss: v2.7.11-alpha

package app

import (
	"testing"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/support/logging"
)

func openWorkbenchLogsTestLogger(t *testing.T) *logging.Logger {
	t.Helper()
	lg, err := logging.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("Open 日志失败: %v", err)
	}
	t.Cleanup(func() { _ = lg.Close() })
	return lg
}

func workbenchTestSeq(t *testing.T, entry httpapi.LogEntry) int {
	t.Helper()
	switch v := entry.Fields["seq"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	default:
		t.Fatalf("日志 %s 缺少 seq 字段: %#v", entry.Name, entry.Fields)
		return 0
	}
}

// TestWorkbenchLogsPreserveRealEventsUnderHTTPFlood 复现真实宿主观测：
// 500 条 http.request 包住 app.started / plugin.installed / workflow.finished。
// 旧实现 recentCap=200 + Recent(200) 只剩 HTTP，前端隐藏 http.request 后页面空白。
func TestWorkbenchLogsPreserveRealEventsUnderHTTPFlood(t *testing.T) {
	lg := openWorkbenchLogsTestLogger(t)
	seq := 0
	logEvent := func(name string) {
		lg.Info(name, map[string]any{"seq": seq})
		seq++
	}

	logEvent("app.started")
	for i := 0; i < 250; i++ {
		logEvent("http.request")
	}
	logEvent("plugin.installed")
	logEvent("workflow.finished")
	for i := 0; i < 250; i++ {
		logEvent("http.request")
	}

	// 前提：旧的 Recent(200) 窗口此刻全部是 http.request。
	raw := lg.Recent(200)
	if len(raw) != 200 {
		t.Fatalf("Recent(200) 应返回 200 条，实际 %d", len(raw))
	}
	for _, ev := range raw {
		if ev.Name != "http.request" {
			t.Fatalf("测试前提不成立：最近 200 条里出现了非 HTTP 事件 %s", ev.Name)
		}
	}

	got := workbenchLogsFn(lg)(200)
	counts := map[string]int{}
	prevSeq := -1
	for i, entry := range got {
		if len(entry.TS) != len("15:04:05.000") {
			t.Fatalf("第 %d 条 TS 格式不对: %q", i, entry.TS)
		}
		if entry.Level == "" {
			t.Fatalf("第 %d 条缺少 level: %+v", i, entry)
		}
		cur := workbenchTestSeq(t, entry)
		if cur <= prevSeq {
			t.Fatalf("合并结果应按原始时间顺序（旧→新）：第 %d 条 seq=%d，前一条 seq=%d", i, cur, prevSeq)
		}
		prevSeq = cur
		counts[entry.Name]++
	}
	for _, want := range []string{"app.started", "plugin.installed", "workflow.finished"} {
		if counts[want] != 1 {
			t.Fatalf("HTTP 洪水下应保留非 HTTP 事件 %s，实际计数 %d（全部计数 %v）", want, counts[want], counts)
		}
	}
	if counts["http.request"] != workbenchHTTPLogs {
		t.Fatalf("HTTP 事件应只保留最近 %d 条，实际 %d", workbenchHTTPLogs, counts["http.request"])
	}
	if len(got) != 3+workbenchHTTPLogs {
		t.Fatalf("合并后应返回 3 条真实事件 + %d 条 HTTP 事件，实际 %d", workbenchHTTPLogs, len(got))
	}
	// 真实事件字段原样透传。
	if got[0].Name != "app.started" || workbenchTestSeq(t, got[0]) != 0 {
		t.Fatalf("首条应为 app.started(seq=0)，实际 %+v", got[0])
	}
}

// TestWorkbenchLogsKeepLatestNonHTTPWithinLimit 验证非 HTTP 事件超过 200 时只保留最近 200 条。
func TestWorkbenchLogsKeepLatestNonHTTPWithinLimit(t *testing.T) {
	lg := openWorkbenchLogsTestLogger(t)
	total := workbenchNonHTTPLogs + 25
	for i := 0; i < total; i++ {
		lg.Info("workflow.event", map[string]any{"seq": i})
	}
	for i := 0; i < 5; i++ {
		lg.Info("http.request", map[string]any{"seq": total + i})
	}

	got := workbenchLogsFn(lg)(200)
	if len(got) != workbenchNonHTTPLogs+5 {
		t.Fatalf("应返回 %d 条非 HTTP + 5 条 HTTP，实际 %d", workbenchNonHTTPLogs, len(got))
	}
	if got[0].Name != "workflow.event" || workbenchTestSeq(t, got[0]) != 25 {
		t.Fatalf("应保留最近 %d 条非 HTTP 事件（seq 从 25 开始），首条实际 %+v", workbenchNonHTTPLogs, got[0])
	}
	if last := got[len(got)-1]; last.Name != "http.request" || workbenchTestSeq(t, last) != total+4 {
		t.Fatalf("最后一条应为最新 HTTP 事件 seq=%d，实际 %+v", total+4, last)
	}
	prevSeq := -1
	for i, entry := range got {
		cur := workbenchTestSeq(t, entry)
		if cur <= prevSeq {
			t.Fatalf("顺序不对：第 %d 条 seq=%d，前一条 seq=%d", i, cur, prevSeq)
		}
		prevSeq = cur
	}
}

// TestWorkbenchLogsNilAndEmptySources 验证没有日志源/没有事件时返回空切片而不是 nil。
func TestWorkbenchLogsNilAndEmptySources(t *testing.T) {
	if got := workbenchLogsFn(nil)(200); got == nil || len(got) != 0 {
		t.Fatalf("nil logger 应返回空切片，实际 %#v", got)
	}
	lg := openWorkbenchLogsTestLogger(t)
	if got := workbenchLogsFn(lg)(200); got == nil || len(got) != 0 {
		t.Fatalf("空日志应返回空切片，实际 %#v", got)
	}
}

// TestWorkbenchLogsSourceConcurrentWithLogging 验证 snapshot 采样与并发写日志无数据竞争
// （配合 go test -race 运行）。
func TestWorkbenchLogsSourceConcurrentWithLogging(t *testing.T) {
	lg := openWorkbenchLogsTestLogger(t)
	source := workbenchLogsFn(lg)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 60; i++ {
			lg.Info("http.request", map[string]any{"seq": i, "method": "GET", "path": "/v1/workbench/snapshot"})
			lg.Info("workflow.tick", map[string]any{"seq": i})
		}
	}()
	for i := 0; i < 30; i++ {
		if got := source(200); len(got) > workbenchNonHTTPLogs+workbenchHTTPLogs {
			t.Fatalf("采样超过上限: %d", len(got))
		}
	}
	<-done
	if got := source(200); len(got) == 0 {
		t.Fatal("并发写日志后应能采样到事件")
	}
}
