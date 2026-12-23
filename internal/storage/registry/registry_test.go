package registry

import (
	"os"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// mk 构造一份可安装的清单。
func mk(name, version string) *manifest.Manifest {
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    name,
			Version: version,
			Mode:    manifest.ModeWasm, SDK: true,
			Tools: []manifest.Tool{{
				Name:         "Ping",
				InputSchema:  []byte(`{"type":"object"}`),
				OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{Entry: "plugin.wasm"},
		},
	}
}

func openTemp(t *testing.T) *Registry {
	t.Helper()
	r, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	return r
}

// TestInstallAssignsUUIDv7 验证安装时分配 UUIDv7 并落盘。
func TestInstallAssignsUUIDv7(t *testing.T) {
	r := openTemp(t)

	recs, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("wasm")}})
	if err != nil {
		t.Fatalf("Install 失败: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("应安装 1 个，实际 %d", len(recs))
	}
	if len(recs[0].ID) != 36 || recs[0].ID[14] != '7' {
		t.Fatalf("ID 不是 UUIDv7: %q", recs[0].ID)
	}
	if recs[0].Hash == "" {
		t.Fatal("应记录产物哈希")
	}

	list := r.List()
	if len(list) != 1 || list[0].ID != recs[0].ID {
		t.Fatalf("List 结果不对: %+v", list)
	}
}

// TestInstallPersistsAcrossReopen 验证索引落盘、重开可读。
func TestInstallPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	r, err := Open(dir)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	if _, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}}); err != nil {
		t.Fatalf("Install 失败: %v", err)
	}

	again, err := Open(dir)
	if err != nil {
		t.Fatalf("重新 Open 失败: %v", err)
	}
	if got := again.List(); len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("重开后记录丢失: %+v", got)
	}
}

// TestInstallDuplicateRejected 验证同版本重复安装被拒绝。
func TestInstallDuplicateRejected(t *testing.T) {
	r := openTemp(t)
	pkg := Package{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}

	if _, err := r.Install([]Package{pkg}); err != nil {
		t.Fatalf("首次安装失败: %v", err)
	}
	if _, err := r.Install([]Package{pkg}); err == nil {
		t.Fatal("重复安装应报错")
	}
}

// TestUpgradeKeepsID 验证升级沿用 ID，并清掉旧版本记录。
func TestUpgradeKeepsID(t *testing.T) {
	r := openTemp(t)

	first, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("v1")}})
	if err != nil {
		t.Fatalf("安装 1.0.0 失败: %v", err)
	}

	second, err := r.Install([]Package{{Manifest: mk("a", "2.0.0"), Entry: []byte("v2")}})
	if err != nil {
		t.Fatalf("安装 2.0.0 失败: %v", err)
	}

	if second[0].ID != first[0].ID {
		t.Fatalf("升级应沿用 ID: %s → %s", first[0].ID, second[0].ID)
	}
	list := r.List()
	if len(list) != 1 || list[0].Version != "2.0.0" {
		t.Fatalf("升级后应只剩新版本: %+v", list)
	}
}

// TestHashMismatchRejected 验证产物与清单声明不一致时拒绝安装。
func TestHashMismatchRejected(t *testing.T) {
	r := openTemp(t)

	m := mk("a", "1.0.0")
	m.Observed = &manifest.Observed{
		Source:   manifest.ObservedSelfReported,
		Artifact: manifest.Artifact{SHA256: strings.Repeat("0", 64)},
	}

	_, err := r.Install([]Package{{Manifest: m, Entry: []byte("real-bytes")}})
	if err == nil {
		t.Fatal("哈希不一致应拒绝安装")
	}
}

// TestBlockingViolationRejected 验证非依赖闭包的阻塞违规仍整体拒绝（依赖环）。
func TestBlockingViolationRejected(t *testing.T) {
	r := openTemp(t)

	a := mk("a", "1.0.0")
	a.Declared.Dependencies.Hard = []manifest.Dependency{
		{Name: "b", VersionRange: "1.0.0", OnFailure: "abort"},
	}
	b := mk("b", "1.0.0")
	b.Declared.Dependencies.Hard = []manifest.Dependency{
		{Name: "a", VersionRange: "1.0.0", OnFailure: "abort"},
	}

	if _, err := r.Install([]Package{{Manifest: a, Entry: []byte("x")}, {Manifest: b, Entry: []byte("y")}}); err == nil {
		t.Fatal("依赖环应拒绝安装")
	}
	if len(r.List()) != 0 {
		t.Fatal("拒绝安装后不应留下记录")
	}
}

// TestInstallToleratesMissingDependency 验证缺硬依赖允许安装（激活期再检查，M21）。
func TestInstallToleratesMissingDependency(t *testing.T) {
	r := openTemp(t)

	m := mk("a", "1.0.0")
	m.Declared.Dependencies.Hard = []manifest.Dependency{
		{Name: "ghost", VersionRange: "1.0.0", OnFailure: "abort"},
	}
	recs, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("缺依赖应允许安装（激活期再检查），实际: %v", err)
	}
	if len(recs) != 1 || len(r.List()) != 1 {
		t.Fatalf("应留下 1 条安装记录: %d", len(r.List()))
	}
}

// TestUninstall 验证卸载删除记录与目录。
func TestUninstall(t *testing.T) {
	r := openTemp(t)

	recs, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("Install 失败: %v", err)
	}

	if err := r.Uninstall(recs[0].ID); err != nil {
		t.Fatalf("Uninstall 失败: %v", err)
	}
	if len(r.List()) != 0 {
		t.Fatal("卸载后不应有记录")
	}
	if err := r.Uninstall(recs[0].ID); err == nil {
		t.Fatal("重复卸载应报错")
	}
}

// TestInstallCreatesDataDirs 验证安装时创建约定的可写目录。
func TestInstallCreatesDataDirs(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	recs, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("Install 失败: %v", err)
	}

	if st, err := os.Stat(r.DataDir(recs[0])); err != nil || !st.IsDir() {
		t.Fatalf("缺少数据目录: %v", err)
	}
}

// TestEntryPathRejectsTraversal 验证产物路径不允许穿越或子目录。
func TestEntryPathRejectsTraversal(t *testing.T) {
	bad := []string{"../evil", "a/b", `a\b`, "..", ""}
	for _, p := range bad {
		m := mk("a", "1.0.0")
		m.Declared.Runtime.Entry = p
		if _, err := entryPath(m); err == nil {
			t.Fatalf("%q 应被拒绝", p)
		}
	}
}
