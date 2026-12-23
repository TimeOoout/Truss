package registry

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestParseFailureCarriesRule 验证清单解析失败返回 M-000 结构化诊断（CR-064）。
func TestParseFailureCarriesRule(t *testing.T) {
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`{"apiVersion":`)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	r := openTemp(t)
	_, err = r.InstallZip(buf.Bytes())
	if err == nil {
		t.Fatal("坏 JSON 应被拒绝")
	}
	var rejected *RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("应为 *RejectedError，实际 %T: %v", err, err)
	}
	if len(rejected.Violations) == 0 || rejected.Violations[0].RuleID != manifest.RuleParse {
		t.Fatalf("应携带 %s 诊断，实际 %+v", manifest.RuleParse, rejected.Violations)
	}
}
