// 本文件（tools.go）：MCP 治理工具的定义与实现（只读检查 + round 检查点）。
//
// 工具：project_check / check / repair（dry-run，不写回） / status / logs / round_start / round_finish。
// 这些工具复用的都是既有内核：project.CheckProjectDir、gate.Check、repair.Repair、twc/round；
// MCP 只做参数编解码，不新增规则；round_start/finish/renew 经宿主 HTTP + 项目令牌操作
// 宿主 dataDir 下的 rounds.json 生命周期索引与 rounds/<roundId>.json RoundJournal，其余只读。
//
// truss: v2.2.0-alpha
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/gate"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/repair"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
)

var errUnknownTool = errors.New("mcp: unknown tool")

const (
	mcpMaxManifests = 512
	mcpMaxLogLines  = 500
)

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func toolDefinitions(allowWrite bool) []toolDef {
	manifestArray := map[string]any{"type": "array", "items": map[string]any{"type": "object"}}
	defs := []toolDef{
		{Name: "project_check", Description: "只读：对 TWC 项目做确定性检查（project check）。参数 dir 为空时从当前目录向上找 truss.project/。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"dir": map[string]any{"type": "string", "description": "项目目录或 truss.project 目录（可选）"},
			}}},
		{Name: "check", Description: "只读：把一批插件清单交给 TrussGate 校验（与 POST /v1/check 同一套规则）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"manifests": manifestArray,
			}, "required": []string{"manifests"}}},
		{Name: "repair", Description: "只读：计算带预算的修复计划（dry-run），返回修复后的清单以供审阅；不写回任何项目文件。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"manifests": manifestArray,
				"budget":    map[string]any{"type": "integer", "minimum": 0, "description": "总代价上限，0 表示不限制"},
			}, "required": []string{"manifests"}}},
		{Name: "status", Description: "只读：返回数据目录的离线状态快照（已安装插件记录）；不查询运行中的宿主进程。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "twc_context", Description: "只读：返回 workflow 节点的最小 context pack（brief/acceptance/upstream/nodeSpec），不创建 round；workflow 省略时仅在唯一 workflow 时自动选择，多个必须指定。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"node": map[string]any{"type": "string"}, "workflow": map[string]any{"type": "string", "description": "workflow id（可选）"}, "dir": map[string]any{"type": "string"}}, "required": []string{"node"}}},
		{Name: "round_start", Description: "开始一轮 M30 检查点：校验 workflow 节点存在，写项目级 stateVersion 并返回 nodeSpec/context（活跃 round 唯一）；可选 workflow 选择。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"node": map[string]any{"type": "string", "description": "所选 workflow 的节点 id"}, "workflow": map[string]any{"type": "string", "description": "workflow id（可选；省略时仅在唯一 workflow 时自动选择，多个必须指定）"}, "actor": map[string]any{"type": "string", "enum": []string{"human", "agent", "system"}}, "goal": map[string]any{"type": "string"}, "dir": map[string]any{"type": "string", "description": "项目目录（可选）"}}, "required": []string{"node"}}},
		{Name: "round_finish", Description: "结束当前 M30 round：校验 round id/fencingToken/stateVersion，跑 project.CheckProjectDir 门禁，写 handoff 并递增 stateVersion。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"round": map[string]any{"type": "string"}, "fencing": map[string]any{"type": "integer"}, "outcome": map[string]any{"type": "string", "enum": []string{"ok", "failed"}}, "summary": map[string]any{"type": "string"}, "actor": map[string]any{"type": "string", "enum": []string{"human", "agent", "system"}}, "goal": map[string]any{"type": "string"}, "decisions": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}, "artifacts": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "next": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "openQuestions": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "dir": map[string]any{"type": "string"}}, "required": []string{"round", "fencing", "summary"}}},
		{Name: "round_state", Description: "只读：读取项目的 round 检查点状态（stateVersion / round / last）。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"dir": map[string]any{"type": "string", "description": "项目目录（可选）"}}}},
		{Name: "round_journal", Description: "只读：读取 RoundJournal（truss.round-journal/v1，decisions/actions/runIds/artifacts）。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"round": map[string]any{"type": "string", "description": "round id（省略=当前 round）"}, "dir": map[string]any{"type": "string", "description": "项目目录（可选）"}}}},
		{Name: "round_renew", Description: "续租当前 round 的 lease（round id + fencingToken，延长 1 小时）。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"round": map[string]any{"type": "string"}, "fencing": map[string]any{"type": "integer"}, "dir": map[string]any{"type": "string"}}, "required": []string{"round", "fencing"}}},
		{Name: "goal_status", Description: "只读：读取项目当前 goal 状态（Host 持有；无 active goal 返回 active:false）。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"dir": map[string]any{"type": "string", "description": "项目目录（可选）"}}}},
		{Name: "goal_context", Description: "只读：读取当前 goal/stage 的上下文（目标、当前阶段、验收节点、预算用量）。", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"dir": map[string]any{"type": "string", "description": "项目目录（可选）"}}}},
		{Name: "logs", Description: "只读：返回最近一个日志会话的事件（events.jsonl 的末尾 N 条）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"lines": map[string]any{"type": "integer", "minimum": 1, "maximum": mcpMaxLogLines},
			}}},
	}
	if allowWrite {
		defs = append(defs, writeToolDefinitions()...)
	}
	return defs
}

