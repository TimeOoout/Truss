// 本文件（decision.go）：decision 节点的事务化等待与回答（M14/M21）。
//
// run.json 的 pendingDecision 暴露当前问题；回答写入 runs/workflows/<run-id>/decision/<node>.answer.json，
// 等待中的 hostInteractor 轮询后把答案 JSON 作为节点输出继续 workflow。
//
// truss: v2.7.10-alpha
package runhost

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

type Interactor struct {
	DataDir string
	Store   runstore.Store
	Record  *runstore.Record
	RunDir  string
}

func decisionFileName(node string) (string, error) {
	node = strings.TrimSpace(node)
	if node == "" || node == "." || node == ".." || filepath.Base(node) != node || strings.ContainsAny(node, `/\`) {
		return "", fmt.Errorf("非法 decision 节点 id %q", node)
	}
	return node, nil
}

func (a *Interactor) Ask(ctx context.Context, req workflow.DecisionRequest) (json.RawMessage, error) {
	if strings.TrimSpace(a.RunDir) == "" {
		return nil, fmt.Errorf("decision 节点 %s 需要 workspace runDir", req.NodeID)
	}
	name, err := decisionFileName(req.NodeID)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(a.RunDir, "decision")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	req.RunID = a.Record.RunID
	req.RunDir = a.RunDir
	requestPath := filepath.Join(dir, name+".request.json")
	answerPath := filepath.Join(dir, name+".answer.json")
	_ = os.Remove(answerPath)
	_ = os.Remove(answerPath + ".claim")
	rawReq, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(requestPath, rawReq, 0o644); err != nil {
		return nil, err
	}
	a.Record.Status = "waiting"
	a.Record.PendingDecision = &req
	if err := a.Store.Save(*a.Record); err != nil {
		return nil, err
	}
	defer func() {
		a.Record.PendingDecision = nil
		a.Record.Status = "running"
		_ = a.Store.Save(*a.Record)
	}()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		raw, rerr := os.ReadFile(answerPath)
		if rerr == nil {
			raw = []byte(strings.TrimSpace(string(raw)))
			if !json.Valid(raw) {
				return nil, fmt.Errorf("decision 答案不是合法 JSON: %s", raw)
			}
			var answer string
			if uerr := json.Unmarshal(raw, &answer); uerr != nil || strings.TrimSpace(answer) == "" {
				// CR-389：journal decision 要求非空 choice；空白/非字符串答案不进入 journal，丢弃后继续等待，
				// 用户可用 truss twc answer 重新作答（AnswerRun 已在前端拒绝空答案，这里是防御性兜底）。
				_ = os.Remove(answerPath)
				_ = os.Remove(answerPath + ".claim")
				continue
			}
			if a.Record.ProjectRoot != "" && a.DataDir != "" {
				store, serr := round.OpenStore(a.Record.ProjectRoot, a.DataDir)
				if serr != nil {
					return nil, fmt.Errorf("写 RoundJournal decision 失败: %w", serr)
				}
				if derr := store.AppendDecision(req.NodeID, req.Actor, req.Prompt, answer, req.RunID, req.Options); derr != nil {
					return nil, fmt.Errorf("写 RoundJournal decision 失败: %w", derr)
				}
			}
			return raw, nil
		}
		if !os.IsNotExist(rerr) {
			return nil, rerr
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待 decision 节点 %s 回答超时/取消: %w", req.NodeID, ctx.Err())
		case <-ticker.C:
		}
	}
}

// answerRun 由宿主 HTTP/CLI 调用：向等待中的 run 写入一个字符串答案。
func AnswerRun(store runstore.Store, runID, node, answer string) error {
	name, err := decisionFileName(node)
	if err != nil {
		return err
	}
	// CR-389：空/纯空白答案在写 claim/answer 之前拒绝，避免 AnswerRun 成功但随后
	// RoundJournal.AppendDecision 因 Choice=="" 校验失败，把等待中的 run 变成 failed；
	// 拒绝时不产生 claim，用户可以重试。
	if strings.TrimSpace(answer) == "" {
		return fmt.Errorf("decision answer 不能为空或纯空白")
	}
	rec, err := store.Get(runID)
	if err != nil {
		return err
	}
	if rec.Status != "waiting" || rec.FinishedAt != nil {
		return fmt.Errorf("run %s 状态为 %q，不在等待 decision", runID, rec.Status)
	}
	if rec.PendingDecision == nil {
		return fmt.Errorf("run %s 当前没有等待中的 decision", runID)
	}
	if rec.PendingDecision.NodeID != name {
		return fmt.Errorf("run %s 等待的是节点 %q，不是 %q", runID, rec.PendingDecision.NodeID, name)
	}
	root, err := store.FindRoot(runID)
	if err != nil {
		return fmt.Errorf("没有工作区，无法回答 decision")
	}
	dir := filepath.Join(root, runID, "decision")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	answerPath := filepath.Join(dir, name+".answer.json")
	claim, err := os.OpenFile(answerPath+".claim", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("decision 已有人回答或正在提交: %w", err)
	}
	_ = claim.Close()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(answerPath + ".claim")
		}
	}()
	tmp, err := os.CreateTemp(dir, name+".answer-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, answerPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	published = true
	return nil
}
