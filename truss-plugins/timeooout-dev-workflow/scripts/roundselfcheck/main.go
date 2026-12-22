// 本文件（main.go）：CI/本地自举检查 —— 在 Truss 仓库上跑 M30 round start → Python workflow → round finish。
//
// round start 之后调用 truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py（build Python 插件→临时宿主 install→truss run .），
// 成功才 finish outcome=ok；任何 workflow 失败都会以 outcome=failed 留下 round 记录并返回非 0。
// 需要 python（可用 TRUSS_PYTHON 指定）和 go；state 写入 gitignored .truss/rounds.json 与 runs/。
//
// truss: v2.3.0-alpha
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/TimeOoout/truss/twc/round"
)

func runWorkflow() error {
	py := os.Getenv("TRUSS_PYTHON")
	if py == "" {
		py = "python"
	}
	script := filepath.Join("truss-plugins", "timeooout-dev-workflow", "scripts", "repo_workflow_selfcheck.py")
	cmd := exec.Command(py, script)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func main() {
	store, err := round.OpenStore(".", filepath.Join(".", ".truss"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "round selfcheck store:", err)
		os.Exit(1)
	}
	start, err := store.StartWithWorkflow("default", "check")
	if err != nil {
		fmt.Fprintln(os.Stderr, "round selfcheck start:", err)
		os.Exit(1)
	}
	verr := runWorkflow()
	outcome := "ok"
	summary := "round selfcheck: repo workflow selfcheck passed"
	if verr != nil {
		outcome = "failed"
		summary = "round selfcheck: repo workflow selfcheck failed: " + verr.Error()
	}
	fin, err := store.FinishWithHandoff(start.Round.ID, outcome, summary, start.Round.FencingToken, round.Handoff{
		Artifacts: []string{"truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py"},
		Next:      []string{"review workflow nodes results in run.json"},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "round selfcheck finish:", err)
		os.Exit(1)
	}
	if verr != nil {
		fmt.Fprintln(os.Stderr, "workflow selfcheck failed:", verr)
		os.Exit(1)
	}
	fmt.Printf("TWC ROUND SELF-CHECK OK stateVersion=%d node=%s runDir=%s\n", fin.State.StateVersion, start.Round.Node, start.Context.RunDir)
}
