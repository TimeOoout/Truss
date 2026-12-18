// 本文件（config_test.go）：M-023 插件配置声明的规则测试。
//
// truss: v2.0.0-alpha

package manifest

import (
	"encoding/json"
	"testing"
)

func TestConfigDeclarationRules(t *testing.T) {
	ok := valid()
	ok.Declared.Config = ConfigSpec{
		"maxBytes": {Type: "number", Default: json.RawMessage(`1024`), Description: "单文件上限"},
		"readOnly": {Type: "boolean", Default: json.RawMessage(`false`)},
		"label":    {Type: "string"},
	}
	if vs := ok.Validate(); len(vs) != 0 {
		t.Fatalf("合法配置声明不应有违规: %v", vs)
	}

	badType := valid()
	badType.Declared.Config = ConfigSpec{"x": {Type: "file"}}
	if v := rulesOf(badType.Validate()); v["M-023"] == "" {
		t.Fatalf("未知配置类型应报 M-023: %v", badType.Validate())
	}

	badDefault := valid()
	badDefault.Declared.Config = ConfigSpec{"x": {Type: "number", Default: json.RawMessage(`"not-a-number"`)}}
	if v := rulesOf(badDefault.Validate()); v["M-023"] == "" {
		t.Fatalf("默认值类型不匹配应报 M-023: %v", badDefault.Validate())
	}

	emptyName := valid()
	emptyName.Declared.Config = ConfigSpec{"": {Type: "string"}}
	if v := rulesOf(emptyName.Validate()); v["M-023"] == "" {
		t.Fatalf("空配置名应报 M-023: %v", emptyName.Validate())
	}
}
