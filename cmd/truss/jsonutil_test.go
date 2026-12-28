// 本文件（jsonutil_test.go）：JSON 输入 BOM 兼容回归。
//
// truss: v2.7.2-alpha

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTrimUTF8BOMForJSONInputs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "inputs.json")
	if err := os.WriteFile(path, []byte("\xEF\xBB\xBF{\"name\":\"测试\"}"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(trimUTF8BOM(raw), &out); err != nil {
		t.Fatalf("BOM JSON 应可解析: %v", err)
	}
	if string(out["name"]) != `"测试"` {
		t.Fatalf("解析结果不对: %s", out["name"])
	}
}
