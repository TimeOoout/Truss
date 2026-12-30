// 本文件（instance_registry.go）：Truss 实例的固定目录注册表与按项目发现。
//
// 每个宿主在就绪后把 {exe, dataDir, workspace, addr, pid, version} 写到
// <用户目录>/.truss/instances/<dataDir-id>.json（TRUSS_INSTANCE_DIR 可覆盖）。
// 路由时动态读取每个实例 <dataDir>/projects/*/root.txt，而不是复制项目清单，
// 这样 hosts 的 project add/remove 会自然反映到 hook 与 MCP 路由。
//
// truss: v2.7.7-alpha

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

const (
	instanceRegistrySchema = "truss.instance/v1"
	instanceRegistryDirEnv = "TRUSS_INSTANCE_DIR"
)

// instanceRegistryDirOverride 由 `truss hook --instance-dir` 设置；单进程 CLI 内有效。
var instanceRegistryDirOverride string

type trussInstance struct {
	Schema    string `json:"schema"`
	ID        string `json:"id"`
	Exe       string `json:"exe"`
	DataDir   string `json:"dataDir"`
	Workspace string `json:"workspace,omitempty"`
	Addr      string `json:"addr,omitempty"`
	PID       int    `json:"pid,omitempty"`
	Version   string `json:"version,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// instanceRegistryDir 返回固定注册目录；TRUSS_INSTANCE_DIR 主要用于测试或自定义安装。
func instanceRegistryDir() (string, error) {
	if dir := strings.TrimSpace(instanceRegistryDirOverride); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	if dir := strings.TrimSpace(os.Getenv(instanceRegistryDirEnv)); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".truss", "instances"), nil
}

// resolveInstanceRegistryDir 解析显式 override / TRUSS_INSTANCE_DIR / 用户目录默认值。
func resolveInstanceRegistryDir(override string) (string, error) {
	if dir := strings.TrimSpace(override); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	return instanceRegistryDir()
}

func instanceID(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err == nil {
		dataDir = abs
	}
	key := filepath.Clean(dataDir)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

func instanceRegistryFile(entryID string) (string, error) {
	dir, err := instanceRegistryDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, entryID+".json"), nil
}

func normalizeInstanceEntry(entry trussInstance) (trussInstance, error) {
	entry.Schema = instanceRegistrySchema
	if strings.TrimSpace(entry.Exe) == "" {
		return entry, fmt.Errorf("实例注册缺少 exe")
	}
	if strings.TrimSpace(entry.DataDir) == "" {
		return entry, fmt.Errorf("实例注册缺少 dataDir")
	}
	for _, p := range []*string{&entry.Exe, &entry.DataDir, &entry.Workspace} {
		if strings.TrimSpace(*p) == "" {
			*p = ""
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return entry, err
		}
		*p = filepath.Clean(abs)
	}
	entry.ID = instanceID(entry.DataDir)
	if strings.TrimSpace(entry.UpdatedAt) == "" {
		entry.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return entry, nil
}

func writeInstanceRegistration(entry trussInstance) (trussInstance, error) {
	entry, err := normalizeInstanceEntry(entry)
	if err != nil {
		return entry, err
	}
	raw, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return entry, err
	}
	raw = append(raw, '\n')
	path, err := instanceRegistryFile(entry.ID)
	if err != nil {
		return entry, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return entry, fmt.Errorf("创建实例注册目录 %s 失败: %w（可用 -instance-dir 或 TRUSS_INSTANCE_DIR 指向可写目录）", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "instance-*.tmp")
	if err != nil {
		// 某些受限环境（如 DSH 沙箱 / 受限令牌）允许直接写目标文件但拒绝 CreateTemp。
		// 回退到直接覆盖写，避免用户只能手工重写 JSON。
		if werr := os.WriteFile(path, raw, 0o644); werr == nil {
			return entry, nil
		} else {
			return entry, fmt.Errorf("写实例注册 %s 失败: %v（临时文件创建失败: %v；可用 -instance-dir 或 TRUSS_INSTANCE_DIR 指向可写目录，或检查沙箱/权限）", path, werr, err)
		}
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return entry, err
	}
	if err := tmp.Close(); err != nil {
		return entry, err
	}
	if err := os.Rename(name, path); err != nil {
		// 临时文件写成功但 rename 被拒时，尝试直接覆盖目标文件。
		if werr := os.WriteFile(path, raw, 0o644); werr == nil {
			return entry, nil
		}
		return entry, fmt.Errorf("替换实例注册 %s 失败: %v（直接写入也失败；可用 -instance-dir 或 TRUSS_INSTANCE_DIR 指向可写目录）", path, err)
	}
	return entry, nil
}

func workspaceForDataDir(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	if filepath.Base(filepath.Clean(abs)) != ".truss" {
		return ""
	}
	return filepath.Dir(filepath.Clean(abs))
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
		Workspace: workspaceForDataDir(dataDir),
		Addr:      strings.TrimSpace(addr),
		PID:       os.Getpid(),
		Version:   version,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

func readInstanceRegistry() ([]trussInstance, []error) {
	dir, err := instanceRegistryDir()
	if err != nil {
		return nil, []error{err}
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{err}
	}
	var out []trussInstance
	var errs []error
	for _, ent := range ents {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		path := filepath.Join(dir, ent.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		var entry trussInstance
		if err := json.Unmarshal(raw, &entry); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if strings.TrimSpace(entry.Schema) != instanceRegistrySchema {
			errs = append(errs, fmt.Errorf("%s: schema=%q 不受支持", path, entry.Schema))
			continue
		}
		if strings.TrimSpace(entry.ID) == "" || strings.TrimSpace(entry.Exe) == "" || strings.TrimSpace(entry.DataDir) == "" {
			errs = append(errs, fmt.Errorf("%s: 缺少 id/exe/dataDir", path))
			continue
		}
		if !filepath.IsAbs(entry.Exe) || !filepath.IsAbs(entry.DataDir) {
			errs = append(errs, fmt.Errorf("%s: exe/dataDir 必须是绝对路径", path))
			continue
		}
		entry.Exe = filepath.Clean(entry.Exe)
		entry.DataDir = filepath.Clean(entry.DataDir)
		if entry.Workspace != "" {
			if !filepath.IsAbs(entry.Workspace) {
				errs = append(errs, fmt.Errorf("%s: workspace 必须是绝对路径", path))
				continue
			}
			entry.Workspace = filepath.Clean(entry.Workspace)
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, _ := time.Parse(time.RFC3339, out[i].UpdatedAt)
		tj, _ := time.Parse(time.RFC3339, out[j].UpdatedAt)
		if ti.Equal(tj) {
			return out[i].ID < out[j].ID
		}
		return ti.After(tj)
	})
	return out, errs
}

// instanceProjects 动态读取实例已注册项目；忽略 _old 等隐藏目录与已失效的 root。
func instanceProjects(entry trussInstance) []string {
	dir := filepath.Join(entry.DataDir, "projects")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var roots []string
	for _, ent := range ents {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name, "root.txt"))
		if err != nil {
			continue
		}
		root := strings.TrimSpace(string(raw))
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		root = filepath.Clean(abs)
		if info, err := os.Stat(filepath.Join(root, project.DirName)); err != nil || !info.IsDir() {
			continue
		}
		key := root
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		roots = append(roots, root)
	}
	sort.Strings(roots)
	return roots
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

func hostAddrInDataDir(dataDir string) string {
	raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func hostPIDInDataDir(dataDir string) int {
	raw, err := os.ReadFile(filepath.Join(dataDir, "truss.pid"))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid
}

func hostVersionAt(addr string) string {
	return hostHealthAt(addr).Version
}

type hostHealth struct {
	Version string
	PID     int
	Alive   bool
}

func hostHealthAt(addr string) hostHealth {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return hostHealth{}
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return hostHealth{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return hostHealth{}
	}
	var payload struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}
	if json.NewDecoder(resp.Body).Decode(&payload) != nil {
		return hostHealth{}
	}
	return hostHealth{Version: strings.TrimSpace(payload.Version), PID: payload.PID, Alive: true}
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
		workspace = workspaceForDataDir(absData)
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
	return normalizeInstanceEntry(trussInstance{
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
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return "", false, err
	}
	path, err := instanceRegistryFile(instanceID(filepath.Clean(abs)))
	if err != nil {
		return "", false, err
	}
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return path, false, nil
		}
		return path, false, err
	}
	return path, true, nil
}
