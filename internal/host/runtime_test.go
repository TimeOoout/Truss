// 本文件（runtime_test.go）：Host RuntimeManager generation 缓存/重试/失效独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"testing"
)

type hostFakeRuntime struct {
	gen     uint64
	stopped int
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
