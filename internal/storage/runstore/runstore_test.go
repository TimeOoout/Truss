// 本文件（runstore_test.go）：run.json 读写、列表、查找、路径安全与 run 目录测试。
//
// truss: v2.5.8-alpha

package runstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreSaveListGetAndFindRootAcrossProjects(t *testing.T) {
	data := t.TempDir()
	p1Runs := ProjectRunsDir(data, "p1")
	p2Runs := ProjectRunsDir(data, "p2")
	p1 := Store{DataDir: data, RunsDir: p1Runs}
	p2 := Store{DataDir: data, RunsDir: p2Runs}
	base := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	recA := Record{RunID: "run-a", ProjectRoot: "/p1", Status: "succeeded", StartedAt: base}
	recB := Record{RunID: "run-b", ProjectRoot: "/p2", Status: "running", StartedAt: base.Add(time.Minute)}
	if err := p1.Save(recA); err != nil {
		t.Fatal(err)
	}
	if err := p2.Save(recB); err != nil {
		t.Fatal(err)
	}
	got, err := p1.Get("run-b")
	if err != nil || got.RunID != "run-b" || got.ProjectRoot != "/p2" {
		t.Fatalf("Get across projects failed: %+v err=%v", got, err)
	}
	if root, err := p1.FindRoot("run-b"); err != nil || filepath.Clean(root) != filepath.Clean(p2Runs) {
		t.Fatalf("FindRoot got %q err=%v", root, err)
	}
	runs := p1.List()
	if len(runs) != 2 || runs[0].RunID != "run-b" || runs[1].RunID != "run-a" {
		t.Fatalf("List order/content wrong: %+v", runs)
	}
	at, err := ReadAt(p1Runs, "run-a")
	if err != nil || at.Status != "succeeded" {
		t.Fatalf("ReadAt failed: %+v err=%v", at, err)
	}
}

func TestStoreRejectsUnsafeRunIDAndEnsureRunDir(t *testing.T) {
	root := t.TempDir()
	s := Store{RunsDir: root}
	for _, id := range []string{"", "../run", "a/b", "A"} {
		if ValidRunID(id) {
			t.Fatalf("ValidRunID accepted unsafe id %q", id)
		}
		if _, err := s.Get(id); err == nil {
			t.Fatalf("Get accepted unsafe id %q", id)
		}
		if _, err := s.FindRoot(id); err == nil {
			t.Fatalf("FindRoot accepted unsafe id %q", id)
		}
		if _, err := ReadAt(root, id); err == nil {
			t.Fatalf("ReadAt accepted unsafe id %q", id)
		}
		if _, err := EnsureRunDir(root, id); err == nil {
			t.Fatalf("EnsureRunDir accepted unsafe id %q", id)
		}
	}
	dir, err := EnsureRunDir(root, "run-safe")
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err != nil || !st.IsDir() {
			t.Fatalf("missing run subdir %s: %v", sub, err)
		}
	}
	if _, err := ReadAt(root, "missing"); err == nil || !strings.Contains(err.Error(), "run.json") {
		t.Fatalf("missing record error unexpected: %v", err)
	}
}
