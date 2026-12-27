package registry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestSameNameDifferentPublisherCoexists covers the v1 identity hole: publisher
// is part of plugin identity, so two publishers may ship the same short name.
func TestSameNameDifferentPublisherCoexists(t *testing.T) {
	a := mk("dup", "1.0.0")
	a.Declared.Publisher = "github.com/alice"
	b := mk("dup", "2.0.0")
	b.Declared.Publisher = "github.com/bob"

	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: a, Entry: []byte("alice-1")}}); err != nil {
		t.Fatalf("first publisher install: %v", err)
	}
	if _, err := r.Install([]Package{{Manifest: b, Entry: []byte("bob-2")}}); err != nil {
		t.Fatalf("same name, other publisher must coexist: %v", err)
	}

	recs := r.List()
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %+v", recs)
	}
	byPub := map[string]Record{}
	for _, rec := range recs {
		byPub[rec.Publisher] = rec
	}
	alice, bob := byPub["github.com/alice"], byPub["github.com/bob"]
	if alice.ID == "" || bob.ID == "" || alice.ID == bob.ID {
		t.Fatalf("distinct records expected: alice=%+v bob=%+v", alice, bob)
	}
	if alice.Dir == bob.Dir {
		t.Fatalf("artifact dirs must be publisher-qualified: %q", alice.Dir)
	}
	read := func(rec Record) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(r.Root(), ".plugin", rec.Dir, rec.Entry))
		if err != nil {
			t.Fatalf("read %s: %v", rec.Dir, err)
		}
		return string(raw)
	}
	if got := read(alice); got != "alice-1" {
		t.Fatalf("alice artifact = %q", got)
	}
	if got := read(bob); got != "bob-2" {
		t.Fatalf("bob artifact = %q", got)
	}
	if r.DataDir(alice) == r.DataDir(bob) {
		t.Fatalf("data dirs must stay isolated: %s", r.DataDir(alice))
	}

	// Upgrading alice replaces only alice's record and artifact tree.
	a2 := mk("dup", "1.1.0")
	a2.Declared.Publisher = "GitHub.com/Alice"
	upgraded, err := r.Install([]Package{{Manifest: a2, Entry: []byte("alice-1.1")}})
	if err != nil {
		t.Fatalf("same-publisher upgrade: %v", err)
	}
	if len(upgraded) != 1 || upgraded[0].ID != alice.ID || upgraded[0].Version != "1.1.0" || upgraded[0].Publisher != "github.com/alice" {
		t.Fatalf("upgrade should keep ID and normalized publisher: %+v", upgraded)
	}
	if _, err := os.Stat(filepath.Join(r.Root(), ".plugin", alice.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old alice artifact dir should be removed: %v", err)
	}
	if got := read(bob); got != "bob-2" {
		t.Fatalf("bob artifact changed after alice upgrade: %q", got)
	}
	if len(r.List()) != 2 {
		t.Fatalf("upgrade must not remove bob: %+v", r.List())
	}
}

// Same name AND same version from different publishers are still distinct
// identities (and can be installed in one atomic batch).
func TestSameNameSameVersionDifferentPublisherBatch(t *testing.T) {
	a := mk("dup", "1.0.0")
	a.Declared.Publisher = "github.com/alice"
	b := mk("dup", "1.0.0")
	b.Declared.Publisher = "github.com/bob"

	r := openTemp(t)
	recs, err := r.Install([]Package{{Manifest: a, Entry: []byte("a")}, {Manifest: b, Entry: []byte("b")}})
	if err != nil {
		t.Fatalf("batch with same name/version from two publishers: %v", err)
	}
	if len(recs) != 2 || recs[0].ID == recs[1].ID || recs[0].Dir == recs[1].Dir {
		t.Fatalf("records must differ by publisher identity: %+v", recs)
	}
}

// Existing v1-style records used a flat Dir ("name-version"). Upgrading such a
// record moves it to the publisher-qualified tree without changing its ID.
func TestUpgradeFromLegacyFlatDir(t *testing.T) {
	r := openTemp(t)
	m := mk("legacy", "1.0.0")
	m.Declared.Publisher = "github.com/alice"
	first, err := r.Install([]Package{{Manifest: m, Entry: []byte("old")}})
	if err != nil {
		t.Fatal(err)
	}
	flat := first[0].Name + "-" + first[0].Version
	if err := os.Rename(filepath.Join(r.Root(), ".plugin", first[0].Dir), filepath.Join(r.Root(), ".plugin", flat)); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.records[0].Dir = flat
	if err := r.saveLocked(); err != nil {
		r.mu.Unlock()
		t.Fatal(err)
	}
	r.mu.Unlock()

	next := mk("legacy", "1.1.0")
	next.Declared.Publisher = "github.com/alice"
	up, err := r.Install([]Package{{Manifest: next, Entry: []byte("new")}})
	if err != nil {
		t.Fatalf("upgrade legacy flat dir: %v", err)
	}
	if up[0].ID != first[0].ID {
		t.Fatalf("legacy upgrade must keep ID: %s -> %s", first[0].ID, up[0].ID)
	}
	if _, err := os.Stat(filepath.Join(r.Root(), ".plugin", flat)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy flat dir should be removed: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(r.Root(), ".plugin", up[0].Dir, up[0].Entry))
	if err != nil || string(raw) != "new" {
		t.Fatalf("new artifact = %q, %v", raw, err)
	}
}

// Same publisher + same version remains a duplicate.
func TestSamePublisherSameVersionRejected(t *testing.T) {
	a := mk("dup", "1.0.0")
	a.Declared.Publisher = "github.com/alice"
	b := mk("dup", "1.0.0")
	b.Declared.Publisher = "github.com/alice"
	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: a, Entry: []byte("a")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Install([]Package{{Manifest: b, Entry: []byte("b")}}); !errors.Is(err, ErrRejected) {
		t.Fatalf("same publisher/version should be rejected as duplicate, got %v", err)
	}
}

// TestSamePublisherUpgradeAllowed 验证同一发布者的升级仍然允许。
func TestSamePublisherUpgradeAllowed(t *testing.T) {
	a := mk("up", "1.0.0")
	a.Declared.Publisher = "github.com/alice"

	b := mk("up", "1.1.0")
	b.Declared.Publisher = "github.com/alice"

	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: a, Entry: []byte("a")}}); err != nil {
		t.Fatalf("首次安装失败: %v", err)
	}
	recs, err := r.Install([]Package{{Manifest: b, Entry: []byte("b")}})
	if err != nil {
		t.Fatalf("同发布者升级应成功: %v", err)
	}
	if recs[0].Version != "1.1.0" {
		t.Fatalf("升级后版本应为 1.1.0，实际 %s", recs[0].Version)
	}
}
