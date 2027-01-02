// 本文件（builtins.go）：开发 workflow 的宿主内置任务（project-check/go-test/go-vet/cross-build/doc-sync/fix/consolidate）。
//
// 本包不依赖 app/stack；recordsbuiltins 的条目合并进同一张 Builtins 表。
//
// truss: v2.7.12-alpha
package devbuiltins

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

	"github.com/TimeOoout/truss/internal/services/recordsbuiltins"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
)

// builtinTasks 是开发流程（dev-workflow）用的宿主内置任务（M25 的最小集合）。
func Builtins() map[string]workflow.Builtin {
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
			return runGoTask(ctx, env.ProjectRoot, nil, "test", "./internal/support/repocheck")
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
