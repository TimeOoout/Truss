package build

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

const testMeta = `{
  "name": "text-tools", "version": "1.0.0", "publisher": "github.com/TimeOoout",
  "tools": [{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]
}`

// TestAssembleWASM 验证 wasm 目标生成的清单与包结构。
func TestAssembleWASM(t *testing.T) {
	artifact := []byte("fake-wasm")
	mraw, archive, err := Assemble([]byte(testMeta), artifact, TargetWASM, "go1.27.5")
	if err != nil {
		t.Fatalf("Assemble 失败: %v", err)
	}

	m, vs, err := manifest.Parse(mraw)
	if err != nil || len(vs) != 0 {
		t.Fatalf("生成的清单不合法: %v %v", err, vs)
	}
	if m.Declared.Mode != manifest.ModeWasm || m.Declared.Runtime.Entry != "plugin.wasm" {
		t.Fatalf("mode/entry 不对: %v %q", m.Declared.Mode, m.Declared.Runtime.Entry)
	}
	if m.Observed == nil || m.Observed.Source != manifest.ObservedBuild {
		t.Fatal("observed.source 应为 build")
	}
	if m.Observed.Artifact.SHA256 == "" || m.Observed.Artifact.Size != int64(len(artifact)) {
		t.Fatalf("产物信息不对: %+v", m.Observed.Artifact)
	}

	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("包不是合法 zip: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["manifest.json"] || !names["plugin.wasm"] {
		t.Fatalf("包内文件不对: %v", names)
	}
}

// TestAssembleExec 验证 exec 目标。
func TestAssembleExec(t *testing.T) {
	mraw, _, err := Assemble([]byte(testMeta), []byte("exe"), TargetExec, "go1.27.5")
	if err != nil {
		t.Fatalf("Assemble 失败: %v", err)
	}
	var m manifest.Manifest
	if err := json.Unmarshal(mraw, &m); err != nil {
		t.Fatalf("清单不是合法 JSON: %v", err)
	}
	if m.Declared.Mode != manifest.ModeExec || m.Declared.Runtime.Command != "plugin.exe" {
		t.Fatalf("mode/command 不对: %v %q", m.Declared.Mode, m.Declared.Runtime.Command)
	}
}

// TestAssembleRejectsUnknownTarget 验证未知目标被拒绝。
func TestAssembleRejectsUnknownTarget(t *testing.T) {
	if _, _, err := Assemble([]byte(testMeta), []byte("x"), "docker", "go"); err == nil {
		t.Fatal("未知目标应报错")
	}
}

// TestAssembleRejectsInvalidMeta 验证非法元数据被拒绝。
func TestAssembleRejectsInvalidMeta(t *testing.T) {
	bad := `{"name":"Bad Name","version":"1.0.0","tools":[]}`
	if _, _, err := Assemble([]byte(bad), []byte("x"), TargetWASM, "go"); err == nil {
		t.Fatal("非法清单应报错")
	}
}

// TestAssembleCarriesArgs 验证构建源顶层 args 写入成品 declared.runtime.args。
func TestAssembleCarriesArgs(t *testing.T) {
	meta := `{"name":"args-demo","version":"1.0.0","args":["--mode","stdio","-q"],"tools":[{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]}`
	want := []string{"--mode", "stdio", "-q"}
	for _, target := range []string{TargetWASM, TargetExec, TargetPython} {
		mraw, _, err := Assemble([]byte(meta), []byte("artifact"), target, "go")
		if err != nil {
			t.Fatalf("%s: Assemble 失败: %v", target, err)
		}
		m, vs, err := manifest.Parse(mraw)
		if err != nil || len(vs) != 0 {
			t.Fatalf("%s: 生成的清单不合法: %v %v", target, err, vs)
		}
		if !slices.Equal(m.Declared.Runtime.Args, want) {
			t.Fatalf("%s: runtime.args 应为 %v，实际 %v", target, want, m.Declared.Runtime.Args)
		}
	}
}

// TestAssembleAllowsManifestWarnings 验证 CR-386：manifest.Parse 的 warning（C-002 ttl 过长 /
// C-003 maxEntryBytes 过大）不阻塞构建，且原值保留在生成清单里供安装期提示与运行时收紧。
func TestAssembleAllowsManifestWarnings(t *testing.T) {
	meta := `{
  "name": "cache-warn", "version": "1.0.0",
  "cache": {"mode": "shared", "ttl": "48h", "maxEntryBytes": 16777216},
  "tools": [{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]
}`
	mraw, _, err := Assemble([]byte(meta), []byte("artifact"), TargetWASM, "go1.27.5")
	if err != nil {
		t.Fatalf("warning 级清单不应阻塞构建: %v", err)
	}
	m, vs, err := manifest.Parse(mraw)
	if err != nil {
		t.Fatalf("生成的清单无法解析: %v", err)
	}
	if m.Declared.Cache == nil || m.Declared.Cache.TTL != "48h" || m.Declared.Cache.MaxEntryBytes != 16777216 {
		t.Fatalf("cache 声明未保留: %+v", m.Declared.Cache)
	}
	rules := map[string]manifest.Severity{}
	for _, v := range vs {
		rules[v.RuleID] = v.Severity
	}
	if rules["C-002"] != manifest.SeverityWarning || rules["C-003"] != manifest.SeverityWarning {
		t.Fatalf("应保留 C-002/C-003 warning，实际: %v", vs)
	}
}

// TestAssembleRejectsManifestErrors 验证 error 级清单仍阻塞构建（只放行 warning）。
func TestAssembleRejectsManifestErrors(t *testing.T) {
	meta := `{
  "name": "cache-bad", "version": "1.0.0",
  "cache": {"mode": "shared", "ttl": "forever", "maxEntryBytes": -1},
  "tools": [{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]
}`
	if _, _, err := Assemble([]byte(meta), []byte("artifact"), TargetWASM, "go1.27.5"); err == nil {
		t.Fatal("error 级清单应阻塞构建")
	}
}

// TestAssembleStillRejectsRuntimeObject 验证构建源仍不能直接写 runtime 对象（入口/健康检查由构建器决定）。
func TestAssembleStillRejectsRuntimeObject(t *testing.T) {
	bad := `{"name":"args-demo","version":"1.0.0","tools":[],"runtime":{"command":"plugin.py"}}`
	if _, _, err := Assemble([]byte(bad), []byte("x"), TargetPython, "go"); err == nil {
		t.Fatal("构建源写 runtime 对象应被严格解码拒绝")
	}
}
