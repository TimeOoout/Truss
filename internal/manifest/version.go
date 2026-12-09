// 版本号与版本范围的解析、比较。
//
// 本文件刻意手写而不引入 semver 库，理由：
//   - v1 只需要「精确相等」和「大于等于」两种语义，库的表达力用不上；
//   - 依赖图与 Gate 层要保证零第三方依赖（CONVENTIONS.md 第 2 条纪律），
//     这样才能在 `go test` 里毫秒级跑完几百个用例；拉一个 semver 库进来就破了这条线。
package manifest

import (
	"fmt"
	"strconv"
	"strings"
)

// Version 是三段式版本号。
//
// 不使用字符串直接比较：字符串比大小会把 "1.10.0" 排在 "1.9.0" 前面，
// 这是版本判断最经典的坑。
type Version struct {
	Major int
	Minor int
	Patch int
}

// String 把版本号还原成 "1.2.3" 形式。
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare 比较两个版本：返回 -1 / 0 / 1。
//
// 返回三态而不是 bool，是为了让调用方能区分「满足」「不满足」，
// 而不是被迫写成 `!less` 这种双重否定的表达式。
func (v Version) Compare(o Version) int {
	switch {
	case v.Major != o.Major:
		return cmpInt(v.Major, o.Major)
	case v.Minor != o.Minor:
		return cmpInt(v.Minor, o.Minor)
	default:
		return cmpInt(v.Patch, o.Patch)
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// ParseVersion 解析 "1.2.3" 形式的三段版本号。
func ParseVersion(s string) (Version, error) {
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("版本号 %q 必须是 MAJOR.MINOR.PATCH 三段", s)
	}

	nums := make([]int, 3)
	for i, p := range parts {
		// 拒绝前导零与空串：strconv.Atoi 会把 "01" 解析成 1，
		// 那会让 "1.02.3" 和 "1.2.3" 被当成同一个版本，属于静默错误。
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return Version{}, fmt.Errorf("版本号 %q 的第 %d 段不合法", s, i+1)
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Version{}, fmt.Errorf("版本号 %q 的第 %d 段不是非负整数", s, i+1)
		}
		nums[i] = n
	}

	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

// Range 是版本约束，v1 只支持两种形式。
type Range struct {
	op      rangeOp
	version Version
}

type rangeOp int

const (
	opExact   rangeOp = iota // "1.2.3"
	opAtLeast                // ">=1.2.3"
)

// ParseRange 解析版本范围。
//
// 支持：形如 "1.2.3" 的精确匹配，或 ">=1.2.3" 的下界匹配。
// 不支持 ^、~、区间、通配——理由见 docs/manifest.md 第 3 节。
func ParseRange(s string) (Range, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return Range{}, fmt.Errorf("版本范围不能为空")
	}

	if strings.HasPrefix(raw, ">=") {
		v, err := ParseVersion(strings.TrimSpace(raw[2:]))
		if err != nil {
			return Range{}, fmt.Errorf("版本范围 %q: %w", s, err)
		}
		return Range{op: opAtLeast, version: v}, nil
	}

	// 明确拒绝常见但未支持的写法，给出可操作的错误信息——
	// 否则用户会以为 ^ 是支持的，只是自己写错了。
	if strings.ContainsAny(raw, "^~*<> ") {
		return Range{}, fmt.Errorf("版本范围 %q 使用了不支持的语法（v1 只支持 \"1.2.3\" 或 \">=1.2.3\"）", s)
	}

	v, err := ParseVersion(raw)
	if err != nil {
		return Range{}, fmt.Errorf("版本范围 %q: %w", s, err)
	}
	return Range{op: opExact, version: v}, nil
}

// Contains 判断某个具体版本是否满足该范围。
func (r Range) Contains(v Version) bool {
	switch r.op {
	case opExact:
		return v.Compare(r.version) == 0
	case opAtLeast:
		return v.Compare(r.version) >= 0
	default:
		return false
	}
}

// String 还原可读的range表达式，用于日志与诊断信息。
func (r Range) String() string {
	if r.op == opAtLeast {
		return ">=" + r.version.String()
	}
	return r.version.String()
}
