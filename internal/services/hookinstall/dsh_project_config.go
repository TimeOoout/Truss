// 本文件（dsh_project_config.go）：0112 拆分自 hookinstall.go。
//
// truss: v2.7.10-alpha

package hookinstall

import (
	"encoding/json"
	"fmt"
	"github.com/TimeOoout/truss/internal/services/dshroute"
	"github.com/TimeOoout/truss/twc/project"
	"os"
	"path/filepath"
	"strings"
)

type ProjectInstallResult struct {
	ConfigPath      string
	BaseDir         string
	ProjectDir      string
	TrussExe        string
	DataDir         string
	MCPEnabled      bool
	MCPAllowWrite   bool
	WorkspaceMapped bool
}

func dirHasTrussProject(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, project.DirName))
	return err == nil && info.IsDir()
}

func sameCleanPath(a, b string) bool {
	return dshroute.PathWithin(a, b) && dshroute.PathWithin(b, a)
}

// resolveDSHProjectInstallScope 决定写哪个显式配置：
//   - 普通项目（-dir 自身就是项目根）：<project>/truss.project/hook.json，且不写 projectDir；
//   - 工作区映射（-dir 自身不是项目根）：<workspace>/.truss/hook.json，写 projectDir 指向其下的子项目。
//
// 显式 -dir 的作用范围只限它自身和它下面的子项目，绝不沿父目录向上落到外层 Truss 项目（CR-384）。
// 否则在仓库内的临时目录里运行 `truss hook install --host dsh -dir <dir>` 会静默改写外层项目的
// truss.project/hook.json。当 -dir 位于某个外层项目内、但自身不是项目根时：
//   - 其下有直接子项目 → 映射到子项目（写 <dir>/.truss/hook.json，不碰外层）；
//   - 其下没有子项目，或 -project 指回外层项目 → 报错，不写任何外层配置。
func resolveDSHProjectInstallScope(dir, projectFlag string) (baseDir, projectDir, configPath string, workspaceMapped bool, err error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	dirAbs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", "", false, err
	}
	dirAbs = filepath.Clean(dirAbs)
	info, err := os.Stat(dirAbs)
	if err != nil {
		return "", "", "", false, fmt.Errorf("目录不可用 %s: %w", dirAbs, err)
	}
	if !info.IsDir() {
		return "", "", "", false, fmt.Errorf("-dir 不是目录: %s", dirAbs)
	}

	// enclosingRoot 是 dirAbs 向上能查到的最近项目根（dirAbs 自身是项目根时等于 dirAbs）。
	// 它只用来识别“位于外层项目内”并给出可操作报错，不再作为写入目标。
	enclosingRoot := ""
	if rootOfDir, rootErr := project.FindProjectRoot(dirAbs); rootErr == nil {
		if abs, absErr := filepath.Abs(filepath.Dir(filepath.Clean(rootOfDir))); absErr == nil {
			enclosingRoot = filepath.Clean(abs)
		}
	}
	dirIsProject := dirHasTrussProject(dirAbs)

	if strings.TrimSpace(projectFlag) != "" {
		rawProject := strings.TrimSpace(projectFlag)
		if !filepath.IsAbs(rawProject) {
			rawProject = filepath.Join(dirAbs, rawProject)
		}
		projectAbs, err := filepath.Abs(rawProject)
		if err != nil {
			return "", "", "", false, err
		}
		projectAbs = filepath.Clean(projectAbs)
		projectInfo, statErr := os.Stat(projectAbs)
		if statErr != nil {
			return "", "", "", false, fmt.Errorf("-project %s 不可用: %w", projectAbs, statErr)
		}
		if !projectInfo.IsDir() {
			return "", "", "", false, fmt.Errorf("-project %s 不是目录", projectAbs)
		}
		projectRoot, findErr := project.FindProjectRoot(projectAbs)
		if findErr != nil {
			return "", "", "", false, fmt.Errorf("-project %s 不是 Truss 项目（找不到 truss.project）", projectAbs)
		}
		projectRootAbs, err := filepath.Abs(filepath.Dir(filepath.Clean(projectRoot)))
		if err != nil {
			return "", "", "", false, err
		}
		projectRootAbs = filepath.Clean(projectRootAbs)
		switch {
		case sameCleanPath(dirAbs, projectRootAbs):
			// -project 就是 -dir 自身这个项目：写项目配置。
			return dirAbs, dirAbs, filepath.Join(dirAbs, project.DirName, dshroute.HookProjectFile), false, nil
		case dirIsProject:
			// -dir 自身已经是项目根，-project 却指向另一个项目：项目根不能当工作区映射
			// （否则会绕开该项目的 truss.project/hook.json，而它优先于 .truss/hook.json）。
			return "", "", "", false, fmt.Errorf("-dir %s 是 Truss 项目根，-project 却指向了另一个项目 %s；项目根请直接省略 -project，或用 -dir 指向包含目标项目的工作区根再配合 -project", dirAbs, projectRootAbs)
		case !dshroute.PathWithin(dirAbs, projectRootAbs):
			if enclosingRoot != "" && sameCleanPath(enclosingRoot, projectRootAbs) {
				return "", "", "", false, fmt.Errorf("-dir %s 位于 Truss 项目 %s 内，-project 不能指回外层项目；显式 -dir 不会向上改写外层项目的 truss.project/hook.json。请把 -dir 指向项目根 %s，或把 -dir 指向包含子项目的工作区根再用 -project 指定其下的子项目", dirAbs, enclosingRoot, enclosingRoot)
			}
			return "", "", "", false, fmt.Errorf("-project %s 解析到了 Truss 项目 %s，不在 -dir %s 之内；显式 -dir 只能映射到其下的子项目，不能向上或向外逃逸。请把 -dir 指向包含目标项目的工作区根，或直接用 -dir 指向项目根", projectAbs, projectRootAbs, dirAbs)
		default:
			return dirAbs, projectRootAbs, filepath.Join(dirAbs, ".truss", dshroute.HookProjectFile), true, nil
		}
	}

	if dirIsProject {
		return dirAbs, dirAbs, filepath.Join(dirAbs, project.DirName, dshroute.HookProjectFile), false, nil
	}

	children, err := directChildProjects(dirAbs)
	if err != nil {
		return "", "", "", false, err
	}
	switch len(children) {
	case 0:
		if enclosingRoot != "" && dshroute.PathWithin(enclosingRoot, dirAbs) && !sameCleanPath(enclosingRoot, dirAbs) {
			return "", "", "", false, fmt.Errorf("-dir %s 位于 Truss 项目 %s 内，但该目录自身不是项目根，其直接子目录中也没有 Truss 项目；显式 -dir 不会向上改写外层项目的 truss.project/hook.json。请把 -dir 指向项目根 %s，或指向包含子项目的工作区根，或用 -project 指定 -dir 下的子项目", dirAbs, enclosingRoot, enclosingRoot)
		}
		return "", "", "", false, fmt.Errorf("从 %s 向上找不到 truss.project，其直接子目录中也没有 Truss 项目；请用 -dir 指向项目或工作区根，或用 -project 指定子项目", dirAbs)
	case 1:
		return dirAbs, children[0], filepath.Join(dirAbs, ".truss", dshroute.HookProjectFile), true, nil
	default:
		return "", "", "", false, fmt.Errorf("工作区 %s 下有多个 Truss 项目：%s；请用 -project 指定要路由的项目", dirAbs, strings.Join(children, ", "))
	}
}

