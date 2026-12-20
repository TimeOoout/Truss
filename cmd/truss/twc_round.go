// 本文件（twc_round.go）：M30 CLI —— truss twc round start/finish/context（lease/fencing/context/handoff）。
//
// truss: v2.2.0-alpha
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/TimeOoout/truss/twc/round"
)

func runTWCRound(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: truss twc round start -node <节点> [-workflow id] [-dir 项目目录]\n      truss twc round renew -round <id> -fencing <token> [-dir 项目目录]\n      truss twc round finish -round <id> [-outcome ok|failed] [-summary 文本] [-dir 项目目录]")
		return 2
	}
	dir := "."
	switch args[0] {
	case "context":
		fs := flag.NewFlagSet("truss twc context", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		node := fs.String("node", "", "workflow 节点 id")
		workflow := fs.String("workflow", "", "workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		ctx, err := round.ContextPackWithWorkflow(dir, *workflow, *node)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss twc context:", err)
			return 1
		}
		raw, _ := json.MarshalIndent(ctx, "", "  ")
		fmt.Println(string(raw))
		return 0
	case "start":
		fs := flag.NewFlagSet("truss twc round start", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		node := fs.String("node", "", "workflow 节点 id")
		workflow := fs.String("workflow", "", "workflow id（省略时仅在唯一 workflow 时自动选择；多个必须指定）")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		res, err := round.StartWithWorkflow(dir, *workflow, *node)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss twc round start:", err)
			return 1
		}
		raw, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(raw))
		return 0
	case "renew":
		fs := flag.NewFlagSet("truss twc round renew", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		id := fs.String("round", "", "当前 round id")
		fencing := fs.Uint64("fencing", 0, "start 返回的 fencingToken")
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		res, err := round.Renew(dir, *id, *fencing)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss twc round renew:", err)
			return 1
		}
		raw, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(raw))
		return 0
	case "finish":
		fs := flag.NewFlagSet("truss twc round finish", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		id := fs.String("round", "", "start 返回的 round id")
		outcome := fs.String("outcome", "ok", "ok 或 failed")
		summary := fs.String("summary", "", "本轮交接摘要")
		fencing := fs.Uint64("fencing", 0, "start 返回的 fencingToken")
		next := fs.String("next", "", "下一节点/下一步建议")
		var artifacts, questions []string
		fs.Func("artifact", "产物路径（可重复）", func(v string) error { artifacts = append(artifacts, v); return nil })
		fs.Func("open-question", "未决问题（可重复）", func(v string) error { questions = append(questions, v); return nil })
		fs.StringVar(&dir, "dir", ".", "项目目录（含 truss.project/）")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		res, err := round.FinishWithHandoff(dir, *id, *outcome, *summary, *fencing, round.Handoff{Artifacts: artifacts, Next: *next, OpenQuestions: questions})
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss twc round finish:", err)
			return 1
		}
		raw, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(raw))
		return 0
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
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx, err := round.ContextPackWithWorkflow(*dir, *workflow, *node)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss twc context:", err)
		return 1
	}
	raw, _ := json.MarshalIndent(ctx, "", "  ")
	fmt.Println(string(raw))
	return 0
}
