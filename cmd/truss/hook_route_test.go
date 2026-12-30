// 本文件（hook_route_test.go）：hook dispatcher 的路由优先级、子进程参数与隐式旧命令兼容测试。
//
// truss: v2.7.7-alpha

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hookArgsContain(args []string, key, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key && args[i+1] == value {
			return true
		}
	}
	return false
}

func hookEnvHas(env []string, key, value string) bool {
	for _, item := range env {
		if item == key+"="+value {
			return true
		}
	}
	return false
}

func captureHookChild(t *testing.T, code int, reply string) *hookChildInvocation {
	t.Helper()
	var captured hookChildInvocation
	old := runHookChild
	t.Cleanup(func() { runHookChild = old })
	runHookChild = func(inv hookChildInvocation) (int, error) {
		captured = inv
		if reply != "" {
			_, _ = io.WriteString(inv.Stdout, reply)
		}
		return code, nil
	}
	return &captured
}

func TestHookDispatcherUsesRegistryAndForwards(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	workspace := t.TempDir()
	project := makeTestProjectRoot(t, filepath.Join(workspace, "lienis-assistant"))
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	dataDir := filepath.Join(workspace, ".truss")
	writeTestInstance(t, exe, dataDir, workspace, project)
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q,"session_id":"s1","tool_name":"write"}`, workspace))
	captured := captureHookChild(t, 7, `{"decision":"allow"}`)
	var out, errOut bytes.Buffer
	code := runProjectHookDispatcher("claude-code", "", filepath.Join(t.TempDir(), "fallback"), bytes.NewReader(payload), &out, &errOut)
	if code != 7 {
		t.Fatalf("child exit code should pass through: code=%d stderr=%s", code, errOut.String())
	}
	if captured.Exe != exe {
		t.Fatalf("dispatch exe=%q want %q", captured.Exe, exe)
	}
	for _, pair := range [][2]string{
		{"--host", "claude-code"},
		{"--data", dataDir},
		{"--dir", project},
	} {
		if !hookArgsContain(captured.Args, pair[0], pair[1]) {
			t.Fatalf("child args missing %s %s: %v", pair[0], pair[1], captured.Args)
		}
	}
	if !hookArgsContain(captured.Args, "--route-by-session", "") && !strings.Contains(strings.Join(captured.Args, " "), "--route-by-session") {
		t.Fatalf("child must run --route-by-session: %v", captured.Args)
	}
	if !hookEnvHas(captured.Env, hookProjectRoutedEnv, "1") {
		t.Fatalf("child env missing recursion guard: %v", captured.Env)
	}
	if !bytes.Equal(captured.Stdin, payload) {
		t.Fatalf("stdin not forwarded exactly: got=%s want=%s", captured.Stdin, payload)
	}
	if out.String() != `{"decision":"allow"}` {
		t.Fatalf("stdout not forwarded: %q", out.String())
	}
}

func TestHookDispatcherExplicitConfigWinsOverRegistry(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	workspace := t.TempDir()
	project := makeTestProjectRoot(t, filepath.Join(workspace, "project"))
	registryExe := writeTestExe(t, filepath.Join(workspace, "registry.exe"))
	explicitExe := writeTestExe(t, filepath.Join(workspace, "explicit.exe"))
	registryData := filepath.Join(workspace, "registry-data")
	writeTestInstance(t, registryExe, registryData, workspace, project)
	writeDSHTestJSON(t, filepath.Join(project, "truss.project", "hook.json"), map[string]any{
		"schema":   dshHookProjectSchema,
		"trussExe": explicitExe,
		"dataDir":  "explicit-data",
	})
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q}`, project))
	captured := captureHookChild(t, 0, "")
	var out, errOut bytes.Buffer
	if code := runProjectHookDispatcher("claude-code", "", filepath.Join(t.TempDir(), "fallback"), bytes.NewReader(payload), &out, &errOut); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}
	if captured.Exe != explicitExe {
		t.Fatalf("explicit exe should win: got=%q want=%q", captured.Exe, explicitExe)
	}
	explicitData := filepath.Join(project, "explicit-data")
	if !hookArgsContain(captured.Args, "--data", explicitData) || !hookArgsContain(captured.Args, "--dir", project) {
		t.Fatalf("explicit route args wrong: %v", captured.Args)
	}
}

