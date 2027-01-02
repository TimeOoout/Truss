// 本文件（workbench_logs.go）：工作台专用日志源——在 http.request 洪水下保留真实事件。
//
// truss: v2.7.11-alpha

package app

import (
	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/support/logging"
)

const (
	// workbenchHTTPEvent 是宿主访问日志的事件名（见 internal/host/logging.go）。
	workbenchHTTPEvent = "http.request"
	// workbenchNonHTTPLogs 与 workbenchHTTPLogs 是单次工作台快照的采样上限。
	// 非 HTTP 事件优先保留；HTTP 访问日志只留最近一小段，打开“隐藏 HTTP 请求”开关后仍可查。
	workbenchNonHTTPLogs = 200
	workbenchHTTPLogs    = 100
)

// workbenchLogsFn 返回工作台 snapshot/SSE 使用的日志来源。
//
// 每次只扫描 logging.Logger 的内存窗口（logging.RecentCap 条），取最近最多
// workbenchNonHTTPLogs 条非 http.request 事件与最近最多 workbenchHTTPLogs 条
// http.request 事件，再按原始时间顺序（旧→新）合并返回。
//
// 为什么必须采样：工作台每 2 秒轮询/SSE 推送一次，每次都会产生 http.request；
// 如果直接取最近 200 条，真实事件（app.started / plugin.installed 等）几秒内就被
// 挤出窗口，前端默认隐藏 http.request 后页面只剩空白。采样后 HTTP 洪水只会挤掉
// 更早的 HTTP 事件，不会挤掉非 HTTP 事件。
//
// 参数 n 仅为匹配 httpapi 日志来源签名（调用方传 200）；采样上限固定，避免调用方
// 传入较小 n 时丢失真实事件。调用是只读的：Logger.Recent 内部加锁并复制切片，
// 返回的 LogEntry 也是新分配，可并发调用。日志文件与 /v1/logs 语义不受影响。
func workbenchLogsFn(lg *logging.Logger) func(int) []httpapi.LogEntry {
	return func(int) []httpapi.LogEntry {
		out := []httpapi.LogEntry{}
		if lg == nil {
			return out
		}
		events := lg.Recent(logging.RecentCap)
		if len(events) == 0 {
			return out
		}

		// 从最新往旧扫描，分别截取最近的 HTTP 与非 HTTP 事件；
		// 扫描到两类都满额即可提前结束，避免无谓遍历旧事件。
		selected := make([]logging.Event, 0, workbenchNonHTTPLogs+workbenchHTTPLogs)
		httpCount, otherCount := 0, 0
		for i := len(events) - 1; i >= 0; i-- {
			if httpCount >= workbenchHTTPLogs && otherCount >= workbenchNonHTTPLogs {
				break
			}
			ev := events[i]
			if ev.Name == workbenchHTTPEvent {
				if httpCount >= workbenchHTTPLogs {
					continue
				}
				httpCount++
			} else {
				if otherCount >= workbenchNonHTTPLogs {
					continue
				}
				otherCount++
			}
			selected = append(selected, ev)
		}

		// selected 是新→旧；倒序还原为原始时间顺序（旧→新），与 logging.Recent 一致。
		out = make([]httpapi.LogEntry, 0, len(selected))
		for i := len(selected) - 1; i >= 0; i-- {
			ev := selected[i]
			out = append(out, httpapi.LogEntry{
				TS: ev.TS.Format("15:04:05.000"), Level: ev.Level, Name: ev.Name, Fields: ev.Fields,
			})
		}
		return out
	}
}
