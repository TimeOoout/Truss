package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

// fakeRuntime 是集成测试用的运行时：记录启停次数，不产生子进程。
type fakeRuntime struct {
	startErr error
	starts   int
	stops    int
}

func (f *fakeRuntime) Start(context.Context) error {
	f.starts++
	return f.startErr
}

func (f *fakeRuntime) Health(context.Context) error { return nil }

func (f *fakeRuntime) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (f *fakeRuntime) Stop(context.Context) error {
	f.stops++
	return nil
}

// newTestStack 建一个只含一个 exec 插件的栈，运行时可注入。
func newTestStack(t *testing.T, rt runtime.Runtime) (*stack, *registry.Registry) {
	t.Helper()

	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开注册表失败: %v", err)
	}

	m := &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    "itest",
			Version: "1.0.0",
			Mode:    manifest.ModeExec,
			Runtime: manifest.Runtime{Command: "plugin.exe"},
		},
	}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatalf("安装测试插件失败: %v", err)
	}

	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil }
	return st, reg
}

// TestStackLoadsAndActivates 覆盖"安装 → 重建（待打开）→ Open 进入运行态"（M21 按需启动）。
func TestStackLoadsAndActivates(t *testing.T) {
	rt := &fakeRuntime{}
	st, _ := newTestStack(t, rt)

	ctx := context.Background()
	if err := st.reload(ctx); err != nil {
		t.Fatalf("reload 失败: %v", err)
	}
	defer st.stop(ctx)

	// v2 按需启动：reload 不自动启动新装插件
	statuses := st.statuses()
	if len(statuses) != 1 || string(statuses[0].State) != "pending" {
		t.Fatalf("reload 后应为 pending，实际 %+v", statuses)
	}
	if rt.starts != 0 {
		t.Fatalf("未打开前不应启动，实际 %d", rt.starts)
	}
	if err := st.schedNow().Open(ctx, "itest@1.0.0"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	statuses = st.statuses()
	if len(statuses) != 1 || string(statuses[0].State) != "running" {
		t.Fatalf("Open 后应有一个 running 实例，实际 %+v", statuses)
	}
	if rt.starts != 1 {
		t.Fatalf("运行时应被启动一次，实际 %d", rt.starts)
	}
	if len(st.pluginsNow()) != 1 {
		t.Fatal("应生成一个插件令牌")
	}
}

// TestStackUninstallRevokes 覆盖"卸载 → 重建 → 令牌撤销、实例消失"。
func TestStackUninstallRevokes(t *testing.T) {
	rt := &fakeRuntime{}
	st, reg := newTestStack(t, rt)

	ctx := context.Background()
	if err := st.reload(ctx); err != nil {
		t.Fatalf("初始 reload 失败: %v", err)
	}
	if len(st.pluginsNow()) != 1 {
		t.Fatal("安装后应有一个令牌")
	}
	if err := st.schedNow().Open(ctx, "itest@1.0.0"); err != nil {
		t.Fatalf("Open: %v", err)
	}

	recs := reg.List()
	if err := reg.Uninstall(recs[0].ID); err != nil {
		t.Fatalf("卸载失败: %v", err)
	}
	if err := st.reload(ctx); err != nil {
		t.Fatalf("卸载后 reload 失败: %v", err)
	}
	defer st.stop(ctx)

	if got := len(st.pluginsNow()); got != 0 {
		t.Fatalf("卸载后令牌应被撤销，实际还剩 %d 个", got)
	}
	if got := len(st.statuses()); got != 0 {
		t.Fatalf("卸载后不应有实例，实际 %d", got)
	}
	if rt.stops == 0 {
		t.Fatal("卸载重建时应停掉旧运行时")
	}
}

// TestStackStartFailureIsReported 覆盖"插件启动失败"：错误要能上报，但不阻断加载。
func TestStackStartFailureIsReported(t *testing.T) {
	boom := errors.New("启动失败")
	rt := &fakeRuntime{startErr: boom}
	st, _ := newTestStack(t, rt)

	ctx := context.Background()
	if err := st.load(ctx); err != nil {
		t.Fatalf("加载不应因启动失败而失败: %v", err)
	}
	if err := st.startErr(ctx); !errors.Is(err, boom) {
		t.Fatalf("启动错误应被上报，实际 %v", err)
	}

	statuses := st.statuses()
	if len(statuses) != 1 || string(statuses[0].State) != "failed" {
		t.Fatalf("实例应标记 failed，实际 %+v", statuses)
	}
	st.stop(ctx)
}
