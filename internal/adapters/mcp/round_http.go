// 本文件（round_http.go）：MCP round_* 工具统一经宿主 HTTP 读写（真实 dataDir / active-run / mirror）。
//
// truss: v2.6.1-alpha

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

func (s *server) hostRoundTool(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	action := ""
	body := map[string]any{}
	dir := "."
	switch name {
	case "round_start":
		var a struct {
			Node      string `json:"node"`
			Workflow  string `json:"workflow"`
			Actor     string `json:"actor"`
			Goal      string `json:"goal"`
			Dir       string `json:"dir"`
			SessionID string `json:"sessionId"`
			Access    string `json:"access"`
		}
		if err := decodeStrict(raw, &a); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(a.Dir) != "" {
			dir = a.Dir
		}
		sessionID := strings.TrimSpace(a.SessionID)
		if sessionID == "" {
			sessionID = strings.TrimSpace(os.Getenv("DSH_SESSION_ID"))
		}
		action, body = "start", map[string]any{"dir": dir, "workflow": a.Workflow, "node": a.Node, "actor": a.Actor, "goal": a.Goal, "sessionId": sessionID, "access": a.Access}
	case "round_finish":
		var a struct {
			Round         string           `json:"round"`
			Outcome       string           `json:"outcome"`
			Summary       string           `json:"summary"`
			Fencing       uint64           `json:"fencing"`
			Artifacts     []string         `json:"artifacts"`
			Next          []string         `json:"next"`
			OpenQuestions []string         `json:"openQuestions"`
			Actor         string           `json:"actor"`
			Goal          string           `json:"goal"`
			Decisions     []map[string]any `json:"decisions"`
			Dir           string           `json:"dir"`
		}
		if err := decodeStrict(raw, &a); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(a.Dir) != "" {
			dir = a.Dir
		}
		action, body = "finish", map[string]any{"dir": dir, "round": a.Round, "outcome": a.Outcome, "summary": a.Summary, "fencing": a.Fencing, "artifacts": a.Artifacts, "next": a.Next, "openQuestions": a.OpenQuestions, "actor": a.Actor, "goal": a.Goal, "decisions": a.Decisions}
	case "round_state":
		var a struct {
			Dir string `json:"dir"`
		}
		if err := decodeStrict(raw, &a); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(a.Dir) != "" {
			dir = a.Dir
		}
		action, body = "state", map[string]any{"dir": dir}
	case "round_journal":
		var a struct {
			Round string `json:"round"`
			Dir   string `json:"dir"`
		}
		if err := decodeStrict(raw, &a); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(a.Dir) != "" {
			dir = a.Dir
		}
		action, body = "journal", map[string]any{"dir": dir, "round": a.Round}
	case "round_renew":
		var a struct {
			Round   string `json:"round"`
			Fencing uint64 `json:"fencing"`
			Dir     string `json:"dir"`
		}
		if err := decodeStrict(raw, &a); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(a.Dir) != "" {
			dir = a.Dir
		}
		action, body = "renew", map[string]any{"dir": dir, "round": a.Round, "fencing": a.Fencing}
	default:
		return nil, fmt.Errorf("未知 round 工具 %s", name)
	}
	start := strings.TrimSpace(dir)
	if start == "" {
		start = "."
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(canonicalMCPProjectDir(pjDir))
	body["dir"] = root
	dir = root
	rawBody, _ := writeJSONBody(body)
	out, err := s.hostDo(ctx, http.MethodPost, "/v1/project/round/"+action, rawBody, "application/json", false, dir)
	if err != nil {
		return nil, err
	}
	if m, ok := out.(map[string]any); ok {
		if res, ok := m["result"]; ok {
			return res, nil
		}
	}
	return out, nil
}
