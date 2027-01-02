// 本文件（workbench_logs_test.go）：0117 工作台日志源的 HTTP 回归。
//
// 覆盖：WorkbenchDeps.Logs 优先于全局 deps.logs、nil 时回退、/v1/logs 仍走全局源、
// http.request 洪水下 snapshot 与 SSE 仍包含非 HTTP 真实事件。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// wbLogsTestRouter 以管理员令牌可直连的方式装配工作台路由。
func wbLogsTestRouter(t *testing.T, snapshot func() (any, error), wb WorkbenchDeps, fallback func(int) []LogEntry) *httptest.Server {
	t.Helper()
	wb.DataDir = t.TempDir()
	wb.Snapshot = snapshot
	opts := []Option{WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(wb)}
	if fallback != nil {
		opts = append(opts, WithLogs(fallback))
	}
	srv := httptest.NewServer(NewRouter("test", opts...))
	t.Cleanup(srv.Close)
	return srv
}

// wbLogsTestSnapshot 请求工作台快照并解出 logs 字段。
func wbLogsTestSnapshot(t *testing.T, srv *httptest.Server) (int, []LogEntry) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/workbench/snapshot", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Truss-Token", "admin")
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var snap struct {
		Logs []LogEntry `json:"logs"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
			t.Fatalf("解析 snapshot 失败: %v", err)
		}
	}
	return resp.StatusCode, snap.Logs
}

// wbLogsTestFlood 构造 500 条 http.request 包住 3 条真实事件的原始日志。
// 最后 200 条全部是 http.request（与真实宿主旧窗口观测一致）。
func wbLogsTestFlood() []LogEntry {
	out := make([]LogEntry, 0, 503)
	add := func(name string, seq int) {
		out = append(out, LogEntry{
			TS: "10:00:00.000", Level: "info", Name: name,
			Fields: map[string]any{"seq": seq, "method": "GET", "path": "/v1/workbench/snapshot", "ms": 1},
		})
	}
	add("app.started", 0)
	for i := 0; i < 250; i++ {
		add("http.request", len(out))
	}
	add("plugin.installed", len(out))
	add("workflow.finished", len(out))
	for i := 0; i < 250; i++ {
		add("http.request", len(out))
	}
	return out
}

// wbLogsTestSample 在工作台路由测试里模拟 app 的采样口径：
// 最近最多 200 条非 http.request + 最近最多 100 条 http.request，按原始时间顺序合并。
func wbLogsTestSample(all []LogEntry) func(int) []LogEntry {
	return func(int) []LogEntry {
		selected := make([]LogEntry, 0, 300)
		httpCount, otherCount := 0, 0
		for i := len(all) - 1; i >= 0; i-- {
			entry := all[i]
			if entry.Name == "http.request" {
				if httpCount >= 100 {
					continue
				}
				httpCount++
			} else {
				if otherCount >= 200 {
					continue
				}
				otherCount++
			}
			selected = append(selected, entry)
		}
		out := make([]LogEntry, 0, len(selected))
		for i := len(selected) - 1; i >= 0; i-- {
			out = append(out, selected[i])
		}
		return out
	}
}

// TestWorkbenchSnapshotPrefersWorkbenchLogs 验证 WorkbenchDeps.Logs 优先且传 200；
// 同时确认 /v1/logs 仍走全局 deps.logs，不被工作台专用源替换。
func TestWorkbenchSnapshotPrefersWorkbenchLogs(t *testing.T) {
	var preferredN, fallbackCalls, fallbackN atomic.Int32
	preferred := []LogEntry{
		{TS: "10:00:00.000", Level: "info", Name: "app.started", Fields: map[string]any{"seq": 0}},
		{TS: "10:00:00.100", Level: "info", Name: "http.request", Fields: map[string]any{"seq": 1}},
	}
	srv := wbLogsTestRouter(t,
		func() (any, error) { return map[string]any{"marker": "ok"}, nil },
		WorkbenchDeps{Logs: func(n int) []LogEntry {
			preferredN.Store(int32(n))
			return preferred
		}},
		func(n int) []LogEntry {
			fallbackCalls.Add(1)
			fallbackN.Store(int32(n))
			return []LogEntry{{TS: "00:00:00.000", Level: "info", Name: "fallback.event"}}
		})

	code, logs := wbLogsTestSnapshot(t, srv)
	if code != http.StatusOK {
		t.Fatalf("snapshot 状态码 = %d", code)
	}
	if len(logs) != 2 || logs[0].Name != "app.started" || logs[1].Name != "http.request" {
		t.Fatalf("snapshot 应优先使用 WorkbenchDeps.Logs，实际 %+v", logs)
	}
	if got := preferredN.Load(); got != 200 {
		t.Fatalf("工作台日志源应收到 n=200，实际 %d", got)
	}
	if got := fallbackCalls.Load(); got != 0 {
		t.Fatalf("优先使用工作台日志源时不应调用全局 deps.logs，实际调用 %d 次", got)
	}

	// /v1/logs 仍使用全局 deps.logs（含 lines 参数透传）。
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/logs?lines=7", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Truss-Token", "admin")
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload struct {
		Events []LogEntry `json:"events"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("解析 /v1/logs 失败: %v", err)
	}
	if resp.StatusCode != http.StatusOK || len(payload.Events) != 1 || payload.Events[0].Name != "fallback.event" {
		t.Fatalf("/v1/logs 应继续返回全局日志源，状态码 %d，内容 %+v", resp.StatusCode, payload.Events)
	}
	if got := fallbackN.Load(); got != 7 {
		t.Fatalf("/v1/logs 应把 lines 作为 n 传给全局日志源，实际 %d", got)
	}
	if got := preferredN.Load(); got != 200 {
		t.Fatalf("/v1/logs 不应调用工作台日志源，preferred n=%d", got)
	}
}

