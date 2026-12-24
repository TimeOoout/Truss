package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

type standaloneRuntime struct {
	starts int
	tool   string
	input  json.RawMessage
}

func (r *standaloneRuntime) Start(context.Context) error  { r.starts++; return nil }
func (r *standaloneRuntime) Health(context.Context) error { return nil }
func (r *standaloneRuntime) Stop(context.Context) error   { return nil }
func (r *standaloneRuntime) Call(_ context.Context, tool string, in json.RawMessage) (json.RawMessage, error) {
	r.tool = tool
	r.input = append(json.RawMessage(nil), in...)
	return json.RawMessage(`{"sum":3}`), nil
}

func standaloneTestStack(t *testing.T, rt runtime.Runtime) (*stack, string) {
	t.Helper()
	reg, err := registry.Open(filepath.Join(t.TempDir(), ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "calc", Version: "1.2.0", Mode: manifest.ModeExec,
		Tools: []manifest.Tool{{
			Name: "Add", InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`),
		}},
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	dataDir := filepath.Join(t.TempDir(), "hostdata")
	st.dataDir = dataDir
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil }
	if err := st.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st, dataDir
}

func TestStandalonePluginCallCore(t *testing.T) {
	rt := &standaloneRuntime{}
	st, dataDir := standaloneTestStack(t, rt)
	ctx := context.Background()
	defer st.stop(ctx)
	res, err := st.callStandalonePlugin(ctx, "calc@1.2.0", "Add", json.RawMessage(`{"a":1,"b":2}`))
	if err != nil {
		t.Fatal(err)
	}
	m := res.(map[string]any)
	if m["plugin"] != "calc" || m["version"] != "1.2.0" || rt.tool != "Add" || string(rt.input) != `{"a":1,"b":2}` {
		t.Fatalf("standalone 结果不对: %#v tool=%q input=%s", m, rt.tool, rt.input)
	}
	recs, rerr := filepath.Glob(filepath.Join(st.reg.Root(), "runs", "plugins", "*", "call.json"))
	if rerr != nil || len(recs) != 1 {
		t.Fatalf("直接调用应在 runs/plugins 留下 call.json: %v %v", recs, rerr)
	}
	if raw, rerr := os.ReadFile(recs[0]); rerr != nil || !strings.Contains(string(raw), `"schema": "truss.plugin-call/v1"`) || !strings.Contains(string(raw), `"caller": "http"`) || !strings.Contains(string(raw), `"status": "ok"`) {
		t.Fatalf("call.json 内容不对: %s %v", raw, rerr)
	}
	if ents, rerr := os.ReadDir(dataDir); rerr == nil && len(ents) > 0 {
		t.Fatalf("standalone 不应创建 run/round/journal 数据: %v", ents)
	} else if rerr != nil && !os.IsNotExist(rerr) {
		t.Fatal(rerr)
	}
	if runs := st.listRuns(); len(runs) != 0 {
		t.Fatalf("standalone 不应创建 run 记录: %+v", runs)
	}
	if _, err := st.callStandalonePlugin(ctx, "calc", "Missing", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "Add") {
		t.Fatalf("未知工具应列可用工具: %v", err)
	}
	if _, err := st.callStandalonePlugin(ctx, "nope", "Add", json.RawMessage(`{}`)); err == nil {
		t.Fatal("未知插件应失败")
	}
	if _, err := st.callStandalonePlugin(ctx, "calc@9.9.9", "Add", json.RawMessage(`{}`)); err == nil {
		t.Fatal("指定未知版本应失败")
	}
	if _, err := st.callStandalonePlugin(ctx, "calc", "__truss_event", json.RawMessage(`{}`)); err == nil {
		t.Fatal("__truss_event 不应可直接调用")
	}
}

func TestStandaloneAndWorkflowInputsSamePlugin(t *testing.T) {
	rt := &standaloneRuntime{}
	st, _ := standaloneTestStack(t, rt)
	ctx := context.Background()
	defer st.stop(ctx)
	if _, err := st.callStandalonePlugin(ctx, "calc", "Add", json.RawMessage(`{"a":1,"b":2}`)); err != nil {
		t.Fatal(err)
	}
	if rt.tool != "Add" || string(rt.input) != `{"a":1,"b":2}` {
		t.Fatalf("standalone input 未原样传入: tool=%q input=%s", rt.tool, rt.input)
	}
	rt.tool, rt.input = "", nil
	proj := filepath.Join(t.TempDir(), "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"calc":{"version":"1.2.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","inputs":{"a":{"type":"number"},"b":{"type":"number"}},"nodes":[{"id":"work","plugin":"calc","tool":"Add","inputs":{"a":"${inputs.a}","b":"${inputs.b}"}}]}`)
	inCtx := httpapi.WithRunInputs(ctx, map[string]json.RawMessage{"a": json.RawMessage(`1`), "b": json.RawMessage(`2`)})
	if _, err := st.runProject(inCtx, proj); err != nil {
		t.Fatalf("workflow inputs run: %v", err)
	}
	if rt.tool != "Add" || string(rt.input) != `{"a":1,"b":2}` {
		t.Fatalf("workflow inputs 未映射到同插件实参: tool=%q input=%s", rt.tool, rt.input)
	}
}

func TestStandalonePluginOpensHardDependency(t *testing.T) {
	reg, err := registry.Open(filepath.Join(t.TempDir(), ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	base := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "base", Version: "1.0.0", Mode: manifest.ModeExec,
		Tools:   []manifest.Tool{{Name: "Calc", InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}},
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	top := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "top", Version: "1.0.0", Mode: manifest.ModeExec,
		Tools:   []manifest.Tool{{Name: "Run", InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}},
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	top.Declared.Dependencies.Hard = []manifest.Dependency{{Name: "base", VersionRange: "1.0.0", OnFailure: "abort"}}
	if _, err := reg.Install([]registry.Package{{Manifest: base, Entry: []byte("bin")}, {Manifest: top, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	rts := map[string]*standaloneRuntime{"base": {}, "top": {}}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = filepath.Join(t.TempDir(), "hostdata")
	st.newRuntime = func(m *manifest.Manifest) (runtime.Runtime, error) { return rts[m.Declared.Name], nil }
	ctx := context.Background()
	if err := st.load(ctx); err != nil {
		t.Fatal(err)
	}
	defer st.stop(ctx)
	if _, err := st.callStandalonePlugin(ctx, "top", "Run", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if rts["top"].tool != "Run" || rts["top"].starts != 1 || rts["base"].starts != 1 {
		t.Fatalf("hard dependency 应自动打开并复用: top=%+v base=%+v", rts["top"], rts["base"])
	}
}
