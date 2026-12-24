// 本文件（main.go）：CI/本地自举检查 —— 在 Truss 仓库上跑 M30 round start → Python workflow → round finish。
//
// round start 之后调用 truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py（build Python 插件→临时宿主 install→truss run .），
// 成功才 finish outcome=ok；任何 workflow 失败都会以 outcome=failed 留下 round 记录并返回非 0。
// 需要 python（可用 TRUSS_PYTHON 指定）和 go；state 写入 .truss/projects/<id>/ 的 rounds.json、rounds.lock、journal 与 runs/。
//
// truss: v2.6.2-alpha
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/round"
)

func runWorkflow() (string, error) {
	py := os.Getenv("TRUSS_PYTHON")
	if py == "" {
		py = "python"
	}
	script := filepath.Join("truss-plugins", "timeooout-dev-workflow", "scripts", "repo_workflow_selfcheck.py")
	cmd := exec.Command(py, script)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	err := cmd.Run()
	return buf.String(), err
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r", ""), "\n", " ")
		fmt.Printf("::error::%s\n", msg)
	}
	os.Exit(1)
}

func main() {
	store, err := round.OpenStore(".", filepath.Join(".", ".truss"))
	if err != nil {
		fail("round selfcheck store: " + err.Error())
	}
	start, err := store.StartWithWorkflow("default", "check")
	if err != nil {
		fail("round selfcheck start: " + err.Error())
	}
	workflowOutput, verr := runWorkflow()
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
		fail("round selfcheck finish: " + err.Error())
	}
	if verr != nil {
		out := strings.TrimSpace(workflowOutput)
		if len(out) > 3500 {
			out = out[len(out)-3500:]
		}
		fail("workflow selfcheck failed: " + verr.Error() + ": " + out)
	}
	fmt.Printf("TWC ROUND SELF-CHECK OK stateVersion=%d node=%s runDir=%s\n", fin.State.StateVersion, start.Round.Node, start.Context.RunDir)
}
