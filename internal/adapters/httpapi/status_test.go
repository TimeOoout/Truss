package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

// TestPluginStatusEndpoint 验证运行状态端点（CR-071）。
func TestPluginStatusEndpoint(t *testing.T) {
	r := NewRouter("test", WithInsecureNoAuth(),
		WithInsecureNoAuth(),
		WithPluginStatus(func() []PluginStatus {
			return []PluginStatus{{ID: "a@1.0.0", State: "running", Layer: 0}}
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/v1/plugins/status", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("状态端点应 200，实际 %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "running") {
		t.Fatalf("响应应包含状态: %s", w.Body.String())
	}
}

// TestPluginStatusEmptyIsArray 验证没有插件时返回 [] 而不是 null（CR-092）。
func TestPluginStatusEmptyIsArray(t *testing.T) {
	r := NewRouter("test", WithInsecureNoAuth(), WithInsecureNoAuth(), WithPluginStatus(func() []PluginStatus { return nil }))

	req := httptest.NewRequest(http.MethodGet, "/v1/plugins/status", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !strings.Contains(w.Body.String(), `"plugins":[]`) {
		t.Fatalf("空列表应序列化为 []，实际 %s", w.Body.String())
	}
}

// activationStore 模拟"安装成功但激活失败"。
type activationStore struct {
	recs []registry.Record
	err  error
}

func (s *activationStore) List() []registry.Record { return s.recs }

func (s *activationStore) InstallZip([]byte) ([]registry.Record, error) { return s.recs, nil }

func (s *activationStore) Uninstall(string) error { return nil }

func (s *activationStore) LastActivation() error { return s.err }

// TestInstallReportsActivationError 验证激活失败不会被吞掉。
func TestInstallReportsActivationError(t *testing.T) {
	store := &activationStore{err: errors.New("插件启动失败")}
	r := NewRouter("test", WithInsecureNoAuth(), WithInsecureNoAuth(), WithStore(store))

	req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("安装本身成功应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "activationError") {
		t.Fatalf("应报告 activationError: %s", w.Body.String())
	}
}
