// 本文件（workflow.go）：项目工作流运行入口（M21 宿主接入）。
//
// 职责：加载项目规格与 workflow，校验项目、按项目插件引用找到已安装实例，接到 scheduler.Call，
// 并把开发流程用的 builtin 任务（project-check / go-test / go-vet / cross-build / fix / doc-sync）注册给 workflow 引擎。
//
// truss: v2.2.0-alpha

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
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
	"github.com/TimeOoout/truss/twc/workspace"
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
		if !workflowUsesPlugins(spec, dag) {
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
	} // 每次 run 新配额窗口（CR-199）
	wsRoot := ""
	runID := forcedRunIDFromContext(ctx)
	if runID == "" {
		runID = workspace.NewRunID()
	}
	runDir := ""
	if s.runsDir != "" {
		runDir, err = ensureRunDir(s.runsDir, runID)
		if err != nil {
			return nil, err
		}
	} else if wsRoot != "" {
		runDir, err = workspace.NewRunDir(wsRoot, runID)
		if err != nil {
			return nil, err
		}
	}
	regErr := s.registerRun(runID, filepath.Dir(pjDir), runDir)
	defer func() {
		s.unregisterRun(runID)
		if mgr := s.approvalManager(); mgr != nil {
			mgr.RevokeRun(runID)
		}
	}()
	rec := RunRecord{RunID: runID, RoundID: s.activeRoundID(filepath.Dir(pjDir)), ProjectRoot: filepath.Dir(pjDir), Status: "running", StartedAt: time.Now().UTC(), Inputs: httpapi.RunInputsFromContext(ctx)}
	if regErr != nil {
		rec.Error = fmt.Sprintf("RoundJournal 登记 run 失败: %v", regErr)
	}
	interactor := &hostInteractor{st: s, rec: &rec, runDir: runDir}
	_ = s.saveRun(rec)
	s.maintainRunsCache(spec, filepath.Dir(pjDir))
	// CR-241：先 registerRun（设置 Host runId），再 Open 插件；Startup hook 的审批申请才能绑定本次 run。
	if sched := s.schedNow(); sched != nil {
		for id, instID := range ids {
			if instID == "" {
				continue
			}
			if err := sched.Open(ctx, instID); err != nil {
				fin := time.Now().UTC()
				rec.FinishedAt = &fin
				rec.Status = "failed"
				rec.Error = fmt.Sprintf("打开项目插件 %s 失败: %v", id, err)
				_ = s.saveRun(rec)
				return nil, fmt.Errorf("打开项目插件 %s 失败: %w", id, err)
			}
		}
	}
	res, err := workflow.Run(ctx, dag, workflow.Options{
		ProjectRoot:   filepath.Dir(pjDir),
		WorkspaceRoot: wsRoot,
		DataDir:       s.dataDir,
		RunID:         runID,
		Caller:        &stackCaller{st: s, ids: ids},
		Interactor:    interactor,
		Builtins:      builtinTasks(),
		Inputs:        httpapi.RunInputsFromContext(ctx),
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
	if jerr := s.recordWorkflowChecks(filepath.Dir(pjDir), runID, dag, res); jerr != nil && err == nil {
		err = fmt.Errorf("记录 journal checks 失败: %w", jerr)
		rec.Status = "failed"
		rec.Error = err.Error()
		_ = s.saveRun(rec)
	}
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
	if _, _, cerr := workspace.CleanRunCache(s.runsRoot(), spec.RunsCacheMaxBytes, preserve); cerr != nil && s.logf != nil {
		s.logf("runs.cache.cleanup.failed", map[string]any{"error": cerr.Error()})
	}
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
		"fix": func(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
			return runGoFmtFix(ctx, env.ProjectRoot)
		},
		"consolidate":      runConsolidate,
		"cr":               runCRRecord,
		"cr-fix":           runCRFixRecord,
		"records-validate": runRecordsValidate,
		"index-build":      runIndexBuild,
		"cr-result":        runCRResult,
	}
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

// latestCRDir 找 .codereview 下最新的轮次目录（YYYY-MM-DD*）。
func latestCRDir(root string) (string, string, error) {
	base := filepath.Join(root, ".codereview")
	ents, err := os.ReadDir(base)
	if err != nil {
		return "", "", fmt.Errorf("读取 .codereview 失败: %w", err)
	}
	best := ""
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), "20") && e.Name() != "bugs" && e.Name() > best {
			best = e.Name()
		}
	}
	if best == "" {
		return "", "", fmt.Errorf("没有 CR 目录")
	}
	return base, best, nil
}

// runCRRecord 是 M25 的 CR 记录门禁（不是质量门禁）：不调用 LLM，只要求最新一轮 CR 归档有 README.md（review 已由独立会话完成）。
func runCRRecord(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, id, err := latestCRDir(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	readme := filepath.Join(base, id, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("CR 节点：最新轮次 %s 缺少 README.md", id)
	}
	return json.Marshal(map[string]any{"crDir": filepath.Join(".codereview", id), "readme": readme, "bytes": len(raw)})
}

// runCRFixRecord 是 M25 的 CR-fix 记录门禁（不是质量门禁）：要求最新一轮有 RESULT.md（修复/验收记录），实际修复由单写入者会话完成。
func runCRFixRecord(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, id, err := latestCRDir(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	result := filepath.Join(base, id, "RESULT.md")
	raw, err := os.ReadFile(result)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("CR-fix 节点：最新轮次 %s 缺少 RESULT.md", id)
	}
	return json.Marshal(map[string]any{"crDir": filepath.Join(".codereview", id), "result": result, "bytes": len(raw)})
}
