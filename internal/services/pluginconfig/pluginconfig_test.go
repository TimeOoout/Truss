// 本文件（pluginconfig_test.go）：有效配置合并优先级测试。
//
// truss: v2.7.10-alpha

package pluginconfig

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/twc/project"
)

func sampleManifest() *manifest.Manifest {
	return &manifest.Manifest{
		Declared: manifest.Declared{
			Name:      "reader",
			Publisher: "github.com/timeooout",
			Config: manifest.ConfigSpec{
				"limit": {Type: "number", Default: json.RawMessage(`10`)},
				"label": {Type: "string", Default: json.RawMessage(`"default"`)},
				"keep":  {Type: "string", Default: json.RawMessage(`"from-plugin"`)},
				"noDef": {Type: "boolean"},
			},
		},
	}
}

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("结果不是合法 JSON 对象: %v (%s)", err, raw)
	}
	return m
}

func TestResolvePriorityAndDefaults(t *testing.T) {
	m := sampleManifest()
	if id := PluginID(m); id != "github.com/timeooout/reader" {
		t.Fatalf("PluginID 错误: %q", id)
	}

	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/reader": {Version: "1.0.0", Config: json.RawMessage(`{"limit":30,"label":"project"}`)},
	}}

	out, err := Resolve(m, proj)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got := decode(t, out)
	if got["limit"].(float64) != 30 {
		t.Fatalf("项目配置应覆盖到 30，实际 %v", got["limit"])
	}
	if got["label"].(string) != "project" {
		t.Fatalf("项目配置应覆盖 label，实际 %v", got["label"])
	}
	if got["keep"].(string) != "from-plugin" {
		t.Fatalf("未被覆盖的插件默认应保留，实际 %v", got["keep"])
	}
	if _, ok := got["extra"]; ok {
		t.Fatalf("workspace pluginDefaults 已按 0082 解绑，不应出现在有效配置: %v", got["extra"])
	}
	if _, ok := got["noDef"]; ok {
		t.Fatalf("没有 default 的项不应出现在合并结果: %v", got)
	}
}

func TestResolveNilProject(t *testing.T) {
	out, err := Resolve(sampleManifest(), nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got := decode(t, out)
	if got["limit"].(float64) != 10 || got["label"].(string) != "default" {
		t.Fatalf("只有插件默认时应得到默认值: %v", got)
	}

	// 完全没有配置声明 → 仍是合法 JSON 对象 "{}"
	out, err = Resolve(&manifest.Manifest{Declared: manifest.Declared{Name: "x"}}, nil)
	if err != nil || string(out) != "{}" {
		t.Fatalf("无配置应返回 {}，实际 %s %v", out, err)
	}
	// publisher 为空时 PluginID 退化为 name
	if id := PluginID(&manifest.Manifest{Declared: manifest.Declared{Name: "x"}}); id != "x" {
		t.Fatalf("publisher 为空时 id 应为 name，实际 %q", id)
	}
}

func TestResolveRejectsNonObjectConfig(t *testing.T) {
	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/reader": {Version: "1.0.0", Config: json.RawMessage(`[1,2]`)},
	}}
	if _, err := Resolve(sampleManifest(), proj); err == nil {
		t.Fatal("非对象配置应报错")
	}
}

func TestResolveCaseInsensitivePluginKeys(t *testing.T) {
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "reader", Publisher: "Example.COM",
		Config: map[string]manifest.ConfigParam{"lang": {Type: "string", Default: []byte(`"en"`)}},
	}}
	ref := project.PluginRef{Config: []byte(`{"lang":"zh","extra":1}`)}
	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{"Example.COM/Reader": ref}}
	got, err := Resolve(m, proj)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(got, &out)
	if out["lang"] != "zh" || out["extra"] != float64(1) {
		t.Fatalf("大小写混合 key 的配置应生效: %s", got)
	}
}

