package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPublisherTraversalRejected 验证 publisher 里的路径穿越被拒绝。
//
// publisher 会拼进数据目录（.data/<publisher>/<name>），
// 允许 ".." 等于允许把数据写到 root 外面。
func TestPublisherTraversalRejected(t *testing.T) {
	bad := []string{
		"a/../../../../escaped",
		"..",
		"../x",
		"a/..",
	}
	for _, p := range bad {
		m := mk("a", "1.0.0")
		m.Declared.Publisher = p

		r := openTemp(t)
		if _, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}}); err == nil {
			t.Fatalf("publisher=%q 应被拒绝", p)
		}
	}
}

// TestPublisherNormalAccepted 验证正常的反向域名 publisher 仍然可用。
func TestPublisherNormalAccepted(t *testing.T) {
	m := mk("a", "1.0.0")
	m.Declared.Publisher = "github.com/TimeOoout"

	r := openTemp(t)
	recs, err := r.Install([]Package{{Manifest: m, Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("正常 publisher 应可安装: %v", err)
	}
	// 数据目录必须在 root 之内。
	root := r.Root()
	dir := r.DataDir(recs[0])
	if !pathWithin(root, dir) {
		t.Fatalf("数据目录逃出了 root: %s", dir)
	}
}

// pathWithin 判断 child 是否在 parent 之内。
func pathWithin(parent, child string) bool {
	p := filepath.Clean(parent) + string(os.PathSeparator)
	return strings.HasPrefix(filepath.Clean(child), p)
}
