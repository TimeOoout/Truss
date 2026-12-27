// 版本号与版本范围的解析、比较。
//
// 本文件刻意手写而不引入 semver 库，理由：
//   - v1 只需要「精确相等」和「大于等于」两种语义，库的表达力用不上；
//   - 依赖图与 Gate 层要保证零第三方依赖（CONVENTIONS.md 第 2 条纪律），
//     这样才能在 `go test` 里毫秒级跑完几百个用例；拉一个 semver 库进来就破了这条线。
// 本文件（version.go）：版本号解析、比较与节点标识生成。
//
// 严格解析（拒绝 +、空白、前导零）：宽松解析会让“清单写的”和“框架认定的”不一致，导致校验通过而修复找不到节点。
//
// truss: v1.0.9-beta.2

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
//
// 解析是**严格**的：不接受外层空白、正负号、前导零。
// 宽松解析会让「清单里写的是什么」和「框架认定的版本」不一致——
// 例如 "+1.2.3" 被当成 1.2.3 之后，依赖图节点是 a@1.2.3，
// 而修复层按原始字符串找 a@+1.2.3，找不到就静默跳过（CR-009）。
func ParseVersion(s string) (Version, error) {
	parts := strings.Split(s, ".")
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
		// 逐字符检查：Atoi 会接受 "+1"，那不是版本号的写法。
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return Version{}, fmt.Errorf("版本号 %q 的第 %d 段只能是十进制数字", s, i+1)
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Version{}, fmt.Errorf("版本号 %q 的第 %d 段不是非负整数", s, i+1)
		}
		nums[i] = n
	}

	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

// NodeID 返回无 publisher 的规范插件标识 name@MAJOR.MINOR.PATCH。
// 运行时与多发布者场景请用 NodeIDFor（publisher/name@version）；无 publisher 时两者结果一致。
//
// 依赖图节点、修复操作的目标、状态去重的键**必须**都由它生成。
// 早期版本里 graph 用规范形式、repair 用原始字符串，结果同一份清单
// 在两个层得到不同的 ID，表现为「校验通过、修复却找不到节点」。
//
// 版本非法时退回原始字符串：这类清单在 Validate 阶段已经报错，
// 这里再抛错只会让调用方多写一段无意义的错误处理。
func NodeID(name, version string) string {
	if v, err := ParseVersion(version); err == nil {
		return name + "@" + v.String()
	}
	return name + "@" + version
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
