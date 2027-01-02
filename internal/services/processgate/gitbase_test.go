// 本文件（gitbase_test.go）：git 输出解析与未跟踪文件行数统计的单元测试（含二进制、重命名、空格路径）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNumstatZ(t *testing.T) {
	raw := []byte("2\t1\ta.txt\x000\t0\t\x00old name.txt\x00new name.txt\x00-\t-\tassets/logo.png\x00")
	units, err := parseNumstatZ(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(units) != 3 {
		t.Fatalf("应解析 3 个条目，实际 %d: %+v", len(units), units)
	}
	if units[0].paths[0] != "a.txt" || units[0].lines != 3 || units[0].status != "M" {
		t.Fatalf("普通条目不符: %+v", units[0])
	}
	if len(units[1].paths) != 2 || units[1].paths[0] != "old name.txt" || units[1].paths[1] != "new name.txt" || units[1].lines != 0 {
		t.Fatalf("重命名条目应含旧/新路径: %+v", units[1])
	}
	if units[2].paths[0] != "assets/logo.png" || units[2].lines != 0 {
		t.Fatalf("二进制条目（-/-）应按 0 行计: %+v", units[2])
	}

	if _, err := parseNumstatZ([]byte("bad-token\x00")); err == nil {
		t.Fatal("字段不足的 numstat 条目应报错")
	}
	if _, err := parseNumstatZ([]byte("1\t2\t\x00only-old\x00")); err == nil {
		t.Fatal("缺少新路径的重命名条目应报错")
	}
	if _, err := parseNumstatZ([]byte("x\t2\tfile\x00")); err == nil {
		t.Fatal("非法行数应报错")
	}
}

func TestParsePorcelainUntracked(t *testing.T) {
	raw := []byte("M  a.txt\x00R  new name.txt\x00old name.txt\x00?? untracked.md\x00?? dir/another.go\x00")
	got, err := parsePorcelainUntracked(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	want := []string{"dir/another.go", "untracked.md"}
	if len(got) != len(want) {
		t.Fatalf("未跟踪文件=%v，期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("未跟踪文件=%v，期望 %v", got, want)
		}
	}
	if _, err := parsePorcelainUntracked([]byte("bad\x00")); err == nil {
		t.Fatal("格式非法的 porcelain 条目应报错")
	}
	if _, err := parsePorcelainUntracked([]byte("R  new name.txt\x00")); err == nil {
		t.Fatal("缺少原路径的重命名条目应报错")
	}
}

func TestCountUntrackedLines(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"with-newline.txt": "a\nb\n",
		"no-newline.txt":   "a\nb",
		"empty.txt":        "",
		"binary.bin":       "\x00\n\n",
		"crlf.txt":         "a\r\nb\r\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]int{
		"with-newline.txt": 2,
		"no-newline.txt":   2,
		"empty.txt":        0,
		"binary.bin":       0,
		"crlf.txt":         2,
	}
	for name, w := range want {
		if got := countUntrackedLines(filepath.Join(dir, name)); got != w {
			t.Errorf("%s 行数=%d，期望 %d", name, got, w)
		}
	}
	if got := countUntrackedLines(filepath.Join(dir, "does-not-exist")); got != 0 {
		t.Errorf("不存在的文件应返回 0 行，实际 %d", got)
	}
}
