package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// fake 是测试用的运行时：记录调用顺序，并按需注入失败。
type fake struct {
	id string

	mu     sync.Mutex
	starts int
	stops  int

	startErr  error
	healthErr error

	// onStart 在 Start 里被调用，用来做并发同步。
	onStart func(ctx context.Context) error
	// rec 记录 "<id>:start" / "<id>:stop"。
	rec *recorder
}

func (f *fake) Start(ctx context.Context) error {
	if f.rec != nil {
		f.rec.add(f.id + ":start")
	}
	f.mu.Lock()
	f.starts++
	f.mu.Unlock()
	if f.onStart != nil {
		if err := f.onStart(ctx); err != nil {
			return err
		}
	}
	return f.startErr
}

func (f *fake) Health(context.Context) error { return f.healthErr }

func (f *fake) Call(_ context.Context, _ string, in json.RawMessage) (json.RawMessage, error) {
	return in, nil
}

func (f *fake) Stop(context.Context) error {
	if f.rec != nil {
		f.rec.add(f.id + ":stop")
	}
	f.mu.Lock()
	f.stops++
	f.mu.Unlock()
	return nil
}

// recorder 是并发安全的调用记录器。
type recorder struct {
	mu    sync.Mutex
	order []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.order = append(r.order, s)
}

func (r *recorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.order...)
}

// mk 构造一份结构合法的清单，hard 是硬依赖的插件名。
func mk(name string, hard ...string) *manifest.Manifest {
	m := &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    name,
			Version: "1.0.0",
			Mode:    manifest.ModeWasm, SDK: true,
			Tools: []manifest.Tool{{
				Name:         "Ping",
				InputSchema:  []byte(`{"type":"object"}`),
				OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{Entry: "plugin.wasm"},
		},
	}
	for _, d := range hard {
		m.Declared.Dependencies.Hard = append(m.Declared.Dependencies.Hard,
			manifest.Dependency{Name: d, VersionRange: "1.0.0", OnFailure: "abort"})
	}
	return m
}

// factoryOf 让每个插件拿到一个带记录器的 fake。
func factoryOf(r *recorder) Factory {
	return func(m *manifest.Manifest) (runtime.Runtime, error) {
		return &fake{id: m.Declared.Name, rec: r}, nil
	}
}

// TestStartRespectsLayers 验证依赖先于依赖方启动：a→b→c 的启动顺序必须是 c,b,a。
func TestStartRespectsLayers(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{
		mk("a", "b"),
		mk("b", "c"),
		mk("c"),
	}, factoryOf(r))
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	defer func() { _ = s.Stop(context.Background()) }()

	want := []string{"c:start", "b:start", "a:start"}
	got := r.list()
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("启动顺序 = %v，期望 %v", got, want)
		}
	}
}

// TestSameLayerConcurrent 验证同层插件并发启动。
//
// 两个插件的 Start 都阻塞在 release 上；如果实现是串行的，
// 只有一个能进入，收集两个信号时就会超时。
func TestSameLayerConcurrent(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})

	s, err := New([]*manifest.Manifest{mk("x"), mk("y")},
		func(m *manifest.Manifest) (runtime.Runtime, error) {
			id := m.Declared.Name
			return &fake{id: id, onStart: func(ctx context.Context) error {
				entered <- id
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}}, nil
		},
		WithStartTimeout(3*time.Second),
	)
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- s.Start(context.Background()) }()

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case id := <-entered:
			seen[id] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("同层插件没有并发启动（只看到 %v）", seen)
		}
	}
	close(release)

	if err := <-done; err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	if !seen["x"] || !seen["y"] {
		t.Fatalf("两个插件都应启动，实际 %v", seen)
	}
	_ = s.Stop(context.Background())
}

