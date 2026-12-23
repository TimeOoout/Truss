// 本文件（python_zip_test.go）：Python 插件 zip 额外脚本（如 truss_sdk.py）的解析测试。
//
// truss: v2.1.0-alpha
package registry

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestParsePackagePythonExtraFiles(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	add("manifest.json", `{"apiVersion":"truss/v1","declared":{"name":"pyx","version":"1.0.0","mode":"python","sdk":true,"tools":[{"name":"Echo","inputSchema":{"type":"object"},"outputSchema":{"type":"object"}}],"runtime":{"command":"plugin.py"}}}`)
	add("plugin.py", "print('hi')\n")
	add("truss_sdk.py", "SDK = 1\n")
	add("nested/ignored.py", "X = 1\n")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pkg, err := parsePackage(buf.Bytes())
	if err != nil {
		t.Fatalf("parsePackage: %v", err)
	}
	if string(pkg.Entry) == "" || string(pkg.Files["truss_sdk.py"]) != "SDK = 1\n" {
		t.Fatalf("附加脚本未收集: %+v", pkg.Files)
	}
	if _, ok := pkg.Files["nested/ignored.py"]; ok {
		t.Fatal("子目录脚本不应收集")
	}
	if _, ok := pkg.Files["manifest.json"]; ok {
		t.Fatal("manifest 不应作为附加脚本")
	}
}
