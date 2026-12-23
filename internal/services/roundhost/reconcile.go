// 本文件（reconcile.go）：round finish 前从持久化 run.json 修复缺失的 terminal run actions。
//
// 调用方提供当前 runstore 记录快照，避免 roundhost 依赖 app stack。
//
// truss: v2.5.8-alpha

package roundhost

import (
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
)

// ReconcileRoundRuns repairs missing terminal run actions from persisted run.json records
// before finish, after a best-effort journal write failed.
func ReconcileRoundRuns(store *round.Store, runs []runstore.Record) error {
	st, err := store.State()
	if err != nil {
		return err
	}
	if st.Round == nil || st.Round.Status != "started" {
		return nil
	}
	statuses := map[string]string{}
	for _, rec := range runs {
		if rec.RoundID != st.Round.ID || rec.RunID == "" {
			continue
		}
		if project.CanonicalProjectDir(rec.ProjectRoot) != project.CanonicalProjectDir(store.Root()) {
			continue
		}
		statuses[rec.RunID] = rec.Status
	}
	return store.ReconcileRuns(statuses)
}
