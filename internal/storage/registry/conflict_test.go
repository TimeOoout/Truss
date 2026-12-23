package registry

import (
	"errors"
	"testing"
)

// TestSameNameDifferentPublisherRejected 验证同名不同发布者被拒绝（CR-074）。
//
// v1 的产物目录与数据目录都按插件名分组：允许共存会让两个插件
// 共用同一个目录，其中一个运行的可能是另一个的二进制。
func TestSameNameDifferentPublisherRejected(t *testing.T) {
	a := mk("dup", "1.0.0")
	a.Declared.Publisher = "github.com/alice"

	b := mk("dup", "2.0.0")
	b.Declared.Publisher = "github.com/bob"

	r := openTemp(t)
	if _, err := r.Install([]Package{{Manifest: a, Entry: []byte("a")}}); err != nil {
		t.Fatalf("第一个应安装成功: %v", err)
	}
	if _, err := r.Install([]Package{{Manifest: b, Entry: []byte("b")}}); !errors.Is(err, ErrNameConflict) {
		t.Fatalf("同名不同发布者应返回 ErrNameConflict，实际: %v", err)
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