func TestHookDispatcherRouteWithoutExeUsesDispatcherExe(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	project := makeTestProjectRoot(t, filepath.Join(t.TempDir(), "project"))
	writeDSHTestJSON(t, filepath.Join(project, "truss.project", "hook.json"), map[string]any{
		"schema":  dshHookProjectSchema,
		"dataDir": ".truss",
	})
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q}`, project))
	captured := captureHookChild(t, 0, "")
	var out, errOut bytes.Buffer
	if code := runProjectHookDispatcher("claude-code", "", t.TempDir(), bytes.NewReader(payload), &out, &errOut); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}
	self, err := currentHookExe()
	if err != nil {
		t.Fatal(err)
	}
	if captured.Exe != self {
		t.Fatalf("missing trussExe should use dispatcher exe: got=%q want=%q", captured.Exe, self)
	}
	if !hookArgsContain(captured.Args, "--data", filepath.Join(project, ".truss")) {
		t.Fatalf("config dataDir not used: %v", captured.Args)
	}
}

func TestHookDispatcherFallbackWhenNoRoute(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	cwd := t.TempDir()
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q}`, cwd))
	fallbackData := filepath.Join(t.TempDir(), "fallback-data")
	captured := captureHookChild(t, 3, "")
	var out, errOut bytes.Buffer
	if code := runProjectHookDispatcher("claude-code", "", fallbackData, bytes.NewReader(payload), &out, &errOut); code != 3 {
		t.Fatalf("fallback exit code=%d stderr=%s", code, errOut.String())
	}
	self, err := currentHookExe()
	if err != nil {
		t.Fatal(err)
	}
	if captured.Exe != self {
		t.Fatalf("fallback exe=%q want dispatcher %q", captured.Exe, self)
	}
	if !hookArgsContain(captured.Args, "--data", fallbackData) {
		t.Fatalf("fallback dataDir not passed: %v", captured.Args)
	}
	for i, arg := range captured.Args {
		if arg == "--dir" {
			t.Fatalf("fallback without --dir must not invent --dir: %v", captured.Args[:i+2])
		}
	}
	if !bytes.Equal(captured.Stdin, payload) {
		t.Fatalf("fallback stdin changed: %s", captured.Stdin)
	}
}

func TestHookDispatcherInvalidConfigFailsClosed(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	project := makeTestProjectRoot(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(project, "truss.project", "hook.json"), []byte(`{"schema":"truss.hook-project/v1","dataDir":".truss","typo":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q}`, project))
	old := runHookChild
	called := false
	t.Cleanup(func() { runHookChild = old })
	runHookChild = func(hookChildInvocation) (int, error) {
		called = true
		return 0, nil
	}
	var out, errOut bytes.Buffer
	code := runProjectHookDispatcher("claude-code", "", t.TempDir(), bytes.NewReader(payload), &out, &errOut)
	if code != 1 || called {
		t.Fatalf("invalid config should fail before child: code=%d called=%v", code, called)
	}
	if !strings.Contains(errOut.String(), "typo") {
		t.Fatalf("stderr should explain invalid config: %s", errOut.String())
	}
}

func TestMaybeRouteHookBySessionImplicitAndGuard(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	t.Setenv(hookProjectRoutedEnv, "")
	workspace := t.TempDir()
	project := makeTestProjectRoot(t, filepath.Join(workspace, "lienis-assistant"))
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	dataDir := filepath.Join(workspace, ".truss")
	writeTestInstance(t, exe, dataDir, workspace, project)
	payload := []byte(fmt.Sprintf(`{"hook_event_name":"PreToolUse","cwd":%q,"session_id":"s2"}`, workspace))
	ev := hookEvent{HookEventName: "PreToolUse", Cwd: workspace, SessionID: "s2"}
	captured := captureHookChild(t, 0, "")
	var out, errOut bytes.Buffer
	handled, code, err := maybeRouteHookBySession(payload, ev, "claude-code", filepath.Join(t.TempDir(), "fallback"), &out, &errOut)
	if err != nil || !handled || code != 0 {
		t.Fatalf("implicit route handled=%v code=%d err=%v stderr=%s", handled, code, err, errOut.String())
	}
	if captured.Exe != exe || !hookArgsContain(captured.Args, "--data", dataDir) || !hookArgsContain(captured.Args, "--dir", project) {
		t.Fatalf("implicit route invocation wrong: exe=%q args=%v", captured.Exe, captured.Args)
	}
	// 子进程带守卫时必须跳过隐式路由，避免无限递归。
	t.Setenv(hookProjectRoutedEnv, "1")
	handled, _, err = maybeRouteHookBySession(payload, ev, "claude-code", t.TempDir(), &out, &errOut)
	if err != nil || handled {
		t.Fatalf("guarded child must skip implicit routing: handled=%v err=%v", handled, err)
	}
}

func TestMaybeRouteHookBySessionNoRouteLeavesLegacyBehavior(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	t.Setenv(hookProjectRoutedEnv, "")
	ev := hookEvent{HookEventName: "PreToolUse", Cwd: t.TempDir()}
	var out, errOut bytes.Buffer
	handled, code, err := maybeRouteHookBySession([]byte(`{}`), ev, "claude-code", t.TempDir(), &out, &errOut)
	if err != nil || handled || code != 0 {
		t.Fatalf("no route must fall through: handled=%v code=%d err=%v", handled, code, err)
	}
}
