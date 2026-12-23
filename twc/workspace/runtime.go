// 本文件（runtime.go）：旧 M20 工作区运行时助手与 run id 生成。
//
// devnote 0082 已将 workspace 从生产运行时解绑：app 不调用 EnsureDefault/共享区助手，
// 也不为 NewCapabilityHost 配置 workspace: 根。DefaultRoot/EnsureDefault/SharedDir/
// NewRunDir 仅保留为离线助手兼容导出，不参与启动、权限、配置或 runs 路径。
// NewRunID 仍被 app 的 run/异步入口使用。
//
// 技术路线：只用标准库；已存在配置时做一次校验（非法则报错，不悄悄覆盖用户配置）。
//
// truss: v2.0.0-alpha

package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

// sharedDirName 是工作区共享区目录名（workspace: 逻辑根映射到这里）。
const sharedDirName = "shared"

// DefaultRoot 返回与数据目录同级的默认工作区根目录（workspace/）。
func DefaultRoot(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	return filepath.Join(filepath.Dir(abs), "workspace")
}

// RootDir 返回工作区根目录（truss.workspace/ 的父目录）。
func RootDir(wsCfgDir string) string {
	return filepath.Dir(filepath.Clean(wsCfgDir))
}

// SharedDir 返回工作区共享区目录（workspace:/ 逻辑根的物理根）。
func SharedDir(wsCfgDir string) string {
	return filepath.Join(RootDir(wsCfgDir), sharedDirName)
}

// EnsureSharedDir 确保共享区目录存在并返回它。
func EnsureSharedDir(wsCfgDir string) (string, error) {
	dir := SharedDir(wsCfgDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建共享区失败: %w", err)
	}
	return dir, nil
}

const defaultWorkspaceJSON = `{
  "schemaVersion": "twc/v1",
  "name": "default",
  "description": "Truss 默认工作区（首次启动自动创建）",
  "projects": []
}
`

// EnsureDefault 确保默认工作区存在：
//   - 与数据目录同级的 `workspace/truss.workspace/workspace.json` 不存在则创建；
//   - 已存在则解析校验（非法配置会返回错误，不覆盖）；
//   - 确保共享区目录 `workspace/shared/` 存在。
//
// 返回 truss.workspace 目录路径；created 表示本次是否新建了 workspace.json。
func EnsureDefault(dataDir string) (wsCfgDir string, created bool, err error) {
	root := DefaultRoot(dataDir)
	wsCfgDir = filepath.Join(root, DirName)
	cfgPath := filepath.Join(wsCfgDir, "workspace.json")

	raw, readErr := os.ReadFile(cfgPath)
	if readErr != nil {
		if !errors.Is(readErr, os.ErrNotExist) {
			return "", false, fmt.Errorf("读取默认工作区配置失败: %w", readErr)
		}
		if err := os.MkdirAll(wsCfgDir, 0o755); err != nil {
			return "", false, fmt.Errorf("创建默认工作区目录失败: %w", err)
		}
		if err := os.WriteFile(cfgPath, []byte(defaultWorkspaceJSON), 0o644); err != nil {
			return "", false, fmt.Errorf("写默认工作区配置失败: %w", err)
		}
		created = true
	} else {
		ws, vs := Parse(raw)
		if ws == nil {
			return "", false, fmt.Errorf("默认工作区配置解析失败: %v", vs)
		}
		for _, v := range vs {
			if v.Severity == project.SeverityError {
				return "", false, fmt.Errorf("默认工作区配置非法: %s", v.String())
			}
		}
	}

	if _, err := EnsureSharedDir(wsCfgDir); err != nil {
		return "", created, err
	}
	return wsCfgDir, created, nil
}

var runIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// NewRunID 生成一个按时间有序的运行 ID（文件名安全）。
func NewRunID() string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// NewRunDir 创建一次运行的隔离目录 runs/workflows/<run-id>/{input,shared,output,tmp} 并返回运行目录。
// wsRoot 是工作区根目录（truss.workspace/ 的父目录）。
func NewRunDir(wsRoot, runID string) (string, error) {
	if !runIDRE.MatchString(runID) {
		return "", fmt.Errorf("workspace: 非法 run-id %q", runID)
	}
	runDir := filepath.Join(wsRoot, "runs", "workflows", runID)
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if err := os.MkdirAll(filepath.Join(runDir, sub), 0o755); err != nil {
			return "", fmt.Errorf("workspace: 创建运行目录失败: %w", err)
		}
	}
	return runDir, nil
}