func (s *server) callTool(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch name {
	case "project_check":
		return projectCheckTool(raw)
	case "check":
		return checkTool(raw)
	case "repair":
		return repairTool(raw)
	case "status":
		return s.statusTool(raw)
	case "logs":
		return s.logsTool(raw)
	case "twc_context":
		return twcContextTool(raw)
	case "round_start":
		return s.hostRoundTool(ctx, "round_start", raw)
	case "round_finish":
		return s.hostRoundTool(ctx, "round_finish", raw)
	case "round_state":
		return s.hostRoundTool(ctx, "round_state", raw)
	case "round_journal":
		return s.hostRoundTool(ctx, "round_journal", raw)
	case "round_renew":
		return s.hostRoundTool(ctx, "round_renew", raw)
	case "goal_status":
		return s.goalReadTool(ctx, "status", raw)
	case "goal_context":
		return s.goalReadTool(ctx, "context", raw)
	default:
		if isWriteTool(name) {
			if !s.cfg.AllowWrite {
				return nil, fmt.Errorf("MCP 写工具 %s 未启用：启动 truss mcp 时加 -allow-write", name)
			}
			return s.writeTool(ctx, name, raw)
		}
		return nil, fmt.Errorf("%w: %s", errUnknownTool, name)
	}
}

func isWriteTool(name string) bool {
	switch name {
	case "workflow_run", "run_list", "run_get", "run_answer", "twc_plan", "twc_apply", "plugin_install", "plugin_uninstall", "plugin_open", "plugin_close", "plugin_call", "approval_list", "approval_answer", "goal_action":
		return true
	}
	return false
}

