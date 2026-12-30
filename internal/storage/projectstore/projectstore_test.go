// 本文件（projectstore_test.go）：项目注册文件路径/读写/移除与 ProjectIDFor 的直接单测。
//
// truss: v2.7.9-alpha

package projectstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectIDForAndRegistrationRoundTrip(t *testing.T) {
	pjDir := filepath.Join(t.TempDir(), "proj", "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := ProjectIDFor(pjDir)
	if !ValidProjectID(id) {
		t.Fatalf("ProjectIDFor(%q)=%q, want 16-hex id", pjDir, id)
	}
	data := t.TempDir()
	root := filepath.Dir(pjDir)
	if err := WriteProjectRegistration(data, id, "tok", root); err != nil {
		t.Fatal(err)
	}
	reg, ok := ReadProjectRegistration(data, id)
	if !ok || reg.ID != id || reg.Root != root || reg.PjDir != pjDir || !reg.HasToken {
		t.Fatalf("unexpected registration: %+v ok=%v", reg, ok)
	}
	list := ListProjectRegistrations(data)
	if len(list) != 1 || list[0].ID != id {
		t.Fatalf("ListProjectRegistrations=%+v", list)
	}

	// 移除只删 root.txt/project.token，保留 runs 等数据。
	runFile := filepath.Join(ProjectRegistrationDir(data, id), "runs", "workflows", "r1", "run.json")
	if err := os.MkdirAll(filepath.Dir(runFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveProjectRegistration(data, id); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadProjectRegistration(data, id); ok {
		t.Fatal("registration should be gone")
	}
	if _, err := os.Stat(runFile); err != nil {
		t.Fatalf("run data must be preserved: %v", err)
	}
	if err := RemoveProjectRegistration(data, "bad"); err == nil {
		t.Fatal("invalid project id should fail")
	}
}

func TestReadProjectRegistrationTokenOnlyAndDirectory(t *testing.T) {
	data := t.TempDir()
	id := "0123456789abcdef"
	dir := ProjectRegistrationDir(data, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadProjectRegistration(data, id); ok {
		t.Fatal("empty directory must not be a registration")
	}
	if err := os.WriteFile(filepath.Join(dir, "project.token"), []byte("tok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, ok := ReadProjectRegistration(data, id)
	if !ok || !reg.HasToken || reg.Root != "" || reg.PjDir != "" {
		t.Fatalf("token-only registration: %+v ok=%v", reg, ok)
	}
	if got := ProjectRegistrationDir(data, id); got != dir {
		t.Fatalf("ProjectRegistrationDir=%q want %q", got, dir)
	}
}
