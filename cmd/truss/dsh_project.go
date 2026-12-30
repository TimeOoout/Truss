// 本文件（dsh_project.go）：DSH 按项目/工作区路由配置的解析与发现。
//
// 显式配置位于 <project>/truss.project/hook.json，或工作区根目录的
// <workspace>/.truss/hook.json（用 projectDir 指向子项目）。dispatcher 与
// MCP 会话 router 共用同一份 schema；显式配置优先于实例注册表。
//
// truss: v2.7.7-alpha

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

const (
	dshHookProjectSchema = "truss.hook-project/v1"
	dshHookProjectFile   = "hook.json"
)

type dshProjectConfig struct {
	Schema     string               `json:"schema"`
	TrussExe   string               `json:"trussExe,omitempty"`
	ProjectDir string               `json:"projectDir,omitempty"`
	DataDir    string               `json:"dataDir"`
	MCP        *dshProjectMCPConfig `json:"mcp,omitempty"`
}

type dshProjectMCPConfig struct {
	Enabled    *bool `json:"enabled,omitempty"`
	AllowWrite *bool `json:"allowWrite,omitempty"`
}

// dshProjectRoute 是解析完成后的路由。相对路径统一相对于 BaseDir
// （普通项目配置=项目根；工作区 .truss 配置=工作区根）展开。
type dshProjectRoute struct {
	ConfigPath    string
	BaseDir       string
	ProjectDir    string
	TrussExe      string
	DataDir       string
	MCPEnabled    bool
	MCPAllowWrite bool
	Source        string
	InstanceID    string
}

func resolveDSHConfigPath(baseDir, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(baseDir, value)
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// pathWithin 判断 target 是否等于 base 或位于 base 之下。Windows 路径大小写不敏感。
func pathWithin(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	if !strings.EqualFold(filepath.VolumeName(base), filepath.VolumeName(target)) {
		return false
	}
	if runtime.GOOS == "windows" {
		base = strings.ToLower(base)
		target = strings.ToLower(target)
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func readDSHProjectRoute(configPath, baseDir, defaultProjectDir string) (dshProjectRoute, error) {
	var out dshProjectRoute
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return out, fmt.Errorf("读取 %s 失败: %w", configPath, err)
	}
	var cfg dshProjectConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return out, fmt.Errorf("解析 %s 失败: %w", configPath, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return out, fmt.Errorf("解析 %s 失败: 包含多余 JSON 内容", configPath)
	}
	if strings.TrimSpace(cfg.Schema) != dshHookProjectSchema {
		return out, fmt.Errorf("%s 的 schema=%q，必须为 %s", configPath, cfg.Schema, dshHookProjectSchema)
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return out, err
	}
	absBase = filepath.Clean(absBase)
	if strings.TrimSpace(cfg.DataDir) == "" {
		return out, fmt.Errorf("%s 缺少 dataDir", configPath)
	}
	dataDir, err := resolveDSHConfigPath(absBase, cfg.DataDir)
	if err != nil {
		return out, err
	}
	exe := ""
	if strings.TrimSpace(cfg.TrussExe) != "" {
		exe, err = resolveDSHConfigPath(absBase, cfg.TrussExe)
		if err != nil {
			return out, err
		}
	}
	projectDir := strings.TrimSpace(defaultProjectDir)
	if strings.TrimSpace(cfg.ProjectDir) != "" {
		projectDir, err = resolveDSHConfigPath(absBase, cfg.ProjectDir)
		if err != nil {
			return out, err
		}
	} else if projectDir != "" {
		projectDir, err = filepath.Abs(projectDir)
		if err != nil {
			return out, err
		}
		projectDir = filepath.Clean(projectDir)
	}
	if projectDir == "" {
		return out, fmt.Errorf("%s 位于工作区 .truss 下，必须提供 projectDir 指向含 truss.project 的 Truss 项目，或在工作区根目录先放 truss.project/hook.json", configPath)
	}
	if info, err := os.Stat(filepath.Join(projectDir, project.DirName)); err != nil || !info.IsDir() {
		if err != nil {
			return out, fmt.Errorf("%s 的 projectDir=%s 下找不到 %s 目录", configPath, projectDir, project.DirName)
		}
		return out, fmt.Errorf("%s 的 projectDir=%s 下 %s 不是目录", configPath, projectDir, project.DirName)
	}
	out = dshProjectRoute{
		ConfigPath:    filepath.Clean(configPath),
		BaseDir:       absBase,
		ProjectDir:    projectDir,
		TrussExe:      exe,
		DataDir:       dataDir,
		MCPEnabled:    true,
		MCPAllowWrite: true,
		Source:        "project-config",
	}
	if cfg.MCP != nil {
		if cfg.MCP.Enabled != nil {
			out.MCPEnabled = *cfg.MCP.Enabled
		}
		if cfg.MCP.AllowWrite != nil {
			out.MCPAllowWrite = *cfg.MCP.AllowWrite
		}
	}
	return out, nil
}

// discoverDSHProjectRoute 从 start 向上查找显式路由配置：
// 每层先看 truss.project/hook.json，再看 .truss/hook.json。找不到返回 (nil, nil)。
func discoverDSHProjectRoute(start string) (*dshProjectRoute, error) {
	start = strings.TrimSpace(start)
	if start == "" {
		start = "."
	}
	abs, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(abs); statErr == nil && !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	dir := filepath.Clean(abs)
	for {
		type candidate struct {
			path              string
			defaultProjectDir string
		}
		dotTrussDefault := ""
		if info, statErr := os.Stat(filepath.Join(dir, project.DirName)); statErr == nil && info.IsDir() {
			dotTrussDefault = dir
		}
		candidates := []candidate{
			{filepath.Join(dir, project.DirName, dshHookProjectFile), dir},
			{filepath.Join(dir, ".truss", dshHookProjectFile), dotTrussDefault},
		}
		for _, c := range candidates {
			info, statErr := os.Stat(c.path)
			if statErr != nil {
				if os.IsNotExist(statErr) {
					continue
				}
				return nil, statErr
			}
			if info.IsDir() {
				return nil, fmt.Errorf("%s 是目录，不是 hook 配置文件", c.path)
			}
			route, err := readDSHProjectRoute(c.path, dir, c.defaultProjectDir)
			if err != nil {
				return nil, err
			}
			return &route, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil, nil
}

// readExistingDSHProjectMCP 保留已有 hook.json 中的 mcp 字段，供重新安装覆盖其它字段时使用。
func readExistingDSHProjectMCP(configPath string) (*dshProjectMCPConfig, error) {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("已有路由配置 %s 不是合法 JSON: %w", configPath, err)
	}
	mcpRaw, ok := fields["mcp"]
	if !ok || len(bytes.TrimSpace(mcpRaw)) == 0 || string(bytes.TrimSpace(mcpRaw)) == "null" {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(mcpRaw))
	dec.DisallowUnknownFields()
	var mcp dshProjectMCPConfig
	if err := dec.Decode(&mcp); err != nil {
		return nil, fmt.Errorf("已有路由配置 %s 的 mcp 字段非法: %w", configPath, err)
	}
	return &mcp, nil
}

// routeConfigValue 尽量写相对 BaseDir 的路径；项目外/跨盘路径写绝对路径。
func routeConfigValue(baseDir, target string) string {
	rel, err := filepath.Rel(baseDir, target)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(target)
}
