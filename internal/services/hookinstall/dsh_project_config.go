// 本文件（dsh_project_config.go）：0112 拆分自 hookinstall.go。
//
// truss: v2.7.9-alpha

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
//   - 普通项目：<project>/truss.project/hook.json，且不写 projectDir；
//   - 工作区映射：<workspace>/.truss/hook.json，写 projectDir 指向子项目。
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
	rootOfDir, rootErr := project.FindProjectRoot(dirAbs)
	rootOfDirAbs := ""
	if rootErr == nil {
		rootOfDirAbs, _ = filepath.Abs(filepath.Dir(filepath.Clean(rootOfDir)))
		rootOfDirAbs = filepath.Clean(rootOfDirAbs)
	}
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
		projectRoot, findErr := project.FindProjectRoot(projectAbs)
		if findErr != nil {
			return "", "", "", false, fmt.Errorf("-project %s 不是 Truss 项目（找不到 truss.project）", projectAbs)
		}
		projectRootAbs, err := filepath.Abs(filepath.Dir(filepath.Clean(projectRoot)))
		if err != nil {
			return "", "", "", false, err
		}
		projectRootAbs = filepath.Clean(projectRootAbs)
		if rootOfDirAbs != "" && !sameCleanPath(rootOfDirAbs, projectRootAbs) {
			return "", "", "", false, fmt.Errorf("-dir %s 位于 Truss 项目 %s 内，不能把该目录当作映射到另一个项目 %s 的工作区；请把 -dir 指向外层非项目目录", dirAbs, rootOfDirAbs, projectRootAbs)
		}
		if sameCleanPath(dirAbs, projectRootAbs) || sameCleanPath(rootOfDirAbs, projectRootAbs) {
			base := projectRootAbs
			if rootOfDirAbs != "" {
				base = rootOfDirAbs
			}
			return base, projectRootAbs, filepath.Join(base, project.DirName, dshroute.HookProjectFile), false, nil
		}
		return dirAbs, projectRootAbs, filepath.Join(dirAbs, ".truss", dshroute.HookProjectFile), true, nil
	}
	if rootOfDirAbs != "" {
		return rootOfDirAbs, rootOfDirAbs, filepath.Join(rootOfDirAbs, project.DirName, dshroute.HookProjectFile), false, nil
	}
	ents, err := os.ReadDir(dirAbs)
	if err != nil {
		return "", "", "", false, err
	}
	var children []string
	for _, ent := range ents {
		if !ent.IsDir() {
			continue
		}
		child := filepath.Join(dirAbs, ent.Name())
		if dirHasTrussProject(child) {
			children = append(children, child)
		}
	}
	switch len(children) {
	case 0:
		return "", "", "", false, fmt.Errorf("从 %s 向上找不到 truss.project，其直接子目录中也没有 Truss 项目；请用 -dir 指向项目或工作区根，或用 -project 指定子项目", dirAbs)
	case 1:
		return dirAbs, children[0], filepath.Join(dirAbs, ".truss", dshroute.HookProjectFile), true, nil
	default:
		return "", "", "", false, fmt.Errorf("工作区 %s 下有多个 Truss 项目：%s；请用 -project 指定要路由的项目", dirAbs, strings.Join(children, ", "))
	}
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