// directChildProjects 返回 dir 下直接包含 truss.project 的子目录（只看一层，不向上也不递归）。
func directChildProjects(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var children []string
	for _, ent := range ents {
		if !ent.IsDir() {
			continue
		}
		child := filepath.Join(dir, ent.Name())
		if dirHasTrussProject(child) {
			children = append(children, child)
		}
	}
	return children, nil
}

func writeFileAtomic(path string, data []byte, pattern string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func InstallDSHProjectConfig(dir, projectFlag, exe, dataDirFlag string) (ProjectInstallResult, error) {
	var out ProjectInstallResult
	baseDir, projectDir, configPath, workspaceMapped, err := resolveDSHProjectInstallScope(dir, projectFlag)
	if err != nil {
		return out, err
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return out, err
	}
	absExe = filepath.Clean(absExe)
	dataDir := ""
	if strings.TrimSpace(dataDirFlag) != "" {
		dataDir, err = filepath.Abs(dataDirFlag)
		if err != nil {
			return out, err
		}
		dataDir = filepath.Clean(dataDir)
	} else {
		dataDir = filepath.Join(baseDir, ".truss")
	}
	existingMCP, err := dshroute.ReadExistingMCP(configPath)
	if err != nil {
		return out, err
	}
	cfg := dshroute.ProjectConfig{
		Schema:   dshroute.HookProjectSchema,
		TrussExe: dshroute.RouteConfigValue(baseDir, absExe),
		DataDir:  dshroute.RouteConfigValue(baseDir, dataDir),
		MCP:      existingMCP,
	}
	if workspaceMapped {
		cfg.ProjectDir = dshroute.RouteConfigValue(baseDir, projectDir)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return out, err
	}
	raw = append(raw, '\n')
	if err := writeFileAtomic(configPath, raw, "hook-*.tmp"); err != nil {
		return out, err
	}
	defaultProjectDir := baseDir
	if workspaceMapped {
		defaultProjectDir = ""
	}
	route, err := dshroute.ReadProjectRoute(configPath, baseDir, defaultProjectDir)
	if err != nil {
		return out, err
	}
	out = ProjectInstallResult{
		ConfigPath:      configPath,
		BaseDir:         baseDir,
		ProjectDir:      route.ProjectDir,
		TrussExe:        route.TrussExe,
		DataDir:         route.DataDir,
		MCPEnabled:      route.MCPEnabled,
		MCPAllowWrite:   route.MCPAllowWrite,
		WorkspaceMapped: workspaceMapped,
	}
	return out, nil
}
