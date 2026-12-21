package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestREPLHostFlagInjection(t *testing.T) {
	got := strings.Join(hostFlagsForREPL("plugin", []string{"install", "--builtin", "dev-workflow"}, "127.0.0.1:1", "D:/data"), " ")
	want := "install -addr 127.0.0.1:1 -data D:/data --builtin dev-workflow"
	if got != want {
		t.Fatalf("plugin flags = %q, want %q", got, want)
	}
	got = strings.Join(hostFlagsForREPL("run", []string{"list"}, "addr", "data"), " ")
	if got != "list -addr addr -data data" {
		t.Fatalf("run list flags = %q", got)
	}
	if got := hostFlagsForREPL("workflow", []string{"list"}, "addr", "data"); strings.Join(got, " ") != "list" {
		t.Fatalf("workflow 不应注入 host flags: %v", got)
	}
}

func TestREPLQuitCancelsAndUnknownFails(t *testing.T) {
	cancelled := false
	cancel := func() { cancelled = true }
	if code := dispatchREPL([]string{"quit"}, cancel, "127.0.0.1:7777", ".truss"); code != 0 || !cancelled {
		t.Fatalf("quit code=%d cancelled=%v", code, cancelled)
	}
	if code := dispatchREPL([]string{"no-such-command"}, func() {}, "127.0.0.1:7777", ".truss"); code != 2 {
		t.Fatalf("unknown repl command code=%d", code)
	}
}

func TestDaemonPathsAndStopMissing(t *testing.T) {
	data, pid, log := daemonPaths(t.TempDir())
	if filepath.Base(pid) != "truss.pid" || filepath.Base(log) != "truss.log" || !strings.HasPrefix(pid, data) {
		t.Fatalf("daemon paths 不对: %s %s %s", data, pid, log)
	}
	if code := stopHost(t.TempDir()); code != 1 {
		t.Fatalf("缺少 PID 文件应退出 1, got %d", code)
	}
}
