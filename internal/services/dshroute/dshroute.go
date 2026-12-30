// 本文件（dshroute.go）：DSH 按项目/工作区路由配置解析、发现与实例路由匹配（0112 slice 3）。
//
// 显式配置位于 <project>/truss.project/hook.json 或 <workspace>/.truss/hook.json（projectDir）。
// 优先级：显式 hook.json > 实例注册表；候选匹配、workspace 歧义与路径校验在此集中实现。
//
// truss: v2.7.9-alpha

package dshroute

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/services/instanceregistry"
	"github.com/TimeOoout/truss/twc/project"
)

const (
	HookProjectSchema = "truss.hook-project/v1"
	HookProjectFile   = "hook.json"
)

type ProjectConfig struct {
	Schema     string     `json:"schema"`
	TrussExe   string     `json:"trussExe,omitempty"`
	ProjectDir string     `json:"projectDir,omitempty"`
	DataDir    string     `json:"dataDir"`
	MCP        *MCPConfig `json:"mcp,omitempty"`
}

type MCPConfig struct {
	Enabled    *bool `json:"enabled,omitempty"`
	AllowWrite *bool `json:"allowWrite,omitempty"`
}

// Route 是解析完成后的路由。相对路径统一相对于 BaseDir
// （普通项目配置=项目根；工作区 .truss 配置=工作区根）展开。
type Route struct {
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

// PathWithin 判断 target 是否等于 base 或位于 base 之下。Windows 路径大小写不敏感。
func PathWithin(base, target string) bool {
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

func ReadProjectRoute(configPath, baseDir, defaultProjectDir string) (Route, error) {
	var out Route
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return out, fmt.Errorf("读取 %s 失败: %w", configPath, err)
	}
	var cfg ProjectConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return out, fmt.Errorf("解析 %s 失败: %w", configPath, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return out, fmt.Errorf("解析 %s 失败: 包含多余 JSON 内容", configPath)
	}
	if strings.TrimSpace(cfg.Schema) != HookProjectSchema {
		return out, fmt.Errorf("%s 的 schema=%q，必须为 %s", configPath, cfg.Schema, HookProjectSchema)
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
		if info, statErr := os.Stat(exe); statErr != nil || info.IsDir() {
			return out, fmt.Errorf("%s 的 trussExe 不可用: %s", configPath, exe)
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
	out = Route{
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

// DiscoverRoute 从 start 向上查找显式路由配置：
// 每层先看 truss.project/hook.json，再看 .truss/hook.json。找不到返回 (nil, nil)。
func DiscoverRoute(start string) (*Route, error) {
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
			{filepath.Join(dir, project.DirName, HookProjectFile), dir},
			{filepath.Join(dir, ".truss", HookProjectFile), dotTrussDefault},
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
			route, err := ReadProjectRoute(c.path, dir, c.defaultProjectDir)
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

// ReadExistingMCP 保留已有 hook.json 中的 mcp 字段，供重新安装覆盖其它字段时使用。
func ReadExistingMCP(configPath string) (*MCPConfig, error) {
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
	var mcp MCPConfig
	if err := dec.Decode(&mcp); err != nil {
		return nil, fmt.Errorf("已有路由配置 %s 的 mcp 字段非法: %w", configPath, err)
	}
	return &mcp, nil
}

// RouteConfigValue 尽量写相对 BaseDir 的路径；项目外/跨盘路径写绝对路径。
func RouteConfigValue(baseDir, target string) string {
	rel, err := filepath.Rel(baseDir, target)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(target)
}

type instanceCandidate struct {
	entry instanceregistry.Instance
	root  string
	at    time.Time
}

// hostHealthAt 由测试替换，用于验证 stale 记录过滤；生产路径调用
// instanceregistry.HostHealthAt。
var hostHealthAt = instanceregistry.HostHealthAt

func instanceEntryStale(entry instanceregistry.Instance, healthCache map[string]instanceregistry.HostHealth) bool {
	addr := strings.TrimSpace(entry.Addr)
	if addr == "" {
		// 旧注册记录可能没有 addr；无法核对时保持兼容，不作为 stale 过滤。
		return false
	}
	health, ok := healthCache[addr]
	if !ok {
		health = hostHealthAt(addr)
		healthCache[addr] = health
	}
	return instanceregistry.EntryStale(entry, health)
}

func candidateUpdatedAt(c instanceCandidate) time.Time {
	if t, err := time.Parse(time.RFC3339, c.entry.UpdatedAt); err == nil {
		return t
	}
	return c.at
}

// preferNewest 在同一项目被多个实例注册时取最近更新的一条。
func preferNewest(candidates []instanceCandidate) instanceCandidate {
	best := candidates[0]
	for _, c := range candidates[1:] {
		if candidateUpdatedAt(c).After(candidateUpdatedAt(best)) {
			best = c
		}
	}
	return best
}

func routeFromInstanceCandidate(c instanceCandidate) (*Route, error) {
	if info, err := os.Stat(c.entry.Exe); err != nil || info.IsDir() {
		return nil, fmt.Errorf("实例 %s 注册的 exe 不可用: %s", c.entry.ID, c.entry.Exe)
	}
	if info, err := os.Stat(c.entry.DataDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("实例 %s 注册的 dataDir 不可用: %s", c.entry.ID, c.entry.DataDir)
	}
	return &Route{
		ProjectDir:    c.root,
		TrussExe:      c.entry.Exe,
		DataDir:       c.entry.DataDir,
		MCPEnabled:    true,
		MCPAllowWrite: true,
		Source:        "instance-registry",
		InstanceID:    c.entry.ID,
	}, nil
}

// ResolveInstanceRoute 按 cwd 在实例注册表中查找：
//  1. cwd 位于某个已注册项目内：取最深的项目根；同一项目有多个实例注册时取最近更新；
//  2. cwd 位于实例 workspace 内且该 workspace 只对应一个注册项目：用该实例；
//  3. 其它情况（包括 workspace 下有多个项目）返回 nil 或歧义错误，由显式 hook.json 消解。
func ResolveInstanceRoute(start string) (*Route, error) {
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
	abs = filepath.Clean(abs)
	entries, _ := instanceregistry.ReadRegistry()
	if len(entries) == 0 {
		return nil, nil
	}
	var candidates []instanceCandidate
	healthCache := map[string]instanceregistry.HostHealth{}
	for _, entry := range entries {
		if instanceEntryStale(entry, healthCache) {
			continue
		}
		at, _ := time.Parse(time.RFC3339, entry.UpdatedAt)
		for _, root := range instanceregistry.InstanceProjects(entry) {
			candidates = append(candidates, instanceCandidate{entry: entry, root: root, at: at})
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	var exact []instanceCandidate
	for _, c := range candidates {
		if PathWithin(c.root, abs) {
			exact = append(exact, c)
		}
	}
	if len(exact) > 0 {
		maxLen := 0
		for _, c := range exact {
			if len(c.root) > maxLen {
				maxLen = len(c.root)
			}
		}
		var deepest []instanceCandidate
		rootKeys := map[string]bool{}
		for _, c := range exact {
			if len(c.root) == maxLen {
				deepest = append(deepest, c)
				rootKeys[strings.ToLower(c.root)] = true
			}
		}
		if len(rootKeys) > 1 {
			roots := make([]string, 0, len(rootKeys))
			for _, c := range deepest {
				roots = append(roots, c.root)
			}
			return nil, fmt.Errorf("cwd %s 同时位于多个已注册 Truss 项目中：%s；请用 hook.json 的 projectDir 明确指定", abs, strings.Join(uniqueStrings(roots), ", "))
		}
		return routeFromInstanceCandidate(preferNewest(deepest))
	}
	var workspaceCandidates []instanceCandidate
	workspaceRoots := map[string]bool{}
	for _, c := range candidates {
		if c.entry.Workspace == "" || !PathWithin(c.entry.Workspace, abs) {
			continue
		}
		if !PathWithin(c.entry.Workspace, c.root) {
			continue
		}
		workspaceCandidates = append(workspaceCandidates, c)
		workspaceRoots[strings.ToLower(c.root)] = true
	}
	if len(workspaceRoots) == 0 {
		return nil, nil
	}
	if len(workspaceRoots) > 1 {
		var roots []string
		for _, c := range workspaceCandidates {
			roots = append(roots, c.root)
		}
		return nil, fmt.Errorf("cwd %s 所属的已注册 workspace 下有多个 Truss 项目：%s；请用 hook.json 的 projectDir 或把 cwd 切到项目内", abs, strings.Join(uniqueStrings(roots), ", "))
	}
	return routeFromInstanceCandidate(preferNewest(workspaceCandidates))
}

func uniqueStrings(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range items {
		key := item
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}
