// 本文件（project_admin.go）：项目注册管理（018）——admin 项目列表与注销。
//
// 注册文件（<data>/projects/<id>/root.txt、project.token）由 host 维护；列表合并磁盘注册
// 与当前宿主内存状态（runtime/active），注销只删注册文件，绝不删除项目源码/工作区，
// 保留 rounds/runs/插件数据；有活动 run 时明确拒绝，成功后使内存注册表与 token 失效并停止空闲 runtime。
//
// truss: v2.7.5-alpha

package app

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/host"
)

// projectAdminError 构造项目注册管理的可预期状态错误（400/404/409），由 httpapi 映射状态码。
func projectAdminError(status int, format string, args ...any) error {
	return &httpapi.ProjectAdminError{Status: status, Message: fmt.Sprintf(format, args...)}
}

// listAdminProjects 返回 admin API 的项目列表：磁盘注册（含宿主重启前的注册）合并
// 当前宿主内存状态（runtime 是否已加载、活动 run 数）。字段稳定，供 CLI -json 直接透传。
func (s *stack) listAdminProjects() (any, error) {
	entries := map[string]*host.ProjectSummary{}
	for _, reg := range host.ListProjectRegistrations(s.dataDir) {
		entries[reg.ID] = &host.ProjectSummary{
			ID: reg.ID, Root: reg.Root, PjDir: reg.PjDir,
			Registered: true, HasToken: reg.HasToken,
		}
	}
	type memProject struct {
		pc *projectContext
		rt *stack
	}
	s.projectReg().Lock()
	mem := make([]memProject, 0)
	for _, pc := range s.projectReg().ProjectsLocked() {
		mem = append(mem, memProject{pc: pc, rt: pc.Runtime})
	}
	s.projectReg().Unlock()

	// 活动 run 计数：root RunState 的实时计数 + runstore 中尚未进入 RunState 的 starting 占位。
	starting := map[string]int{}
	for _, rec := range s.listRuns() {
		if rec.ProjectRoot == "" || rec.Status != "starting" {
			continue
		}
		starting[host.CanonicalProjectDir(rec.ProjectRoot)]++
	}
	rootState := s.rootStack().runState
	for _, m := range mem {
		e := entries[m.pc.ID]
		if e == nil {
			e = &host.ProjectSummary{ID: m.pc.ID}
			entries[m.pc.ID] = e
		}
		if e.Root == "" {
			e.Root = m.pc.Root
		}
		if e.PjDir == "" {
			e.PjDir = m.pc.PjDir
		}
		e.InMemory = true
		if m.pc.Token != "" {
			e.HasToken = true
		}
		e.Runtime = m.rt != nil
		m.pc.ActMu.Lock()
		pending := m.pc.PendingRuns
		m.pc.ActMu.Unlock()
		key := host.CanonicalProjectDir(m.pc.Root)
		live := 0
		if rootState != nil {
			live = rootState.ActiveProjectRuns(m.pc.Root)
		}
		activeRuns := live + starting[key]
		if pending > activeRuns {
			activeRuns = pending
		}
		if activeRuns > e.ActiveRuns {
			e.ActiveRuns = activeRuns
		}
		if activeRuns > 0 || (m.rt != nil && m.rt.hasActiveRuns()) {
			e.Active = true
		}
	}
	out := make([]host.ProjectSummary, 0, len(entries))
	for _, e := range entries {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return map[string]any{"projects": out}, nil
}

// unregisterProject 注销一个项目的注册（只删 <data>/projects/<id>/{root.txt,project.token}）。
// 有活动/启动中的 run 时返回 ErrProjectBusy（映射 409）；成功后使内存注册表与项目 token 失效、
// 停止空闲 runtime；保留 rounds/runs/插件数据与项目源码/工作区。
func (s *stack) unregisterProject(ctx context.Context, id string) (any, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !host.ValidProjectID(id) {
		return nil, projectAdminError(http.StatusBadRequest, "非法项目 ID %q（需要 16 位小写十六进制）", id)
	}
	reg, regOK := host.ReadProjectRegistration(s.dataDir, id)
	pc := s.projectReg().ContextByID(id)
	if !regOK && pc == nil {
		return nil, projectAdminError(http.StatusNotFound, "项目未注册或已注销: %s", id)
	}
	out := host.ProjectSummary{ID: id}
	if regOK {
		out.Root, out.PjDir = reg.Root, reg.PjDir
	}
	if pc == nil {
		// 仅磁盘注册（例如宿主重启后尚未加载）：没有内存注册表/token/runtime 需要失效。
		if err := host.RemoveProjectRegistration(s.dataDir, id); err != nil {
			return nil, err
		}
		return out, nil
	}
	out.Root, out.PjDir = pc.Root, pc.PjDir
	// 与 run 准入互斥：准入在 ActMu 内检查 Current 并递增 PendingRuns；这里持 ActMu 检查并摘除注册。
	pc.ActMu.Lock()
	defer pc.ActMu.Unlock()
	if !s.projectReg().Current(pc) {
		return nil, projectAdminError(http.StatusNotFound, "项目未注册或已注销: %s", id)
	}
	// 串行化同一项目的 run：拿不到 RunMu 说明有 run 正在执行或排队。
	if !pc.RunMu.TryLock() {
		return nil, projectAdminError(http.StatusConflict, "项目有活动运行: %s（有活动或排队中的 run）", id)
	}
	defer pc.RunMu.Unlock()
	s.projectReg().Lock()
	rt := pc.Runtime
	s.projectReg().Unlock()
	if pc.PendingRuns > 0 || s.hasActiveRunForProject(pc.Root) || (rt != nil && rt.hasActiveRuns()) || s.hasUnfinishedRunRecord(pc.Root) {
		return nil, projectAdminError(http.StatusConflict, "项目有活动运行: %s（等待活动 run 结束/取消后再注销）", id)
	}
	if err := host.RemoveProjectRegistration(s.dataDir, id); err != nil {
		return nil, err
	}
	removed, oldRT := s.projectReg().Unregister(pc.PjDir)
	if removed == nil {
		return nil, projectAdminError(http.StatusNotFound, "项目未注册或已注销: %s", id)
	}
	s.stopIdleProjectRuntime(ctx, oldRT)
	out.Root, out.PjDir = removed.Root, removed.PjDir
	out.Registered, out.HasToken, out.InMemory, out.Runtime, out.Active, out.ActiveRuns = false, false, false, false, false, 0
	return out, nil
}

// hasUnfinishedRunRecord reports whether the run store still has a starting/running/waiting
// record for projectRoot (covers async starting placeholders not yet in RunState).
func (s *stack) hasUnfinishedRunRecord(projectRoot string) bool {
	want := host.CanonicalProjectDir(projectRoot)
	for _, rec := range s.listRuns() {
		if rec.ProjectRoot == "" || host.CanonicalProjectDir(rec.ProjectRoot) != want {
			continue
		}
		switch rec.Status {
		case "starting", "running", "waiting":
			return true
		}
	}
	return false
}

// stopIdleProjectRuntime 停止已从注册表摘除的项目 runtime 的调度器；注销结果不因停止超时/取消而回滚。
func (s *stack) stopIdleProjectRuntime(ctx context.Context, rt *stack) {
	if rt == nil {
		return
	}
	sched := rt.schedNow()
	if sched == nil {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = sched.Stop(stopCtx)
}
