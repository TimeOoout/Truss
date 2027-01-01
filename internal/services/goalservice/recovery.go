// 本文件（recovery.go）：宿主启动时的 goal 崩溃对账（CR-391）。
//
// 宿主重启后 runstore.RecoverInterruptedRuns 先把中断的 run 标为 failed；本文件随后扫描
// dataDir/projects/*/goals 里的 running goal，把当前 stage 与其绑定 round 中未记账的
// 失败/缺失 run 对账：累计 Attempts/TotalRounds/NoProgress 并写入 LastError；重试耗尽、
// 连续无进展、预算或期限耗尽时把 goal 置为 blocked，并以 failed 收口绑定的 active round。
// 仍可重试时保留 active round 打开，用户直接运行 goal check 在同一 round 内重试；若绑定 round
// 已结束/丢失（或收口失败），清掉陈旧绑定，后续 goal check 会重新开始 stage round。
// 仅在存在中断证据时改状态，可安全重复调用（幂等、跨项目）。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/round"
)

// RecoverReport summarizes one startup goal-recovery pass.
type RecoverReport struct {
	Scanned      int      // projects with a running goal scanned
	Recovered    int      // running goals whose state was reconciled
	Blocked      int      // goals moved to blocked
	RoundsClosed int      // bound active rounds closed as failed
	Issues       []string // non-fatal per-goal problems (for startup log)
}

