// 本文件（logs.go）：GET /v1/logs 最近事件查询。
//
// 技术路线：从 logging.Logger 的环形缓存取最近 N 行，不读历史文件。
//
// truss: v2.0.0-alpha

package httpapi

import "net/http"

// LogEntry 是对外的日志条目形状（与 logging.Event 对齐，但不暴露内部类型）。
type LogEntry struct {
	TS     string         `json:"ts"`
	Level  string         `json:"level"`
	Name   string         `json:"name"`
	Fields map[string]any `json:"fields,omitempty"`
}

// handleLogs 返回最近的事件，供演示页展示"谁在什么时候做了什么"。
//
// 只读、只返回内存里最近的 N 条：不读整个文件、不提供写入口。
func handleLogs(recent func(int) []LogEntry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if recent == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error": "日志未接入",
			})
			return
		}
		n := 50
		if v := r.URL.Query().Get("lines"); v != "" {
			if parsed, ok := atoiSafe(v); ok {
				n = parsed
			}
		}
		if n > 500 {
			n = 500
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": recent(n)})
	}
}

// atoiSafe 是只接受正整数的轻量解析：避免为一行代码引入 strconv 之外的东西。
func atoiSafe(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return 0, false
		}
	}
	return n, n > 0
}
