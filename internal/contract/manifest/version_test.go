package manifest

import "testing"

// TestParseVersion 覆盖三段版本号的正常与异常输入。
func TestParseVersion(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    Version
		wantErr bool
	}{
		{name: "普通", in: "1.2.3", want: Version{1, 2, 3}},
		{name: "零", in: "0.0.0", want: Version{0, 0, 0}},
		{name: "大版本", in: "10.20.30", want: Version{10, 20, 30}},
		{name: "两段", in: "1.2", wantErr: true},
		{name: "四段", in: "1.2.3.4", wantErr: true},
		{name: "空", in: "", wantErr: true},
		{name: "非数字", in: "1.a.3", wantErr: true},
		{name: "负数", in: "1.-2.3", wantErr: true},
		{name: "前导零", in: "1.02.3", wantErr: true},
		// 严格解析：外层空白不再被悄悄裁掉（CR-009）。
		{name: "带空格", in: " 1.2.3 ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseVersion(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseVersion(%q) 期望报错，实际成功得到 %v", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVersion(%q) 意外报错: %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("ParseVersion(%q) = %v, 期望 %v", tt.in, got, tt.want)
			}
		})
	}
}

// TestVersionCompare 重点验证「字符串比较会出错」的那个经典场景：1.10.0 vs 1.9.0。
func TestVersionCompare(t *testing.T) {
	v110 := Version{1, 10, 0}
	v19 := Version{1, 9, 0}

	if got := v110.Compare(v19); got != 1 {
		t.Fatalf("1.10.0 应大于 1.9.0，实际 Compare 返回 %d", got)
	}
	if got := v19.Compare(v110); got != -1 {
		t.Fatalf("1.9.0 应小于 1.10.0，实际 Compare 返回 %d", got)
	}
	if got := v19.Compare(Version{1, 9, 0}); got != 0 {
		t.Fatalf("相同版本应返回 0，实际 %d", got)
	}
}

// TestParseRange 覆盖两种受支持的写法和若干被明确拒绝的写法。
func TestParseRange(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		match   []string // 应满足的版本
		miss    []string // 不应满足的版本
		wantErr bool
	}{
		{
			name:  "精确",
			in:    "1.2.3",
			match: []string{"1.2.3"},
			miss:  []string{"1.2.4", "1.2.2", "2.0.0"},
		},
		{
			name:  "下界",
			in:    ">=1.2.0",
			match: []string{"1.2.0", "1.2.1", "1.10.0", "2.0.0"},
			miss:  []string{"1.1.9", "0.9.9"},
		},
		{name: "脱字符不支持", in: "^1.2.0", wantErr: true},
		{name: "波浪号不支持", in: "~1.2", wantErr: true},
		{name: "区间不支持", in: ">=1.0.0 <2.0.0", wantErr: true},
		{name: "通配不支持", in: "1.*", wantErr: true},
		{name: "空", in: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := ParseRange(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseRange(%q) 期望报错，实际成功", tt.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRange(%q) 意外报错: %v", tt.in, err)
			}
			for _, s := range tt.match {
				v, _ := ParseVersion(s)
				if !r.Contains(v) {
					t.Errorf("%q 应满足 %q", s, tt.in)
				}
			}
			for _, s := range tt.miss {
				v, _ := ParseVersion(s)
				if r.Contains(v) {
					t.Errorf("%q 不应满足 %q", s, tt.in)
				}
			}
		})
	}
}
