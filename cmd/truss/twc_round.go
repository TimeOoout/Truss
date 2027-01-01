// 本文件（twc_round.go）：M30 CLI —— truss twc round start/state/journal/renew/finish 与 context（lease/fencing/context/handoff）。
//
// truss: v2.7.10-alpha
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// defaultRoundSessionID 是 round 归属的默认 session：DSH shell 会注入 DSH_SESSION_ID。
func defaultRoundSessionID() string {
	return strings.TrimSpace(os.Getenv("DSH_SESSION_ID"))
}

func hostRoundCall(addr, dataDir, projectDir, action string, payload map[string]any) int {
	root, _, err := cliProjectContext(projectDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc round "+action+":", err)
		return 1
	}
	payload["dir"] = root
	body, _ := json.Marshal(payload)
	client := &hostHTTP{addr: addr, dataDir: dataDir, projectDir: root}
	status, raw, err := client.request(context.Background(), http.MethodPost, "/v1/project/round/"+action, body, "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc round "+action+":", err)
		return 1
	}
	if status < 200 || status >= 300 {
		printHostResponse(status, raw)
		return 1
	}
	if prettyPrintRaw(raw) != 0 {
		return 1
	}
	return 0
}

func runTWCRound(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: truss twc round start -node <节点> [-workflow id] [-access write|read] [-session <session-id>] [-dir 项目目录]\n      truss twc round state [-dir 项目目录]\n      truss twc round journal [-round <id>] [-dir 项目目录]\n      truss twc round renew -round <id> -fencing <token> [-dir 项目目录]\n      truss twc round finish -round <id> [-fencing <token>] [-outcome ok|failed] [-summary 文本] [-dir 项目目录]\n      truss twc context -node <节点> [-workflow id] [-dir 项目目录]\n      write round finish 需 -round 与 -fencing；read round 无需 -fencing（显式 finish/release）")
		return 2
	}
	dir := "."
	switch args[0] {
	case "journal":
		fs := flag.NewFlagSet("truss twc round journal", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		id := fs.String("round", "", "round id（省略=当前 round）")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return hostRoundCall(*addr, *dataDir, dir, "journal", map[string]any{"dir": dir, "round": *id})
	case "state":
		fs := flag.NewFlagSet("truss twc round state", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return hostRoundCall(*addr, *dataDir, dir, "state", map[string]any{"dir": dir})
	case "context":
		fs := flag.NewFlagSet("truss twc context", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		node := fs.String("node", "", "workflow 节点 id")
		workflow := fs.String("workflow", "", "workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return hostRoundCall(*addr, *dataDir, dir, "context", map[string]any{"dir": dir, "workflow": *workflow, "node": *node})
	case "start":
		fs := flag.NewFlagSet("truss twc round start", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		node := fs.String("node", "", "workflow 节点 id")
		workflow := fs.String("workflow", "", "workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
		actor := fs.String("actor", "", "round actor：human / agent / system")
		goal := fs.String("goal", "", "本轮 goal 文本（可选）")
		sessionID := fs.String("session", defaultRoundSessionID(), "round 所属 session ID（默认读取 DSH_SESSION_ID；空=unowned）")
		access := fs.String("access", "write", "round access：write（默认；占项目写锁）或 read（独立只读记录；不占写锁、不授权编辑；可显式 finish，未结束时 30 分钟 lease 自动过期）")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return hostRoundCall(*addr, *dataDir, dir, "start", map[string]any{"dir": dir, "workflow": *workflow, "node": *node, "actor": *actor, "goal": *goal, "sessionId": strings.TrimSpace(*sessionID), "access": strings.TrimSpace(*access)})
	case "renew":
		fs := flag.NewFlagSet("truss twc round renew", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		id := fs.String("round", "", "当前 round id")
		fencing := fs.Uint64("fencing", 0, "start 返回的 fencingToken")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return hostRoundCall(*addr, *dataDir, dir, "renew", map[string]any{"dir": dir, "round": *id, "fencing": *fencing})
	case "finish":
		fs := flag.NewFlagSet("truss twc round finish", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		id := fs.String("round", "", "start 返回的 round id")
		outcome := fs.String("outcome", "ok", "ok 或 failed")
		summary := fs.String("summary", "", "本轮交接摘要")
		fencing := fs.Uint64("fencing", 0, "start 返回的 fencingToken（write round 必填；read round 显式 finish 可省略）")
		var next []string
		fs.Func("next", "下一节点/下一步建议（可重复）", func(v string) error { next = append(next, v); return nil })
		actor := fs.String("actor", "", "finish actor：human / agent / system")
		goal := fs.String("goal", "", "goal 文本（仅在 start 未设置时补写）")
		decisionsFile := fs.String("decisions-file", "", "手工 decisions JSON 数组文件")
		var decisionRaw []string
		fs.Func("decision-json", "手工 decision JSON 对象（可重复）", func(v string) error { decisionRaw = append(decisionRaw, v); return nil })
		var artifacts, questions []string
		fs.Func("artifact", "产物路径（可重复）", func(v string) error { artifacts = append(artifacts, v); return nil })
		fs.Func("open-question", "未决问题（可重复）", func(v string) error { questions = append(questions, v); return nil })
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
		dataDir := fs.String("data", defaultDataDir(), "数据目录")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		var decisions []map[string]any
		if *decisionsFile != "" {
			raw, err := os.ReadFile(*decisionsFile)
			if err != nil {
				fmt.Fprintln(os.Stderr, "truss twc round finish decisions-file:", err)
				return 1
			}
			if err := json.Unmarshal(raw, &decisions); err != nil || decisions == nil {
				fmt.Fprintln(os.Stderr, "decisions-file 必须是 JSON 数组")
				return 2
			}
		}
		for _, s := range decisionRaw {
			var d map[string]any
			if err := json.Unmarshal([]byte(s), &d); err != nil || d == nil {
				fmt.Fprintln(os.Stderr, "decision-json 必须是 JSON 对象:", s)
				return 2
			}
			decisions = append(decisions, d)
		}
		return hostRoundCall(*addr, *dataDir, dir, "finish", map[string]any{
			"dir": dir, "round": *id, "outcome": *outcome, "summary": *summary, "fencing": *fencing,
			"artifacts": artifacts, "next": next, "openQuestions": questions,
			"actor": *actor, "goal": *goal, "decisions": decisions,
		})
	default:
		fmt.Fprintln(os.Stderr, "未知 twc round 子命令:", args[0])
		return 2
	}
}

func runTWCContext(args []string) int {
	fs := flag.NewFlagSet("truss twc context", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	node := fs.String("node", "", "workflow 节点 id")
	workflow := fs.String("workflow", "", "workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
	dir := fs.String("dir", ".", "项目目录（含 truss.project/）")
	addr := fs.String("addr", "", "运行中的 Truss 宿主地址（默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	dataDir := fs.String("data", defaultDataDir(), "数据目录")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return hostRoundCall(*addr, *dataDir, *dir, "context", map[string]any{"dir": *dir, "workflow": *workflow, "node": *node})
}
