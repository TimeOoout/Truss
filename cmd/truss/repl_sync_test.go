// 本文件（repl_sync_test.go）：REPL 与顶层 CLI/help 的同步门禁。
//
// truss: v2.7.1-alpha

package main

import (
	"strings"
	"testing"
)

func TestREPLCommandCatalogIsInSyncWithTopLevelHelp(t *testing.T) {
	helpNames := map[string]bool{}
	for _, e := range topLevelHelp {
		helpNames[e.Name] = true
		if _, ok := helpFor(e.Name); !ok {
			t.Errorf("topLevelHelp %q has no helpFor text", e.Name)
		}
		_, dispatched := replDispatch[e.Name]
		_, unavailable := replUnavailableHelp[e.Name]
		if dispatched == unavailable {
			t.Errorf("command %q must be either in replDispatch or replUnavailableHelp exactly once", e.Name)
		}
	}
	for name := range replDispatch {
		if !helpNames[name] {
			t.Errorf("replDispatch command %q is missing from topLevelHelp", name)
		}
	}
	for name, reason := range replUnavailableHelp {
		if !helpNames[name] {
			t.Errorf("unavailable command %q is missing from topLevelHelp", name)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("unavailable command %q has no reason", name)
		}
	}
	for _, name := range []string{"workbench", "goal", "version", "hook"} {
		if _, ok := replDispatch[name]; !ok {
			t.Errorf("REPL command %q must be dispatched", name)
		}
	}
	for _, name := range []string{"serve", "stop", "mcp"} {
		if _, ok := replUnavailableHelp[name]; !ok {
			t.Errorf("command %q must be explicitly marked unavailable in REPL", name)
		}
	}
}

func TestREPLHelpListsOnlySupportedCommands(t *testing.T) {
	out, code := captureStdoutCode(func() int { return runREPLHelp(nil) })
	if code != 0 {
		t.Fatalf("runREPLHelp exit=%d", code)
	}
	before, after, ok := strings.Cut(out, "请在 REPL 外运行：")
	if !ok {
		t.Fatalf("REPL help missing unavailable section:\n%s", out)
	}
	for _, name := range []string{"workbench", "goal", "version", "hook"} {
		if !strings.Contains(before, "\n  "+name+" ") {
			t.Errorf("REPL help missing supported command %q:\n%s", name, before)
		}
	}
	for _, name := range []string{"serve", "stop", "mcp"} {
		if strings.Contains(before, "\n  "+name+" ") {
			t.Errorf("REPL help lists %q as available:\n%s", name, before)
		}
		if !strings.Contains(after, "\n  "+name+" ") {
			t.Errorf("REPL help missing unavailable command %q:\n%s", name, after)
		}
	}
	if !strings.Contains(out, "不需要 `truss` 前缀") || !strings.Contains(out, "hook install") {
		t.Fatalf("REPL help lost usage hints:\n%s", out)
	}
}

func TestREPLDispatchVersionAndHostFlagInjection(t *testing.T) {
	out, code := captureStdoutCode(func() int {
		return dispatchREPL([]string{"version"}, func() {}, "127.0.0.1:7000", "D:/data")
	})
	if code != 0 || !strings.Contains(out, "truss version") {
		t.Fatalf("REPL version: code=%d out=%q", code, out)
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"workbench", []string{"-no-open"}, "-addr 127.0.0.1:7000 -data D:/data -no-open"},
		{"goal", []string{"status"}, "status -addr 127.0.0.1:7000 -data D:/data"},
		{"hook", []string{"install", "--host", "dsh"}, "install -data D:/data --host dsh"},
	}
	for _, tc := range cases {
		if got := strings.Join(hostFlagsForREPL(tc.name, tc.args, "127.0.0.1:7000", "D:/data"), " "); got != tc.want {
			t.Errorf("hostFlagsForREPL(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}