// RecoverActive reconciles running goals under dataDir with the state left by a crashed host.
// It must run after runstore.RecoverInterruptedRuns so interrupted runs are already terminal.
// A goal without unaccounted interrupted runs or a stale bound round is left untouched, which
// makes repeated startup passes idempotent.
func RecoverActive(dataDir string, now time.Time) RecoverReport {
	rep := RecoverReport{}
	if strings.TrimSpace(dataDir) == "" {
		return rep
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	ents, err := os.ReadDir(filepath.Join(dataDir, "projects"))
	if err != nil {
		return rep
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		store := NewStore(dataDir, e.Name())
		running, rerr := store.Running()
		if rerr != nil {
			rep.Issues = append(rep.Issues, fmt.Sprintf("project %s: 读取 goals 失败: %v", e.Name(), rerr))
			continue
		}
		if len(running) == 0 {
			continue
		}
		rep.Scanned++
		for _, g := range running {
			changed, blocked, closed, issues := reconcileGoal(dataDir, e.Name(), store, g, now)
			for _, issue := range issues {
				rep.Issues = append(rep.Issues, fmt.Sprintf("project %s goal %s: %s", e.Name(), g.ID, issue))
			}
			if changed {
				rep.Recovered++
			}
			if blocked {
				rep.Blocked++
			}
			if closed {
				rep.RoundsClosed++
			}
		}
	}
	return rep
}

// reconcileGoal reconciles one running goal's current stage against its bound round and runs.
// It returns whether the goal changed, whether it became blocked, whether its bound round was
// closed as failed, and non-fatal issues to surface in the startup log.
func reconcileGoal(dataDir, projectID string, store *Store, g *GoalState, now time.Time) (changed, blocked, roundsClosed bool, issues []string) {
	if g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		g.Status = "blocked"
		g.FinishReason = "goal 启动恢复：currentStage 非法"
		g.UpdatedAt = now
		if err := store.Save(g); err != nil {
			return false, false, false, []string{"保存 blocked goal 失败: " + err.Error()}
		}
		return true, true, false, nil
	}
	st := &g.Stages[g.CurrentStage]
	if st.RoundID == "" {
		// 尚未绑定 round（没有进行中的阶段执行），没有崩溃对账证据。
		return false, false, false, nil
	}
	root := resolveGoalRoot(dataDir, projectID, g)
	runsDir := runstore.ProjectRunsDir(dataDir, projectID)
	allRuns := (runstore.Store{RunsDir: runsDir}).List()
	runByID := make(map[string]runstore.Record, len(allRuns))
	for _, rec := range allRuns {
		if rec.RunID != "" {
			runByID[rec.RunID] = rec
		}
	}

	var roundStore *round.Store
	var roundState round.State
	roundKnown := false
	if root != "" {
		if rs, rerr := round.OpenStore(root, dataDir); rerr != nil {
			issues = append(issues, "打开 round store 失败: "+rerr.Error())
		} else if stt, serr := rs.State(); serr != nil {
			issues = append(issues, "读取 round 状态失败: "+serr.Error())
		} else {
			roundStore, roundState, roundKnown = rs, stt, true
		}
	}
	boundActive := roundKnown && roundState.Round != nil && roundState.Round.Status == "started" && roundState.Round.ID == st.RoundID
	boundClosedOutcome := ""
	roundMissing := false
	if roundKnown && !boundActive {
		if roundState.Last != nil && roundState.Last.ID == st.RoundID {
			boundClosedOutcome = roundState.Last.Outcome
		} else {
			roundMissing = true
		}
	}

	// 候选 run：绑定 round 的 journal runIds + run.json 中 RoundID 等于本 stage round 的记录。
	// 崩溃时 goal 还没 append RunIDs，所以必须从 round/journal 反查（CR-391）。
	candidates := []string{}
	seen := map[string]bool{}
	if boundActive && roundStore != nil {
		if j, jerr := roundStore.Journal(st.RoundID); jerr == nil {
			for _, rid := range j.RunIDs {
				if rid != "" && !seen[rid] {
					seen[rid] = true
					candidates = append(candidates, rid)
				}
			}
		}
	}
	boundRuns := make([]runstore.Record, 0)
	for _, rec := range allRuns {
		if rec.RoundID == st.RoundID && rec.RunID != "" {
			boundRuns = append(boundRuns, rec)
		}
	}
	sort.Slice(boundRuns, func(i, j int) bool {
		if boundRuns[i].StartedAt.Equal(boundRuns[j].StartedAt) {
			return boundRuns[i].RunID < boundRuns[j].RunID
		}
		return boundRuns[i].StartedAt.Before(boundRuns[j].StartedAt)
	})
	for _, rec := range boundRuns {
		if !seen[rec.RunID] {
			seen[rec.RunID] = true
			candidates = append(candidates, rec.RunID)
		}
	}
	accounted := map[string]bool{}
	for _, rid := range st.RunIDs {
		accounted[rid] = true
	}
	type interruptedRun struct {
		id      string
		missing bool
	}
	unaccounted := make([]interruptedRun, 0)
	for _, rid := range candidates {
		if accounted[rid] {
			continue
		}
		rec, ok := runByID[rid]
		if ok && rec.Status == "succeeded" {
			// 成功的 run 不是崩溃失败证据；留给后续 goal check 显式推进，避免恢复流程误判。
			continue
		}
		unaccounted = append(unaccounted, interruptedRun{id: rid, missing: !ok})
	}

	lastErr := ""
	clearRound := false
	if len(unaccounted) > 0 {
		for _, item := range unaccounted {
			wasRetry := st.Attempts > 1
			st.Attempts++
			if wasRetry {
				// 与 Check 的 post-run 记账一致：retry 尝试是在 run 结束后才累加 TotalRounds。
				g.TotalRounds++
			}
			st.RunIDs = append(st.RunIDs, item.id)
			if item.missing {
				lastErr = fmt.Sprintf("宿主重启后对账：阶段 run %s 记录缺失，按中断失败处理", item.id)
				continue
			}
			rec := runByID[item.id]
			detail := rec.Error
			if strings.TrimSpace(detail) == "" {
				detail = "status=" + rec.Status
			}
			lastErr = fmt.Sprintf("宿主重启后对账：阶段 run %s 未完成（status=%s）：%s", item.id, rec.Status, detail)
		}
		if roundKnown && !boundActive {
			clearRound = true
		}
	} else if roundKnown && !boundActive && (boundClosedOutcome != "" || roundMissing) {
		// round 已结束/丢失但 goal 阶段状态还停在 running；没有可计入的失败 run 时也按一次中断尝试对账。
		wasRetry := st.Attempts > 1
		st.Attempts++
		if wasRetry {
			g.TotalRounds++
		}
		if boundClosedOutcome != "" {
			lastErr = fmt.Sprintf("宿主重启后对账：绑定的 round %s 已结束（outcome=%s），但 goal 阶段状态未落盘，stage 需要重试", st.RoundID, boundClosedOutcome)
		} else {
			lastErr = fmt.Sprintf("宿主重启后对账：绑定的 round %s 不存在或已被替换，stage 需要重试", st.RoundID)
		}
		clearRound = true
	} else {
		// 没有中断证据（例如正常失败后已记账、或 round 仍 active 且没有未记账 run）：幂等跳过。
		return false, false, false, issues
	}

	digestErrText := ""
	if root == "" {
		digestErrText = "无法定位项目根，无法核对 round 与项目进展"
	} else if afterDigest, derr := GoalProjectDigest(root); derr != nil {
		digestErrText = "计算 goal 项目进展摘要失败: " + derr.Error()
	} else {
		if g.ProgressDigest != "" && afterDigest == g.ProgressDigest {
			g.NoProgress++
		} else {
			g.NoProgress = 0
		}
		g.ProgressDigest = afterDigest
	}
	if digestErrText != "" {
		lastErr = strings.TrimSpace(lastErr + "；" + digestErrText)
	}

	blockReason := ""
	switch {
	case !g.DeadlineAt.IsZero() && now.After(g.DeadlineAt):
		blockReason = "goal 时间预算耗尽"
		lastErr = strings.TrimSpace("goal 时间预算耗尽；" + lastErr)
	case digestErrText != "":
		if root == "" {
			blockReason = "goal 启动恢复：无法定位项目根"
		} else {
			blockReason = "goal 项目进展摘要失败"
		}
	case st.Attempts > g.Budget.MaxRetriesPerRound+1 || g.NoProgress >= 2:
		blockReason = "stage 重试耗尽或连续无进展"
	case g.TotalRounds >= g.Budget.MaxRounds && st.Attempts > 1:
		blockReason = "goal 总轮次预算耗尽"
	}

	if blockReason != "" {
		g.Status = "blocked"
		g.FinishReason = blockReason
		if clearRound {
			st.RoundID = ""
			st.RoundFencing = 0
		}
		if st.RoundID != "" && boundActive && roundStore != nil {
			closed, warn := closeRecoveredRound(roundStore, runsDir, runByID, st.RoundID, st.RoundFencing, "goal 启动恢复："+blockReason)
			if warn != "" {
				issues = append(issues, warn)
				lastErr = strings.TrimSpace(lastErr + "；" + warn)
				if strings.Contains(warn, "lease 已过期") {
					// round 已过期无法 finish；清掉绑定，后续新 round start 会把旧 round 标记 expired。
					st.RoundID = ""
					st.RoundFencing = 0
				}
			}
			if closed {
				roundsClosed = true
				st.Status = "stopped"
			}
		}
		st.LastError = lastErr
		g.UpdatedAt = now
		if err := store.Save(g); err != nil {
			return false, false, false, append(issues, "保存 blocked goal 失败: "+err.Error())
		}
		return true, true, roundsClosed, issues
	}

	if clearRound {
		st.RoundID = ""
		st.RoundFencing = 0
	}
	st.LastError = lastErr
	g.UpdatedAt = now
	if err := store.Save(g); err != nil {
		return false, false, false, append(issues, "保存 recovered goal 失败: "+err.Error())
	}
	return true, false, false, issues
}

