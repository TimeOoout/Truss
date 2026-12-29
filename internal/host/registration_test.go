// 本文件（registration_test.go）：项目注册文件读取/列出/移除、上下文退役与 runtime 拒绝重建的独立测试（018）。
//
// truss: v2.7.5-alpha

package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeRegistrationTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRegistrationReadListAndRemove(t *testing.T) {
	data := t.TempDir()
	spec := hostTestSpec(t, "agent")
	reg := NewProjectRegistry[any]()
	makeProject := func() (*ProjectContext[any], string, string) {
		root := t.TempDir()
		pjDir := filepath.Join(root, "truss.project")
		if err := os.MkdirAll(pjDir, 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, err := reg.Ensure(pjDir, spec, data, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ctx, root, pjDir
	}
	ctx1, root1, pjDir1 := makeProject()
	ctx2, root2, pjDir2 := makeProject()
	if ctx1.ID == ctx2.ID {
		t.Fatal("两个项目应有不同的项目 ID")
	}
	// 项目 1 额外带 rounds 数据；注销注册必须保留它。
	keepRound := filepath.Join(ProjectRegistrationDir(data, ctx1.ID), "rounds", "r1.json")
	writeRegistrationTestFile(t, keepRound)
	// 只有 runs 数据、没有注册文件的目录不算已注册；非法 ID 目录被忽略。
	writeRegistrationTestFile(t, filepath.Join(data, "projects", "0123456789abcdef", "runs", "workflows", "r1", "run.json"))
	writeRegistrationTestFile(t, filepath.Join(data, "projects", "not-an-id", "root.txt"))

	list := ListProjectRegistrations(data)
	if len(list) != 2 {
		t.Fatalf("应只列出 2 个已注册项目，实际 %d: %+v", len(list), list)
	}
	if list[0].ID > list[1].ID {
		t.Fatalf("列表应按 id 排序: %+v", list)
	}
	read, ok := ReadProjectRegistration(data, ctx1.ID)
	if !ok || read.Root != CanonicalProjectDir(root1) || read.PjDir != CanonicalProjectDir(pjDir1) || !read.HasToken {
		t.Fatalf("注册读取不对: ok=%v %+v (root=%s pjDir=%s)", ok, read, root1, pjDir1)
	}
	if read2, ok := ReadProjectRegistration(data, ctx2.ID); !ok || read2.Root != CanonicalProjectDir(root2) || read2.PjDir != CanonicalProjectDir(pjDir2) {
		t.Fatalf("第二项目注册读取不对: ok=%v %+v (root=%s pjDir=%s)", ok, read2, root2, pjDir2)
	}
	if _, ok := ReadProjectRegistration(data, "not-an-id"); ok {
		t.Fatal("非法 ID 不应读取到注册")
	}

	// 移除项目 1：删除两个注册文件；rounds 数据与仍非空的目录保留。
	if err := RemoveProjectRegistration(data, ctx1.ID); err != nil {
		t.Fatalf("remove registration: %v", err)
	}
	for _, name := range []string{"root.txt", "project.token"} {
		if _, err := os.Stat(filepath.Join(ProjectRegistrationDir(data, ctx1.ID), name)); !os.IsNotExist(err) {
			t.Fatalf("%s 应被删除: %v", name, err)
		}
	}
	if _, err := os.Stat(keepRound); err != nil {
		t.Fatalf("rounds 数据不应被删除: %v", err)
	}
	if _, err := os.Stat(ProjectRegistrationDir(data, ctx1.ID)); err != nil {
		t.Fatalf("非空注册目录应保留: %v", err)
	}
	if err := RemoveProjectRegistration(data, ctx1.ID); err != nil {
		t.Fatalf("重复移除注册应幂等: %v", err)
	}
	if _, ok := ReadProjectRegistration(data, ctx1.ID); ok {
		t.Fatal("移除后不应再读到已注册项目")
	}

	// 移除项目 2：没有其它数据时目录变空并被删除。
	if err := RemoveProjectRegistration(data, ctx2.ID); err != nil {
		t.Fatalf("remove registration: %v", err)
	}
	if _, err := os.Stat(ProjectRegistrationDir(data, ctx2.ID)); !os.IsNotExist(err) {
		t.Fatalf("空注册目录应被删除: %v", err)
	}
	if got := ListProjectRegistrations(data); len(got) != 0 {
		t.Fatalf("移除后应无已注册项目: %+v", got)
	}
	if !ValidProjectID(ctx1.ID) || ValidProjectID("NOT-AN-ID") || ValidProjectID(ctx1.ID+"0") || ValidProjectID("../"+ctx1.ID) {
		t.Fatal("项目 ID 校验边界不对")
	}
	if err := RemoveProjectRegistration(data, "../"+ctx1.ID); !errors.Is(err, ErrInvalidProjectID) {
		t.Fatalf("非法 ID 应返回 ErrInvalidProjectID: %v", err)
	}
}

func TestProjectRegistryUnregisterRetiresContextAndTokens(t *testing.T) {
	data := t.TempDir()
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg := NewProjectRegistry[any]()
	ctx, err := reg.Ensure(pjDir, hostTestSpec(t, "agent"), data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Current(ctx) || reg.ContextByID(ctx.ID) != ctx {
		t.Fatal("ensure 后上下文应已注册")
	}
	if _, ok := reg.ProjectDirForToken(ctx.Token); !ok {
		t.Fatal("ensure 后 token 应可解析")
	}
	removed, rt := reg.Unregister(pjDir)
	var zero any
	if removed != ctx || rt != zero {
		t.Fatalf("unregister 应返回被摘除上下文与零 runtime: %v %v", removed, rt)
	}
	if !ctx.retired {
		t.Fatal("被注销的上下文应标记 retired")
	}
	if _, ok := reg.ProjectDirForToken(ctx.Token); ok {
		t.Fatal("注销后 token 映射必须失效")
	}
	if reg.ContextByID(ctx.ID) != nil || reg.Current(ctx) {
		t.Fatal("注销后内存注册表不应再包含该上下文")
	}
	if reg.AuthorizeProjectRun(ctx.Token, root) {
		t.Fatal("注销后 AuthorizeProjectRun 必须拒绝")
	}
	if removed2, _ := reg.Unregister(pjDir); removed2 != nil {
		t.Fatal("重复注销应返回 nil 上下文")
	}
	// Unregister 只动内存；注册文件由调用方显式移除。
	if _, err := os.Stat(filepath.Join(data, "projects", ctx.ID, "project.token")); err != nil {
		t.Fatalf("Unregister 不应直接删除注册文件: %v", err)
	}
}

func TestRuntimeManagerRejectsRetiredProject(t *testing.T) {
	reg := NewProjectRegistry[*hostFakeRuntime]()
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pc, err := reg.Ensure(pjDir, hostTestSpec(t, "agent"), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	builds := 0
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
				return &hostFakeRuntime{}, nil
			},
			SetRuntimeGen: func(rt *hostFakeRuntime, gen uint64) { rt.gen = gen },
		},
	}
	rt, err := m.Get(context.Background(), pc)
	if err != nil || rt == nil {
		t.Fatalf("首次 Get 应构建 runtime: rt=%v err=%v", rt, err)
	}
	removed, old := reg.Unregister(pjDir)
	if removed != pc || old != rt {
		t.Fatalf("Unregister 应返回上下文与原 runtime: %v %v", removed, old)
	}
	if pc.Runtime != nil {
		t.Fatal("Unregister 应摘除缓存 runtime")
	}
	if _, err := m.Get(context.Background(), pc); !errors.Is(err, ErrProjectNotRegistered) {
		t.Fatalf("retired 上下文不得再构建 runtime: %v", err)
	}
	if builds != 1 {
		t.Fatalf("retired 上下文不应触发新的 Build，实际 builds=%d", builds)
	}
}

func TestRuntimeManagerStopsRuntimeBuiltDuringUnregister(t *testing.T) {
	reg := NewProjectRegistry[*hostFakeRuntime]()
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pc, err := reg.Ensure(pjDir, hostTestSpec(t, "agent"), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	built := &hostFakeRuntime{}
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
				close(started)
				<-release
				return built, nil
			},
			SetRuntimeGen: func(rt *hostFakeRuntime, gen uint64) { rt.gen = gen },
		},
	}
	errCh := make(chan error, 1)
	go func() {
		_, gerr := m.Get(context.Background(), pc)
		errCh <- gerr
	}()
	<-started
	if removed, _ := reg.Unregister(pjDir); removed != pc {
		t.Fatal("Unregister 应摘除上下文")
	}
	close(release)
	if gerr := <-errCh; !errors.Is(gerr, ErrProjectNotRegistered) {
		t.Fatalf("构建期间被注销应返回 ErrProjectNotRegistered: %v", gerr)
	}
	if built.stopped != 1 {
		t.Fatalf("被注销打断的 runtime 应被停止一次，实际 %d", built.stopped)
	}
	if pc.Runtime != nil {
		t.Fatal("已退役上下文不得装回新 runtime")
	}
}