func decodeStrict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func projectCheckTool(raw json.RawMessage) (any, error) {
	var args struct {
		Dir string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	dir := args.Dir
	if dir == "" {
		dir = "."
	}
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	return project.CheckProjectDir(pjDir), nil
}

func manifestArrayArg(raw json.RawMessage, dst *[]*manifest.Manifest) error {
	if len(raw) == 0 || string(raw) == "null" {
		return errors.New("缺少 manifests 字段")
	}
	var ms []*manifest.Manifest
	if err := json.Unmarshal(raw, &ms); err != nil {
		return fmt.Errorf("manifests 不合法: %w", err)
	}
	if len(ms) > mcpMaxManifests {
		return fmt.Errorf("一次最多处理 %d 份清单，实际 %d 份", mcpMaxManifests, len(ms))
	}
	*dst = ms
	return nil
}

func checkTool(raw json.RawMessage) (any, error) {
	var args struct {
		Manifests json.RawMessage `json:"manifests"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	var ms []*manifest.Manifest
	if err := manifestArrayArg(args.Manifests, &ms); err != nil {
		return nil, err
	}
	res, err := gate.Check(ms)
	if err != nil {
		return nil, fmt.Errorf("gate 校验失败: %w", err)
	}
	return map[string]any{"ok": !res.Blocking(), "unverified": res.Unverified, "violations": nonNilViolations(res.Violations)}, nil
}

func repairTool(raw json.RawMessage) (any, error) {
	var args struct {
		Manifests json.RawMessage `json:"manifests"`
		Budget    int             `json:"budget"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if args.Budget < 0 {
		return nil, errors.New("budget 不能为负数")
	}
	var ms []*manifest.Manifest
	if err := manifestArrayArg(args.Manifests, &ms); err != nil {
		return nil, err
	}
	res, err := repair.Repair(ms, repair.Config{Budget: args.Budget})
	if err != nil {
		return nil, fmt.Errorf("无法修复: %w", err)
	}
	fixed := res.Manifests
	if fixed == nil {
		fixed = []*manifest.Manifest{}
	}
	feasible := res.Plan.Feasible()
	status := "verified"
	switch {
	case !feasible:
		status = "unverified"
	case res.Unverified:
		status = "structural_only"
	}
	return map[string]any{
		"feasible": feasible, "status": status, "unverified": res.Unverified,
		"plan": res.Plan, "beforeViolations": nonNilViolations(res.Before),
		"afterViolations": nonNilViolations(res.After), "repaired": fixed,
	}, nil
}

type installedEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher,omitempty"`
	Hash        string `json:"hash"`
	InstalledAt string `json:"installedAt,omitempty"`
}

func (s *server) statusTool(raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	base := s.cfg.DataDir
	entries := []installedEntry{}
	// CR-104：只读读取 index.json，不调用 registry.Open（后者会 MkdirAll(.plugin)）。
	records, rerr := registry.ListReadOnly(base)
	if rerr != nil {
		return nil, rerr
	}
	for _, rec := range records {
		entries = append(entries, installedEntry{
			ID: rec.ID, Name: rec.Name, Version: rec.Version, Publisher: rec.Publisher,
			Hash: rec.Hash, InstalledAt: rec.InstalledAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	abs, _ := filepath.Abs(base)
	return map[string]any{
		"dataDir": abs, "installed": entries, "source": "registry",
		"note": "offline snapshot; live runtime state (running/failed) is not queried",
	}, nil
}

func (s *server) logsTool(raw json.RawMessage) (any, error) {
	var args struct {
		Lines int `json:"lines"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	lines := args.Lines
	if lines <= 0 {
		lines = 50
	}
	if lines > mcpMaxLogLines {
		lines = mcpMaxLogLines
	}
	logRoot := filepath.Join(s.cfg.DataDir, ".log")
	ents, err := os.ReadDir(logRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{"session": "", "events": []json.RawMessage{}}, nil
		}
		return nil, err
	}
	var sessions []string
	for _, e := range ents {
		if e.IsDir() {
			sessions = append(sessions, e.Name())
		}
	}
	if len(sessions) == 0 {
		return map[string]any{"session": "", "events": []json.RawMessage{}}, nil
	}
	sort.Strings(sessions)
	session := sessions[len(sessions)-1]
	f, err := os.Open(filepath.Join(logRoot, session, "events.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// 只读尾部最多 256 KiB（800 行左右足够 lines<=500），避免整份 events.jsonl 进内存。
	const tailLimit = 256 << 10
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	offset := st.Size() - tailLimit
	if offset < 0 {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), tailLimit)
	var events []json.RawMessage
	first := offset > 0
	if first {
		var prev [1]byte
		if _, rerr := f.ReadAt(prev[:], offset-1); rerr == nil && prev[0] == '\n' {
			first = false // offset 正好在行首：不丢首行
		}
	}
	for sc.Scan() {
		if first {
			first = false
			continue
		} // 起始于半行时丢弃
		line := strings.TrimSpace(sc.Text())
		if line == "" || !json.Valid([]byte(line)) {
			continue
		}
		events = append(events, json.RawMessage(line))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(events) > lines {
		events = events[len(events)-lines:]
	}
	if events == nil {
		events = []json.RawMessage{}
	}
	return map[string]any{"session": session, "events": events}, nil
}

func nonNilViolations(vs []manifest.Violation) []manifest.Violation {
	if vs == nil {
		return []manifest.Violation{}
	}
	return vs
}

func roundStartTool(raw json.RawMessage) (any, error) {
	var args struct {
		Node     string `json:"node"`
		Workflow string `json:"workflow"`
		Dir      string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	return round.StartWithWorkflow(args.Dir, args.Workflow, args.Node)
}

func roundFinishTool(raw json.RawMessage) (any, error) {
	var args struct {
		Round         string   `json:"round"`
		Outcome       string   `json:"outcome"`
		Summary       string   `json:"summary"`
		Fencing       uint64   `json:"fencing"`
		Artifacts     []string `json:"artifacts"`
		Next          []string `json:"next"`
		OpenQuestions []string `json:"openQuestions"`
		Dir           string   `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	return round.FinishWithHandoff(args.Dir, args.Round, args.Outcome, args.Summary, args.Fencing, round.Handoff{Artifacts: args.Artifacts, Next: args.Next, OpenQuestions: args.OpenQuestions})
}

func roundStateTool(raw json.RawMessage) (any, error) {
	var args struct {
		Dir string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	return round.ReadState(args.Dir)
}

func roundJournalTool(raw json.RawMessage) (any, error) {
	var args struct {
		Round string `json:"round"`
		Dir   string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	if args.Round == "" {
		st, err := round.ReadState(args.Dir)
		if err != nil {
			return nil, err
		}
		if st.Round == nil {
			return nil, fmt.Errorf("没有当前 round，需指定 round id")
		}
		args.Round = st.Round.ID
	}
	return round.ReadJournal(args.Dir, args.Round)
}

func roundRenewTool(raw json.RawMessage) (any, error) {
	var args struct {
		Round   string `json:"round"`
		Fencing uint64 `json:"fencing"`
		Dir     string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	return round.Renew(args.Dir, args.Round, args.Fencing)
}

func twcContextTool(raw json.RawMessage) (any, error) {
	var args struct {
		Node     string `json:"node"`
		Workflow string `json:"workflow"`
		Dir      string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	if strings.TrimSpace(args.Dir) == "" {
		args.Dir = "."
	}
	return round.ContextPackWithWorkflow(args.Dir, args.Workflow, args.Node)
}
