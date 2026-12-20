// 本文件（hook.go）：`truss hook` —— agent 宿主的 opt-in hook 入口（M14）。
//
// 从一个规范化 JSON 事件（stdin）或 --event 读取会话事件：session-start 注入 workflow 约定，
// pre-tool 在编辑工具前要求存在活动 round；输出 JSON（decision allow/block + context/message）。
//
// truss: v2.5.0-alpha
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

type hookEvent struct {
	Event string `json:"event"`
	Cwd   string `json:"cwd,omitempty"`
	Dir   string `json:"dir,omitempty"`
	Tool  string `json:"tool,omitempty"`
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
	ID       string    `json:"id"`
	Workflow string    `json:"workflow"`
	Node     string    `json:"node"`
	Status   string    `json:"status"`
	Lease    time.Time `json:"leaseExpiresAt"`
}

func activeRoundIn(pjDir string) *activeRound {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(pjDir), ".truss", "rounds.json"))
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
	switch strings.ToLower(strings.TrimSpace(event.Event)) {
	case "session-start", "userpromptsubmit", "user-prompt-submit":
		files, _ := project.ListWorkflowFiles(pjDir)
		ids := make([]string, 0, len(files))
		for _, wf := range files {
			ids = append(ids, wf.ID)
		}
		var b strings.Builder
		b.WriteString("[Truss hook] 本项目使用 Truss workflow 治理：不要自己反复重放检查步骤。\n")
		if len(ids) > 0 {
			b.WriteString("可用 workflow: " + strings.Join(ids, ", ") + "\n")
			b.WriteString("先运行 `truss twc context -workflow <id> -node <入口节点>`，再 `truss twc round start -workflow <id> -node <节点>`；")
		}
		b.WriteString("修改后用 `truss run -workflow <id> .` 执行编排，失败时只读失败节点输出再修。\n")
		if r := activeRoundIn(pjDir); r != nil {
			b.WriteString(fmt.Sprintf("当前活动 round: %s（workflow=%s node=%s）", r.ID, r.Workflow, r.Node))
		}
		res.Context = b.String()
	case "pre-tool", "pretooluse":
		if isEditTool(event.Tool) {
			if activeRoundIn(pjDir) == nil {
				res.Decision = "block"
				res.Message = "编辑前先走 Truss 检查点：运行 `truss twc context -workflow <id> -node <节点>` 并 `truss twc round start -workflow <id> -node <节点>`，然后按该 workflow 执行（truss hook: no active round）。"
			}
		}
	case "post-tool", "posttooluse":
		if isEditTool(event.Tool) {
			res.Message = "修改后请用 `truss run -workflow <id> .` 验证；不要把已编排的检查手工重放一遍。"
		}
	}
	return res
}

func runHook(args []string) int {
	fs := flag.NewFlagSet("truss hook", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	eventName := fs.String("event", "", "事件：session-start / pre-tool / post-tool / stop")
	dir := fs.String("dir", "", "项目目录（默认 stdin.cwd 或当前目录）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var ev hookEvent
	if *eventName == "" {
		raw, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &ev); err != nil {
				fmt.Fprintln(os.Stderr, "truss hook: stdin 不是合法 JSON:", err)
				return 2
			}
		}
	}
	if *eventName != "" {
		ev.Event = *eventName
	}
	if *dir != "" {
		ev.Dir = *dir
	}
	if strings.TrimSpace(ev.Event) == "" {
		fmt.Fprintln(os.Stderr, "用法: truss hook --event session-start|pre-tool|post-tool [--dir 项目目录]；也可从 stdin 读 {event,dir,cwd,tool}")
		return 2
	}
	res := hookDecision(ev)
	raw, _ := json.Marshal(res)
	fmt.Println(string(raw))
	if res.Decision == "block" {
		return 2
	}
	return 0
}
