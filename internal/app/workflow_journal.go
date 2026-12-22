// 本文件（workflow_journal.go）：0088 workflow run 的 roundId 与 check 类节点结果采集。
//
// truss: v2.5.8-alpha

package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

func (s *stack) activeRoundID(projectDir string) string {
	if s.dataDir == "" || projectDir == "" {
		return ""
	}
	store, err := round.OpenStore(projectDir, s.dataDir)
	if err != nil {
		return ""
	}
	st, err := store.State()
	if err != nil || st.Round == nil || st.Round.Status != "started" || !time.Now().UTC().Before(st.Round.LeaseExpiresAt) {
		return ""
	}
	return st.Round.ID
}

func checkKindForNode(n project.WorkflowNode) string {
	name := n.Builtin
	if name == "" {
		name = n.Tool
	}
	switch name {
	case "project-check":
		return "project-check"
	case "records-validate":
		return "records-validate"
	case "index-build":
		return "index-build"
	case "doc-sync":
		return "doc-sync"
	case "go-test":
		return "test"
	case "go-vet":
		return "vet"
	case "cross-build":
		return "build"
	}
	return ""
}

func (s *stack) recordWorkflowChecks(projectDir, runID string, dag *project.WorkflowDAG, res workflow.Result) error {
	if dag == nil || len(res.Steps) == 0 {
		return nil
	}
	byID := map[string]project.WorkflowNode{}
	for _, n := range dag.Nodes {
		byID[n.ID] = n
	}
	var checks []round.RunCheckInput
	for _, step := range res.Steps {
		if step.Status == "skipped" {
			continue
		}
		node, ok := byID[step.ID]
		if !ok {
			continue
		}
		kind := checkKindForNode(node)
		if kind == "" {
			continue
		}
		passed := step.Status == "ok"
		violations := 0
		if !passed {
			violations = 1
		}
		evidence := fmt.Sprintf("run %s node %s: %s", runID, step.ID, step.Status)
		if strings.TrimSpace(step.Error) != "" {
			evidence += ": " + step.Error
		}
		checks = append(checks, round.RunCheckInput{Kind: kind, Passed: passed, Violations: violations, Evidence: evidence})
	}
	if len(checks) == 0 || s.dataDir == "" {
		return nil
	}
	store, err := round.OpenStore(projectDir, s.dataDir)
	if err != nil {
		return err
	}
	return store.AppendChecks(runID, checks)
}

func (s *stack) recordRunEvent(projectRoot, runID, status string) error {
	if s.dataDir == "" || projectRoot == "" {
		return nil
	}
	store, err := round.OpenStore(projectRoot, s.dataDir)
	if err != nil {
		return err
	}
	return store.RecordRun(runID, status)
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
