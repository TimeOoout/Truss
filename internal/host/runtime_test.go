// 本文件（runtime_test.go）：Host RuntimeManager generation 缓存/重试/失效独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type hostFakeRuntime struct {
	gen     uint64
	stopped int
}

func TestRuntimeManagerClearsStoppedRuntimeOnBuildFailureAndRetries(t *testing.T) {
	reg := NewProjectRegistry[*hostFakeRuntime]()
	pc := &ProjectContext[*hostFakeRuntime]{RuntimeGen: 1}
	reg.Lock()
	reg.ProjectsLocked()["p"] = pc
	reg.Unlock()
	builds := 0
	failBuild := false
	var pending *hostFakeRuntime
	m := &RuntimeManager[*hostFakeRuntime]{
		Registry: reg,
		Hooks: RuntimeHooks[*hostFakeRuntime]{
			Valid: func(pc *ProjectContext[*hostFakeRuntime], rt *hostFakeRuntime) bool {
				return rt != nil && rt.gen == pc.RuntimeGen
			},
			Stop: func(_ context.Context, rt *hostFakeRuntime) {
				if rt != nil {
					rt.stopped++
				}
			},
			Build: func(context.Context, *ProjectContext[*hostFakeRuntime]) (*hostFakeRuntime, error) {
				builds++
				if failBuild {
					return nil, errors.New("build failed")
				}
				return &hostFakeRuntime{}, nil
			},
			SetRuntimeGen: func(rt *hostFakeRuntime, gen uint64) { rt.gen = gen },
		},
	}
	old, err := m.Get(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	pending = old
	m.Invalidate() // old becomes stale and will be stopped before the rebuild attempt
	failBuild = true
	if _, err := m.Get(context.Background(), pc); err == nil {
		t.Fatal("expected build failure")
	}
	if pc.Runtime != nil {
		t.Fatalf("failed build left stopped runtime cached: %#v", pending)
	}
	if pending.stopped != 1 {
		t.Fatalf("old runtime should be stopped exactly once before failed build, got %d", pending.stopped)
	}
	failBuild = false
	retried, err := m.Get(context.Background(), pc)
	if err != nil {
		t.Fatalf("Get must retry build after a failed attempt: %v", err)
	}
	if retried == old || builds != 3 || pc.Runtime != retried {
		t.Fatalf("retry did not build a fresh runtime: builds=%d old=%v retried=%v", builds, old, retried)
	}
}

func TestRuntimeManagerConcurrentGetSingleFlight(t *testing.T) {
	reg := NewProjectRegistry[*hostFakeRuntime]()
	pc := &ProjectContext[*hostFakeRuntime]{RuntimeGen: 1}
	reg.Lock()
	reg.ProjectsLocked()["p"] = pc
	reg.Unlock()
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	builds := 0
	m := &RuntimeManager[*hostFakeRuntime]{
		Registry: reg,
		Hooks: RuntimeHooks[*hostFakeRuntime]{
			Valid: func(pc *ProjectContext[*hostFakeRuntime], rt *hostFakeRuntime) bool {
				return rt != nil && rt.gen == pc.RuntimeGen
			},
			Stop: func(context.Context, *hostFakeRuntime) {},
			Build: func(context.Context, *ProjectContext[*hostFakeRuntime]) (*hostFakeRuntime, error) {
				builds++
				once.Do(func() { close(started) })
				<-release
				return &hostFakeRuntime{}, nil
			},
			SetRuntimeGen: func(rt *hostFakeRuntime, gen uint64) { rt.gen = gen },
		},
	}
	const callers = 12
	goGate := make(chan struct{})
	results := make([]*hostFakeRuntime, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-goGate
			rt, err := m.Get(context.Background(), pc)
			results[i] = rt
			if err != nil {
				errs <- err
			}
		}(i)
	}
	close(goGate)
	<-started
	// Let all other callers reach Get and wait on the per-project build mutex.
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Get failed: %v", err)
	}
	if builds != 1 {
		t.Fatalf("concurrent Get started %d builds; want single-flight build=1", builds)
	}
	for i, rt := range results {
		if rt == nil || rt != results[0] {
			t.Fatalf("caller %d got different runtime: %p want %p", i, rt, results[0])
		}
	}
}

func TestRuntimeManagerCachesRetriesAndInvalidates(t *testing.T) {
	reg := NewProjectRegistry[*hostFakeRuntime]()
	pc := &ProjectContext[*hostFakeRuntime]{RuntimeGen: 1}
	reg.Lock()
	projects := reg.ProjectsLocked()
	projects["p"] = pc
	reg.Unlock()
	builds := 0
	var built []*hostFakeRuntime
	m := &RuntimeManager[*hostFakeRuntime]{
		Registry: reg,
		Hooks: RuntimeHooks[*hostFakeRuntime]{
			Valid: func(pc *ProjectContext[*hostFakeRuntime], rt *hostFakeRuntime) bool {
				return rt != nil && rt.gen == pc.RuntimeGen
			},
			Stop: func(_ context.Context, rt *hostFakeRuntime) {
				if rt != nil {
					rt.stopped++
				}
			},
			Build: func(_ context.Context, pc *ProjectContext[*hostFakeRuntime]) (*hostFakeRuntime, error) {
				builds++
				if builds == 1 {
					// 模拟 build 期间发生 reload/spec invalidation（CR-278）。
					reg.Lock()
					pc.RuntimeGen++
					reg.Unlock()
				}
				rt := &hostFakeRuntime{}
				built = append(built, rt)
				return rt, nil
			},
			SetRuntimeGen: func(rt *hostFakeRuntime, gen uint64) { rt.gen = gen },
		},
	}
	ctx := context.Background()
	rt, err := m.Get(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	if rt == nil || builds != 2 || rt.gen != 2 || len(built) != 2 || built[0].stopped != 1 {
		t.Fatalf("stale build retry wrong: rt=%#v builds=%d built=%d", rt, builds, len(built))
	}
	again, err := m.Get(ctx, pc)
	if err != nil || again != rt || builds != 2 {
		t.Fatalf("cached runtime should not rebuild: builds=%d err=%v", builds, err)
	}
	got := m.Runtimes(func(_ *ProjectContext[*hostFakeRuntime], rt *hostFakeRuntime) bool { return rt != nil })
	if len(got) != 1 || got[0] != rt {
		t.Fatalf("runtime snapshot wrong: %#v", got)
	}
	m.Invalidate()
	rt2, err := m.Get(ctx, pc)
	if err != nil || rt2 == rt || builds != 3 || rt.stopped != 1 || rt2.gen != 3 {
		t.Fatalf("invalidate/rebuild wrong: rt2=%#v builds=%d oldStopped=%d", rt2, builds, rt.stopped)
	}
}