func TestResolveValidatesDeclaredTypes(t *testing.T) {
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "typed", Publisher: "github.com/timeooout",
		Config: manifest.ConfigSpec{
			"text": {Type: "string"},
			"num":  {Type: "number"},
			"flag": {Type: "boolean"},
			"obj":  {Type: "object"},
			"list": {Type: "array"},
		},
	}}
	good := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/typed": {Version: "1.0.0",
			Config: json.RawMessage(`{"text":"hi","num":42.5,"flag":true,"obj":{"a":1},"list":[1,2]}`)},
	}}
	out, err := Resolve(m, good)
	if err != nil {
		t.Fatalf("类型匹配的覆盖值应通过: %v", err)
	}
	got := decode(t, out)
	if got["num"].(float64) != 42.5 || got["text"].(string) != "hi" || got["flag"].(bool) != true {
		t.Fatalf("有效覆盖值应保留: %v", got)
	}

	cases := []struct {
		name         string
		cfg          string
		param        string
		declaredType string
		actualType   string
	}{
		{"number 不能是字符串", `{"num":"8080"}`, "num", "number", "string"},
		{"string 不能是数字", `{"text":1}`, "text", "string", "number"},
		{"boolean 不能是字符串", `{"flag":"true"}`, "flag", "boolean", "string"},
		{"object 不能是数组", `{"obj":[1]}`, "obj", "object", "array"},
		{"array 不能是对象", `{"list":{"a":1}}`, "list", "array", "object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
				"github.com/timeooout/typed": {Version: "1.0.0", Config: json.RawMessage(tc.cfg)},
			}}
			_, err := Resolve(m, proj)
			if err == nil {
				t.Fatalf("类型不符应报错: cfg=%s", tc.cfg)
			}
			msg := err.Error()
			for _, want := range []string{"github.com/timeooout/typed", `"` + tc.param + `"`, tc.declaredType, tc.actualType} {
				if !strings.Contains(msg, want) {
					t.Fatalf("错误信息应包含 %q: %v", want, msg)
				}
			}
		})
	}
}

func TestResolveEnforcesRequired(t *testing.T) {
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "req", Publisher: "github.com/timeooout",
		Config: manifest.ConfigSpec{
			"endpoint": {Type: "string", Required: true},
			"limit":    {Type: "number", Required: true, Default: json.RawMessage(`5`)},
			"optional": {Type: "string"},
		},
	}}
	// required 且无 default、项目未提供：报错并指名插件与参数。
	_, err := Resolve(m, nil)
	if err == nil {
		t.Fatal("缺失 required 参数应报错")
	}
	for _, want := range []string{"github.com/timeooout/req", `"endpoint"`, "必填"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("错误信息应包含 %q: %v", want, err)
		}
	}
	// required 带 default：无需项目提供也满足（limit 有 default=5）。
	mDefaultOnly := &manifest.Manifest{Declared: manifest.Declared{
		Name: "req2", Publisher: "github.com/timeooout",
		Config: manifest.ConfigSpec{"limit": {Type: "number", Required: true, Default: json.RawMessage(`5`)}},
	}}
	out, err := Resolve(mDefaultOnly, nil)
	if err != nil {
		t.Fatalf("required 但有 default 应满足: %v", err)
	}
	if got := decode(t, out); got["limit"].(float64) != 5 {
		t.Fatalf("default 应出现在结果中: %v", got)
	}

	// 项目提供 endpoint 后通过，limit 由 default 满足。
	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/req": {Version: "1.0.0", Config: json.RawMessage(`{"endpoint":"https://example.test"}`)},
	}}
	out, err = Resolve(m, proj)
	if err != nil {
		t.Fatalf("required 由项目提供后应通过: %v", err)
	}
	got := decode(t, out)
	if got["endpoint"] != "https://example.test" || got["limit"].(float64) != 5 {
		t.Fatalf("合并结果错误: %v", got)
	}

	// required 参数提供了但类型不符：仍报类型错误。
	bad := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/req": {Version: "1.0.0", Config: json.RawMessage(`{"endpoint":123}`)},
	}}
	if _, err := Resolve(m, bad); err == nil || !strings.Contains(err.Error(), "类型不符") {
		t.Fatalf("required 参数类型不符应报错: %v", err)
	}
}