// TestStartFailureRollsBack 验证启动失败会回滚，且上层不会被启动。
func TestStartFailureRollsBack(t *testing.T) {
	bad := errors.New("boom")
	r := &recorder{}

	s, err := New([]*manifest.Manifest{
		mk("a", "b"),
		mk("b"),
	}, func(m *manifest.Manifest) (runtime.Runtime, error) {
		f := &fake{id: m.Declared.Name, rec: r}
		if m.Declared.Name == "b" {
			f.startErr = bad
		}
		return f, nil
	})
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	err = s.Start(context.Background())
	if err == nil {
		t.Fatal("依赖启动失败时 Start 应返回错误")
	}
	if !errors.Is(err, bad) {
		t.Fatalf("错误应包含底层原因，实际: %v", err)
	}

	for _, st := range s.Status() {
		if st.ID == "a@1.0.0" && st.State != StatePending {
			t.Fatalf("依赖失败时上层不应启动，实际状态 %s", st.State)
		}
	}
	if err := s.Start(context.Background()); !errors.Is(err, ErrStopped) {
		t.Fatalf("回滚后再次 Start 应返回 ErrStopped，实际: %v", err)
	}
}

// TestHealthFailureRollsBack 验证健康检查失败同样算启动失败。
func TestHealthFailureRollsBack(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("a")},
		func(m *manifest.Manifest) (runtime.Runtime, error) {
			return &fake{id: "a", healthErr: errors.New("unhealthy")}, nil
		})
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	if err := s.Start(context.Background()); err == nil {
		t.Fatal("健康检查失败时 Start 应返回错误")
	}
}

// TestCycleRejected 验证成环的集合在构造阶段就被拒绝。
func TestCycleRejected(t *testing.T) {
	_, err := New([]*manifest.Manifest{
		mk("a", "b"),
		mk("b", "a"),
	}, func(m *manifest.Manifest) (runtime.Runtime, error) { return &fake{}, nil })

	if err == nil {
		t.Fatal("成环应返回错误")
	}
}

// TestBlockingViolationRejected 验证缺依赖的集合被拒绝。
func TestBlockingViolationRejected(t *testing.T) {
	_, err := New([]*manifest.Manifest{mk("a", "ghost")},
		func(m *manifest.Manifest) (runtime.Runtime, error) { return &fake{}, nil })

	if err == nil {
		t.Fatal("幻影依赖应返回错误")
	}
}

// TestDeferredDependencyCheck 验证激活期依赖检查：缺依赖插件标记 failed，其余照常启动（M21）。
func TestDeferredDependencyCheck(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{mk("a", "ghost"), mk("b")},
		factoryOf(r), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatalf("启用延迟依赖检查时 New 不应失败: %v", err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = s.Stop(context.Background()) }()
	states := map[string]State{}
	for _, st := range s.Status() {
		states[st.ID] = st.State
	}
	if states["a@1.0.0"] != StateFailed {
		t.Fatalf("缺依赖的 a 应为 failed，实际 %v", states["a@1.0.0"])
	}
	if states["b@1.0.0"] != StateRunning {
		t.Fatalf("无关的 b 应正常运行，实际 %v", states["b@1.0.0"])
	}
}

// TestStopReverseOrder 验证停止顺序与启动相反，且状态落到 stopped。
func TestStopReverseOrder(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{
		mk("a", "b"),
		mk("b"),
	}, factoryOf(r))
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	if err := s.Stop(ctx); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}

	for _, st := range s.Status() {
		if st.State != StateStopped {
			t.Fatalf("%s 状态应为 stopped，实际 %s", st.ID, st.State)
		}
	}

	order := r.list()
	if len(order) < 2 || order[len(order)-2] != "a:stop" || order[len(order)-1] != "b:stop" {
		t.Fatalf("停止顺序不对: %v", order)
	}
}

// TestStartTwiceAndStopIdempotent 验证生命周期边界。
func TestStartTwiceAndStopIdempotent(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("a")},
		func(m *manifest.Manifest) (runtime.Runtime, error) { return &fake{id: "a"}, nil })
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	if err := s.Start(ctx); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("重复 Start 应返回 ErrAlreadyStarted，实际: %v", err)
	}
	if err := s.Stop(ctx); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	if err := s.Stop(ctx); err != nil {
		t.Fatalf("重复 Stop 应幂等，实际: %v", err)
	}
}

