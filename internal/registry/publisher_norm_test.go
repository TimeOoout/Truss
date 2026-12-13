package registry

import "testing"

// TestPublisherNormalized 验证 publisher 在安装时归一为小写（CR-088）。
func TestPublisherNormalized(t *testing.T) {
	m := mk("norm", "1.0.0")
	m.Declared.Publisher = "  GitHub.com/Foo  "

	r := openTemp(t)
	recs, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("安装失败: %v", err)
	}
	if recs[0].Publisher != "github.com/foo" {
		t.Fatalf("publisher 应归一为 github.com/foo，实际 %q", recs[0].Publisher)
	}

	// 大小写变体的升级应被认作同一发布者，而不是 409。
	up := mk("norm", "1.1.0")
	up.Declared.Publisher = "github.com/FOO"
	if _, err := r.Install([]Package{{Manifest: up, Entry: []byte("y")}}); err != nil {
		t.Fatalf("大小写变体升级应成功: %v", err)
	}
}

// TestBeforeRemoveOnlyOnUpgrade 验证被拒绝的安装不会触发"停进程"钩子（CR-090）。
func TestBeforeRemoveOnlyOnUpgrade(t *testing.T) {
	r := openTemp(t)
	called := 0
	r.SetBeforeRemove(func() { called++ })

	// 第一次安装：没有旧目录要删，钩子不该触发。
	if _, err := r.Install([]Package{{Manifest: mk("hook", "1.0.0"), Entry: []byte("a")}}); err != nil {
		t.Fatalf("首次安装失败: %v", err)
	}
	if called != 0 {
		t.Fatalf("首次安装不应触发钩子，实际 %d 次", called)
	}

	// 升级：触发一次。
	if _, err := r.Install([]Package{{Manifest: mk("hook", "2.0.0"), Entry: []byte("b")}}); err != nil {
		t.Fatalf("升级失败: %v", err)
	}
	if called != 1 {
		t.Fatalf("升级应触发一次钩子，实际 %d 次", called)
	}

	// 被拒绝的安装（同名不同版本但结构非法）：不该再触发。
	bad := mk("hook", "3.0.0")
	bad.Declared.Name = "BadName"
	_, _ = r.Install([]Package{{Manifest: bad, Entry: []byte("c")}})
	if called != 1 {
		t.Fatalf("被拒绝的安装不应触发钩子，实际 %d 次", called)
	}
}
