// 本文件（config_test.go）：SCHEMA-002 —— 项目级 config 覆盖值类型与插件声明不符的测试。
//
// 覆盖：各声明类型的正/负用例（number 只接受 JSON 数字，字符串 "8080" 不符）、大小写不敏感
// 的 publisher/name 与裸 name 匹配、未声明键/无 manifest/无关插件跳过、缺失或畸形 project.json 跳过。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"strings"
	"testing"
)

// configTestManifest 是带 config 声明的插件清单（publisher 用混合大小写验证匹配）。
const configTestManifest = `{
  "name": "reader",
  "version": "1.0.0",
  "publisher": "github.com/Acme",
  "config": {
    "port": {"type": "number", "description": "Listen port", "default": 8080},
    "label": {"type": "string", "description": "Display label"},
    "ratio": {"type": "number"},
    "enabled": {"type": "boolean"},
    "nested": {"type": "object"},
    "tags": {"type": "array"},
    "requiredFlag": {"type": "boolean", "required": true}
  },
  "tools": []
}`

func TestSchema002ConfigOverrideTypesMatch(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
	writeFixture(t, root, "truss.project/project.json", `{
  "schemaVersion": "twc/v1",
  "plugins": {
    "github.com/acme/reader": {
      "version": "1.0.0",
      "config": {
        "port": 9090,
        "label": "reader",
        "ratio": 1.5,
        "enabled": false,
        "nested": {"a": 1},
        "tags": ["x", "y"],
        "undeclared": "ignored"
      }
    },
    "some/other": {"version": "1.0.0", "config": {"port": "not-our-plugin"}}
  }
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("类型匹配的覆盖值、未声明键与无关插件都应跳过: %v", rep.Violations)
	}
}

func TestSchema002ConfigOverrideTypeMismatch(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
	writeFixture(t, root, "truss.project/project.json", `{
  "schemaVersion": "twc/v1",
  "plugins": {
    "github.com/acme/reader": {
      "version": "1.0.0",
      "config": {
        "port": "8080",
        "label": 42,
        "ratio": true,
        "enabled": "yes",
        "nested": ["not", "object"],
        "tags": {"not": "array"},
        "requiredFlag": null
      }
    }
  }
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK {
		t.Fatal("config 覆盖值类型不符应使 Report.OK=false")
	}
	base := "truss.project/project.json#plugins.github.com/acme/reader.config."
	requireViolation(t, rep, RuleConfigOverride, base+"port", "声明为 number")
	requireViolation(t, rep, RuleConfigOverride, base+"port", `"8080"`)
	requireViolation(t, rep, RuleConfigOverride, base+"label", "声明为 string")
	requireViolation(t, rep, RuleConfigOverride, base+"ratio", "声明为 number")
	requireViolation(t, rep, RuleConfigOverride, base+"enabled", "声明为 boolean")
	requireViolation(t, rep, RuleConfigOverride, base+"nested", "声明为 object")
	requireViolation(t, rep, RuleConfigOverride, base+"tags", "声明为 array")
	requireViolation(t, rep, RuleConfigOverride, base+"requiredFlag", "声明为 boolean")
	requireViolation(t, rep, RuleConfigOverride, base+"requiredFlag", "覆盖值为 null")

	errs := rep.Errors()
	if len(errs) != 7 {
		t.Fatalf("应恰好 7 个 SCHEMA-002 error，实际 %d: %v", len(errs), rep.Violations)
	}
	for _, v := range errs {
		if v.RuleID != RuleConfigOverride || v.Severity != SeverityError {
			t.Errorf("应为 SCHEMA-002 error: %s", v.String())
		}
		if v.Fix == "" || !strings.Contains(v.Message, "类型不符") ||
			!strings.Contains(v.Message, "声明为") || !strings.Contains(v.Message, "覆盖值为") {
			t.Errorf("SCHEMA-002 消息/修复建议不完整: %s (fix=%q)", v.String(), v.Fix)
		}
	}
}

func TestSchema002PluginKeyMatching(t *testing.T) {
	t.Run("case-insensitive publisher/name key", func(t *testing.T) {
		root := t.TempDir()
		writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
		writeFixture(t, root, "truss.project/project.json", `{
  "plugins": {"GitHub.COM/ACME/Reader": {"version": "1.0.0", "config": {"port": "8080"}}}
}`)
		rep, err := Check(root)
		if err != nil {
			t.Fatal(err)
		}
		// 错误路径沿用项目文件里实际写的键（大小写保持原样）。
		requireViolation(t, rep, RuleConfigOverride,
			"truss.project/project.json#plugins.GitHub.COM/ACME/Reader.config.port", "声明为 number")
	})

	t.Run("bare name key matches manifest with publisher", func(t *testing.T) {
		root := t.TempDir()
		writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
		writeFixture(t, root, "truss.project/project.json", `{
  "plugins": {"READER": {"version": "1.0.0", "config": {"port": "8080"}}}
}`)
		rep, err := Check(root)
		if err != nil {
			t.Fatal(err)
		}
		requireViolation(t, rep, RuleConfigOverride,
			"truss.project/project.json#plugins.READER.config.port", "声明为 number")
	})
}

func TestSchema002SkipsUndefinedPluginsAndUndeclaredKeys(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
	writeFixture(t, root, "truss.project/project.json", `{
  "plugins": {
    "ghost": {"version": "1.0.0", "config": {"port": "8080"}},
    "other/reader": {"version": "1.0.0", "config": {"port": "8080"}},
    "github.com/acme/reader": {
      "version": "1.0.0",
      "config": {"unknown": "x", "Port": "8080"}
    }
  }
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("未匹配到 manifest 的插件、未声明键（含大小写不同的键）应跳过: %v", rep.Violations)
	}
}

func TestSchema002SkipsMissingOrMalformedInputs(t *testing.T) {
	manifestOnly := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()
		writeFixture(t, root, "truss-plugins/reader/plugin.json", configTestManifest)
		return root
	}

	t.Run("no project.json", func(t *testing.T) {
		rep, err := Check(manifestOnly(t))
		if err != nil {
			t.Fatal(err)
		}
		if !rep.OK || len(rep.Violations) != 0 {
			t.Fatalf("无 project.json 应跳过: %v", rep.Violations)
		}
	})

	t.Run("malformed project.json", func(t *testing.T) {
		root := manifestOnly(t)
		writeFixture(t, root, "truss.project/project.json", "{not json")
		rep, err := Check(root)
		if err != nil {
			t.Fatal(err)
		}
		if !rep.OK || len(rep.Violations) != 0 {
			t.Fatalf("畸形 project.json 应跳过（由 project check 报告）: %v", rep.Violations)
		}
	})

	t.Run("plugins not an object", func(t *testing.T) {
		root := manifestOnly(t)
		writeFixture(t, root, "truss.project/project.json", `{"plugins": []}`)
		rep, err := Check(root)
		if err != nil {
			t.Fatal(err)
		}
		if !rep.OK || len(rep.Violations) != 0 {
			t.Fatalf("非对象 plugins 应跳过: %v", rep.Violations)
		}
	})

	for name, cfg := range map[string]string{
		"config is array":  `{"plugins": {"github.com/acme/reader": {"config": ["x"]}}}`,
		"config is null":   `{"plugins": {"github.com/acme/reader": {"config": null}}}`,
		"plugin ref stray": `{"plugins": {"github.com/acme/reader": "not-an-object"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := manifestOnly(t)
			writeFixture(t, root, "truss.project/project.json", cfg)
			rep, err := Check(root)
			if err != nil {
				t.Fatal(err)
			}
			if !rep.OK || len(rep.Violations) != 0 {
				t.Fatalf("形状非法/缺失的 config 应跳过（运行时 pluginconfig 兜底）: %v", rep.Violations)
			}
		})
	}

	t.Run("manifest without config declaration", func(t *testing.T) {
		root := t.TempDir()
		writeFixture(t, root, "truss-plugins/reader/plugin.json", validDemoManifest)
		writeFixture(t, root, "truss.project/project.json", `{
  "plugins": {"local/demo": {"version": "1.0.0", "config": {"port": "8080"}}}
}`)
		rep, err := Check(root)
		if err != nil {
			t.Fatal(err)
		}
		if !rep.OK || len(rep.Violations) != 0 {
			t.Fatalf("manifest 未声明 config 时应跳过: %v", rep.Violations)
		}
	})
}

func TestSchema002NameOnlyManifestMatchesShortKey(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/bare/plugin.json", `{
  "name": "bare",
  "config": {"port": {"type": "number", "description": "Listen port"}},
  "tools": []
}`)
	writeFixture(t, root, "truss.project/project.json", `{
  "plugins": {"bare": {"version": "1.0.0", "config": {"port": "1"}}}
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	requireViolation(t, rep, RuleConfigOverride,
		"truss.project/project.json#plugins.bare.config.port", "声明为 number")
}
