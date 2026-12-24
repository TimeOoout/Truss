// 本文件（hook.go）：`truss hook` —— agent 宿主的 opt-in hook 入口（M14）。
//
// 从一个规范化 JSON 事件（stdin）或 --event 读取会话事件：session-start 注入 workflow 约定，
// pre-tool 在编辑工具前要求存在活动 round；输出 JSON（decision allow/block + context/message）。
//
// truss: v2.6.1-alpha
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

type hookEvent struct {
	Event          string          `json:"event"`
	Host           string          `json:"host,omitempty"`
	HookEventName  string          `json:"hook_event_name,omitempty"`
	Cwd            string          `json:"cwd,omitempty"`
	Dir            string          `json:"dir,omitempty"`
	Tool           string          `json:"tool,omitempty"`
	ToolName       string          `json:"tool_name,omitempty"`
	ToolInput      json.RawMessage `json:"tool_input,omitempty"`
	StopHookActive bool            `json:"stop_hook_active,omitempty"`
	SessionID      string          `json:"session_id,omitempty"`
	RouteBySession bool            `json:"-"`
}

func isGuardedWriteTool(tool string) bool {
	if isEditTool(tool) {
		return true
	}
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "bash" || t == "shell" {
		return true
	}
	if strings.Contains(t, "mcp__") {
		for _, name := range []string{"workflow_run", "run_answer", "twc_apply", "approval_answer", "plugin_install", "plugin_uninstall"} {
			if strings.Contains(t, name) {
				return true
			}
		}
	}
	return false
}

func guardedToolEvent(event hookEvent) bool {
	t := strings.ToLower(strings.TrimSpace(event.Tool))
	if t != "bash" && t != "shell" {
		return isGuardedWriteTool(event.Tool)
	}
	var in struct {
		Command string `json:"command"`
	}
	if len(event.ToolInput) > 0 && json.Unmarshal(event.ToolInput, &in) == nil {
		cmd := strings.TrimSpace(in.Command)
		if cmd == "" {
			return true
		}
		if strings.ContainsAny(cmd, ">\n") {
			return true
		}
		lower := strings.ToLower(cmd)
		simpleShell := !strings.ContainsAny(lower, "&|;<>`$()")
		if strings.HasPrefix(lower, "truss plugin call ") && simpleShell {
			return false
		}
		if simpleShell {
			for _, prefix := range []string{"ls", "dir", "pwd", "cat ", "type ", "echo ", "rg ", "grep ", "git status", "git diff", "git log", "git show", "git branch", "git rev-parse"} {
				if lower == prefix || strings.HasPrefix(lower, prefix+" ") || strings.HasPrefix(lower, prefix) && strings.HasSuffix(prefix, " ") {
					return false
				}
			}
		}
	}
	return true
}

type hookResult struct {
	Decision string `json:"decision"` // allow / block
	Event    string `json:"event,omitempty"`
	Context  string `json:"context,omitempty"`
	Message  string `json:"message,omitempty"`
}

func isEditTool(tool string) bool {
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "" {
		return false
	}
	for _, hint := range []string{"write", "edit", "patch", "notebook", "multiedit"} {
		if strings.Contains(t, hint) {
			return true
		}
	}
	return false
}

type activeRound struct {
	ID             string    `json:"id"`
	Workflow       string    `json:"workflow"`
	Node           string    `json:"node"`
	OwnerSessionID string    `json:"ownerSessionId,omitempty"`
	Status         string    `json:"status"`
	Lease          time.Time `json:"leaseExpiresAt"`
	Access         string    `json:"access,omitempty"`
}

func isWriteRound(r *activeRound) bool {
	return r != nil && (r.Access == "" || r.Access == "write")
}

var hookDataDir string

