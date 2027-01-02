// 本文件（hook.go）：`truss hook` —— agent 宿主的 opt-in hook 入口（M14）。
//
// 从一个规范化 JSON 事件（stdin）或 --event 读取会话事件：session-start 注入 workflow 约定，
// pre-tool 在编辑工具前要求存在活动 round；输出 JSON（decision allow/block + context/message）。
//
// truss: v2.7.10-alpha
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

	"github.com/TimeOoout/truss/internal/services/hookconfig"
	"github.com/TimeOoout/truss/twc/project"
)

type hookEvent struct {
	Event              string          `json:"event"`
	Host               string          `json:"host,omitempty"`
	HookEventName      string          `json:"hook_event_name,omitempty"`
	Cwd                string          `json:"cwd,omitempty"`
	Dir                string          `json:"dir,omitempty"`
	Tool               string          `json:"tool,omitempty"`
	ToolName           string          `json:"tool_name,omitempty"`
	ToolInput          json.RawMessage `json:"tool_input,omitempty"`
	StopHookActive     bool            `json:"stop_hook_active,omitempty"`
	SessionID          string          `json:"session_id,omitempty"`
	ParentSessionID    string          `json:"parent_session_id,omitempty"`
	SessionOrigin      string          `json:"session_origin,omitempty"`
	AncestorSessionIDs []string        `json:"ancestor_session_ids,omitempty"`
	Source             string          `json:"source,omitempty"`
	RouteBySession     bool            `json:"-"`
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

// eventInheritsRound：子会话继承父会话/祖先的 active write round。
//
// 仅当 --route-by-session、payload 的 session_origin 为 subagent，且 round owner
// 出现在该会话的祖先链（parent_session_id + ancestor_session_ids）中时成立。
// 精确 owner 仍由 eventOwnsRound 判定：子会话只获得编辑授权，不获得 finish/renew、
// Goal 推进或 Stop 阻断等生命周期权限；side/rewind 会话即使有 parentSession 也不继承。
func eventInheritsRound(event hookEvent, round *activeRound) bool {
	if round == nil || !event.RouteBySession {
		return false
	}
	sessionID := strings.TrimSpace(event.SessionID)
	owner := strings.TrimSpace(round.OwnerSessionID)
	if sessionID == "" || owner == "" || sessionID == owner {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(event.SessionOrigin), "subagent") {
		return false
	}
	if strings.TrimSpace(event.ParentSessionID) == owner {
		return true
	}
	for _, ancestor := range event.AncestorSessionIDs {
		if strings.TrimSpace(ancestor) == owner {
			return true
		}
	}
	return false
}

func currentHookConfig(pjDir string) hookconfig.Resolved {
	dataDir := strings.TrimSpace(hookDataDir)
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	return hookconfig.Load(dataDir, filepath.Dir(pjDir))
}

func currentHookProjectName(pjDir string) string {
	root := filepath.Dir(pjDir)
	if raw, err := os.ReadFile(filepath.Join(pjDir, "project.json")); err == nil {
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &p) == nil && strings.TrimSpace(p.Name) != "" {
			return p.Name
		}
	}
	return filepath.Base(root)
}

func hookRoundParams(round *activeRound) map[string]string {
	if round == nil {
		return map[string]string{}
	}
	owner := strings.TrimSpace(round.OwnerSessionID)
	if owner == "" {
		owner = "未绑定"
	}
	return map[string]string{
		"active_round_id": round.ID, "active_round_workflow": round.Workflow, "active_round_node": round.Node,
		"owner_session": owner, "lease_expires_at": round.Lease.Format(time.RFC3339),
	}
}

