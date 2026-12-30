// 本文件（instance_registry_test.go）：用户级实例注册表、项目动态发现与 CLI 测试。
//
// truss: v2.7.7-alpha

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestExe(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("test-exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func makeTestProjectRoot(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeTestInstance 把项目 root.txt 写进实例 dataDir 并注册实例。
func writeTestInstance(t *testing.T, exe, dataDir, workspace string, projects ...string) trussInstance {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dataDir, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, root := range projects {
		dir := filepath.Join(dataDir, "projects", fmt.Sprintf("p%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "root.txt"), []byte(root+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry, err := writeInstanceRegistration(trussInstance{
		Exe:       exe,
		DataDir:   dataDir,
		Workspace: workspace,
		Version:   "test",
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestResolveInstanceRouteExactWorkspaceAndAmbiguity(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	workspace := t.TempDir()
	project := makeTestProjectRoot(t, filepath.Join(workspace, "lienis-assistant"))
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	dataDir := filepath.Join(workspace, ".truss")
	entry := writeTestInstance(t, exe, dataDir, workspace, project)

	// _old 目录是迁移残留，必须被忽略，不能制造重复/歧义。
	oldRoot := filepath.Join(dataDir, "projects", "_old_x")
	if err := os.MkdirAll(oldRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldRoot, "root.txt"), []byte(project+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sub := filepath.Join(project, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{project, sub, workspace} {
		route, err := resolveInstanceRoute(cwd)
		if err != nil || route == nil {
			t.Fatalf("cwd=%s route=%+v err=%v", cwd, route, err)
		}
		if route.Source != "instance-registry" || route.InstanceID != entry.ID {
			t.Fatalf("cwd=%s route source/id mismatch: %+v", cwd, route)
		}
		if route.ProjectDir != project || route.TrussExe != exe || route.DataDir != dataDir {
			t.Fatalf("cwd=%s route fields mismatch: %+v", cwd, route)
		}
		if !route.MCPEnabled || !route.MCPAllowWrite {
			t.Fatalf("registry route should default MCP on/write: %+v", route)
		}
	}
	if route, err := resolveInstanceRoute(filepath.Dir(workspace)); err != nil || route != nil {
		t.Fatalf("parent of workspace must not match: route=%+v err=%v", route, err)
	}
	if route, err := resolveInstanceRoute(t.TempDir()); err != nil || route != nil {
		t.Fatalf("unrelated cwd must not match: route=%+v err=%v", route, err)
	}

	// 同一 workspace 再注册一个项目后，根目录 cwd 必须报歧义；项目内 cwd 仍精确命中。
	p2 := makeTestProjectRoot(t, filepath.Join(workspace, "p2"))
	writeTestInstance(t, exe, dataDir, workspace, project, p2)
	if route, err := resolveInstanceRoute(workspace); err == nil || route != nil || !strings.Contains(err.Error(), "多个") {
		t.Fatalf("workspace with two projects should be ambiguous: route=%+v err=%v", route, err)
	}
	if route, err := resolveInstanceRoute(sub); err != nil || route == nil || route.ProjectDir != project {
		t.Fatalf("project cwd should still resolve exactly: route=%+v err=%v", route, err)
	}
}

func TestResolveInstanceRoutePrefersNewestAndRejectsMissingExe(t *testing.T) {
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	workspace := t.TempDir()
	project := makeTestProjectRoot(t, filepath.Join(workspace, "project"))
	exe1 := writeTestExe(t, filepath.Join(workspace, "old", "truss.exe"))
	exe2 := writeTestExe(t, filepath.Join(workspace, "new", "truss.exe"))
	data1 := filepath.Join(workspace, "data1")
	data2 := filepath.Join(workspace, "data2")
	if _, err := writeInstanceRegistration(trussInstance{Exe: exe1, DataDir: data1, Workspace: workspace, UpdatedAt: "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := writeInstanceRegistration(trussInstance{Exe: exe2, DataDir: data2, Workspace: workspace, UpdatedAt: "2026-02-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	// 两个 dataDir 都登记同一个项目 root。
	for _, data := range []string{data1, data2} {
		dir := filepath.Join(data, "projects", "p0")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "root.txt"), []byte(project+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	route, err := resolveInstanceRoute(project)
	if err != nil || route == nil {
		t.Fatalf("route=%+v err=%v", route, err)
	}
	if route.TrussExe != exe2 || route.DataDir != data2 {
		t.Fatalf("should prefer newest registration: %+v", route)
	}

	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	workspace2 := t.TempDir()
	project2 := makeTestProjectRoot(t, filepath.Join(workspace2, "project"))
	missingExe := filepath.Join(workspace2, "missing.exe")
	data := filepath.Join(workspace2, ".truss")
	writeTestInstance(t, missingExe, data, workspace2, project2)
	if route, err := resolveInstanceRoute(project2); err == nil || route != nil || !strings.Contains(err.Error(), "exe 不可用") {
		t.Fatalf("missing exe should error: route=%+v err=%v", route, err)
	}
}

func TestInstanceRegistryCLIRegisterListUnregister(t *testing.T) {
	regDir := t.TempDir()
	t.Setenv(instanceRegistryDirEnv, regDir)
	workspace := t.TempDir()
	dataDir := filepath.Join(workspace, ".truss")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	if err := os.WriteFile(filepath.Join(dataDir, "truss.addr"), []byte("127.0.0.1:39999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "truss.pid"), []byte("4242\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runInstance([]string{"register", "-data", dataDir, "-exe", exe, "-version", "v-test"}); code != 0 {
		t.Fatalf("instance register exit=%d", code)
	}
	entries, errs := readInstanceRegistry()
	if len(errs) != 0 || len(entries) != 1 {
		t.Fatalf("entries=%+v errs=%v", entries, errs)
	}
	entry := entries[0]
	if entry.Exe != exe || entry.DataDir != dataDir || entry.Workspace != workspace || entry.Addr != "127.0.0.1:39999" || entry.PID != 4242 || entry.Version != "v-test" {
		t.Fatalf("unexpected registered entry: %+v", entry)
	}
	if _, err := os.Stat(filepath.Join(regDir, entry.ID+".json")); err != nil {
		t.Fatalf("registry file missing: %v", err)
	}
	if code := runInstance([]string{"unregister", "-data", dataDir}); code != 0 {
		t.Fatalf("instance unregister exit=%d", code)
	}
	if entries, _ := readInstanceRegistry(); len(entries) != 0 {
		t.Fatalf("registry should be empty after unregister: %+v", entries)
	}
}

func TestInstanceRegistryIgnoresInvalidFiles(t *testing.T) {
	regDir := t.TempDir()
	t.Setenv(instanceRegistryDirEnv, regDir)
	if err := os.WriteFile(filepath.Join(regDir, "bad.json"), []byte(`{"schema":"wrong"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(regDir, "broken.json"), []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, errs := readInstanceRegistry()
	if len(entries) != 0 || len(errs) < 2 {
		t.Fatalf("invalid registry files should be skipped with errors: entries=%+v errs=%v", entries, errs)
	}
	if route, err := resolveInstanceRoute(t.TempDir()); err != nil || route != nil {
		t.Fatalf("invalid registry must not match: route=%+v err=%v", route, err)
	}
}
