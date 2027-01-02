// 本文件（journal.go）：runhost 的 round 状态查询、check 节点结果采集与 run action 写入。
//
// truss: v2.7.11-alpha

package runhost

import (
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

func ActiveRoundID(dataDir, projectDir string) string {
	if dataDir == "" || projectDir == "" {
		return ""
	}
	store, err := round.OpenStore(projectDir, dataDir)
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
	case "index-build", "index-check":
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

func RecordWorkflowChecks(dataDir, projectDir, runID string, dag *project.WorkflowDAG, res workflow.Result) error {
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
			// 依赖被跳过/失败的节点未执行，不单独生成 check；失败根源节点自身保留 failed，
			// 会作为 failed check 记录到 journal（CR-387）。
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
	if len(checks) == 0 || dataDir == "" {
		return nil
	}
	store, err := round.OpenStore(projectDir, dataDir)
	if err != nil {
		return err
	}
	return store.AppendChecks(runID, checks)
}

func RecordRunEvent(dataDir, projectRoot, runID, status string) error {
	if dataDir == "" || projectRoot == "" {
		return nil
	}
	store, err := round.OpenStore(projectRoot, dataDir)
	if err != nil {
		return err
	}
	return store.RecordRun(runID, status)
}
