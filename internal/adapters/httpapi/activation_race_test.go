// 本文件（activation_race_test.go）：CR-368 安装/卸载激活结果读取串行化回归。
//
// truss: v2.5.9-alpha

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

type serialActivationStore struct {
	active atomic.Int32
	max    atomic.Int32
	recs   []registry.Record
}

func (s *serialActivationStore) enter() {
	n := s.active.Add(1)
	for {
		old := s.max.Load()
		if n <= old || s.max.CompareAndSwap(old, n) {
			return
		}
	}
}
func (s *serialActivationStore) exit() { s.active.Add(-1) }

func (s *serialActivationStore) List() []registry.Record { return s.recs }
func (s *serialActivationStore) InstallZip([]byte) ([]registry.Record, error) {
	s.enter()
	defer s.exit()
	time.Sleep(25 * time.Millisecond)
	return s.recs, nil
}
func (s *serialActivationStore) LastActivation() error {
	s.enter()
	defer s.exit()
	time.Sleep(25 * time.Millisecond)
	return nil
}
func (s *serialActivationStore) Uninstall(string) error {
	s.enter()
	defer s.exit()
	time.Sleep(25 * time.Millisecond)
	return nil
}

func TestInstallActivationReadIsSerialized(t *testing.T) {
	store := &serialActivationStore{recs: []registry.Record{{ID: "p1", Name: "p", Version: "1.0.0"}}}
	r := NewRouter("test", WithInsecureNoAuth(), WithStore(store))
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("install status=%d body=%s", w.Code, w.Body.String())
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		req := httptest.NewRequest(http.MethodDelete, "/v1/plugins/p1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("uninstall status=%d body=%s", w.Code, w.Body.String())
		}
	}()
	close(start)
	wg.Wait()
	if got := store.max.Load(); got > 1 {
		t.Fatalf("install/uninstall activation windows overlapped: max concurrent=%d", got)
	}
}
