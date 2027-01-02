// 本文件（gofmt_test.go）：把 CI 的 gofmt 门禁前移到 go test，避免本地 workflow 通过但 CI 因格式失败。
//
// truss: v2.7.11-alpha

package repocheck

import (
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoFilesGofmt 检查 cmd/internal/twc/sdk/truss-plugins 下所有 Go 文件均已 gofmt。
// 与 CI 的 `gofmt -l cmd internal twc sdk truss-plugins` 对齐；CRLF 先统一为 LF，避免 Windows checkout 误报。
func TestGoFilesGofmt(t *testing.T) {
	root := repoRoot(t)
	for _, top := range []string{"cmd", "internal", "twc", "sdk", "truss-plugins"} {
		base := filepath.Join(root, top)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if path != base && skipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := normalizeCRLF(string(raw))
			formatted, err := format.Source([]byte(src))
			rel, _ := filepath.Rel(root, path)
			if err != nil {
				t.Errorf("%s: gofmt 解析失败: %v", filepath.ToSlash(rel), err)
				return nil
			}
			if string(formatted) != src {
				t.Errorf("%s: 未通过 gofmt；请运行 gofmt -w 后再验证", filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", top, err)
		}
	}
}
