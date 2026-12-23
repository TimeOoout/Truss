package manifest

import "testing"

// TestParseVersionStrict 锁定版本解析的严格性（CR-009）。
//
// 宽松解析会让「清单里写的是什么」与「框架认定的版本」不一致：
// "+1.2.3" 被当成 1.2.3 后，依赖图节点是 a@1.2.3，而修复层按原始字符串
// 找 a@+1.2.3，找不到就静默跳过。
func TestParseVersionStrict(t *testing.T) {
	bad := []string{
		"+1.2.3",  // 正号
		"-1.2.3",  // 负号
		" 1.2.3",  // 前导空白
		"1.2.3 ",  // 尾随空白
		"1. 2.3",  // 段内空白
		"1.2.3\n", // 换行
		"1.2",     // 两段
		"1.2.3.4", // 四段
		"1.02.3",  // 前导零
		"",        // 空
		"1.2.x",   // 非数字
	}
	for _, s := range bad {
		if _, err := ParseVersion(s); err == nil {
			t.Fatalf("%q 应被拒绝", s)
		}
	}
}

// TestParseVersionAccept 验证正常写法仍然接受。
func TestParseVersionAccept(t *testing.T) {
	good := []string{"1.2.3", "0.0.0", "10.20.30"}
	for _, s := range good {
		if _, err := ParseVersion(s); err != nil {
			t.Fatalf("%q 应被接受: %v", s, err)
		}
	}
}

// TestNodeIDCanonical 验证节点 ID 只有一种生成方式。
func TestNodeIDCanonical(t *testing.T) {
	if got := NodeID("a", "1.2.3"); got != "a@1.2.3" {
		t.Fatalf("NodeID = %q", got)
	}
	// 非法版本退回原始字符串：这类清单在 Validate 阶段已经报错。
	if got := NodeID("a", "+1.2.3"); got != "a@+1.2.3" {
		t.Fatalf("非法版本的 NodeID = %q", got)
	}
}

// TestVersionNodeIDMatchesGraph 验证 NodeID 与 Version.String() 的一致性。
func TestVersionNodeIDMatchesGraph(t *testing.T) {
	v, err := ParseVersion("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if NodeID("a", "1.2.3") != "a@"+v.String() {
		t.Fatal("NodeID 与 Version.String() 不一致")
	}
}
