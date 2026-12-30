// 本文件（dshroute_test.go）：路由配置解析/优先级、路径校验与 dispatcher 的直接单测。
//
// truss: v2.7.9-alpha

package dshroute

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDSHRouteFile(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverRoutePrecedenceAndValidation(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	projectHook := filepath.Join(root, "truss.project", HookProjectFile)
	workspaceHook := filepath.Join(root, ".truss", HookProjectFile)
	writeDSHRouteFile(t, projectHook, []byte(`{"schema":"truss.hook-project/v1","dataDir":"project-data","mcp":{"enabled":false}}`))
	writeDSHRouteFile(t, workspaceHook, []byte(`{"schema":"truss.hook-project/v1","dataDir":"workspace-data"}`))

	route, err := DiscoverRoute(root)
	if err != nil {
		t.Fatal(err)
	}
	if route == nil || route.DataDir != filepath.Join(root, "project-data") || route.MCPEnabled || route.ProjectDir != root {
		t.Fatalf("project hook should win: %+v", route)
	}
	if err := os.Remove(projectHook); err != nil {
		t.Fatal(err)
	}
	route, err = DiscoverRoute(root)
	if err != nil {
		t.Fatal(err)
	}
	if route == nil || route.DataDir != filepath.Join(root, "workspace-data") || !route.MCPEnabled {
		t.Fatalf("workspace hook fallback: %+v", route)
	}
	// 非法/未知字段 fail-closed，不静默回落。
	writeDSHRouteFile(t, projectHook, []byte(`{"schema":"truss.hook-project/v1","dataDir":"x","unknown":true}`))
	if _, err := DiscoverRoute(root); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("unknown field should fail, got %v", err)
	}
}

func TestPathWithinAndRouteConfigValue(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !PathWithin(base, sub) || !PathWithin(base, base) || PathWithin(sub, base) {
		t.Fatalf("PathWithin unexpected for %q %q", base, sub)
	}
	if got := RouteConfigValue(base, sub); got != "sub" {
		t.Fatalf("RouteConfigValue=%q want sub", got)
	}
}

func TestDispatcherBuildsChildInvocationAndForwardsCode(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "truss.exe")
	data := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]any{
		"schema": HookProjectSchema, "trussExe": exe, "dataDir": data,
	})
	writeDSHRouteFile(t, filepath.Join(proj, "truss.project", HookProjectFile), cfg)

	payload := []byte(`{"cwd":` + mustJSON(proj) + `}`)
	var got HookChildInvocation
	code := RunProjectHookDispatcher("claude-code", "", "fallback", "fallback", bytes.NewReader(payload), io.Discard, io.Discard,
		func(inv HookChildInvocation) (int, error) { got = inv; return 7, nil })
	if code != 7 {
		t.Fatalf("dispatcher code=%d want 7", code)
	}
	if got.Exe != exe || !argsContain(got.Args, "--route-by-session") || !argsContain(got.Args, "--dir") || !argsContain(got.Args, proj) {
		t.Fatalf("unexpected child invocation: %+v", got)
	}
	if !envHas(got.Env, HookProjectRoutedEnv, "1") {
		t.Fatalf("child env missing recursion guard: %v", got.Env)
	}
	if env := HookChildEnv([]string{"TRUSS_HOOK_ROUTED=0", "A=1"}); envHas(env, HookProjectRoutedEnv, "0") || !envHas(env, HookProjectRoutedEnv, "1") {
		t.Fatalf("HookChildEnv must replace guard: %v", env)
	}

	// 无路由时使用兜底 exe/dataDir。
	noRoute := t.TempDir()
	var fallback HookChildInvocation
	code = RunProjectHookDispatcher("claude-code", "", "fallback-data", "fallback-data", bytes.NewReader([]byte(`{"cwd":`+mustJSON(noRoute)+`}`)), io.Discard, io.Discard,
		func(inv HookChildInvocation) (int, error) { fallback = inv; return 3, nil })
	if code != 3 || fallback.Exe == "" || !strings.Contains(strings.Join(fallback.Args, " "), "fallback-data") {
		t.Fatalf("fallback dispatcher code=%d inv=%+v", code, fallback)
	}
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func argsContain(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func envHas(env []string, key, value string) bool {
	want := key + "=" + value
	for _, e := range env {
		if e == want {
			return true
		}
	}
	return false
}

var _ = context.Background
