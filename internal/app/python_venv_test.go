// 本文件（python_venv_test.go）：requiresPython 简单约束解析测试（M11）。
//
// truss: v2.1.0-alpha
package app

import "testing"

func TestPythonVersionSatisfies(t *testing.T) {
	cases := []struct {
		have, want string
		ok         bool
	}{
		{"3.12.10", ">=3.12,<4", true},
		{"3.11.9", ">=3.12,<4", false},
		{"3.12.10", "==3.12.10", true},
		{"3.12.10", "~=3.12.0", true},
		{"3.13.0", "~=3.12.0", false},
		{"3.12.10", "", true},
	}
	for _, c := range cases {
		got, err := pythonVersionSatisfies(c.have, c.want)
		if err != nil || got != c.ok {
			t.Errorf("satisfies(%s, %q) = %v, %v; want %v", c.have, c.want, got, err, c.ok)
		}
	}
	if _, err := pythonVersionSatisfies("3.12.10", ">=abc"); err == nil {
		t.Fatal("非法约束应报错")
	}
}

func TestFindUVExplicitPathOnly(t *testing.T) {
	t.Setenv("TRUSS_UV", "  C:\\tools\\uv.exe  ")
	if got := findUV(); got != "C:\\tools\\uv.exe" {
		t.Fatalf("TRUSS_UV 应被 trim 后原样返回，得到 %q", got)
	}
	t.Setenv("TRUSS_UV", "")
	if got := findUV(); got != "" {
		t.Fatalf("未设置 TRUSS_UV 应返回空（不自动使用 PATH uv），得到 %q", got)
	}
}
