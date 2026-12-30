// 本文件（instance_registry.go）：实例注册表 CLI 兼容包装 + 路由候选匹配（slice 3 迁移到 dshroute）。
//
// 注册表读写、健康核对、项目根发现与 stale 判定在 internal/services/instanceregistry；
// 这里只保留 CLI 入口需要的薄包装和尚待 slice 3 下沉的路由匹配函数。
//
// truss: v2.7.9-alpha

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/services/instanceregistry"
)

const (
	instanceRegistrySchema = instanceregistry.Schema
	instanceRegistryDirEnv = instanceregistry.DirEnv
)

// instanceRegistryDirOverride 由 `truss hook --instance-dir` 设置；单进程 CLI 内有效。
var instanceRegistryDirOverride string

type trussInstance = instanceregistry.Instance

func syncInstanceRegistryOverride() {
	instanceregistry.DirOverride = instanceRegistryDirOverride
}

func instanceRegistryDir() (string, error) {
	syncInstanceRegistryOverride()
	return instanceregistry.RegistryDir()
}

func resolveInstanceRegistryDir(override string) (string, error) {
	return instanceregistry.ResolveRegistryDir(override)
}

func instanceRegistryFile(entryID string) (string, error) {
	syncInstanceRegistryOverride()
	return instanceregistry.RegistryFile(entryID)
}

func writeInstanceRegistration(entry trussInstance) (trussInstance, error) {
	syncInstanceRegistryOverride()
	return instanceregistry.WriteRegistration(entry)
}

func readInstanceRegistry() ([]trussInstance, []error) {
	syncInstanceRegistryOverride()
	return instanceregistry.ReadRegistry()
}

func instanceProjects(entry trussInstance) []string {
	return instanceregistry.InstanceProjects(entry)
}

func hostAddrInDataDir(dataDir string) string {
	return instanceregistry.HostAddrInDataDir(dataDir)
}

func hostPIDInDataDir(dataDir string) int {
	return instanceregistry.HostPIDInDataDir(dataDir)
}

func hostVersionAt(addr string) string {
	return instanceregistry.HostVersionAt(addr)
}

func hostHealthAt(addr string) instanceregistry.HostHealth {
	return instanceregistry.HostHealthAt(addr)
}

// registerHostInstance 在宿主就绪后调用；失败只应由调用方告警，不影响宿主启动。
func registerHostInstance(dataDir, addr string) (trussInstance, error) {
	exe, err := os.Executable()
	if err != nil {
		return trussInstance{}, err
	}
	return writeInstanceRegistration(trussInstance{
		Exe:       exe,
		DataDir:   dataDir,
		Workspace: instanceregistry.WorkspaceForDataDir(dataDir),
		Addr:      strings.TrimSpace(addr),
		PID:       os.Getpid(),
		Version:   version,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

// buildInstanceEntry 供 `truss instance register` 使用：默认从 dataDir 读取 addr/pid，
// version 从健康检查读取，失败时回退到当前 exe 版本。
func buildInstanceEntry(dataDir, exe, addr, workspace, versionOverride string) (trussInstance, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = defaultDataDir()
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return trussInstance{}, err
	}
	absData = filepath.Clean(absData)
	info, err := os.Stat(absData)
	if err != nil {
		return trussInstance{}, fmt.Errorf("数据目录不可用 %s: %w", absData, err)
	}
	if !info.IsDir() {
		return trussInstance{}, fmt.Errorf("数据目录不是目录: %s", absData)
	}
	if strings.TrimSpace(exe) == "" {
		if p, err := os.Executable(); err == nil {
			exe = p
		}
	}
	if strings.TrimSpace(exe) == "" {
		return trussInstance{}, fmt.Errorf("无法确定 truss 可执行文件，请传 -exe")
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return trussInstance{}, err
	}
	absExe = filepath.Clean(absExe)
	if info, err := os.Stat(absExe); err != nil || info.IsDir() {
		return trussInstance{}, fmt.Errorf("truss 可执行文件不可用: %s", absExe)
	}
	if strings.TrimSpace(addr) == "" {
		addr = hostAddrInDataDir(absData)
	}
	addr = strings.TrimSpace(addr)
	if strings.TrimSpace(workspace) == "" {
		workspace = instanceregistry.WorkspaceForDataDir(absData)
	} else {
		workspace, err = filepath.Abs(workspace)
		if err != nil {
			return trussInstance{}, err
		}
		workspace = filepath.Clean(workspace)
	}
	ver := strings.TrimSpace(versionOverride)
	if ver == "" {
		ver = hostVersionAt(addr)
	}
	if ver == "" {
		ver = version
	}
	return instanceregistry.NormalizeEntry(trussInstance{
		Exe:       absExe,
		DataDir:   absData,
		Workspace: workspace,
		Addr:      addr,
		PID:       hostPIDInDataDir(absData),
		Version:   ver,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

func removeInstanceRegistration(dataDir string) (string, bool, error) {
	syncInstanceRegistryOverride()
	return instanceregistry.RemoveInstanceRegistration(dataDir)
}

type instanceCandidate struct {
	entry trussInstance
	root  string
	at    time.Time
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

func routeFromInstanceCandidate(c instanceCandidate) (*dshProjectRoute, error) {
	if info, err := os.Stat(c.entry.Exe); err != nil || info.IsDir() {
		return nil, fmt.Errorf("实例 %s 注册的 exe 不可用: %s", c.entry.ID, c.entry.Exe)
	}
	if info, err := os.Stat(c.entry.DataDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("实例 %s 注册的 dataDir 不可用: %s", c.entry.ID, c.entry.DataDir)
	}
	return &dshProjectRoute{
		ProjectDir:    c.root,
		TrussExe:      c.entry.Exe,
		DataDir:       c.entry.DataDir,
		MCPEnabled:    true,
		MCPAllowWrite: true,
		Source:        "instance-registry",
		InstanceID:    c.entry.ID,
	}, nil
}

// resolveInstanceRoute 按 cwd 在实例注册表中查找：
//  1. cwd 位于某个已注册项目内：取最深的项目根；同一项目有多个实例注册时取最近更新；
//  2. cwd 位于实例 workspace 内且该 workspace 只对应一个注册项目：用该实例；
//  3. 其它情况（包括 workspace 下有多个项目）返回 nil 或歧义错误，由显式 hook.json 消解。
func resolveInstanceRoute(start string) (*dshProjectRoute, error) {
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
	entries, _ := readInstanceRegistry()
	if len(entries) == 0 {
		return nil, nil
	}
	var candidates []instanceCandidate
	for _, entry := range entries {
		at, _ := time.Parse(time.RFC3339, entry.UpdatedAt)
		for _, root := range instanceProjects(entry) {
			candidates = append(candidates, instanceCandidate{entry: entry, root: root, at: at})
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	var exact []instanceCandidate
	for _, c := range candidates {
		if pathWithin(c.root, abs) {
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
		if c.entry.Workspace == "" || !pathWithin(c.entry.Workspace, abs) {
			continue
		}
		if !pathWithin(c.entry.Workspace, c.root) {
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
