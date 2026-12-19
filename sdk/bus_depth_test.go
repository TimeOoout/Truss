package sdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// CR-200 回归：SDK publish 带上当前 call depth，不自行 +1（由宿主投递计）。
func TestPublishCarriesCurrentCallDepth(t *testing.T) {
	got := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Truss-Call-Depth")
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	defer srv.Close()
	ctx := withCallDepth(withHost(context.Background(), &host{name: "p", addr: strings.TrimPrefix(srv.URL, "http://"), token: "tok"}), 2)
	if err := Publish(ctx, "topic", []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	if got != "2" {
		t.Fatalf("depth header = %q, want 2", got)
	}
}
