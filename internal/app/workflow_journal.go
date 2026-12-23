// 本文件（workflow_journal.go）：app 对 runhost journal 采集的兼容薄入口。
// round 收口 reconcile 已迁至 internal/services/roundhost/reconcile.go。
//
// truss: v2.5.8-alpha

package app

import (
	"github.com/TimeOoout/truss/internal/services/runhost"
	"github.com/TimeOoout/truss/twc/project"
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
