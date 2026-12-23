package manifest

import "testing"

// valid 返回一份结构合法的清单，供各用例按需改字段。
func valid() *Manifest {
	return &Manifest{
		APIVersion: APIVersionV1,
		Declared: Declared{
			Name:    "text-tools",
			Version: "1.0.0",
			Mode:    ModeWasm,
			SDK:     true,
			Runtime: Runtime{Entry: "plugin.wasm"},
		},
	}
}

// rulesOf 返回命中规则 ID 的集合，便于断言。
func rulesOf(vs []Violation) map[string]Severity {
	out := make(map[string]Severity, len(vs))
	for _, v := range vs {
		out[v.RuleID] = v.Severity
	}
	return out
}

// TestIdentityFieldsValid 验证身份字段齐全时没有任何违规。
func TestIdentityFieldsValid(t *testing.T) {
	m := valid()
	m.Declared.ID = "018f4c2a-7b3e-7c9a-9f21-3d5e8a6b0c11"
	m.Declared.Publisher = "github.com/TimeOoout"
	m.Declared.License = "Apache-2.0"
	m.Declared.RequiresTruss = "0.7.0"

	if vs := m.Validate(); len(vs) != 0 {
		t.Fatalf("不应有违规，实际: %v", vs)
	}
}

// TestIdentityFieldsAbsent 验证这些字段都可缺省（安装时再补）。
func TestIdentityFieldsAbsent(t *testing.T) {
	if vs := valid().Validate(); len(vs) != 0 {
		t.Fatalf("身份字段缺省时不应报错，实际: %v", vs)
	}
}

// TestInvalidID 验证只接受 UUIDv7。
func TestInvalidID(t *testing.T) {
	cases := []string{
		"not-a-uuid",
		"018f4c2a-7b3e-4c9a-9f21-3d5e8a6b0c11", // v4，不是 v7
		"018f4c2a-7b3e-7c9a-1f21-3d5e8a6b0c11", // 变体位不是 8/9/a/b
	}
	for _, id := range cases {
		m := valid()
		m.Declared.ID = id
		if _, ok := rulesOf(m.Validate())["M-012"]; !ok {
			t.Fatalf("id %q 应违规则 M-012", id)
		}
	}
}

// TestInvalidPublisher 验证发布者标识的字符集。
//
// 大写与斜杠是允许的（github.com/TimeOoout）；空格与下划线不可以。
func TestInvalidPublisher(t *testing.T) {
	for _, p := range []string{"bad publisher", "under_score", "-leading"} {
		m := valid()
		m.Declared.Publisher = p
		if _, ok := rulesOf(m.Validate())["M-013"]; !ok {
			t.Fatalf("publisher %q 应触发 M-013", p)
		}
	}
}

// TestInvalidLicense 验证许可证格式。
func TestInvalidLicense(t *testing.T) {
	m := valid()
	m.Declared.License = "MIT License" // 含空格
	if _, ok := rulesOf(m.Validate())["M-014"]; !ok {
		t.Fatal("含空格的 license 应触发 M-014")
	}
}

// TestInvalidRequiresTruss 验证最低框架版本必须是三段版本号。
func TestInvalidRequiresTruss(t *testing.T) {
	m := valid()
	m.Declared.RequiresTruss = "0.7"
	if _, ok := rulesOf(m.Validate())["M-015"]; !ok {
		t.Fatal("两段版本号应触发 M-015")
	}
}

// TestCacheDefault 验证 cache 段缺省时合法。
func TestCacheDefault(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{}
	if vs := m.Validate(); len(vs) != 0 {
		t.Fatalf("空 cache 段应合法，实际: %v", vs)
	}
}

// TestCachePrivateRejected 验证 v1 不支持 private 模式。
func TestCachePrivateRejected(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{Mode: "private"}

	sev, ok := rulesOf(m.Validate())["C-001"]
	if !ok {
		t.Fatal("private 模式应触发 C-001")
	}
	if sev != SeverityError {
		t.Fatalf("private 模式应为 error，实际 %v", sev)
	}
}

// TestCacheTLDTooLong 验证超长 TTL 只给警告（自动收紧），不阻塞安装。
func TestCacheTLDTooLong(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{Mode: CacheShared, TTL: "48h"}

	sev, ok := rulesOf(m.Validate())["C-002"]
	if !ok {
		t.Fatal("超长 ttl 应触发 C-002")
	}
	if sev != SeverityWarning {
		t.Fatalf("超长 ttl 应为 warning（自动收紧），实际 %v", sev)
	}
}

// TestCacheTTLBad 验证无法解析的 TTL 是错误。
func TestCacheTTLBad(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{TTL: "forever"}

	sev, ok := rulesOf(m.Validate())["C-002"]
	if !ok || sev != SeverityError {
		t.Fatalf("非法 ttl 应为 error，实际 ok=%v sev=%v", ok, sev)
	}
}

// TestCacheEntryTooLarge 验证单条上限超出只给警告。
func TestCacheEntryTooLarge(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{MaxEntryBytes: MaxCacheEntryBytes + 1}

	sev, ok := rulesOf(m.Validate())["C-003"]
	if !ok {
		t.Fatal("超大 maxEntryBytes 应触发 C-003")
	}
	if sev != SeverityWarning {
		t.Fatalf("超大 maxEntryBytes 应为 warning，实际 %v", sev)
	}
}

// TestCacheEntryNegative 验证负数上限是错误。
func TestCacheEntryNegative(t *testing.T) {
	m := valid()
	m.Declared.Cache = &Cache{MaxEntryBytes: -1}

	sev, ok := rulesOf(m.Validate())["C-003"]
	if !ok || sev != SeverityError {
		t.Fatalf("负数 maxEntryBytes 应为 error，实际 ok=%v sev=%v", ok, sev)
	}
}

// TestParseWithNewFields 验证新字段能通过严格解析（未知字段会被拒绝）。
func TestParseWithNewFields(t *testing.T) {
	raw := []byte(`{
      "apiVersion": "truss/v1",
      "declared": {
        "id": "018f4c2a-7b3e-7c9a-9f21-3d5e8a6b0c11",
        "name": "a", "version": "1.0.0", "mode": "wasm", "sdk": true,
        "publisher": "github.com/TimeOoout",
        "license": "MIT",
        "requiresTruss": "0.7.0",
        "cache": {"mode": "off", "ttl": "30m"},
        "runtime": {"entry": "plugin.wasm"}
      }
    }`)

	m, vs, err := Parse(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(vs) != 0 {
		t.Fatalf("不应有违规: %v", vs)
	}
	if m.Declared.Cache == nil || m.Declared.Cache.Mode != CacheOff {
		t.Fatalf("cache 段解析错误: %+v", m.Declared.Cache)
	}
}