type hookGoal struct {
	ID           string          `json:"id"`
	Goal         string          `json:"goal"`
	Status       string          `json:"status"`
	CurrentStage int             `json:"currentStage"`
	TotalRounds  int             `json:"totalRounds"`
	NoProgress   int             `json:"noProgress"`
	DeadlineAt   time.Time       `json:"deadlineAt"`
	Budget       hookGoalBudget  `json:"budget"`
	Stages       []hookGoalStage `json:"stages"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

type hookGoalBudget struct {
	MaxRounds int `json:"maxRounds"`
}

type hookGoalStage struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Instructions    string   `json:"instructions"`
	Status          string   `json:"status"`
	RoundID         string   `json:"roundId"`
	RoundNode       string   `json:"roundNode"`
	AcceptanceNodes []string `json:"acceptanceNodes"`
	LastError       string   `json:"lastError"`
}

func activeGoalIn(pjDir string) *hookGoal {
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	dir := filepath.Join(dataDir, "projects", CLIProjectID(pjDir), "goals")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var latest *hookGoal
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var g hookGoal
		if json.Unmarshal(raw, &g) != nil || g.Status != "running" {
			continue
		}
		if latest == nil || g.UpdatedAt.After(latest.UpdatedAt) {
			cp := g
			latest = &cp
		}
	}
	return latest
}

func currentHookGoalStage(g *hookGoal) *hookGoalStage {
	if g == nil || g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		return nil
	}
	return &g.Stages[g.CurrentStage]
}

func hookCheckGoal(pjDir string) (*hookGoal, error) {
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	addr := "127.0.0.1:7777"
	if raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr")); err == nil {
		if a := strings.TrimSpace(string(raw)); a != "" {
			addr = a
		}
	}
	root := filepath.Dir(pjDir)
	body, _ := json.Marshal(map[string]string{"dir": root})
	client := &hostHTTP{addr: addr, dataDir: dataDir, projectDir: root}
	status, raw, err := client.request(context.Background(), http.MethodPost, "/v1/project/goal/check", body, "application/json")
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("goal check HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	var env struct {
		Result hookGoal `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.Result.ID == "" {
		return nil, fmt.Errorf("goal check 响应非法: %s", strings.TrimSpace(string(raw)))
	}
	return &env.Result, nil
}

