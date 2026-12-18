// 本文件（config_test.go）：sdk.Config() 的环境变量接口测试（M23）。
//
// truss: v2.0.0-alpha

package sdk

import "testing"

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("TRUSS_PLUGIN_CONFIG", "")
	got, err := Config()
	if err != nil || string(got) != "{}" {
		t.Fatalf("无配置应返回 {}，实际 %q %v", got, err)
	}

	t.Setenv("TRUSS_PLUGIN_CONFIG", `{"limit":20,"readOnly":true}`)
	got, err = Config()
	if err != nil || string(got) != `{"limit":20,"readOnly":true}` {
		t.Fatalf("应原样返回配置，实际 %q %v", got, err)
	}

	t.Setenv("TRUSS_PLUGIN_CONFIG", `[1,2]`)
	if _, err := Config(); err == nil {
		t.Fatal("非对象配置应报错")
	}
	t.Setenv("TRUSS_PLUGIN_CONFIG", `{bad`)
	if _, err := Config(); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}
