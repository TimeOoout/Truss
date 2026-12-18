// 本文件（workspace.go）：启动时解析工作区（M20）。
//
// 职责：优先从当前工作目录向上查找 truss.workspace/（仓库自举会发现仓库根的工作区）；
// 找不到则使用与数据目录同级的默认 workspace/（首次启动自动创建）。
// 在全局：app.Run 启动时调用，结果交给能力网关做 workspace: 逻辑根的物理根。
//
// 技术路线：只做配置发现与共享区准备；非法工作区配置直接报错（不悄悄忽略用户配置），
// 引用项目缺失只是 workspace check 的 warning，不影响启动。
//
// truss: v2.0.0-alpha

package app

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/project"
	"github.com/TimeOoout/truss/internal/workspace"
)

// prepareWorkspace 返回 truss.workspace 配置目录；created 表示本次是否新建了默认工作区。
func prepareWorkspace(dataDir string) (string, bool, error) {
	if cwd, err := os.Getwd(); err == nil {
		if dir, findErr := workspace.FindWorkspaceRoot(cwd); findErr == nil {
			rep := workspace.CheckDir(dir)
			if !rep.OK {
				return "", false, fmt.Errorf("工作区配置非法（%s）: %v", dir, rep.Violations)
			}
			if _, err := workspace.EnsureSharedDir(dir); err != nil {
				return "", false, err
			}
			return dir, false, nil
		}
	}
	dir, created, err := workspace.EnsureDefault(dataDir)
	if err != nil {
		return "", false, err
	}
	return dir, created, nil
}

// loadWorkspaceSpec 读取并解析工作区配置（prepareWorkspace 已保证文件合法；这里只取结构）。
func loadWorkspaceSpec(wsCfgDir string) (*workspace.Workspace, error) {
	raw, err := os.ReadFile(filepath.Join(wsCfgDir, "workspace.json"))
	if err != nil {
		return nil, err
	}
	ws, vs := workspace.Parse(raw)
	if ws == nil {
		return nil, fmt.Errorf("解析工作区配置失败: %v", vs)
	}
	return ws, nil
}

// loadActiveProject 从当前目录向上查找 truss.project/ 并读取 ProjectSpec（M23 配置来源）。
// 找不到或规格有 error 时返回 nil（不阻断启动；项目运行属 M21）。
func loadActiveProject() (*project.ProjectSpec, string) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, ""
	}
	dir, err := project.FindProjectRoot(cwd)
	if err != nil {
		return nil, ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		return nil, ""
	}
	spec, vs := project.ParseProjectSpec(raw)
	if spec == nil {
		return nil, ""
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, ""
		}
	}
	return spec, filepath.Dir(dir)
}
