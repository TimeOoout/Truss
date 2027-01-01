// 本文件（domain.go）：goal 纯领域函数：workflow 快照校验、项目 digest、模板展开、context 与验收判定。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
)

func GoalSHA(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// GoalProjectDigest hashes regular files under root for progress detection.
// Only the generated root-relative directories .git/.truss/runs/shared are
// excluded; same-named nested directories remain part of the project. Traversal
// and read errors are returned instead of silently hashing a partial tree.
func GoalProjectDigest(root string) (string, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("读取项目根 %q: %w", root, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("项目根不是目录: %s", root)
	}
	h := sha256.New()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (rel == ".truss" || rel == ".git" || rel == "runs" || rel == "shared") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		f, oerr := os.Open(path)
		if oerr != nil {
			return fmt.Errorf("读取项目文件 %s: %w", rel, oerr)
		}
		h.Write([]byte(rel))
		h.Write([]byte{0})
		if _, cerr := io.Copy(h, f); cerr != nil {
			_ = f.Close()
			return fmt.Errorf("读取项目文件 %s: %w", rel, cerr)
		}
		if cerr := f.Close(); cerr != nil {
			return fmt.Errorf("关闭项目文件 %s: %w", rel, cerr)
		}
		h.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("扫描项目摘要: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ValidateGoalStage(projectDir string, in GoalStageSpec) (GoalStage, error) {
	st := GoalStage{ID: strings.TrimSpace(in.ID), Title: strings.TrimSpace(in.Title), Instructions: in.Instructions, Status: "pending"}
	if st.ID == "" {
		return st, fmt.Errorf("goal stage 缺少 id")
	}
	var raw []byte
	var dag *project.WorkflowDAG
	if len(in.InlineWorkflow) > 0 && strings.TrimSpace(string(in.InlineWorkflow)) != "" && strings.TrimSpace(string(in.InlineWorkflow)) != "null" {
		// CR-326：inline 尚无可用的 Host round 上下文/互斥路径，明确拒绝而不是半实现。
		return st, fmt.Errorf("inline workflow stage 暂不支持（A 当前仅支持引用 project workflow）；请改用 workflow 引用")
	} else {
		wf, wraw, err := project.ReadWorkflow(projectDir, in.Workflow)
		if err != nil {
			return st, err
		}
		raw = wraw
		var vs []project.Violation
		dag, vs = project.ParseWorkflowDAG(raw)
		if dag == nil || len(vs) > 0 {
			return st, fmt.Errorf("workflow %q 非法: %v", wf.ID, vs)
		}
		st.WorkflowID = wf.ID
		st.WorkflowPath = wf.Path
		sha := GoalSHA(raw)
		if in.WorkflowSHA256 != "" && !strings.EqualFold(strings.TrimSpace(in.WorkflowSHA256), sha) {
			return st, fmt.Errorf("workflow %q sha256 不匹配: want %s got %s", wf.ID, in.WorkflowSHA256, sha)
		}
		st.WorkflowSHA256 = sha
	}
	st.WorkflowSHA256 = GoalSHA(raw)
	nodes := map[string]bool{}
	for _, n := range dag.Nodes {
		nodes[n.ID] = true
	}
	for _, n := range in.AcceptanceNodes {
		if !nodes[n] {
			return st, fmt.Errorf("stage %s 的验收节点 %q 不在 workflow 中", st.ID, n)
		}
		st.AcceptanceNodes = append(st.AcceptanceNodes, n)
	}
	node := strings.TrimSpace(in.Node)
	if node == "" && len(dag.Nodes) > 0 {
		node = dag.Nodes[0].ID
	}
	if node != "" && !nodes[node] {
		return st, fmt.Errorf("stage %s 的起始节点 %q 不在 workflow 中", st.ID, node)
	}
	st.RoundNode = node
	if len(st.AcceptanceNodes) == 0 {
		for _, n := range dag.Nodes {
			if n.Builtin != "" {
				st.AcceptanceNodes = append(st.AcceptanceNodes, n.ID)
			}
		}
		if len(st.AcceptanceNodes) == 0 {
			for _, n := range dag.Nodes {
				st.AcceptanceNodes = append(st.AcceptanceNodes, n.ID)
			}
		}
	}
	return st, nil
}

func GoalTemplateStage(templateID, workflowOverride string) (GoalStageSpec, error) {
	id := strings.ToLower(strings.TrimSpace(templateID))
	wf := strings.TrimSpace(workflowOverride)
	st := GoalStageSpec{ID: id}
	switch id {
	case "dev":
		if wf == "" {
			wf = "default"
		}
		st.Title = "Dev"
		st.Instructions = "按 goal 实现变更；用标准 devnote（truss-meta + 四节）记录决策，并运行 truss run -workflow devnote .；完成后运行 truss goal check 进行确定性验收。"
	case "test":
		if wf == "" {
			wf = "default"
		}
		st.Title = "Test"
		st.Instructions = "补齐/运行测试并修复失败；验收证据只引用确定性 run/round 记录；完成后运行 truss goal check。"
	case "cr":
		if wf == "" {
			wf = "cr"
		}
		st.Title = "CR"
		st.Instructions = "用 truss run -workflow cr . 在 round.json 写 findings[] 与 README，经 records-validate → human disposition → cr-result → index-build 收尾；A 可邀请宿主子 agent 参与，之后运行 truss goal check。"
	default:
		return GoalStageSpec{}, fmt.Errorf("未知 goal template %q（可选 dev/test/cr）", templateID)
	}
	st.Workflow = wf
	return st, nil
}

func GoalContext(g *GoalState) any {
	if g == nil {
		return map[string]any{"active": false}
	}
	if g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		return map[string]any{"active": true, "goalId": g.ID, "status": g.Status, "error": "goal currentStage 越界，请检查 goal 文件"}
	}
	st := g.Stages[g.CurrentStage]
	return map[string]any{
		"active": true, "goalId": g.ID, "goal": g.Goal, "status": g.Status,
		"currentStage": g.CurrentStage, "stageId": st.ID, "stageTitle": st.Title,
		"instructions": st.Instructions, "acceptanceNodes": st.AcceptanceNodes,
		"budget": g.Budget, "totalRounds": g.TotalRounds, "noProgress": g.NoProgress,
		"roundId": st.RoundID, "roundFencing": st.RoundFencing, "roundNode": st.RoundNode,
	}
}

// GoalAcceptanceError verifies the referenced acceptance nodes really ran ok.
// workflow.Run returns a partial result (run status succeeded_with_skips) when an onFailure:skip
// node fails: the failed node keeps status failed and its dependents are skipped, so neither the
// node statuses nor the top-level status can satisfy goal acceptance (CR-325 / CR-387).
func GoalAcceptanceError(rec *runstore.Record, nodes []string) string {
	if rec == nil || rec.Result == nil {
		return "验收结果缺失"
	}
	status := map[string]string{}
	for _, step := range rec.Result.Steps {
		status[step.ID] = step.Status
	}
	for _, id := range nodes {
		s, ok := status[id]
		if !ok {
			return fmt.Sprintf("验收节点 %s 未执行", id)
		}
		if s != "ok" {
			return fmt.Sprintf("验收节点 %s 未通过（status=%s）", id, s)
		}
	}
	return ""
}
