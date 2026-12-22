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

func activeRoundID(projectDir string) string {
	st, err := round.ReadState(projectDir)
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

func recordWorkflowChecks(projectDir, runID string, dag *project.WorkflowDAG, res workflow.Result) error {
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
	return round.AppendChecks(projectDir, runID, checks)
}
