// 本文件（project_admin_test.go）：项目注册管理（018）——admin 列表合并运行态、活动 run 拒绝注销、
// 注销只删注册文件并失效内存注册表/token、停止空闲 runtime 的 app 层测试。
//
// truss: v2.7.5-alpha

package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/storage/runstore"
)

func adminProjectList(t *testing.T, st *stack) []host.ProjectSummary {
	t.Helper()
	res, err := st.listAdminProjects()
	if err != nil {
		t.Fatalf("listAdminProjects: %v", err)
	}
	m, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("listAdminProjects result type = %T", res)
	}
	list, ok := m["projects"].([]host.ProjectSummary)
	if !ok {
		t.Fatalf("projects field type = %T", m["projects"])
	}
	return list
}

func findProjectSummary(list []host.ProjectSummary, id string) (host.ProjectSummary, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return host.ProjectSummary{}, false
}

func requireProjectAdminStatus(t *testing.T, err error, want int) {
	t.Helper()
	var pe *httpapi.ProjectAdminError
	if !errors.As(err, &pe) || pe.Status != want {
		t.Fatalf("error = %v, want *httpapi.ProjectAdminError status %d", err, want)
	}
}

func TestAdminProjectListMergesDiskAndMemory(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = data
	defer st.stopAll(context.Background())
	if got := adminProjectList(t, st); len(got) != 0 {
		t.Fatalf("空数据目录应无项目: %+v", got)
	}

	// 内存项目：ensure 后写入注册并由宿主持有 context/token。
	projA := filepath.Join(root, "proj-a")
	writeTestFile(t, filepath.Join(projA, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"a","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(projA, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	if _, err := st.ensureProjectApprovals(projA); err != nil {
		t.Fatal(err)
	}
	pc := mustProjectCtx(t, st, projA)

	// 仅磁盘注册：模拟宿主重启后尚未加载/ensure 的项目。
	rootB := filepath.Join(root, "proj-b")
	pjDirB := filepath.Join(rootB, "truss.project")
	if err := os.MkdirAll(pjDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	idB := host.ProjectIDFor(pjDirB)
	if err := host.WriteProjectRegistration(data, idB, "offline-token", filepath.Dir(host.CanonicalProjectDir(pjDirB))); err != nil {
		t.Fatal(err)
	}
	// 干扰目录：非法 ID 的 root.txt 与只有 runs 数据的合法 ID 目录都不算已注册项目。
	writeTestFile(t, filepath.Join(data, "projects", "not-an-id", "root.txt"), "x")
	writeTestFile(t, filepath.Join(data, "projects", "0123456789abcdef", "runs", "workflows", "r1", "run.json"), "{}")

	list := adminProjectList(t, st)
	if len(list) != 2 {
		t.Fatalf("应列出 2 个项目，实际 %d: %+v", len(list), list)
	}
	a, ok := findProjectSummary(list, pc.ID)
	if !ok {
		t.Fatalf("列表缺少内存项目 %s: %+v", pc.ID, list)
	}
	wantRoot := host.CanonicalProjectDir(projA)
	wantPjDir := host.CanonicalProjectDir(filepath.Join(projA, "truss.project"))
	if a.Root != wantRoot || a.PjDir != wantPjDir {
		t.Fatalf("内存项目 root/pjDir 不对: %+v", a)
	}
	if !a.Registered || !a.HasToken || !a.InMemory || a.Runtime || a.Active || a.ActiveRuns != 0 {
		t.Fatalf("内存项目字段不对: %+v", a)
	}
	b, ok := findProjectSummary(list, idB)
	if !ok {
		t.Fatalf("列表缺少仅磁盘注册项目 %s: %+v", idB, list)
	}
	if !b.Registered || !b.HasToken || b.InMemory || b.Runtime || b.Active || b.ActiveRuns != 0 {
		t.Fatalf("仅磁盘项目字段不对: %+v", b)
	}
	if b.Root != host.CanonicalProjectDir(rootB) || b.PjDir != host.CanonicalProjectDir(pjDirB) {
		t.Fatalf("仅磁盘项目 root/pjDir 不对: %+v", b)
	}

	// 项目 runtime 构建后列表应显示 runtime=true。
	if _, err := st.projectRuntime(context.Background(), pc); err != nil {
		t.Fatalf("projectRuntime: %v", err)
	}
	a, ok = findProjectSummary(adminProjectList(t, st), pc.ID)
	if !ok || !a.Runtime || a.Active {
		t.Fatalf("runtime 字段不对: ok=%v %+v", ok, a)
	}
}

func TestUnregisterProjectRefusesActiveRunThenCleansUp(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "itest", Version: "1.0.0", Publisher: "github.com/timeooout", Mode: manifest.ModeExec,
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	entered := make(chan string, 2)
	release := make(chan struct{})
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) {
		return &blockingRuntime{name: "itest", entered: entered, release: release}, nil
	}
	st.dataDir = data
	proj := filepath.Join(root, "proj-a")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"a","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/itest":{"version":"1.0.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"work","plugin":"github.com/timeooout/itest","tool":"Echo"}]}`)
	id := host.ProjectIDFor(filepath.Join(proj, "truss.project"))
	keepRound := filepath.Join(host.ProjectRegistrationDir(data, id), "rounds", "keep.json")
	writeTestFile(t, keepRound, "{}")

	released := false
	releaseRun := func() {
		if !released {
			released = true
			close(release)
		}
	}
	defer releaseRun()
	done := make(chan error, 1)
	go func() {
		_, rerr := st.runProjectWorkflow(context.Background(), proj, "default")
		done <- rerr
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("run 未进入插件 Call")
	}

	// 活动 run 期间：列表 active=true，注销被拒绝且注册/内存/token 均保留。
	a, ok := findProjectSummary(adminProjectList(t, st), id)
	if !ok || !a.Active || a.ActiveRuns < 1 || !a.Runtime || !a.InMemory {
		t.Fatalf("活动 run 期间列表状态不对: ok=%v %+v", ok, a)
	}
	pc := mustProjectCtx(t, st, proj)
	_, err = st.unregisterProject(context.Background(), id)
	requireProjectAdminStatus(t, err, http.StatusConflict)
	for _, name := range []string{"root.txt", "project.token"} {
		if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), name)); err != nil {
			t.Fatalf("被拒绝时注册文件 %s 应保留: %v", name, err)
		}
	}
	if !st.authorizeProjectRun(pc.Token, proj) {
		t.Fatal("被拒绝时项目 token 应继续有效")
	}

	releaseRun()
	select {
	case rerr := <-done:
		if rerr != nil {
			t.Fatalf("run should finish after release: %v", rerr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run 未在释放后结束")
	}
	rt := pc.Runtime
	if rt == nil {
		t.Fatal("插件 workflow 结束后项目 runtime 应已缓存")
	}

	out, err := st.unregisterProject(context.Background(), id)
	if err != nil {
		t.Fatalf("run 结束后注销应成功: %v", err)
	}
	sum, ok := out.(host.ProjectSummary)
	if !ok {
		t.Fatalf("unregister result type = %T", out)
	}
	if sum.ID != id || sum.Root != host.CanonicalProjectDir(proj) || sum.Registered || sum.HasToken || sum.InMemory || sum.Runtime || sum.Active || sum.ActiveRuns != 0 {
		t.Fatalf("注销后的摘要应反映已移除状态: %+v", sum)
	}
	// 只删 root.txt/project.token；rounds/runs、项目源码与注册目录保留。
	for _, name := range []string{"root.txt", "project.token"} {
		if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, id), name)); !os.IsNotExist(err) {
			t.Fatalf("注册文件 %s 应被删除: %v", name, err)
		}
	}
	if _, err := os.Stat(keepRound); err != nil {
		t.Fatalf("rounds 数据应保留: %v", err)
	}
	runsDir := filepath.Join(data, "projects", id, "runs", "workflows")
	if ents, err := os.ReadDir(runsDir); err != nil || len(ents) == 0 {
		t.Fatalf("runs 历史应保留: err=%v ents=%d", err, len(ents))
	}
	if _, err := os.Stat(filepath.Join(proj, "truss.project", "project.json")); err != nil {
		t.Fatalf("项目源码/工作区不得被删除: %v", err)
	}
	// 内存注册表/token 失效，缓存 runtime 被摘除并停止。
	if st.projectReg().ContextByID(id) != nil {
		t.Fatal("注销后内存注册表不应再有该项目")
	}
	if _, ok := st.projectDirForToken(pc.Token); ok || st.authorizeProjectRun(pc.Token, proj) {
		t.Fatal("注销后项目 token 必须失效")
	}
	if pc.Runtime != nil {
		t.Fatal("注销后缓存的 runtime 应被摘除")
	}
	for _, s := range rt.schedNow().Status() {
		if string(s.State) == "running" {
			t.Fatalf("注销后空闲 runtime 仍运行: %+v", s)
		}
	}
	if _, ok := findProjectSummary(adminProjectList(t, st), id); ok {
		t.Fatal("注销后列表不应再包含该项目")
	}
	// 已退役上下文即使被旧调用方持有，也不得再构建 runtime。
	if _, err := st.projectRuntime(context.Background(), pc); !errors.Is(err, host.ErrProjectNotRegistered) {
		t.Fatalf("已注销上下文不应再构建 runtime: %v", err)
	}
}

