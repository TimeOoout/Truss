// 本文件（instanceregistry_test.go）：实例注册表读写/项目发现/健康检查的直接单测。
//
// truss: v2.7.9-alpha

package instanceregistry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func withDirOverride(t *testing.T, dir string) {
	t.Helper()
	old := DirOverride
	DirOverride = dir
	t.Cleanup(func() { DirOverride = old })
}

func TestRegistryWriteReadProjectsAndRemove(t *testing.T) {
	regDir := t.TempDir()
	withDirOverride(t, regDir)
	data := filepath.Join(t.TempDir(), ".truss")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(t.TempDir(), "proj")
	pid := "0123456789abcdef"
	if err := os.MkdirAll(filepath.Join(proj, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(data, "projects", pid), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "projects", pid, "root.txt"), []byte(proj+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := WriteRegistration(Instance{
		Exe: os.Args[0], DataDir: data, Workspace: filepath.Dir(data),
		Addr: "127.0.0.1:1", UpdatedAt: "2026-12-30T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID == "" || entry.Schema != Schema {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	entries, errs := ReadRegistry()
	if len(errs) != 0 || len(entries) != 1 || entries[0].ID != entry.ID {
		t.Fatalf("ReadRegistry entries=%+v errs=%v", entries, errs)
	}
	roots := InstanceProjects(entries[0])
	if len(roots) != 1 || roots[0] != proj {
		t.Fatalf("InstanceProjects=%v want [%s]", roots, proj)
	}
	if path, ok, err := RemoveInstanceRegistration(data); err != nil || !ok || path == "" {
		t.Fatalf("RemoveInstanceRegistration path=%q ok=%v err=%v", path, ok, err)
	}
}

func TestResolveRegistryDirExplicitAndEnv(t *testing.T) {
	old := DirOverride
	DirOverride = ""
	t.Cleanup(func() { DirOverride = old })
	explicit := filepath.Join(t.TempDir(), "explicit")
	if got, err := ResolveRegistryDir(explicit); err != nil || got != explicit {
		t.Fatalf("ResolveRegistryDir(explicit)=%q,%v", got, err)
	}
	envDir := filepath.Join(t.TempDir(), "env")
	t.Setenv(DirEnv, envDir)
	if got, err := ResolveRegistryDir(""); err != nil || got != envDir {
		t.Fatalf("ResolveRegistryDir(env)=%q,%v", got, err)
	}
}

func TestHostHealthAt(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "version": "v9.9.9", "pid": 4321})
	}))
	defer ts.Close()
	h := HostHealthAt(ts.Listener.Addr().String())
	if !h.Alive || h.Version != "v9.9.9" || h.PID != 4321 {
		t.Fatalf("HostHealthAt=%+v", h)
	}
	if h2 := HostHealthAt("127.0.0.1:1"); h2.Alive {
		t.Fatalf("unreachable host should not be alive: %+v", h2)
	}
}

func TestNormalizeEntryRejectsMissingFields(t *testing.T) {
	if _, err := NormalizeEntry(Instance{}); err == nil {
		t.Fatal("missing exe/dataDir should fail")
	}
}

func TestEntryStale(t *testing.T) {
	entry := Instance{Addr: "127.0.0.1:7788", PID: 100, Version: "v2.7.9-alpha"}
	cases := []struct {
		name   string
		health HostHealth
		want   bool
	}{
		{"healthy", HostHealth{Alive: true, PID: 100, Version: "v2.7.9-alpha"}, false},
		{"no reply", HostHealth{}, true},
		{"pid mismatch", HostHealth{Alive: true, PID: 101, Version: "v2.7.9-alpha"}, true},
		{"version mismatch", HostHealth{Alive: true, PID: 100, Version: "v2.7.8-alpha"}, true},
		{"old host no pid/version", HostHealth{Alive: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EntryStale(entry, tc.health); got != tc.want {
				t.Fatalf("EntryStale=%v want %v", got, tc.want)
			}
		})
	}
}
