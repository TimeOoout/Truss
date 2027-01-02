// Package logging 负责会话日志与崩溃现场。
//
// 设计前提：**日志跑在框架进程内**。崩溃时丢数据的原因是缓冲，不是"进程在一起"——
// 每条事件写完立即 Sync，最坏只丢当前这一条。为此上一个单独的日志进程
// 需要处理 IPC、启动顺序、日志进程自己崩了怎么办，代价远大于收益。
//
// 目录结构（每个启动一个分组）：
//
//	logs/2026-12-12T12-34-56/
//	  meta.json       版本、参数、启动时间
//	  events.jsonl    结构化事件，一行一条
//	  framework.log   人读的文本
//	  crash-<ts>.json 崩溃现场（panic 栈 + 最近事件）
//
// 本文件（logging.go）：按启动时间分组的会话日志与崩溃现场。
//
// truss: v1.0.9-beta.5
package logging

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// RecentCap 是内存里保留的最近事件数上限，工作台等只读消费者可按整个窗口取数。
// 不保留全部：长期运行需要内存有界。
//
// 崩溃现场只写其中最近 crashRecentCap 条（见 Crash），避免 crash 文件随窗口膨胀。
const (
	RecentCap      = 2000
	recentCap      = RecentCap
	crashRecentCap = 200
)

// maxFileBytes 是单个事件文件的上限。超过就轮转，
// 否则一次长跑会把 events.jsonl 写成几百 MB，谁都不想打开它。
const maxFileBytes = 8 << 20

// Event 是一条日志事件。
type Event struct {
	TS     time.Time      `json:"ts"`
	Level  string         `json:"level"`
	Name   string         `json:"name"`
	Fields map[string]any `json:"fields,omitempty"`
}

// Logger 是一次运行的日志会话。
type Logger struct {
	dir string

	mu     sync.Mutex
	events *os.File
	text   *os.File
	// recent 是固定容量的环形窗口：未满时按时间顺序追加；满后循环覆盖最旧事件，
	// 内存占用固定为 recentCap 条，不会随长期运行增长。
	recent    []Event
	recentPos int // 窗口满后指向最旧事件（下一次覆盖位置）
	seq       int
	bytes     int64
	closed    bool
}

// Open 创建一个新会话目录。
func Open(root string, meta map[string]any) (*Logger, error) {
	session := time.Now().Format("2006-01-02T15-04-05")
	dir := filepath.Join(root, session)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("logging: 创建会话目录失败: %w", err)
	}

	events, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("logging: 打开事件文件失败: %w", err)
	}
	var written int64
	if st, err := events.Stat(); err == nil {
		written = st.Size()
	}
	text, err := os.OpenFile(filepath.Join(dir, "framework.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		_ = events.Close()
		return nil, fmt.Errorf("logging: 打开文本日志失败: %w", err)
	}

	// meta 记录"这次运行是什么环境"，崩溃后能对上号。
	if meta == nil {
		meta = map[string]any{}
	}
	meta["startedAt"] = time.Now().UTC().Format(time.RFC3339)
	raw, _ := json.MarshalIndent(meta, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "meta.json"), raw, 0o644)

	return &Logger{dir: dir, events: events, text: text, seq: 1, bytes: written, recent: make([]Event, 0, recentCap)}, nil
}

// Dir 返回会话目录。
func (l *Logger) Dir() string { return l.dir }

