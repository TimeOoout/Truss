// 本文件（main.go）：CI 自举检查 —— 在 Truss 仓库上跑一次 M30 round start → finish。
//
// 它证明 Truss 能用自己的 round 协议 + project.CheckProjectDir 门禁规范自己的仓库。
// 需要 workflow 节点 check 存在于 truss.project/workflow.dag.json；state 写入 gitignored .truss/rounds.json 与 runs/。
//
// truss: v2.2.0-alpha
package main

import (
	"fmt"
	"os"

	"github.com/TimeOoout/truss/twc/round"
)

func main() {
	start, err := round.Start(".", "check")
	if err != nil {
		fmt.Fprintln(os.Stderr, "round selfcheck start:", err)
		os.Exit(1)
	}
	fin, err := round.FinishFenced(".", start.Round.ID, "ok", "CI round selfcheck", start.Round.FencingToken)
	if err != nil {
		fmt.Fprintln(os.Stderr, "round selfcheck finish:", err)
		os.Exit(1)
	}
	fmt.Printf("TWC ROUND SELF-CHECK OK stateVersion=%d node=%s runDir=%s\n", fin.State.StateVersion, start.Round.Node, start.Context.RunDir)
}