// normalizeHookEvent 把短横线、无横线与 CamelCase 事件拼写统一为规范短横线名，
// 供 hookDecision 与 hookOutput 共用，避免 `--event pre-tool` 等写法只在决策侧生效。
func normalizeHookEvent(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "session-start", "sessionstart":
		return "session-start"
	case "user-prompt-submit", "userpromptsubmit":
		return "user-prompt-submit"
	case "pre-tool", "pretooluse", "pre-tool-use":
		return "pre-tool"
	case "post-tool", "posttooluse", "post-tool-use":
		return "post-tool"
	case "stop":
		return "stop"
	case "subagent-stop", "subagentstop":
		return "subagent-stop"
	default:
		return v
	}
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
	inheritedWriteRound := writeRound
	if writeRound == nil || ownedWriteRound != nil || !eventInheritsRound(event, writeRound) {
		inheritedWriteRound = nil
	}
	goal := activeGoalIn(pjDir)
	if writeRound != nil && ownedWriteRound == nil {
		goal = nil
	}
	cfg := currentHookConfig(pjDir)
	params := map[string]string{
		"hook_event": normalizeHookEvent(event.Event), "host": strings.TrimSpace(event.Host),
		"tool": strings.TrimSpace(event.Tool), "project_name": currentHookProjectName(pjDir),
		"project_root": filepath.Dir(pjDir),
	}
	if params["tool"] == "" {
		params["tool"] = strings.TrimSpace(event.ToolName)
	}
	renderPrompt := func(key string) string {
		return hookconfig.Render(cfg.Effective[key], params)
	}
	mergeRoundParams := func(round *activeRound) {
		for k, v := range hookRoundParams(round) {
			params[k] = v
		}
	}
	switch normalizeHookEvent(event.Event) {
	case "session-start", "user-prompt-submit":
		files, _ := project.ListWorkflowFiles(pjDir)
		ids := make([]string, 0, len(files))
		for _, wf := range files {
			ids = append(ids, wf.ID)
		}
		var b strings.Builder
		params["workflow_ids"] = strings.Join(ids, ", ")
		b.WriteString(renderPrompt("sessionStartIntro"))
		inherited := inheritedWriteRound != nil
		if len(ids) > 0 && !inherited {
			b.WriteString(renderPrompt("sessionStartWorkflows"))
		}
		if r := ownedWriteRound; r != nil {
			mergeRoundParams(r)
			b.WriteString(renderPrompt("sessionStartOwnedRound"))
		} else if r := inheritedWriteRound; r != nil {
			mergeRoundParams(r)
			b.WriteString(renderPrompt("sessionStartInheritedRound"))
		} else if r := writeRound; r != nil {
			mergeRoundParams(r)
			b.WriteString(renderPrompt("sessionStartOtherWriteRound"))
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
			params["read_rounds"] = strings.Join(owners, ", ")
			b.WriteString(renderPrompt("sessionStartReadRounds"))
		}
		if goal != nil {
			st := currentHookGoalStage(goal)
			sid := "-"
			if st != nil {
				sid = st.ID
			}
			params["goal_id"] = goal.ID
			params["goal_text"] = goal.Goal
			params["goal_stage"] = sid
			params["goal_rounds"] = fmt.Sprintf("%d", goal.TotalRounds)
			params["goal_max_rounds"] = fmt.Sprintf("%d", goal.Budget.MaxRounds)
			params["goal_no_progress"] = fmt.Sprintf("%d", goal.NoProgress)
			params["goal_instructions"] = ""
			if st != nil && strings.TrimSpace(st.Instructions) != "" {
				params["goal_instructions"] = "；下一步：" + st.Instructions
			}
			b.WriteString(renderPrompt("sessionStartGoal"))
		}
		res.Context = b.String()
	case "pre-tool":
		if guardedToolEvent(event) {
			if writeRound == nil {
				res.Decision = "block"
				res.Message = renderPrompt("preToolNoRound")
			} else if ownedWriteRound == nil && inheritedWriteRound == nil {
				res.Decision = "block"
				mergeRoundParams(writeRound)
				res.Message = renderPrompt("preToolOtherOwner")
			} else if ownedWriteRound != nil && goal != nil {
				if st := currentHookGoalStage(goal); st != nil && st.RoundID != "" && st.RoundID != ownedWriteRound.ID {
					res.Decision = "block"
					mergeRoundParams(ownedWriteRound)
					params["goal_id"] = goal.ID
					params["goal_stage"] = st.ID
					params["goal_reason"] = st.RoundID
					res.Message = renderPrompt("preToolGoalStageMismatch")
				}
			}
		}
	case "post-tool":
		if guardedToolEvent(event) {
			res.Message = renderPrompt("postToolVerify")
		}
	case "stop", "subagent-stop":
		if goal != nil && goal.Status == "running" {
			if event.StopHookActive {
				res.Decision = "allow"
				params["goal_id"] = goal.ID
				params["stop_hook_active"] = "true"
				params["goal_reason"] = "stop_hook_active=true，已停止自动循环以避免无限重试"
				params["goal_rounds"] = fmt.Sprintf("%d", goal.TotalRounds)
				params["goal_max_rounds"] = fmt.Sprintf("%d", goal.Budget.MaxRounds)
				res.Message = renderPrompt("stopGoalExhausted")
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
				params["goal_id"] = goal.ID
				params["goal_reason"] = reason
				params["goal_rounds"] = fmt.Sprintf("%d", goal.TotalRounds)
				params["goal_max_rounds"] = fmt.Sprintf("%d", goal.Budget.MaxRounds)
				res.Message = renderPrompt("stopGoalExhausted")
			} else {
				checked, cerr := hookCheckGoal(pjDir)
				if cerr != nil {
					// CR-329：宿主不可达/HTTP 错误是基础设施问题，不是验收失败；允许停止，
					// 由用户先启动/修复宿主，而不是让 agent 无休止重试。
					res.Decision = "allow"
					params["goal_id"] = goal.ID
					params["goal_last_error"] = cerr.Error()
					res.Message = renderPrompt("stopGoalHostError")
				} else if checked.Status == "done" {
					res.Decision = "allow"
					params["goal_id"] = checked.ID
					params["goal_rounds"] = fmt.Sprintf("%d", checked.TotalRounds)
					params["goal_max_rounds"] = fmt.Sprintf("%d", checked.Budget.MaxRounds)
					res.Message = renderPrompt("stopGoalDone")
				} else if checked.Status == "blocked" || checked.Status == "failed" || checked.Status == "aborted" {
					res.Decision = "allow"
					params["goal_id"] = checked.ID
					params["goal_status"] = checked.Status
					res.Message = renderPrompt("stopGoalHalted")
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
					params["goal_id"] = checked.ID
					params["goal_stage"] = sid
					params["goal_rounds"] = fmt.Sprintf("%d", checked.TotalRounds)
					params["goal_max_rounds"] = fmt.Sprintf("%d", checked.Budget.MaxRounds)
					params["goal_last_error"] = ""
					if last != "" {
						params["goal_last_error"] = "失败摘要：" + last + "。"
					}
					if instr != "" {
						params["goal_instructions"] = instr
					} else {
						params["goal_instructions"] = "请按阶段要求修复后再次停止触发验收。"
					}
					res.Message = renderPrompt("stopGoalBlocked")
				}
			}
		} else if r := ownedWriteRound; r != nil {
			res.Decision = "block"
			mergeRoundParams(r)
			res.Message = renderPrompt("stopRoundOpen")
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
	toolFlag := fs.String("tool", "", "工具名（pre-tool / post-tool 时指定；等价于事件 JSON 的 tool/tool_name）")
	routeBySession := fs.Bool("route-by-session", false, "DSH 多会话路由：按 session_id 校验 active round owner（dispatcher 子进程使用）")
	routeByProject := fs.Bool("route-by-project", false, "DSH 多实例路由：按 cwd 读取 hook.json / 实例注册表并转发给对应 truss 实例")
	instanceDir := fs.String("instance-dir", "", "DSH 实例注册目录（默认 TRUSS_INSTANCE_DIR 或用户目录 .truss/instances）")
	fs.StringVar(&hookDataDir, "data", defaultDataDir(), "Truss 数据目录")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	prevInstanceDir := instanceRegistryDirOverride
	defer func() { instanceRegistryDirOverride = prevInstanceDir }()
	if v := strings.TrimSpace(*instanceDir); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss hook: -instance-dir 无效:", err)
			return 2
		}
		instanceRegistryDirOverride = filepath.Clean(abs)
	}
	if *routeByProject {
		return runProjectHookDispatcher(*host, *dir, hookDataDir, os.Stdin, os.Stdout, os.Stderr)
	}
	var ev hookEvent
	var raw []byte
	if *eventName == "" {
		raw, _ = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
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
	if *toolFlag != "" {
		ev.Tool = *toolFlag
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
	if selectedHost == "" {
		selectedHost = "generic"
	}
	// CR-377：回填选定的宿主名，保证模板参数 {{host}} 与实际输出适配一致。
	ev.Host = selectedHost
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
	out, code := hookOutput(selectedHost, res)
	fmt.Println(out)
	return code
}

// hookOutput 把内部结果转成宿主可消费的 JSON；generic 用 decision/exit code，claude-code 用
// Claude Code hooks 的 hookSpecificOutput 形状（PreToolUse deny 通过 JSON，而不是 exit 2）。
func hookOutput(host string, res hookResult) (string, int) {
	if host == "claude-code" {
		// CR-376：与 hookDecision 共用 normalizeHookEvent，覆盖所有被接受的事件拼写。
		event := normalizeHookEvent(res.Event)
		hookName := res.Event
		switch event {
		case "session-start":
			hookName = "SessionStart"
		case "user-prompt-submit":
			hookName = "UserPromptSubmit"
		case "pre-tool":
			hookName = "PreToolUse"
		case "post-tool":
			hookName = "PostToolUse"
		case "stop":
			hookName = "Stop"
		case "subagent-stop":
			hookName = "SubagentStop"
		}
		if event == "pre-tool" && res.Decision == "block" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "permissionDecision": "deny", "permissionDecisionReason": res.Message,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if event == "session-start" || event == "user-prompt-submit" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "additionalContext": res.Context,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if event == "post-tool" && res.Message != "" {
			out := map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": hookName, "additionalContext": res.Message,
			}}
			raw, _ := json.Marshal(out)
			return string(raw), 0
		}
		if (event == "stop" || event == "subagent-stop") && res.Decision == "block" {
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