// TestOpenStartsDependencyClosure 验证按需打开会启动硬依赖闭包，并复用已运行实例（M21）。
func TestOpenStartsDependencyClosure(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{mk("b", "a"), mk("a")},
		factoryOf(r), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "b@1.0.0"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Stop(ctx) }()
	states := map[string]State{}
	for _, st := range s.Status() {
		states[st.ID] = st.State
	}
	if states["a@1.0.0"] != StateRunning || states["b@1.0.0"] != StateRunning {
		t.Fatalf("b 的依赖闭包应都被启动: %v", states)
	}
	starts := map[string]int{}
	for _, o := range r.order {
		if len(o) > 6 && o[len(o)-6:] == ":start" {
			starts[o[:len(o)-6]]++
		}
	}
	if starts["a"] != 1 || starts["b"] != 1 {
		t.Fatalf("a、b 应各启动一次: %v %v", starts, r.order)
	}
	// 再次打开：已运行实例复用，不重复启动
	if err := s.Open(ctx, "b@1.0.0"); err != nil {
		t.Fatalf("重复 Open: %v", err)
	}
	starts2 := map[string]int{}
	for _, o := range r.order {
		if len(o) > 6 && o[len(o)-6:] == ":start" {
			starts2[o[:len(o)-6]]++
		}
	}
	if starts2["a"] != 1 || starts2["b"] != 1 {
		t.Fatalf("重复 Open 不应重复启动: %v", r.order)
	}
}

// TestOpenFailsWhenDependencyMissing 验证缺硬依赖时 Open 失败且不启动目标。
func TestOpenFailsWhenDependencyMissing(t *testing.T) {
	r := &recorder{}
	s, err := New([]*manifest.Manifest{mk("c", "ghost")},
		factoryOf(r), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Open(context.Background(), "c@1.0.0"); err == nil {
		t.Fatal("缺依赖时 Open 应报错")
	}
	for _, o := range r.order {
		if o == "c:start" {
			t.Fatal("缺依赖时不应启动 c")
		}
	}
}

func schedulerStates(s *Scheduler) map[string]State {
	out := map[string]State{}
	for _, st := range s.Status() {
		out[st.ID] = st.State
	}
	return out
}

func TestSchedulerCloseStopsDependents(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("b", "a"), mk("a")}, factoryOf(&recorder{}), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "b@1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	states := schedulerStates(s)
	if states["a@1.0.0"] != StateStopped || states["b@1.0.0"] != StateStopped {
		t.Fatalf("关闭 a 应连带停止 b: %v", states)
	}
	// 重新只打开 a：b 不应被自动重启
	if err := s.Open(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	states = schedulerStates(s)
	if states["a@1.0.0"] != StateRunning || states["b@1.0.0"] != StateStopped {
		t.Fatalf("重新 Open(a) 只应启动 a: %v", states)
	}
}

func TestSchedulerReapIdleSkipsActiveDependent(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("b", "a"), mk("a")}, factoryOf(&recorder{}),
		WithDeferredDependencyCheck(), WithIdleTimeout(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "b@1.0.0"); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Minute)
	s.instances["a@1.0.0"].touch(old)
	if got := s.ReapIdle(ctx); len(got) != 0 {
		t.Fatalf("a 仍有活跃依赖方 b，不应回收: %v", got)
	}
	if schedulerStates(s)["a@1.0.0"] != StateRunning {
		t.Fatal("a 应仍为 running")
	}
	s.instances["b@1.0.0"].touch(old)
	got := s.ReapIdle(ctx)
	if len(got) != 2 {
		t.Fatalf("a、b 都空闲时应都回收: %v", got)
	}
	states := schedulerStates(s)
	if states["a@1.0.0"] != StateStopped || states["b@1.0.0"] != StateStopped {
		t.Fatalf("回收后都应为 stopped: %v", states)
	}
}