func TestUnregisterProjectDiskOnlyAndBusyErrors(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = data

	_, err = st.unregisterProject(context.Background(), "bad")
	requireProjectAdminStatus(t, err, http.StatusBadRequest)
	_, err = st.unregisterProject(context.Background(), "0123456789abcdef")
	requireProjectAdminStatus(t, err, http.StatusNotFound)

	// 仅磁盘注册：宿主重启后尚未 ensure 的项目也能注销；保留 rounds 数据。
	rootB := filepath.Join(root, "proj-b")
	pjDirB := filepath.Join(rootB, "truss.project")
	if err := os.MkdirAll(pjDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	idB := host.ProjectIDFor(pjDirB)
	if err := host.WriteProjectRegistration(data, idB, "offline-token", filepath.Dir(host.CanonicalProjectDir(pjDirB))); err != nil {
		t.Fatal(err)
	}
	keepRound := filepath.Join(host.ProjectRegistrationDir(data, idB), "rounds", "keep.json")
	writeTestFile(t, keepRound, "{}")
	out, err := st.unregisterProject(context.Background(), strings.ToUpper(idB))
	if err != nil {
		t.Fatalf("仅磁盘注册项目注销应成功: %v", err)
	}
	sum, ok := out.(host.ProjectSummary)
	if !ok || sum.ID != idB || sum.Registered || sum.HasToken || sum.InMemory || sum.Root != host.CanonicalProjectDir(rootB) {
		t.Fatalf("仅磁盘注销摘要不对: ok=%v %+v", ok, sum)
	}
	for _, name := range []string{"root.txt", "project.token"} {
		if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, idB), name)); !os.IsNotExist(err) {
			t.Fatalf("注册文件 %s 应被删除: %v", name, err)
		}
	}
	if _, err := os.Stat(keepRound); err != nil {
		t.Fatalf("rounds 数据应保留: %v", err)
	}
	if _, err := os.Stat(pjDirB); err != nil {
		t.Fatalf("项目源码/工作区不得被删除: %v", err)
	}

	// starting 占位（异步 run 尚未进入 RunState）也必须阻止注销；改成终态后可注销。
	projC := filepath.Join(root, "proj-c")
	writeTestFile(t, filepath.Join(projC, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"c","description":"d","acceptance":["ok"]}`)
	if _, err := st.ensureProjectApprovals(projC); err != nil {
		t.Fatal(err)
	}
	pcC := mustProjectCtx(t, st, projC)
	store := runstore.Store{DataDir: data, RunsDir: runstore.ProjectRunsDir(data, pcC.ID)}
	if err := store.Save(runstore.Record{RunID: "run-starting", ProjectRoot: pcC.Root, Status: "starting", StartedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	_, err = st.unregisterProject(context.Background(), pcC.ID)
	requireProjectAdminStatus(t, err, http.StatusConflict)
	if _, err := os.Stat(filepath.Join(host.ProjectRegistrationDir(data, pcC.ID), "project.token")); err != nil {
		t.Fatalf("被拒绝时注册应保留: %v", err)
	}
	if err := store.Save(runstore.Record{RunID: "run-starting", ProjectRoot: pcC.Root, Status: "succeeded", StartedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.unregisterProject(context.Background(), pcC.ID); err != nil {
		t.Fatalf("终态后注销应成功: %v", err)
	}
}
