// 本文件（wiring_regression_test.go）：0093/CR-356/CR-357 接线回归测试。
//
// truss: v2.5.8-alpha

package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

func TestPluginFactoryDepsReadsCapDepsAtCallTime(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	deps := st.pluginFactoryDeps(
		map[string]string{"p": "tok"},
		map[string]string{"p": t.TempDir()},
		map[string]string{"p": t.TempDir()},
	)
	// 首次 load 在 app.Run 装配 capDeps 之前发生：factory 端口必须读取调用时的 s.capDeps。
	st.capDeps = httpapi.CapabilityDeps{
		Host: fakeCapabilityHost{},
	}
	got, err := deps.ExecForPlugin("p", "fs.read", nil)
	if err != nil || got != "ok" {
		t.Fatalf("exec port did not see assigned capDeps: %#v %v", got, err)
	}
	if _, err := deps.OpenFileForPlugin("p", "x.txt", "r"); err == nil || !strings.Contains(err.Error(), "open:p:x.txt") {
		t.Fatalf("open-file port did not see assigned capDeps: %v", err)
	}
}

type fakeCapabilityHost struct{}

func (fakeCapabilityHost) Read(plugin, path string) ([]byte, error)     { return []byte("ok"), nil }
func (fakeCapabilityHost) Write(plugin, path string, data []byte) error { return nil }
func (fakeCapabilityHost) Stat(plugin, path string) (os.FileInfo, error) {
	return nil, errors.New("unsupported")
}
func (fakeCapabilityHost) List(plugin, path string) ([]os.DirEntry, error) { return nil, nil }
func (fakeCapabilityHost) OpenFile(plugin, path, mode string) (*capability.OpenedFile, error) {
	return nil, errors.New("open:" + plugin + ":" + path)
}

func TestForkForProjectSharesProjectRegistry(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	rt := st.forkForProject(&projectContext{ID: "p"})
	if rt.projectReg() != st.projectReg() {
		t.Fatal("CR-357: project fork must share the root stack project registry")
	}
}