func TestSchedulerCallOnlyWhenRunning(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("a")}, factoryOf(&recorder{}), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.Call(ctx, "a@1.0.0", "Ping", json.RawMessage(`{}`)); err == nil {
		t.Fatal("未运行时 Call 应报错")
	}
	if err := s.Open(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	out, err := s.Call(ctx, "a@1.0.0", "Ping", json.RawMessage(`{"x":1}`))
	if err != nil || string(out) != `{"x":1}` {
		t.Fatalf("Call 结果不对: %s %v", out, err)
	}
	if s.instances["a@1.0.0"].usedAt().IsZero() {
		t.Fatal("Call 应刷新 lastUsed")
	}
	if err := s.Close(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Call(ctx, "a@1.0.0", "Ping", json.RawMessage(`{}`)); err == nil {
		t.Fatal("关闭后 Call 应报错")
	}
}

func TestSchedulerCallDependency(t *testing.T) {
	s, err := New([]*manifest.Manifest{mk("b", "a"), mk("a"), mk("c")}, factoryOf(&recorder{}), WithDeferredDependencyCheck())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "b@1.0.0"); err != nil {
		t.Fatal(err)
	}
	out, err := s.CallDependency(ctx, "b", "a", "Ping", json.RawMessage(`{"x":1}`))
	if err != nil || string(out) != `{"x":1}` {
		t.Fatalf("声明过的依赖边调用应成功: %s %v", out, err)
	}
	if _, err := s.CallDependency(ctx, "b", "c", "Ping", json.RawMessage(`{}`)); err == nil {
		t.Fatal("不在声明依赖边上的目标应被拒绝")
	}
	if _, err := s.CallDependency(ctx, "b", "b", "Ping", json.RawMessage(`{}`)); err == nil {
		t.Fatal("自调用应被拒绝")
	}
}

type gatedRuntime struct {
	entered chan struct{}
	release chan struct{}
}

func (g *gatedRuntime) Start(context.Context) error  { return nil }
func (g *gatedRuntime) Health(context.Context) error { return nil }
func (g *gatedRuntime) Stop(context.Context) error   { return nil }
func (g *gatedRuntime) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	close(g.entered)
	<-g.release
	return json.RawMessage(`{}`), nil
}

func TestReapIdleSkipsInFlightCall(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	rt := &gatedRuntime{entered: entered, release: release}
	s, err := New([]*manifest.Manifest{mk("a")},
		func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil },
		WithDeferredDependencyCheck(), WithIdleTimeout(20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Call(ctx, "a@1.0.0", "Ping", json.RawMessage(`{}`))
		done <- err
	}()
	<-entered
	time.Sleep(50 * time.Millisecond)
	if got := s.ReapIdle(ctx); len(got) != 0 {
		t.Fatalf("进行中的 Call 不应被回收: %v", got)
	}
	if schedulerStates(s)["a@1.0.0"] != StateRunning {
		t.Fatal("调用中的实例应仍为 running")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s.instances["a@1.0.0"].touch(time.Now().Add(-time.Minute))
	if got := s.ReapIdle(ctx); len(got) != 1 {
		t.Fatalf("调用结束后空闲应被回收: %v", got)
	}
}

// TestOpenAfterCloseRecreatesRuntime：Close 后重新 Open 必须通过 factory 重建一次性 Runtime。
func TestOpenAfterCloseRecreatesRuntime(t *testing.T) {
	r := &recorder{}
	count := 0
	f := func(m *manifest.Manifest) (runtime.Runtime, error) {
		count++
		return &fake{id: m.Declared.Name, rec: r}, nil
	}
	s, err := New([]*manifest.Manifest{mk("a")}, f, WithDeferredDependencyCheck())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Open(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(ctx, "a@1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Open(ctx, "a@1.0.0"); err != nil {
		t.Fatalf("Close 后重新 Open 应重建运行时: %v", err)
	}
	if count != 2 {
		t.Fatalf("factory 应被调用 2 次（New + 重启），实际 %d", count)
	}
	if got := schedulerStates(s)["a@1.0.0"]; got != StateRunning {
		t.Fatalf("重新打开后应为 running，实际 %s", got)
	}
	_ = s.Stop(ctx)
}
