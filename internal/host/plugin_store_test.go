// 本文件（plugin_store_test.go）：Host LoggedStore 激活状态与卸载前停插件回调独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/support/logging"
)

func TestLoggedStoreActivationAndStopCallback(t *testing.T) {
	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log, err := logging.Open(filepath.Join(t.TempDir(), ".log"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	stopped := ""
	store := NewLoggedStore(reg, log, nil, func(id string) { stopped = id })
	wantErr := errors.New("activation failed")
	store.setActivation(wantErr)
	if !errors.Is(store.LastActivation(), wantErr) {
		t.Fatal("LastActivation should return the stored error")
	}
	if err := store.Uninstall("missing"); err == nil {
		t.Fatal("uninstalling missing record should fail")
	}
	if stopped != "missing" {
		t.Fatalf("StopPlugin callback not invoked before uninstall: %q", stopped)
	}
}
