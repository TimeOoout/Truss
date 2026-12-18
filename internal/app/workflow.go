// 本文件（workflow.go）：项目工作流运行入口（M21 宿主接入）。
//
// 职责：加载项目规格与 workflow，校验项目、按项目插件引用找到已安装实例，接到 scheduler.Call，
// 并把开发流程用的 builtin 任务（project-check / go-test / go-vet / cross-build）注册给 workfow 引擎。
//
// truss: v2.0.0-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/project"
	"github.com/TimeOoout/truss/internal/workflow"
	"github.com/TimeOoout/truss/internal/workspace"
)

// stackCaller 把 workflow 的插件调用映射到已安装的调度器实例。
type stackCaller struct {
	st  *stack
	ids map[string]string
}

func (c *stackCaller) Call(ctx context.Context, plugin, tool string, input json.RawMessage) (json.RawMessage, error) {
	id, ok := c.ids[plugin]
	if !ok {
		return nil, fmt.Errorf("项目引用的插件 %q 未安装或版本不匹配", plugin)
	}
	sched := c.st.schedNow()
	if sched == nil {
		return nil, fmt.Errorf("调度器未就绪")
	}
	return sched.Call(ctx, id, tool, input)
}

// runProject 执行一个项目的工作流（dir 为空时用当前目录向上找 truss.project/）。
func (s *stack) runProject(ctx context.Context, dir string) (any, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	start := dir
	if start == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		start = cwd
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return nil, err
	}
	rep := project.CheckProjectDir(pjDir)
	if !rep.OK {
		return nil, fmt.Errorf("project check 失败: %v", rep.Violations)
	}
	rawSpec, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		return nil, err
	}
	rawDag, err := os.ReadFile(filepath.Join(pjDir, "workflow.dag.json"))
	if err != nil {
		return nil, err
	}
	spec, _ := project.ParseProjectSpec(rawSpec)
	dag, _ := project.ParseWorkflowDAG(rawDag)
	if spec == nil || dag == nil {
		return nil, fmt.Errorf("项目规格/工作流解析失败")
	}
	installed := []*manifest.Manifest{}
	for _, rec := range s.reg.List() {
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr == nil && m != nil {
			installed = append(installed, m)
		}
	}
	if vs := project.CheckActivation(spec, dag, installed); len(vs) > 0 {
		return nil, fmt.Errorf("项目激活检查失败: %v", vs)
	}
	ids := map[string]string{}
	for id, ref := range spec.Plugins {
		found := ""
		for _, m := range installed {
			pub := strings.ToLower(m.Declared.Publisher)
			if strings.ToLower(id) == pub+"/"+m.Declared.Name && m.Declared.Version == ref.Version {
				found = manifest.NodeID(m.Declared.Name, m.Declared.Version)
				break
			}
		}
		ids[id] = found
	}
	// 未找到的插件保留空值；workflow 调用时会报明确错误。
	wsRoot := ""
	if s.workspaceShared != "" {
		wsRoot = filepath.Dir(s.workspaceShared)
	}
	// 运行前按需打开项目引用的插件（含硬依赖闭包），否则 scheduler.Call 会拒绝未运行实例。
	if sched := s.schedNow(); sched != nil {
		for id, instID := range ids {
			if instID == "" {
				continue
			}
			if err := sched.Open(ctx, instID); err != nil {
				return nil, fmt.Errorf("打开项目插件 %s 失败: %w", id, err)
			}
		}
	}
	runID := workspace.NewRunID()
	runDir := ""
	if wsRoot != "" {
		runDir, err = workspace.NewRunDir(wsRoot, runID)
		if err != nil {
			return nil, err
		}
	}
	if h := s.hostNow(); h != nil {
		h.SetRunRoot(runDir)
		defer h.SetRunRoot("")
	}
	rec := RunRecord{RunID: runID, ProjectRoot: filepath.Dir(pjDir), Status: "running", StartedAt: time.Now().UTC()}
	_ = s.saveRun(rec)
	res, err := workflow.Run(ctx, dag, workflow.Options{
		ProjectRoot:   filepath.Dir(pjDir),
		WorkspaceRoot: wsRoot,
		RunID:         runID,
		Caller:        &stackCaller{st: s, ids: ids},
		Builtins:      builtinTasks(),
	})
	fin := time.Now().UTC()
	rec.FinishedAt = &fin
	if err != nil {
		rec.Status = "failed"
		rec.Error = err.Error()
	} else {
		rec.Status = "succeeded"
	}
	rr := res
	rec.Result = &rr
	_ = s.saveRun(rec)
	if err != nil {
		return res, err
	}
	return res, nil
}

// builtinTasks 是开发流程（dev-workflow）用的宿主内置任务（M25 的最小集合）。
func builtinTasks() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{
		"project-check": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			rep := project.CheckProjectDir(filepath.Join(env.ProjectRoot, project.DirName))
			if !rep.OK {
				return nil, fmt.Errorf("project check 失败: %v", rep.Violations)
			}
			return json.Marshal(rep)
		},
		"go-test": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return runGoTask(ctx, env.ProjectRoot, nil, "test", "./...")
		},
		"go-vet": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return runGoTask(ctx, env.ProjectRoot, nil, "vet", "./...")
		},
		"cross-build": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return runGoTask(ctx, env.ProjectRoot, []string{"GOOS=linux", "GOARCH=amd64"}, "build", "./...")
		},
		"doc-sync": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			// 确定性文档同步检查：跑 repocheck（文件头/文档头/包清单/依赖表/自举 spec）。
			// 不自动改写文档——改写需要人工确认；这里只产出可审阅的校验结果。
			return runGoTask(ctx, env.ProjectRoot, nil, "test", "./internal/repocheck")
		},
	}
}

func goBin() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	name := "go"
	if strings.EqualFold(filepath.Ext(os.Args[0]), ".exe") {
		name = "go.exe"
	}
	cand := filepath.Join(runtime.GOROOT(), "bin", name)
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	return "go"
}

func runGoTask(ctx context.Context, dir string, extraEnv []string, args ...string) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, goBin(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("go %s 失败: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return json.Marshal(map[string]any{"ok": true, "output": string(out)})
}
