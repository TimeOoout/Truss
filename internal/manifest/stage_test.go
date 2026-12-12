package manifest

import "testing"

// TestStageValidation 验证发布阶段取值与版本名长度（M-021）。
func TestStageValidation(t *testing.T) {
	bad := []Stage{"stable", "GA", "preview"}
	for _, s := range bad {
		m := valid()
		m.Declared.Stage = s
		if _, ok := rulesOf(m.Validate())["M-021"]; !ok {
			t.Fatalf("stage=%q 应触发 M-021", s)
		}
	}

	good := []Stage{StageAlpha, StageBeta, StageRC, StageRelease, ""}
	for _, s := range good {
		m := valid()
		m.Declared.Stage = s
		if _, ok := rulesOf(m.Validate())["M-021"]; ok {
			t.Fatalf("stage=%q 不应触发 M-021", s)
		}
	}
}

// TestCodenameTooLong 验证版本名长度上限。
func TestCodenameTooLong(t *testing.T) {
	m := valid()
	m.Declared.Codename = string(make([]rune, 33))
	if _, ok := rulesOf(m.Validate())["M-021"]; !ok {
		t.Fatal("超长 codename 应触发 M-021")
	}
}

// TestEnvironmentLabelValidation 验证环境标签格式（M-022）。
func TestEnvironmentLabelValidation(t *testing.T) {
	bad := []string{"Windows", "linux/", "/amd64", "linux amd64", "linux/amd64/"}
	for _, e := range bad {
		m := valid()
		m.Declared.Environments = []string{e}
		if _, ok := rulesOf(m.Validate())["M-022"]; !ok {
			t.Fatalf("环境标签 %q 应触发 M-022", e)
		}
	}

	m := valid()
	m.Declared.Environments = []string{"windows", "linux/amd64"}
	if vs := m.Validate(); len(vs) != 0 {
		t.Fatalf("合法标签不应报错: %v", vs)
	}
}

// TestSupported 验证环境匹配规则。
func TestSupported(t *testing.T) {
	cases := []struct {
		envs   []string
		goos   string
		goarch string
		want   bool
	}{
		{nil, "windows", "amd64", true},                          // 省略 = 不限
		{[]string{"windows"}, "windows", "arm64", true},          // 只写 os
		{[]string{"windows/amd64"}, "windows", "amd64", true},    // os/arch
		{[]string{"windows/amd64"}, "windows", "arm64", false},   // arch 不符
		{[]string{"linux", "darwin"}, "windows", "amd64", false}, // 都不符
	}

	for _, c := range cases {
		d := Declared{Environments: c.envs}
		if got := d.Supported(c.goos, c.goarch); got != c.want {
			t.Fatalf("envs=%v %s/%s: got %v want %v", c.envs, c.goos, c.goarch, got, c.want)
		}
	}
}

// TestStagePenalty 验证阶段惩罚：稳定阶段删边更贵。
func TestStagePenalty(t *testing.T) {
	cases := map[Stage]int{
		"": 0, StageAlpha: 0, StageBeta: 1, StageRC: 2, StageRelease: 3,
	}
	for s, want := range cases {
		if got := s.Penalty(); got != want {
			t.Fatalf("stage=%q penalty=%d want %d", s, got, want)
		}
	}
}