// Log 记录一条事件。写入后立即同步，保证崩溃前的事件不会停在缓冲区。
func (l *Logger) Log(level, name string, fields map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}

	ev := Event{TS: time.Now().UTC(), Level: level, Name: name, Fields: fields}

	if raw, err := json.Marshal(ev); err == nil {
		line := append(raw, '\n')
		// 超过单文件上限就轮转，避免长期运行写成一个巨大的文件。
		if l.events == nil || l.bytes+int64(len(line)) > maxFileBytes {
			l.rotateLocked()
		}
		if l.events == nil {
			return
		}
		if n, err := l.events.Write(line); err == nil {
			l.bytes += int64(n)
		}
		// Sync 是这里的核心：不 Sync 就等于在用缓冲区，崩溃会丢。
		_ = l.events.Sync()
	}

	// 人读版本：时间 + 级别 + 事件名 + 键值对。
	var b strings.Builder
	fmt.Fprintf(&b, "%s %-5s %s", ev.TS.Format("15:04:05.000"), strings.ToUpper(level), name)
	for k, v := range fields {
		fmt.Fprintf(&b, " %s=%v", k, v)
	}
	_, _ = l.text.WriteString(b.String() + "\n")
	_ = l.text.Sync()

	if len(l.recent) < recentCap {
		l.recent = append(l.recent, ev)
	} else {
		// 窗口已满：覆盖最旧事件并前移起点。固定容量环形缓冲，O(1) 且内存有界。
		l.recent[l.recentPos] = ev
		l.recentPos = (l.recentPos + 1) % recentCap
	}
}

// Info 记录普通事件。
func (l *Logger) Info(name string, fields map[string]any) { l.Log("info", name, fields) }

// Error 记录错误事件。
func (l *Logger) Error(name string, fields map[string]any) { l.Log("error", name, fields) }

// Recent 返回最近 n 条事件（按时间从旧到新）；n <= 0 返回窗口内全部事件。
// 返回的是副本，调用方可以安全持有；事件字段本身按只读约定共享。
func (l *Logger) Recent(n int) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()

	total := len(l.recent)
	if n <= 0 || n > total {
		n = total
	}
	if n == 0 {
		return nil
	}
	if total < recentCap {
		return append([]Event(nil), l.recent[total-n:]...)
	}
	// 窗口已满：recentPos 指向最旧事件，按环形顺序取最后 n 条（旧→新）。
	start := l.recentPos + recentCap - n
	if start >= recentCap {
		start -= recentCap
	}
	out := make([]Event, n)
	for i := 0; i < n; i++ {
		out[i] = l.recent[(start+i)%recentCap]
	}
	return out
}

// Crash 写崩溃现场：panic 值、栈、最近事件。
//
// 单独一个文件而不是塞进 events.jsonl：崩溃现场是一次性的、体积大，
// 混在事件流里会让正常日志变得难读。
func (l *Logger) Crash(v any, stack []byte) error {
	snapshot := struct {
		At     time.Time `json:"at"`
		Panic  string    `json:"panic"`
		Stack  string    `json:"stack"`
		Recent []Event   `json:"recent"`
	}{
		At:     time.Now().UTC(),
		Panic:  fmt.Sprint(v),
		Stack:  string(stack),
		Recent: l.Recent(crashRecentCap),
	}

	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("logging: 序列化崩溃现场失败: %w", err)
	}

	// 时间戳 + 随机后缀：Windows 时钟精度约 15ms，同一时刻两次 panic
	// 会拿到相同的时间串，只靠纳秒仍然会互相覆盖（CR-087）。
	ts := time.Now().Format("20060102-150405.000000000")
	f, err := os.CreateTemp(l.dir, "crash-"+ts+"-*.json")
	if err != nil {
		return fmt.Errorf("logging: 创建崩溃现场失败: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return fmt.Errorf("logging: 写崩溃现场失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("logging: 关闭崩溃现场失败: %w", err)
	}
	return nil
}

// rotateLocked 切换到一个新的事件文件。调用方必须持有锁。
func (l *Logger) rotateLocked() {
	if l.events != nil {
		_ = l.events.Close()
	}

	l.seq++
	name := fmt.Sprintf("events-%d.jsonl", l.seq)
	f, err := os.OpenFile(filepath.Join(l.dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		// 轮转失败：置 nil 让下一条日志重试，否则会一直往已关闭的句柄里写（CR-087）。
		l.events = nil
		return
	}
	l.events = f
	l.bytes = 0
}

// Close 关闭文件句柄。
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true

	err1 := l.events.Close()
	err2 := l.text.Close()
	if err1 != nil {
		return err1
	}
	return err2
}