func activeRoundIn(pjDir string) *activeRound {
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	id := CLIProjectID(pjDir)
	if raw, err := os.ReadFile(filepath.Join(dataDir, "projects", id, "activity.json")); err == nil {
		var snap struct {
			HostPID     int          `json:"hostPID"`
			ActiveRound *activeRound `json:"activeRound"`
		}
		if json.Unmarshal(raw, &snap) == nil && snap.HostPID > 0 && processImageMatches(snap.HostPID) && snap.ActiveRound != nil && snap.ActiveRound.Status == "started" {
			if snap.ActiveRound.Lease.IsZero() || time.Now().Before(snap.ActiveRound.Lease) {
				return snap.ActiveRound
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "projects", id, "rounds.json"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(filepath.Dir(pjDir), ".truss", "rounds.json"))
	}
	if err != nil {
		return nil
	}
	var st struct {
		Round *activeRound `json:"round"`
	}
	if json.Unmarshal(raw, &st) != nil || st.Round == nil || st.Round.Status != "started" {
		return nil
	}
	if !st.Round.Lease.IsZero() && time.Now().After(st.Round.Lease) {
		return nil
	}
	return st.Round
}

func activeReadRoundsIn(pjDir string) []activeRound {
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "projects", CLIProjectID(pjDir), "read_rounds.json"))
	if err != nil {
		return nil
	}
	var f struct {
		Rounds []activeRound `json:"rounds"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	now := time.Now()
	out := make([]activeRound, 0, len(f.Rounds))
	for _, r := range f.Rounds {
		if r.Access == "read" && r.Status == "started" && (r.Lease.IsZero() || now.Before(r.Lease)) {
			out = append(out, r)
		}
	}
	return out
}

// eventOwnsRound：--route-by-session 且 payload 带 session_id 时，只允许 owner
// session 使用该 round；无 session_id 的旧宿主保持项目级兼容语义。
func eventOwnsRound(event hookEvent, round *activeRound) bool {
	if round == nil || !event.RouteBySession {
		return true
	}
	sessionID := strings.TrimSpace(event.SessionID)
	if sessionID == "" {
		return true
	}
	return strings.TrimSpace(round.OwnerSessionID) == sessionID
}

func roundOwnerBlockMessage(round *activeRound) string {
	if strings.TrimSpace(round.OwnerSessionID) == "" {
		return fmt.Sprintf("当前项目的 active write round %s 未绑定 owner session（lease 到 %s；可能由旧版本或非 DSH 终端启动）；只读问答可继续，编辑请等待该 round finish 或 lease 过期。（truss hook: active round has no session owner）", round.ID, round.Lease.Format(time.RFC3339))
	}
	return fmt.Sprintf("当前项目的 active write round %s 属于另一个 DSH 会话（owner session %s，lease 到 %s）；只读问答可继续，编辑请等待该 round finish 或 lease 过期，不要抢占、不要自动开第二个。（truss hook: active round owned by another session）", round.ID, round.OwnerSessionID, round.Lease.Format(time.RFC3339))
}

func hookDecision(event hookEvent) hookResult {
	res := hookResult{Decision: "allow", Event: event.Event}
	start := strings.TrimSpace(event.Dir)
	if start == "" {
		start = strings.TrimSpace(event.Cwd)
	}
	if start == "" {
		start = "."
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return res
	}
	round := activeRoundIn(pjDir)
	writeRound := round
	if !isWriteRound(writeRound) {
		writeRound = nil
	}
	ownedWriteRound := writeRound
	if writeRound != nil && !eventOwnsRound(event, writeRound) {
		ownedWriteRound = nil
	}
	goal := activeGoalIn(pjDir)
	if writeRound != nil && ownedWriteRound == nil {
		goal = nil
	}
	switch strings.ToLower(strings.TrimSpace(event.Event)) {
	case "session-start", "sessionstart", "userpromptsubmit", "user-prompt-submit":
		files, _ := project.ListWorkflowFiles(pjDir)
		ids := make([]string, 0, len(files))
		for _, wf := range files {
			ids = append(ids, wf.ID)
		}
		var b strings.Builder
		b.WriteString("[Truss hook] 本项目使用 Truss workflow 治理：不要自己反复重放检查步骤。\n")
		if len(ids) > 0 {
			b.WriteString("可用 workflow: " + strings.Join(ids, ", ") + "\n")
			b.WriteString("纯问答/只读不需要 round，也不受项目 active write round 阻塞；准备修改项目文件时，再运行 `truss twc context -workflow <id> -node <入口节点>` + `truss twc round start -workflow <id> -node <节点> --access write`。\n")
		}
		b.WriteString("修改后用 `truss run -workflow <id> .` 执行编排，失败时只读失败节点输出再修。\n")
		if r := ownedWriteRound; r != nil {
			b.WriteString(fmt.Sprintf("当前活动 write round: %s（workflow=%s node=%s，owner=当前会话）", r.ID, r.Workflow, r.Node))
		} else if r := writeRound; r != nil {
			b.WriteString(fmt.Sprintf("另一个会话正在修改这个项目（round %s，owner session %s，lease 到期 %s），读取的文件可能正在变化；只读问答可继续，发现结果异常可等该 round finish 或 lease 过期后重试。", r.ID, r.OwnerSessionID, r.Lease.Format(time.RFC3339)))
		}
		if reads := activeReadRoundsIn(pjDir); len(reads) > 0 {
			owners := make([]string, 0, len(reads))
			for _, rr := range reads {
				o := rr.OwnerSessionID
				if o == "" {
					o = "unowned"
				}
				owners = append(owners, rr.ID+"("+o+")")
			}
			b.WriteString(fmt.Sprintf("\n存在 %d 个 active read round（只读，不占写锁、不作为写冲突）：%s。", len(reads), strings.Join(owners, ", ")))
		}
		if goal != nil {
			st := currentHookGoalStage(goal)
			sid := "-"
			if st != nil {
				sid = st.ID
			}
			b.WriteString(fmt.Sprintf("\n[goal] %s：%s（stage=%s，预算 %d/%d 轮，noProgress=%d）", goal.ID, goal.Goal, sid, goal.TotalRounds, goal.Budget.MaxRounds, goal.NoProgress))
			if st != nil && strings.TrimSpace(st.Instructions) != "" {
				b.WriteString("；下一步：" + st.Instructions)
			}
		}
		res.Context = b.String()
	case "pre-tool", "pretooluse":
		if guardedToolEvent(event) {
			if writeRound == nil {
				res.Decision = "block"
				res.Message = "编辑前先走 Truss 检查点：运行 `truss twc context -workflow <id> -node <节点>` 并 `truss twc round start -workflow <id> -node <节点> --access write`，然后按该 workflow 执行（truss hook: no active write round）。"
			} else if ownedWriteRound == nil {
				res.Decision = "block"
				res.Message = roundOwnerBlockMessage(writeRound)
			} else if goal != nil {
				if st := currentHookGoalStage(goal); st != nil && st.RoundID != "" && st.RoundID != ownedWriteRound.ID {
					res.Decision = "block"
					res.Message = fmt.Sprintf("当前 round %s 不属于 goal %s 的阶段 %s（应为 %s）；运行 truss goal context 查看下一步。", ownedWriteRound.ID, goal.ID, st.ID, st.RoundID)
				}
			}
		}
	case "post-tool", "posttooluse":
		if guardedToolEvent(event) {
			res.Message = "修改后请用 `truss run -workflow <id> .` 验证；不要把已编排的检查手工重放一遍。"
		}
	case "stop", "subagentstop", "subagent-stop":
		if goal != nil && goal.Status == "running" {
			if event.StopHookActive {
				res.Decision = "allow"
				res.Message = fmt.Sprintf("stop_hook_active=true，goal %s 停止自动循环以避免无限重试；请人工查看 truss goal status。", goal.ID)
				break
			}
			expired := !goal.DeadlineAt.IsZero() && time.Now().After(goal.DeadlineAt)
			exhausted := goal.TotalRounds >= goal.Budget.MaxRounds || goal.NoProgress >= 2 || expired
			if exhausted {
				reason := "预算耗尽"
				if expired {
					reason = "时间预算耗尽"
				} else if goal.NoProgress >= 2 {
					reason = "连续无进展"
				}
				res.Decision = "allow"
				res.Message = fmt.Sprintf("goal %s 停止自动推进：%s（%d/%d 轮）。请人工查看 truss goal status。", goal.ID, reason, goal.TotalRounds, goal.Budget.MaxRounds)
			} else {
				checked, cerr := hookCheckGoal(pjDir)
				if cerr != nil {
					// CR-329：宿主不可达/HTTP 错误是基础设施问题，不是验收失败；允许停止，
					// 由用户先启动/修复宿主，而不是让 agent 无休止重试。
					res.Decision = "allow"
					res.Message = fmt.Sprintf("goal %s 的确定性验收暂时无法执行（宿主不可达或检查出错：%v）；请先启动/检查 Truss 宿主，然后运行 truss goal status 或 truss goal check。", goal.ID, cerr)
				} else if checked.Status == "done" {
					res.Decision = "allow"
					res.Message = fmt.Sprintf("goal %s 全部阶段通过（%d/%d 轮）。", checked.ID, checked.TotalRounds, checked.Budget.MaxRounds)
				} else if checked.Status == "blocked" || checked.Status == "failed" || checked.Status == "aborted" {
					res.Decision = "allow"
					res.Message = fmt.Sprintf("goal %s 已停止（%s），请人工查看 truss goal status。", checked.ID, checked.Status)
				} else {
					res.Decision = "block"
					st := currentHookGoalStage(checked)
					sid, last, instr := "-", "", ""
					if st != nil {
						sid, instr = st.ID, st.Instructions
					}
					if st != nil && st.LastError != "" {
						last = st.LastError
					}
					msg := fmt.Sprintf("goal %s 的阶段 %s 尚未通过验收（轮次 %d/%d）。", checked.ID, sid, checked.TotalRounds, checked.Budget.MaxRounds)
					if last != "" {
						msg += "失败摘要：" + last + "。"
					}
					if instr != "" {
						msg += "下一步：" + instr
					} else {
						msg += "请按阶段要求修复后再次停止触发验收。"
					}
					res.Message = msg
				}
			}
		} else if r := ownedWriteRound; r != nil {
			res.Decision = "block"
			res.Message = fmt.Sprintf("active round %s 尚未 finish；先完成 truss run 并用 `truss twc round finish` 收口后再停止。", r.ID)
		}
	}
	return res
}

// ensureHookHost 在 hook 找不到存活宿主时静默拉起 daemon（0082 slice 4；不污染 hook stdout JSON）。
func ensureHookHost(event hookEvent) error {
	start := strings.TrimSpace(event.Dir)
	if start == "" {
		start = strings.TrimSpace(event.Cwd)
	}
	if start == "" {
		start = "."
	}
	if _, err := project.FindProjectRoot(start); err != nil {
		return nil
	}
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	addr := "127.0.0.1:7777"
	if raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr")); err == nil {
		if a := strings.TrimSpace(string(raw)); a != "" {
			addr = a
		}
	}
	if hostHealthy(addr) {
		return nil
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	os.Stdout, os.Stderr = devnull, devnull
	code := startDaemon(addr, dataDir, 0)
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = devnull.Close()
	if code != 0 || !hostHealthy(addr) {
		return fmt.Errorf("宿主自动启动失败（addr=%s data=%s）；请手动运行 truss serve -daemon -data %s", addr, dataDir, dataDir)
	}
	return nil
}

func runHook(args []string) int {
	if len(args) > 0 && args[0] == "install" {
		return runHookInstall(args[1:])
	}
	fs := flag.NewFlagSet("truss hook", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	eventName := fs.String("event", "", "事件：session-start / pre-tool / post-tool / stop")
	dir := fs.String("dir", "", "项目目录（默认 stdin.cwd 或当前目录）")
	host := fs.String("host", "", "宿主适配：generic / claude-code（默认从 hook_event_name 自动判断）")
	routeBySession := fs.Bool("route-by-session", false, "DSH 多会话路由：按 session_id 校验 active round owner")
	fs.StringVar(&hookDataDir, "data", defaultDataDir(), "Truss 数据目录")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var ev hookEvent
	if *eventName == "" {
		raw, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		if len(strings.TrimSpace(string(raw))) > 0 {
			raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
			if err := json.Unmarshal(raw, &ev); err != nil {
				fmt.Fprintln(os.Stderr, "truss hook: stdin 不是合法 JSON:", err)
				return 2
			}
		}
	}
	if *eventName != "" {
		ev.Event = *eventName
	}
	if ev.Event == "" {
		ev.Event = ev.HookEventName
	}
	if ev.Tool == "" {
		ev.Tool = ev.ToolName
	}
	if *dir != "" {
		ev.Dir = *dir
	}
	ev.RouteBySession = *routeBySession
	selectedHost := strings.TrimSpace(*host)
	if selectedHost == "" {
		selectedHost = strings.TrimSpace(ev.Host)
	}
	if selectedHost == "" && strings.TrimSpace(ev.HookEventName) != "" {
		selectedHost = "claude-code"
	}
	if strings.TrimSpace(ev.Event) == "" {
		fmt.Fprintln(os.Stderr, "用法: truss hook --event session-start|pre-tool|post-tool [--dir 项目目录]；也可从 stdin 读 {event,dir,cwd,tool}")
		return 2
	}
	startErr := ensureHookHost(ev)
	res := hookDecision(ev)
	if startErr != nil {
		if res.Decision != "block" && strings.Contains(strings.ToLower(ev.Event), "tool") {
			res.Decision = "block"
		}
		if res.Message != "" {
			res.Message += "；"
		}
		res.Message += startErr.Error()
	}
	raw, code := hookOutput(selectedHost, res)
	fmt.Println(raw)
	return code
}

// hookOutput 把内部结果转成宿主可消费的 JSON；generic 用 decision/exit code，claude-code 用
// Claude Code hooks 的 hookSpecificOutput 形状（PreToolUse deny 通过 JSON，而不是 exit 2）。
func hookOutput(host string, res hookResult) (string, int) {
	if host == "claude-code" {
		event := strings.ToLower(res.Event)
		hookName := res.Event
		switch event {
		case "sessionstart":
			hookName = "SessionStart"
		case "userpromptsubmit", "user-prompt-submit":
			hookName = "UserPromptSubmit"
		case "pretooluse":
			hookName = "PreToolUse"
		case "posttooluse":
			hookName = "PostToolUse"
		case "stop":
			hookName = "Stop"
		case "subagentstop", "subagent-stop":
			hookName = "SubagentStop"
		}
		if event == "pretooluse" && res.Decision == "block" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "permissionDecision": "deny", "permissionDecisionReason": res.Message,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if event == "sessionstart" || event == "userpromptsubmit" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "additionalContext": res.Context,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if event == "posttooluse" && res.Message != "" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "additionalContext": res.Message,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if (event == "stop" || event == "subagentstop" || event == "subagent-stop") && res.Decision == "block" {
			out := map[string]any{"decision": "block", "reason": res.Message}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		return "{}", 0
	}
	raw, _ := json.Marshal(res)
	code := 0
	if res.Decision == "block" {
		code = 2
	}
	return string(raw), code
}
