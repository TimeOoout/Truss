// 本文件（pluginconfig_test.go）：有效配置合并优先级测试。
//
// truss: v2.0.0-alpha

package pluginconfig

import (
	"encoding/json"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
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

	ws := &workspace.Workspace{PluginDefaults: map[string]workspace.PluginDefault{
		"github.com/timeooout/reader": {Config: json.RawMessage(`{"limit":20,"label":"workspace","extra":"w"}`)},
	}}
	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{
		"github.com/timeooout/reader": {Version: "1.0.0", Config: json.RawMessage(`{"limit":30,"label":"project"}`)},
	}}

	out, err := Resolve(m, ws, proj)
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
	if got["extra"].(string) != "w" {
		t.Fatalf("工作区新增键应保留，实际 %v", got["extra"])
	}
	if _, ok := got["noDef"]; ok {
		t.Fatalf("没有 default 的项不应出现在合并结果: %v", got)
	}
}

func TestResolveNilWorkspaceProject(t *testing.T) {
	out, err := Resolve(sampleManifest(), nil, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got := decode(t, out)
	if got["limit"].(float64) != 10 || got["label"].(string) != "default" {
		t.Fatalf("只有插件默认时应得到默认值: %v", got)
	}

	// 完全没有配置声明 → 仍是合法 JSON 对象 "{}"
	out, err = Resolve(&manifest.Manifest{Declared: manifest.Declared{Name: "x"}}, nil, nil)
	if err != nil || string(out) != "{}" {
		t.Fatalf("无配置应返回 {}，实际 %s %v", out, err)
	}
	// publisher 为空时 PluginID 退化为 name
	if id := PluginID(&manifest.Manifest{Declared: manifest.Declared{Name: "x"}}); id != "x" {
		t.Fatalf("publisher 为空时 id 应为 name，实际 %q", id)
	}
}

func TestResolveRejectsNonObjectConfig(t *testing.T) {
	ws := &workspace.Workspace{PluginDefaults: map[string]workspace.PluginDefault{
		"github.com/timeooout/reader": {Config: json.RawMessage(`[1,2]`)},
	}}
	if _, err := Resolve(sampleManifest(), ws, nil); err == nil {
		t.Fatal("非对象配置应报错")
	}
}

func TestResolveCaseInsensitivePluginKeys(t *testing.T) {
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "reader", Publisher: "Example.COM",
		Config: map[string]manifest.ConfigParam{"lang": {Type: "string", Default: []byte(`"en"`)}},
	}}
	ref := project.PluginRef{Config: []byte(`{"lang":"zh"}`)}
	ws := &workspace.Workspace{PluginDefaults: map[string]workspace.PluginDefault{
		"example.com/reader": {Config: []byte(`{"extra":1}`)},
	}}
	proj := &project.ProjectSpec{Plugins: map[string]project.PluginRef{"Example.COM/Reader": ref}}
	got, err := Resolve(m, ws, proj)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(got, &out)
	if out["lang"] != "zh" || out["extra"] != float64(1) {
		t.Fatalf("大小写混合 key 的配置应生效: %s", got)
	}
}
