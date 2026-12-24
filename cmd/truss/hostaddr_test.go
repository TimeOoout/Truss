// 本文件（hostaddr_test.go）：客户端 -addr 未指定时读取 <data>/truss.addr 的回归测试。
//
// truss: v2.6.2-alpha

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveHostAddrPrefersExplicitThenAddrFileThenDefault(t *testing.T) {
	data := t.TempDir()
	if got := resolveHostAddr("", data); got != fallbackHostAddr {
		t.Fatalf("missing addr file: got %q want %q", got, fallbackHostAddr)
	}
	if err := os.WriteFile(filepath.Join(data, "truss.addr"), []byte(" 127.0.0.1:7801 \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveHostAddr("", data); got != "127.0.0.1:7801" {
		t.Fatalf("truss.addr fallback: got %q", got)
	}
	if got := resolveHostAddr("127.0.0.1:9999", data); got != "127.0.0.1:9999" {
		t.Fatalf("explicit -addr must win: got %q", got)
	}
}

func TestHostHTTPUsesAddrFileWhenAddrFlagOmitted(t *testing.T) {
	const wantToken = "admin-test-token"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Truss-Token") != wantToken {
			http.Error(w, "bad token", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer ts.Close()
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "admin.token"), []byte(wantToken+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "truss.addr"), []byte(strings.TrimPrefix(ts.URL, "http://")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Equivalent to a client command that did not pass -addr: hostHTTP gets an empty addr.
	status, raw, err := (&hostHTTP{addr: "", dataDir: data}).request(context.Background(), http.MethodGet, "/healthz", nil, "")
	if err != nil || status != http.StatusOK || !strings.Contains(string(raw), `"status":"ok"`) {
		t.Fatalf("hostHTTP did not use data/truss.addr: status=%d raw=%s err=%v", status, raw, err)
	}
}

func TestHostRequestErrorMentionsAddrHint(t *testing.T) {
	err := hostRequestError("127.0.0.1:1", "D:/data", context.DeadlineExceeded)
	if err == nil || !strings.Contains(err.Error(), "-addr") || !strings.Contains(err.Error(), "truss.addr") {
		t.Fatalf("connection error should point to -addr/truss.addr: %v", err)
	}
}
