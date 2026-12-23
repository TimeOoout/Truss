package build

import (
	"archive/zip"
	"bytes"
	"encoding/json"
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
