// 本文件（workflow_journal.go）：app 对 runhost journal 采集的兼容薄入口；round 收口 reconcile 留在此处。
//
// truss: v2.5.8-alpha

package app

import (
	"github.com/TimeOoout/truss/internal/runhost"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

func (s *stack) activeRoundID(projectDir string) string {
	return runhost.ActiveRoundID(s.dataDir, projectDir)
}

func (s *stack) recordWorkflowChecks(projectDir, runID string, dag *project.WorkflowDAG, res workflow.Result) error {
	return runhost.RecordWorkflowChecks(s.dataDir, projectDir, runID, dag, res)
}

func (s *stack) recordRunEvent(projectRoot, runID, status string) error {
	return runhost.RecordRunEvent(s.dataDir, projectRoot, runID, status)
}

// reconcileRoundRuns repairs missing terminal run actions from the project's
// persisted run.json records before finish, after a best-effort journal write failed.
func (s *stack) reconcileRoundRuns(store *round.Store) error {
	st, err := store.State()
	if err != nil {
		return err
	}
	if st.Round == nil || st.Round.Status != "started" {
		return nil
	}
	statuses := map[string]string{}
	for _, rec := range s.listRuns() {
		if rec.RoundID != st.Round.ID || rec.RunID == "" {
			continue
		}
		if canonicalProjectDir(rec.ProjectRoot) != canonicalProjectDir(store.Root()) {
			continue
		}
		statuses[rec.RunID] = rec.Status
	}
	return store.ReconcileRuns(statuses)
}
