package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/services/hookconfig"
)

func writeHookOwnedRound(t *testing.T, dataDir, root, owner string) {
	t.Helper()
	dir := filepath.Join(dataDir, "projects", CLIProjectID(filepath.Join(root, "truss.project")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`{"round":{"id":"r-owned","workflow":"default","node":"check","ownerSessionId":%q,"status":"started","leaseExpiresAt":%q}}`, owner, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHookPromptConfigMergePreviewAndDecisionInvariance(t *testing.T) {
	root := writeHookProject(t)
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	if err := hookconfig.SaveFile(hookconfig.GlobalPath(data), map[string]string{
		"preToolNoRound": "GLOBAL {{hook_event}} {{project_name}}",
		"postToolVerify": "",
	}); err != nil {
		t.Fatal(err)
	}
	if err := hookconfig.SaveFile(hookconfig.ProjectPath(root), map[string]string{
		"preToolNoRound": "PROJECT {{project_name}} {{hook_event}}",
	}); err != nil {
		t.Fatal(err)
	}
	got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"})
	if got.Decision != "block" || got.Message != "PROJECT p pre-tool" {
		t.Fatalf("project override must render on the next hook call without changing block decision: %+v", got)
	}
	post := hookDecision(hookEvent{Event: "post-tool", Dir: root, Tool: "Edit"})
	if post.Decision != "allow" || post.Message != "" {
		t.Fatalf("explicit empty global template must clear only the text: %+v", post)
	}
	other := writeHookProject(t)
	globalOnly := hookDecision(hookEvent{Event: "pre-tool", Dir: other, Tool: "Edit"})
	if globalOnly.Decision != "block" || globalOnly.Message != "GLOBAL pre-tool p" {
		t.Fatalf("other project must inherit global template: %+v", globalOnly)
	}
	if err := hookconfig.ResetFile(hookconfig.ProjectPath(root)); err != nil {
		t.Fatal(err)
	}
	fallback := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"})
	if fallback.Decision != "block" || fallback.Message != "GLOBAL pre-tool p" {
		t.Fatalf("reset must restore global inheritance: %+v", fallback)
	}
	if err := os.WriteFile(hookconfig.ProjectPath(root), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	safe := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"})
	if safe.Decision != "block" || safe.Message != "GLOBAL pre-tool p" {
		t.Fatalf("invalid project hooks file must fall back to the valid global layer without crashing: %+v", safe)
	}
}

func TestHookRouteBySessionUsesOwnedRound(t *testing.T) {
	rootA := writeHookProject(t)
	rootB := writeHookProject(t)
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	writeHookOwnedRound(t, data, rootA, "session-a")
	writeHookOwnedRound(t, data, rootB, "session-b")

	event := func(root, session string) hookEvent {
		return hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit", SessionID: session, RouteBySession: true}
	}
	if got := hookDecision(event(rootA, "session-a")); got.Decision != "allow" {
		t.Fatalf("owner session should edit in its own project: %+v", got)
	}
	if got := hookDecision(event(rootB, "session-b")); got.Decision != "allow" {
		t.Fatalf("other project's owner should edit there: %+v", got)
	}
	if got := hookDecision(event(rootA, "session-b")); got.Decision != "block" || !strings.Contains(got.Message, "另一个 DSH 会话") {
		t.Fatalf("non-owner in same project must block with owner reason: %+v", got)
	}
	if got := hookDecision(event(rootA, "")); got.Decision != "allow" {
		t.Fatalf("missing session_id should keep legacy project-level allow: %+v", got)
	}
	legacy := event(rootA, "session-b")
	legacy.RouteBySession = false
	if got := hookDecision(legacy); got.Decision != "allow" {
		t.Fatalf("without route-by-session the legacy behavior should stay: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "Stop", Dir: rootA, SessionID: "session-b", RouteBySession: true}); got.Decision != "allow" {
		t.Fatalf("other session's stop should not be blocked by this project's owned round: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "session-start", Dir: rootA, SessionID: "session-b", RouteBySession: true}); strings.Contains(got.Context, "当前活动 round") {
		t.Fatalf("non-owner session context must not claim the active round: %s", got.Context)
	}
}

func TestHookRouteBySessionRejectsUnownedRound(t *testing.T) {
	root := writeHookProject(t)
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	writeHookOwnedRound(t, data, root, "")
	got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit", SessionID: "session-a", RouteBySession: true})
	if got.Decision != "block" || !strings.Contains(got.Message, "未绑定 owner session") {
		t.Fatalf("unowned round must block session-routed edits: %+v", got)
	}
	if legacy := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"}); legacy.Decision != "allow" {
		t.Fatalf("legacy payload should still accept unowned round: %+v", legacy)
	}
}

func writeHookProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pj, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "workflows", "default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHookSessionStartContextAndEditGuard(t *testing.T) {
	root := writeHookProject(t)
	start := hookDecision(hookEvent{Event: "session-start", Dir: root})
	if start.Decision != "allow" || !strings.Contains(start.Context, "default") || !strings.Contains(start.Context, "truss run") {
		t.Fatalf("session-start 应注入 workflow 约定: %+v", start)
	}
	blocked := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"})
	if blocked.Decision != "block" || !strings.Contains(blocked.Message, "round start") {
		t.Fatalf("无 active round 的编辑应被阻止: %+v", blocked)
	}
	if read := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Read"}); read.Decision != "allow" {
		t.Fatalf("只读工具不应被阻止: %+v", read)
	}
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := `{"round":{"id":"r1","workflow":"default","node":"check","status":"started","leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}}`
	if err := os.WriteFile(filepath.Join(root, ".truss", "rounds.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if allowed := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"}); allowed.Decision != "allow" {
		t.Fatalf("有 active round 时应允许编辑: %+v", allowed)
	}
}

func TestHookLazyStartAndWriteConflictHints(t *testing.T) {
	root := writeHookProject(t)
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	noRound := hookDecision(hookEvent{Event: "session-start", Dir: root, SessionID: "session-b", RouteBySession: true})
	if !strings.Contains(noRound.Context, "纯问答/只读不需要 round") || !strings.Contains(noRound.Context, "准备修改项目文件时") {
		t.Fatalf("session-start must explain lazy rounds: %s", noRound.Context)
	}
	// 其他会话的 active write round：提示但允许只读/聊天，编辑被带着 owner 信息拒绝。
	writeHookOwnedRound(t, data, root, "session-a")
	hint := hookDecision(hookEvent{Event: "user-prompt-submit", Dir: root, SessionID: "session-b", RouteBySession: true})
	if !strings.Contains(hint.Context, "另一个会话正在修改") || !strings.Contains(hint.Context, "只读问答可继续") {
		t.Fatalf("other session's write round should inject warning: %s", hint.Context)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Read", SessionID: "session-b", RouteBySession: true}); got.Decision != "allow" {
		t.Fatalf("read-only should stay allowed under other writer: %+v", got)
	}
	blocked := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit", SessionID: "session-b", RouteBySession: true})
	if blocked.Decision != "block" || !strings.Contains(blocked.Message, "session-a") || !strings.Contains(blocked.Message, "只读问答可继续") {
		t.Fatalf("other-writer block should name owner and read-only allowance: %+v", blocked)
	}
	// read round 独立存 sidecar，不占写锁、不触发写冲突提示；编辑仍需 write round。
	dir := filepath.Join(data, "projects", CLIProjectID(filepath.Join(root, "truss.project")))
	if err := os.WriteFile(filepath.Join(dir, "rounds.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "read_rounds.json"), []byte(`{"rounds":[{"id":"r-read","workflow":"default","node":"check","ownerSessionId":"reader","access":"read","status":"started","leaseExpiresAt":"`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit", SessionID: "session-b", RouteBySession: true}); got.Decision != "block" || !strings.Contains(got.Message, "no active write round") {
		t.Fatalf("read round must not grant editing: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "stop", Dir: root, SessionID: "session-b", RouteBySession: true}); got.Decision != "allow" {
		t.Fatalf("read round must not block stop: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "session-start", Dir: root, SessionID: "session-b", RouteBySession: true}); strings.Contains(got.Context, "另一个会话正在修改") || !strings.Contains(got.Context, "active read round") {
		t.Fatalf("read round should be shown only as read-only presence: %s", got.Context)
	}
}

func TestHookClaudeCodeOutputShape(t *testing.T) {
	root := writeHookProject(t)
	start := hookDecision(hookEvent{Event: "SessionStart", Dir: root})
	out, code := hookOutput("claude-code", start)
	if code != 0 || !strings.Contains(out, `"hookEventName":"SessionStart"`) || !strings.Contains(out, `"additionalContext"`) {
		t.Fatalf("Claude SessionStart 输出不对: code=%d out=%s", code, out)
	}
	blocked := hookDecision(hookEvent{Event: "PreToolUse", Dir: root, Tool: "Edit"})
	out, code = hookOutput("claude-code", blocked)
	if code != 0 || !strings.Contains(out, `"permissionDecision":"deny"`) {
		t.Fatalf("Claude PreToolUse 应返回 deny JSON: code=%d out=%s", code, out)
	}
}

func TestHookReadsHostActivitySnapshot(t *testing.T) {
	root := writeHookProject(t)
	pjDir := filepath.Join(root, "truss.project")
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	dir := filepath.Join(data, "projects", CLIProjectID(pjDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"hostPID":` + strconv.Itoa(os.Getpid()) + `,"updatedAt":"2026-12-21T00:00:00Z","activeRound":{"id":"r1","workflow":"default","node":"check","status":"started","leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "activity.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if allowed := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Edit"}); allowed.Decision != "allow" {
		t.Fatalf("activity snapshot active round should allow: %+v", allowed)
	}
}

func TestHookGuardsBashMCPAndStop(t *testing.T) {
	root := writeHookProject(t)
	for _, tool := range []string{"Bash", "mcp__truss__workflow_run", "mcp__truss__twc_apply"} {
		got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: tool})
		if got.Decision != "block" {
			t.Fatalf("%s without round should block: %+v", tool, got)
		}
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Read"}); got.Decision != "allow" {
		t.Fatalf("Read should allow: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash", ToolInput: []byte(`{"command":"ls -la"}`)}); got.Decision != "allow" {
		t.Fatalf("read-only Bash should allow without round: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash", ToolInput: []byte(`{"command":"truss plugin call x T --input a=b"}`)}); got.Decision != "allow" {
		t.Fatalf("single standalone plugin call should allow without round: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash", ToolInput: []byte(`{"command":"truss plugin call x T && rm -rf x"}`)}); got.Decision != "block" {
		t.Fatalf("combined standalone command must still require round: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "mcp__truss__plugin_call"}); got.Decision != "allow" {
		t.Fatalf("MCP plugin_call should allow without round: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash", ToolInput: []byte(`{"command":"echo hi > out.txt"}`)}); got.Decision != "block" {
		t.Fatalf("Bash redirect must require round: %+v", got)
	}
	for _, cmd := range []string{
		`{"command":"cat x; rm -rf y"}`,
		`{"command":"echo hi && del x"}`,
		`{"command":"ls | tee out"}`,
		`{"command":"git status; touch x"}`,
		`{"command":"echo $(touch x)"}`,
	} {
		if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash", ToolInput: []byte(cmd)}); got.Decision != "block" {
			t.Fatalf("read-only prefix with shell metacharacters must require round: %s: %+v", cmd, got)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := `{"round":{"id":"r1","workflow":"default","node":"check","status":"started","leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}}`
	if err := os.WriteFile(filepath.Join(root, ".truss", "rounds.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := hookDecision(hookEvent{Event: "pre-tool", Dir: root, Tool: "Bash"}); got.Decision != "allow" {
		t.Fatalf("Bash with active round should allow: %+v", got)
	}
	if got := hookDecision(hookEvent{Event: "Stop", Dir: root}); got.Decision != "block" {
		t.Fatalf("Stop with active round should block: %+v", got)
	}
}

func TestClaudeStopBlockOutput(t *testing.T) {
	root := writeHookProject(t)
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := `{"round":{"id":"r1","workflow":"default","node":"check","status":"started","leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}}`
	if err := os.WriteFile(filepath.Join(root, ".truss", "rounds.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	res := hookDecision(hookEvent{Event: "Stop", Dir: root})
	if res.Decision != "block" {
		t.Fatalf("Stop decision should block: %+v", res)
	}
	out, code := hookOutput("claude-code", res)
	if code != 0 || !strings.Contains(out, `"decision":"block"`) {
		t.Fatalf("Claude Stop block output wrong: code=%d out=%s", code, out)
	}
}

func TestHookGoalContextAndStopGate(t *testing.T) {
	root := writeHookProject(t)
	pjDir := filepath.Join(root, "truss.project")
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	dir := filepath.Join(data, "projects", CLIProjectID(pjDir), "goals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	goal := `{"id":"g1","goal":"finish X","status":"running","currentStage":0,"totalRounds":1,"noProgress":0,"updatedAt":"2026-12-21T00:00:00Z","deadlineAt":"2099-01-01T00:00:00Z","budget":{"maxRounds":15},"stages":[{"id":"dev","instructions":"fix tests","status":"running","roundId":"r1"}]}`
	if err := os.WriteFile(filepath.Join(dir, "g1.json"), []byte(goal), 0o644); err != nil {
		t.Fatal(err)
	}
	start := hookDecision(hookEvent{Event: "session-start", Dir: root})
	if !strings.Contains(start.Context, "[goal] g1") || !strings.Contains(start.Context, "fix tests") {
		t.Fatalf("goal context missing: %s", start.Context)
	}
	if got := hookDecision(hookEvent{Event: "Stop", Dir: root}); got.Decision != "allow" || !strings.Contains(got.Message, "宿主不可达") {
		t.Fatalf("host-unavailable goal stop gate should allow with guidance: %+v", got)
	}
	exhausted := strings.Replace(goal, `"totalRounds":1`, `"totalRounds":15`, 1)
	if err := os.WriteFile(filepath.Join(dir, "g1.json"), []byte(exhausted), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := hookDecision(hookEvent{Event: "Stop", Dir: root}); got.Decision != "allow" || !strings.Contains(got.Message, "预算耗尽") {
		t.Fatalf("exhausted goal should allow: %+v", got)
	}
}

func TestHookStopCallsGoalCheckAndAllowsDone(t *testing.T) {
	root := writeHookProject(t)
	pjDir := filepath.Join(root, "truss.project")
	data := t.TempDir()
	old := hookDataDir
	hookDataDir = data
	defer func() { hookDataDir = old }()
	dir := filepath.Join(data, "projects", CLIProjectID(pjDir), "goals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	goal := `{"id":"g1","goal":"finish X","status":"running","currentStage":0,"totalRounds":1,"noProgress":0,"updatedAt":"2026-12-21T00:00:00Z","deadlineAt":"2099-01-01T00:00:00Z","budget":{"maxRounds":15},"stages":[{"id":"dev","status":"running","roundId":"r1"}]}`
	if err := os.WriteFile(filepath.Join(dir, "g1.json"), []byte(goal), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/project/goal/check" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":"g1","status":"done","totalRounds":1,"budget":{"maxRounds":15}}}`))
	}))
	defer ts.Close()
	if err := os.WriteFile(filepath.Join(data, "truss.addr"), []byte(strings.TrimPrefix(ts.URL, "http://")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "admin.token"), []byte("admin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tokDir := filepath.Join(data, "projects", CLIProjectID(pjDir))
	if err := os.WriteFile(filepath.Join(tokDir, "project.token"), []byte("ptok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := hookDecision(hookEvent{Event: "Stop", Dir: root})
	if got.Decision != "allow" || !strings.Contains(got.Message, "全部阶段通过") {
		t.Fatalf("goal check done should allow: %+v", got)
	}
}
