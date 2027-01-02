// 本文件（glob_test.go）：glob 语义（* 单段、? 单 rune、** 任意深度、Windows 反斜杠、// / . / 尾 / 清理、
// 非法模式）与里程碑表解析测试；glob 行为必须与 twc/project/architecture.go 的 arch-check 一致（CR-398）。
//
// truss: v2.7.12-alpha

package processgate

import (
	"testing"
)

func TestCompileAndMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"internal/**", "internal/a.go", true},
		{"internal/**", "internal/services/x/y.go", true},
		{"internal/**", "internalx/a.go", false},
		{"internal/**", "docs/internal/a.go", false},
		{"**/*.md", "README.md", true},
		{"**/*.md", "docs/a.md", true},
		{"**/*.md", "docs/a.txt", false},
		{"**", "anything/at/all.txt", true},
		{"*.go", "main.go", true},
		{"*.go", "internal/a.go", false},
		{"a/*/c", "a/b/c", true},
		{"a/*/c", "a/b/d/c", false},
		{"docs/**", "docs/a.md", true},
		{"docs/**", "docs/sub/a.md", true},
		{"docs/**", "docs2/a.md", false},
		{"ROADMAP.md", "ROADMAP.md", true},
		{"ROADMAP.md", "docs/ROADMAP.md", false},
		{".codereview/**", ".codereview/2027-01-02/round.json", true},
		{"internal\\**", "internal/a.go", true},
		{"./docs/**", "docs/a.md", true},
		{"internal/**/*.go", "internal/a.go", true},
		{"internal/**/*.go", "internal/a/b.go", true},
		{"internal/**/*.go", "internal/a/b.txt", false},
		{"src/*_test.go", "src/x_test.go", true},
		{"src/*_test.go", "src/nested/x_test.go", false},
		// ? 匹配单个字符（Unicode rune），与 arch-check 一致。
		{"src/?.go", "src/a.go", true},
		{"src/?.go", "src/ab.go", false},
		{"src/?.go", "src/.go", false},
		{"src/a?c.go", "src/abc.go", true},
		{"src/a?c.go", "src/ac.go", false},
		{"docs/?.md", "docs/中.md", true},
		{"docs/?.md", "docs/😀.md", true},
		{"docs/??.md", "docs/中a.md", true},
		{"docs/??.md", "docs/中.md", false},
		// ** 可匹配零个路径段。
		{"**/ROADMAP.md", "ROADMAP.md", true},
		{"**/ROADMAP.md", "docs/ROADMAP.md", true},
		{"internal/**/*.go", "internal/a.go", true},
		// //、. 段与尾 / 被清理（与 twc/project.ValidateArchPattern 一致）。
		{"docs//**", "docs/a.md", true},
		{"docs/", "docs", true},
		{"docs/", "docs/a.md", false},
		{"internal///./**/", "internal/a.go", true},
		{"internal///./**/", "internal/a/b.go", true},
		{"internal///./**/", "internalx/a.go", false},
	}
	for _, tc := range cases {
		g, err := compileGlob(tc.pattern)
		if err != nil {
			t.Fatalf("compileGlob(%q): %v", tc.pattern, err)
		}
		if got := g.matches(tc.path); got != tc.want {
			t.Errorf("glob %q 匹配 %q = %v，期望 %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestCompileGlobInvalid(t *testing.T) {
	bad := []string{
		"", "   ", "/abs/**", "../x", "a/../b", ".", "./", "a/\x00b",
		"C:/secret/**", "c:relative", "C:\\secret\\**",
	}
	for _, p := range bad {
		if _, err := compileGlob(p); err == nil {
			t.Errorf("compileGlob(%q) 应返回错误", p)
		}
	}
}

func TestCompileGlobNormalizes(t *testing.T) {
	cases := map[string]string{
		"docs//**":           "docs/**",
		"./docs/":            "docs",
		"internal///./**/":   "internal/**",
		"src\\?.go":          "src/?.go",
		"  ./sdk//./a?c.go/": "sdk/a?c.go",
	}
	for in, want := range cases {
		g, err := compileGlob(in)
		if err != nil {
			t.Fatalf("compileGlob(%q): %v", in, err)
		}
		if g.raw != want {
			t.Errorf("compileGlob(%q).raw = %q，期望 %q", in, g.raw, want)
		}
	}
}

func TestParseMilestoneStatuses(t *testing.T) {
	t.Run("chinese tables ignore non-milestone tables", func(t *testing.T) {
		text := `# ROADMAP

| 阶段（规划，不是版本号） | 目标 | 状态 |
|---|---|---|
| v2 | 受控协作 | 当前阶段 |

## 里程碑

### v2

| 里程碑 | 归属 | 状态 | 成果 / 验收 |
|---|---|---|---|
| v2-24 | v2 后续 | 已完成 | 架构规则 |
| v2-25 | v2 后续 | 未开始 | 门禁 |
| v2-26 | v2 后续 | 进行中 | 插件规范 |

### v3

| 里程碑 | 归属 | 状态 | 目标 / 验收 |
|---|---|---|---|
| v3-01 | v3 | 未开始 | TWC L2 |
`
		got, err := parseMilestoneStatuses(text)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		want := map[string]string{"v2-24": "已完成", "v2-25": "未开始", "v2-26": "进行中", "v3-01": "未开始"}
		if len(got) != len(want) {
			t.Fatalf("解析结果 %v，期望 %v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s 状态=%q，期望 %q", k, got[k], v)
			}
		}
	})

	t.Run("english template milestone section only", func(t *testing.T) {
		text := `# ROADMAP

## 里程碑

| id | title | status | targetVersion | crIds | devnoteIds | evidence |
|---|---|---|---|---|---|---|
| M0 | 项目起步 | doing | v0.1.0-alpha | — | — | x |
| M1 | 收尾 | done | v0.2.0-alpha | — | — | x |

## 决策索引

| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
| 0001 | 2027-01-02 | x | accepted | r | — | M0 |
`
		got, err := parseMilestoneStatuses(text)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(got) != 2 || got["M0"] != "doing" || got["M1"] != "done" {
			t.Fatalf("应只解析里程碑章节的英文表: %v", got)
		}
	})

	t.Run("duplicate conflicting status is an error", func(t *testing.T) {
		text := `## 里程碑

| 里程碑 | 归属 | 状态 |
|---|---|---|
| v2-25 | v2 | 未开始 |
| v2-25 | v2 | 已完成 |
`
		if _, err := parseMilestoneStatuses(text); err == nil {
			t.Fatal("重复且状态冲突的里程碑应报错")
		}
	})

	t.Run("no table yields empty map", func(t *testing.T) {
		got, err := parseMilestoneStatuses("# ROADMAP\n\n没有表格。\n")
		if err != nil {
			t.Fatalf("不应报错: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("应为空: %v", got)
		}
	})
}

func TestIsMilestoneCompleted(t *testing.T) {
	for _, s := range []string{"已完成", "完成", "done", "Done", "completed", "`已完成`"} {
		if !isMilestoneCompleted(s) {
			t.Errorf("isMilestoneCompleted(%q) 应为 true", s)
		}
	}
	for _, s := range []string{"未开始", "进行中", "延后", "doing", "todo", ""} {
		if isMilestoneCompleted(s) {
			t.Errorf("isMilestoneCompleted(%q) 应为 false", s)
		}
	}
}
