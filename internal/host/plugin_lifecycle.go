// 本文件（plugin_lifecycle.go）：Host 插件 scheduler 集合的关闭/空闲回收/停止/状态合并辅助。
//
// 调用方负责从主栈与项目 runtime 收集 scheduler 列表；这里集中错误归并和状态合并语义。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/scheduler"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

// RunningPluginIDs returns IDs currently running in sched (nil-safe).
func RunningPluginIDs(sched *scheduler.Scheduler) []string {
	if sched == nil {
		return nil
	}
	var out []string
	for _, st := range sched.Status() {
		if st.State == scheduler.StateRunning {
			out = append(out, st.ID)
		}
	}
	return out
}

// ReopenRunningPlugins reopens previously running IDs on the new scheduler, logging failures.
func ReopenRunningPlugins(ctx context.Context, sched *scheduler.Scheduler, ids []string, logf func(string, map[string]any)) {
	if sched == nil {
		return
	}
	for _, id := range ids {
		if err := sched.Open(ctx, id); err != nil && logf != nil {
			logf("plugin.reopen.failed", map[string]any{"plugin": id, "error": err.Error()})
		}
	}
}

// CloseOnSchedulers closes nodeID on every scheduler, preserving close/not-found semantics.
func CloseOnSchedulers(ctx context.Context, schedulers []*scheduler.Scheduler, nodeID string) error {
	var errs []error
	var notFound error
	hadScheduler := false
	closed := false
	closeOne := func(sc *scheduler.Scheduler) {
		if sc == nil {
			return
		}
		hadScheduler = true
		if err := sc.Close(ctx, nodeID); err != nil {
			if errors.Is(err, scheduler.ErrStopped) || strings.Contains(err.Error(), "未找到插件") {
				notFound = err
			} else {
				errs = append(errs, err)
			}
		} else {
			closed = true
		}
	}
	for _, sc := range schedulers {
		closeOne(sc)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if !closed && !hadScheduler {
		return fmt.Errorf("调度器未就绪")
	}
	if !closed && notFound != nil {
		return notFound
	}
	return nil
}

// ReapIdleSchedulers reaps idle plugins across schedulers and deduplicates IDs.
func ReapIdleSchedulers(ctx context.Context, schedulers []*scheduler.Scheduler) []string {
	var out []string
	seen := map[string]bool{}
	for _, sched := range schedulers {
		if sched == nil {
			continue
		}
		for _, id := range sched.ReapIdle(ctx) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// StopAllSchedulers stops every scheduler without being canceled by the signal's ctx.
func StopAllSchedulers(ctx context.Context, schedulers []*scheduler.Scheduler) {
	for _, sched := range schedulers {
		if sched != nil {
			_ = sched.Stop(context.WithoutCancel(ctx))
		}
	}
}

// MergePluginStatuses merges status sets in order; running wins for duplicate IDs,
// otherwise later runtime status overwrites the earlier one (CR-071).
func MergePluginStatuses(sets [][]scheduler.Status) []scheduler.Status {
	var out []scheduler.Status
	index := map[string]int{}
	for _, items := range sets {
		for _, st := range items {
			if i, ok := index[st.ID]; ok {
				if out[i].State != scheduler.StateRunning || st.State == scheduler.StateRunning {
					out[i] = st
				}
			} else {
				index[st.ID] = len(out)
				out = append(out, st)
			}
		}
	}
	return out
}

// FindInstalledPlugin resolves an install record ID to plugin name/version.
func FindInstalledPlugin(reg *registry.Registry, recordID string) (name, version string, err error) {
	for _, rec := range reg.List() {
		if rec.ID == recordID {
			return rec.Name, rec.Version, nil
		}
	}
	return "", "", fmt.Errorf("未找到插件记录 %s", recordID)
}

// OpenInstalledPlugin opens an installed plugin by record ID on the current scheduler.
func OpenInstalledPlugin(ctx context.Context, state *PluginRuntimeState, reg *registry.Registry, recordID string) error {
	nodeID, key, err := installedIdentity(reg, recordID)
	if err != nil {
		return err
	}
	sched := state.Scheduler()
	if sched == nil {
		return fmt.Errorf("调度器未就绪")
	}
	if h := state.Host(); h != nil {
		h.ResetUsage(key)
	}
	return sched.Open(ctx, nodeID)
}

// InstalledNodeID resolves an install record ID to its publisher-qualified runtime node ID.
func InstalledNodeID(reg *registry.Registry, recordID string) (string, error) {
	nodeID, _, err := installedIdentity(reg, recordID)
	return nodeID, err
}

func installedIdentity(reg *registry.Registry, recordID string) (nodeID, pluginKey string, err error) {
	for _, rec := range reg.List() {
		if rec.ID != recordID {
			continue
		}
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr != nil || m == nil {
			return "", "", fmt.Errorf("清单 %s 损坏: %v", rec.ID, perr)
		}
		return manifest.NodeIDFor(m), manifest.PluginID(m), nil
	}
	return "", "", fmt.Errorf("未找到插件记录 %s", recordID)
}

// StopInstalledPlugin stops every scheduler's instances of the plugin identified by record ID.
// It is a no-op when the record no longer exists (matching the previous uninstall pre-stop hook).
func StopInstalledPlugin(ctx context.Context, reg *registry.Registry, schedulers []*scheduler.Scheduler, recordID string) {
	nodeID, _, err := installedIdentity(reg, recordID)
	if err != nil {
		return
	}
	for _, sched := range schedulers {
		if sched != nil {
			_ = sched.StopOne(context.WithoutCancel(ctx), nodeID)
		}
	}
}
