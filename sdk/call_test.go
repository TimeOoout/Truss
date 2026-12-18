// 本文件（call_test.go）：sdk.Call 宿主代理调用与嵌套深度 header 的测试。
//
// truss: v2.0.0-alpha

package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallHostProxy(t *testing.T) {
	var gotTarget, gotTool, gotDepth, gotToken string
	var gotInput json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/plugin/call" {
			http.NotFound(w, r)
			return
		}
		gotToken = r.Header.Get("X-Truss-Token")
		gotDepth = r.Header.Get("X-Truss-Call-Depth")
		var body struct {
			Target string          `json:"target"`
			Tool   string          `json:"tool"`
			Input  json.RawMessage `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotTarget, gotTool, gotInput = body.Target, body.Tool, body.Input
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"ok":true}}`))
	}))
	defer srv.Close()
	ctx := withHost(context.Background(), &host{
		name: "b", addr: strings.TrimPrefix(srv.URL, "http://"), token: "tok",
	})
	out, err := Call(ctx, "a", "Lookup", []byte(`{"q":1}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if string(out) != `{"ok":true}` || gotTarget != "a" || gotTool != "Lookup" || gotToken != "tok" || gotDepth != "1" {
		t.Fatalf("调用细节不对: out=%s target=%s tool=%s token=%s depth=%s", out, gotTarget, gotTool, gotToken, gotDepth)
	}
	if strings.TrimSpace(string(gotInput)) != `{"q":1}` {
		t.Fatalf("input 未透传: %s", gotInput)
	}
	if _, err := Call(withCallDepth(ctx, 2), "a", "Lookup", []byte(`{}`)); err != nil {
		t.Fatalf("带深度 Call: %v", err)
	}
	if gotDepth != "3" {
		t.Fatalf("嵌套深度应传 depth+1: %s", gotDepth)
	}
}