// closeRecoveredRound closes the bound active round as failed for a goal that recovery blocks.
// It first reconciles terminal run actions into the journal so finish validation succeeds.
func closeRecoveredRound(rs *round.Store, runsDir string, runByID map[string]runstore.Record, roundID string, fencing uint64, summary string) (bool, string) {
	stt, err := rs.State()
	if err != nil {
		return false, "读取 round 状态失败: " + err.Error()
	}
	if stt.Round == nil || stt.Round.Status != "started" || stt.Round.ID != roundID {
		return false, ""
	}
	if fencing == 0 {
		fencing = stt.Round.FencingToken
	}
	if j, jerr := rs.Journal(roundID); jerr == nil && len(j.RunIDs) > 0 {
		statuses := map[string]string{}
		for _, rid := range j.RunIDs {
			if rec, ok := runByID[rid]; ok {
				statuses[rid] = rec.Status
			} else if rec, rerr := runstore.ReadAt(runsDir, rid); rerr == nil {
				statuses[rid] = rec.Status
			} else {
				// 缺失 run 记录已按中断失败对账，journal 也按 failed 补齐 run action。
				statuses[rid] = "failed"
			}
		}
		if rerr := rs.ReconcileRuns(statuses); rerr != nil {
			return false, "补齐 round journal run action 失败: " + rerr.Error()
		}
	}
	if _, ferr := rs.FinishWithHandoff(roundID, "failed", summary, fencing, round.Handoff{OpenQuestions: []string{summary}}); ferr != nil {
		return false, "收口 round 失败: " + ferr.Error()
	}
	return true, ""
}

// resolveGoalRoot locates the project root for a goal file: persisted ProjectRoot first, then the
// legacy activity.json snapshot, then the project registration root.txt.
func resolveGoalRoot(dataDir, projectID string, g *GoalState) string {
	if g != nil && strings.TrimSpace(g.ProjectRoot) != "" {
		return strings.TrimSpace(g.ProjectRoot)
	}
	dir := filepath.Join(dataDir, "projects", projectID)
	if raw, err := os.ReadFile(filepath.Join(dir, "activity.json")); err == nil {
		var snap struct {
			ProjectRoot string `json:"projectRoot"`
		}
		if json.Unmarshal(raw, &snap) == nil && strings.TrimSpace(snap.ProjectRoot) != "" {
			return strings.TrimSpace(snap.ProjectRoot)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "root.txt")); err == nil {
		if root := strings.TrimSpace(string(raw)); root != "" {
			return root
		}
	}
	return ""
}
