// 本文件（workflow.go）：项目工作流入口的宿主适配：项目解析/admission/runtime 分发与 builtin 注册。
//
// 职责：加载项目规格与 workflow，校验项目、按项目插件引用找到已安装实例，接到 scheduler.Call，
// 单次 run 执行（run 记录、插件调用、decision、journal 采集）委托 internal/runhost。
//
// truss: v2.5.8-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/pluginconfig"
	"github.com/TimeOoout/truss/internal/recordsbuiltins"
	"github.com/TimeOoout/truss/internal/runhost"
	"github.com/TimeOoout/truss/internal/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

// runProject 执行默认 workflow（兼容旧调用方）。
func (s *stack) runProject(ctx context.Context, dir string) (any, error) {
	return s.runProjectWorkflow(ctx, dir, "")
}

// runProjectWorkflow 执行项目工作流；workflowID 为空时按默认/唯一 workflow 选择。
func (s *stack) runProjectWorkflow(ctx context.Context, dir, workflowID string) (any, error) {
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
	wf, rawDag, err := project.ReadWorkflow(pjDir, workflowID)
	if err != nil {
		return nil, err
	}
	spec, _ := project.ParseProjectSpec(rawSpec)
	dag, _ := project.ParseWorkflowDAG(rawDag)
	if spec == nil || dag == nil {
		return nil, fmt.Errorf("项目规格/工作流解析失败")
	}
	preparedInputs, ierr := workflow.PrepareInputs(dag, httpapi.RunInputsFromContext(ctx))
	if ierr != nil {
		return nil, ierr
	}
	ctx = httpapi.WithRunInputs(ctx, preparedInputs)
	var admissionPC *projectContext
	if s.ownContext == nil {
		pc, perr := s.ensureProjectContext(pjDir, spec)
		if perr != nil {
			return nil, fmt.Errorf("加载项目上下文失败: %w", perr)
		}
		pc.ActMu.Lock()
		if err := s.checkRoundRunAdmission(ctx, filepath.Dir(pjDir)); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		pc.pendingRuns++
		pc.ActMu.Unlock()
		admissionPC = pc
		defer func() {
			pc.ActMu.Lock()
			pc.pendingRuns--
			pc.ActMu.Unlock()
		}()
	} else if err := s.checkRoundRunAdmission(ctx, filepath.Dir(pjDir)); err != nil {
		return nil, err
	}
	projectCtx := s.ownContext
	if projectCtx == nil {
		projectCtx = admissionPC
		// CR-238：所有路径（含 builtin-only）都按项目串行；跨项目由独立 runtime 并发。
		projectCtx.RunMu.Lock()
		defer projectCtx.RunMu.Unlock()
		s.refreshProjectSpecIfChanged(projectCtx, spec)
		// 无插件依赖的 workflow 用 fork runtime 并发。
		if !runhost.WorkflowUsesPlugins(spec, dag) {
			return s.runBuiltinOnlyWorkflow(ctx, pjDir, spec, dag, projectCtx)
		}
		// 有插件依赖：进入项目级 runtime（每个项目一个 scheduler/host/tokens/runMu），跨项目可并发。
		rt, rerr := s.projectRuntime(ctx, projectCtx)
		if rerr != nil {
			return nil, rerr
		}
		return rt.runProjectWorkflow(ctx, dir, workflowID)
	}
	s.runMu.Lock()
	defer s.runMu.Unlock()
	installed := []*manifest.Manifest{}
	for _, rec := range s.reg.List() {
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr == nil && m != nil {
			installed = append(installed, m)
		}
	}
	if vs := project.CheckActivationAt(spec, dag, installed, wf.Path); len(vs) > 0 {
		return nil, fmt.Errorf("项目激活检查失败: %v", vs)
	}
	ids := map[string]string{}
	for id, ref := range spec.Plugins {
		found := ""
		for _, m := range installed {
			if strings.EqualFold(pluginconfig.PluginID(m), id) && m.Declared.Version == ref.Version {
				found = manifest.NodeID(m.Declared.Name, m.Declared.Version)
				break
			}
		}
		if found == "" {
			return nil, fmt.Errorf("项目插件 %s@%s 未安装或版本不匹配", id, ref.Version)
		}
		ids[id] = found
	}
	if h := s.hostNow(); h != nil {
		h.ResetUsage("")
	}
	res, err := s.runHost(false).Run(ctx, pjDir, spec, dag, ids)
	if err != nil {
		return res, err
	}
	return res, nil
}

// maintainRunsCache 在 run 启动段清理旧缓存；preserve 使用宿主级活动 run 注册表，
// 覆盖主栈/项目 runtime/builtin fork 的全部活动 run（CR-233）。
func (s *stack) maintainRunsCache(spec *project.ProjectSpec, projectRoot string) {
	if spec == nil || spec.RunsCacheMaxBytes <= 0 || s.runsRoot() == "" {
		return
	}
	preserve := s.preserveRunIDs()
	if s.dataDir != "" {
		if store, err := round.OpenStore(projectRoot, s.dataDir); err == nil {
			if st, serr := store.State(); serr == nil && st.Round != nil && st.Round.Status == "started" {
				if j, jerr := store.Journal(st.Round.ID); jerr == nil {
					for _, id := range j.RunIDs {
						preserve[id] = true
					}
				}
			}
		}
	}
	if _, _, cerr := runstore.CleanRunCache(s.runsRoot(), spec.RunsCacheMaxBytes, preserve); cerr != nil && s.logf != nil {
		s.logf("runs.cache.cleanup.failed", map[string]any{"error": cerr.Error()})
	}
}