// TestWorkbenchSnapshotFallsBackToGlobalLogs 验证未注入 WorkbenchDeps.Logs 时回退 deps.logs(200)。
func TestWorkbenchSnapshotFallsBackToGlobalLogs(t *testing.T) {
	var fallbackN atomic.Int32
	srv := wbLogsTestRouter(t,
		func() (any, error) { return map[string]any{"marker": "ok"}, nil },
		WorkbenchDeps{},
		func(n int) []LogEntry {
			fallbackN.Store(int32(n))
			return []LogEntry{{TS: "00:00:00.000", Level: "info", Name: "fallback.event"}}
		})

	code, logs := wbLogsTestSnapshot(t, srv)
	if code != http.StatusOK {
		t.Fatalf("snapshot 状态码 = %d", code)
	}
	if len(logs) != 1 || logs[0].Name != "fallback.event" {
		t.Fatalf("nil 工作台日志源时应回退全局 deps.logs，实际 %+v", logs)
	}
	if got := fallbackN.Load(); got != 200 {
		t.Fatalf("回退时全局日志源应收到 n=200，实际 %d", got)
	}
}

// TestWorkbenchSnapshotLogsSurviveHTTPRequestFlood 验证 http.request 洪水下
// snapshot.logs 仍是混合事件且包含非 HTTP 真实事件，并按原始时间顺序排列。
func TestWorkbenchSnapshotLogsSurviveHTTPRequestFlood(t *testing.T) {
	all := wbLogsTestFlood()
	srv := wbLogsTestRouter(t,
		func() (any, error) { return map[string]any{"marker": "ok"}, nil },
		WorkbenchDeps{Logs: wbLogsTestSample(all)},
		nil)

	code, logs := wbLogsTestSnapshot(t, srv)
	if code != http.StatusOK {
		t.Fatalf("snapshot 状态码 = %d", code)
	}
	counts := map[string]int{}
	prevSeq := -1.0
	for i, entry := range logs {
		counts[entry.Name]++
		seq, ok := entry.Fields["seq"].(float64)
		if !ok {
			t.Fatalf("第 %d 条缺少 seq 字段: %+v", i, entry)
		}
		if seq <= prevSeq {
			t.Fatalf("snapshot.logs 应按原始时间顺序（旧→新）：第 %d 条 seq=%v，前一条 seq=%v", i, seq, prevSeq)
		}
		prevSeq = seq
	}
	for _, want := range []string{"app.started", "plugin.installed", "workflow.finished"} {
		if counts[want] != 1 {
			t.Fatalf("http.request 洪水下 snapshot.logs 应仍含 %s，实际计数 %d（全部 %v）", want, counts[want], counts)
		}
	}
	if counts["http.request"] != 100 {
		t.Fatalf("snapshot.logs 应只保留最近 100 条 http.request，实际 %d", counts["http.request"])
	}
	if len(logs) != 103 {
		t.Fatalf("snapshot.logs 应为 3 条真实事件 + 100 条 HTTP 事件，实际 %d", len(logs))
	}
}

// TestWorkbenchEventsPrefersWorkbenchLogs 验证 SSE send() 同样优先使用 WorkbenchDeps.Logs。
func TestWorkbenchEventsPrefersWorkbenchLogs(t *testing.T) {
	var preferredN, fallbackCalls atomic.Int32
	srv := wbLogsTestRouter(t,
		func() (any, error) { return map[string]any{"marker": "sse"}, nil },
		WorkbenchDeps{Logs: func(n int) []LogEntry {
			preferredN.Store(int32(n))
			return []LogEntry{
				{TS: "10:00:00.000", Level: "info", Name: "app.started"},
				{TS: "10:00:00.100", Level: "info", Name: "http.request"},
			}
		}},
		func(int) []LogEntry {
			fallbackCalls.Add(1)
			return []LogEntry{{TS: "00:00:00.000", Level: "info", Name: "fallback.event"}}
		})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/workbench/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Truss-Token", "admin")
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	var data string
	for i := 0; i < 20; i++ {
		line, rerr := br.ReadString('\n')
		if rerr != nil {
			t.Fatalf("读取 SSE 事件失败: %v", rerr)
		}
		if strings.HasPrefix(line, "data: ") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			break
		}
	}
	cancel()
	if data == "" {
		t.Fatal("未收到 SSE snapshot 数据")
	}
	var snap struct {
		Logs []LogEntry `json:"logs"`
	}
	if err := json.Unmarshal([]byte(data), &snap); err != nil {
		t.Fatalf("解析 SSE snapshot 失败: %v", err)
	}
	if len(snap.Logs) != 2 || snap.Logs[0].Name != "app.started" || snap.Logs[1].Name != "http.request" {
		t.Fatalf("SSE snapshot 应优先使用 WorkbenchDeps.Logs，实际 %+v", snap.Logs)
	}
	if got := preferredN.Load(); got != 200 {
		t.Fatalf("SSE 工作台日志源应收到 n=200，实际 %d", got)
	}
	if got := fallbackCalls.Load(); got != 0 {
		t.Fatalf("SSE 优先使用工作台日志源时不应调用全局 deps.logs，实际 %d 次", got)
	}
}
