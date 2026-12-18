// 本文件（bus_test.go）：sdk.Publish / sdk.Subscribe 与事件投递的单元测试。
//
// truss: v2.1.0-alpha
package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublishPostsToHost(t *testing.T) {
	var gotPath, gotToken string
	var body struct {
		Topic string          `json:"topic"`
		Data  json.RawMessage `json:"data"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Truss-Token")
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	defer srv.Close()
	ctx := withHost(context.Background(), &host{name: "p", addr: strings.TrimPrefix(srv.URL, "http://"), token: "tok"})
	if err := Publish(ctx, "word.added", []byte(`{"word":"hi"}`)); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if gotPath != "/v1/bus/publish" || gotToken != "tok" || body.Topic != "word.added" || string(body.Data) != `{"word":"hi"}` {
		t.Fatalf("Publish 请求不对: path=%s token=%s body=%+v", gotPath, gotToken, body)
	}
	if err := Publish(ctx, "t", []byte("{bad")); err == nil {
		t.Fatal("非法 JSON data 应被拒")
	}
}

func TestSubscribeStoresHandlerAndDelivers(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	defer srv.Close()
	eventHandlers.Lock()
	eventHandlers.byTopic = map[string][]func(context.Context, []byte) error{}
	eventHandlers.Unlock()
	ctx := withHost(context.Background(), &host{name: "p", addr: strings.TrimPrefix(srv.URL, "http://"), token: "tok"})
	var got []byte
	if err := Subscribe(ctx, "t", func(_ context.Context, data []byte) error { got = data; return nil }); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if gotPath != "/v1/bus/subscribe" {
		t.Fatalf("Subscribe 请求路径不对: %s", gotPath)
	}
	n, err := deliverEvent(ctx, json.RawMessage(`{"topic":"t","data":{"x":2}}`))
	if err != nil || n != 1 || string(got) != `{"x":2}` {
		t.Fatalf("事件投递不对: n=%d got=%s err=%v", n, got, err)
	}
}
