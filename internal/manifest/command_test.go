package manifest

import "testing"

// TestExecCommandMustBeBare 验证 runtime.command 不能带路径（CR-063）。
func TestExecCommandMustBeBare(t *testing.T) {
	bad := []string{
		`C:\Windows\System32\cmd.exe`,
		`..\..\..\Windows\System32\cmd.exe`,
		`bin/plugin.exe`,
		`sub\plugin.exe`,
		`/usr/bin/sh`,
		`..`,
	}
	for _, cmd := range bad {
		m := execManifest()
		m.Declared.Runtime.Command = cmd
		if !hasRule(m.Validate(), "M-005") {
			t.Fatalf("command=%q 应触发 M-005", cmd)
		}
	}

	good := []string{"plugin.exe", "plugin", "lifecycle-plugin.exe"}
	for _, cmd := range good {
		m := execManifest()
		m.Declared.Runtime.Command = cmd
		if hasRule(m.Validate(), "M-005") {
			t.Fatalf("command=%q 不应触发 M-005", cmd)
		}
	}
}

// execManifest 返回一份最小的 exec 形态清单。
func execManifest() *Manifest {
	return &Manifest{
		APIVersion: APIVersionV1,
		Declared: Declared{
			Name:    "a",
			Version: "1.0.0",
			Mode:    ModeExec,
			Runtime: Runtime{Command: "plugin.exe"},
		},
	}
}

// hasRule 判断诊断里是否命中某条规则。
func hasRule(vs []Violation, rule string) bool {
	for _, v := range vs {
		if v.RuleID == rule {
			return true
		}
	}
	return false
}