// builtinTasks 是开发流程（dev-workflow）用的宿主内置任务（M25 的最小集合）。
func builtinTasks() map[string]workflow.Builtin {
	tasks := map[string]workflow.Builtin{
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
		"fix": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return runGoFmtFix(ctx, env.ProjectRoot)
		},
		"consolidate": runConsolidate,
	}
	for name, fn := range recordsbuiltins.Builtins() {
		tasks[name] = fn
	}
	return tasks
}

// runGoFmtFix 是 M25 的确定性 fix builtin：只做 gofmt（不自动改文档、不执行 LLM 修改）。
// 跳过隐藏目录（.truss/.cache/.goSDK 等）、vendor、node_modules；返回实际被格式化的相对路径。
func runGoFmtFix(ctx context.Context, projectRoot string) (json.RawMessage, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // 不把 symlink/设备文件交给 gofmt -w
		}
		if strings.HasSuffix(d.Name(), ".go") {
			multi, lerr := hasMultipleHardLinks(path)
			if lerr != nil {
				return lerr
			}
			if multi {
				return nil // 硬链接可能指向项目外：不交给 gofmt -w（CR-131）
			}
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("fix: 扫描 Go 文件失败: %w", err)
	}
	gofmt := "gofmt"
	if p := filepath.Join(filepath.Dir(goBin()), "gofmt"); runtime.GOOS == "windows" {
		gofmt = p + ".exe"
	} else {
		gofmt = p
	}
	if _, err := os.Stat(gofmt); err != nil {
		if p, lerr := exec.LookPath("gofmt"); lerr == nil {
			gofmt = p
		}
	}
	changed := []string{}
	changedPaths := []string{}
	// Windows 命令行长度有限：gofmt 分批调用（每批 128 个文件），避免大仓库的固定路径列表撑爆 CreateProcess。
	const gofmtBatch = 128
	if len(files) > 0 {
		for start := 0; start < len(files); start += gofmtBatch {
			end := start + gofmtBatch
			if end > len(files) {
				end = len(files)
			}
			args := append([]string{"-l"}, files[start:end]...)
			out, lerr := exec.CommandContext(ctx, gofmt, args...).CombinedOutput()
			if lerr != nil {
				return nil, fmt.Errorf("fix: gofmt -l 失败: %v: %s", lerr, strings.TrimSpace(string(out)))
			}
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				changedPaths = append(changedPaths, line)
				display := line
				if rel, rerr := filepath.Rel(root, line); rerr == nil {
					display = filepath.ToSlash(rel)
				}
				changed = append(changed, display)
			}
		}
		for start := 0; start < len(changedPaths); start += gofmtBatch {
			end := start + gofmtBatch
			if end > len(changedPaths) {
				end = len(changedPaths)
			}
			args := append([]string{"-w"}, changedPaths[start:end]...)
			if out, werr := exec.CommandContext(ctx, gofmt, args...).CombinedOutput(); werr != nil {
				return nil, fmt.Errorf("fix: gofmt -w 失败: %v: %s", werr, strings.TrimSpace(string(out)))
			}
		}
	}
	return json.Marshal(map[string]any{"changed": changed, "checked": len(files)})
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

// runConsolidate 是 M25 的确定性 consolidate：只汇总本次 run 的节点结果、当前版本与待写入文档建议，
// 产出 release-report JSON；不直接修改 ROADMAP/docs/.devnote（设计见 devnote 0063）。
func runConsolidate(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(env.ProjectRoot, "ROADMAP.md"))
	if err != nil {
		return nil, fmt.Errorf("consolidate: 读取 ROADMAP 失败: %w", err)
	}
	re := regexp.MustCompile(`(?m)^- 当前版本：\*\*([^*\n]+)\*\*`)
	m := re.FindSubmatch(raw)
	if m == nil {
		return nil, fmt.Errorf("consolidate: ROADMAP 顶部没有当前版本")
	}
	nodes := make([]map[string]any, 0, len(env.Steps))
	for _, s := range env.Steps {
		if s.Status != "ok" {
			return nil, fmt.Errorf("consolidate: 节点 %s 未成功（%s）", s.ID, s.Status)
		}
		nodes = append(nodes, map[string]any{"id": s.ID, "status": s.Status, "durationMs": s.DurationMS})
	}
	version := string(m[1])
	report := map[string]any{
		"runId": env.RunID, "projectRoot": env.ProjectRoot, "runDir": env.RunDir,
		"version": version, "finishedAt": time.Now().UTC().Format(time.RFC3339), "nodes": nodes,
		"pendingDocs": []string{"把本次 runId=" + env.RunID + " 的节点结果写入 ROADMAP changelog（人工确认后）"},
	}
	return json.Marshal(report)
}
