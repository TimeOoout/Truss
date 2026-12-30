// 本文件（instanceregistry.go）：Truss 实例固定目录注册表与按项目发现（0112 slice 2）。
//
// 每个宿主就绪后把 {exe, dataDir, workspace, addr, pid, version} 写到
// <用户目录>/.truss/instances/<dataDir-id>.json（DirEnv / DirOverride 可覆盖）。
//
// truss: v2.7.9-alpha

package instanceregistry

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
	Schema = "truss.instance/v1"
	DirEnv = "TRUSS_INSTANCE_DIR"
)

// DirOverride 由 `truss hook --instance-dir` 设置；单进程 CLI 内有效。
var DirOverride string

type Instance struct {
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

// registryDir 返回固定注册目录；TRUSS_INSTANCE_DIR 主要用于测试或自定义安装。
func registryDir() (string, error) {
	if dir := strings.TrimSpace(DirOverride); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	if dir := strings.TrimSpace(os.Getenv(DirEnv)); dir != "" {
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

// RegistryDir returns the resolved registry directory (DirOverride > DirEnv > ~/.truss/instances).
func RegistryDir() (string, error) {
	return registryDir()
}

// ResolveRegistryDir 解析显式 override / TRUSS_INSTANCE_DIR / 用户目录默认值。
func ResolveRegistryDir(override string) (string, error) {
	if dir := strings.TrimSpace(override); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	return registryDir()
}

func InstanceID(dataDir string) string {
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

func RegistryFile(entryID string) (string, error) {
	dir, err := registryDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, entryID+".json"), nil
}

func NormalizeEntry(entry Instance) (Instance, error) {
	entry.Schema = Schema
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
	entry.ID = InstanceID(entry.DataDir)
	if strings.TrimSpace(entry.UpdatedAt) == "" {
		entry.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return entry, nil
}

func WriteRegistration(entry Instance) (Instance, error) {
	entry, err := NormalizeEntry(entry)
	if err != nil {
		return entry, err
	}
	raw, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return entry, err
	}
	raw = append(raw, '\n')
	path, err := RegistryFile(entry.ID)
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

func WorkspaceForDataDir(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	if filepath.Base(filepath.Clean(abs)) != ".truss" {
		return ""
	}
	return filepath.Dir(filepath.Clean(abs))
}
func ReadRegistry() ([]Instance, []error) {
	dir, err := registryDir()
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
	var out []Instance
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
		var entry Instance
		if err := json.Unmarshal(raw, &entry); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if strings.TrimSpace(entry.Schema) != Schema {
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

// InstanceProjects 动态读取实例已注册项目；忽略 _old 等隐藏目录与已失效的 root。
func InstanceProjects(entry Instance) []string {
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

func HostAddrInDataDir(dataDir string) string {
	raw, err := os.ReadFile(filepath.Join(dataDir, "truss.addr"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func HostPIDInDataDir(dataDir string) int {
	raw, err := os.ReadFile(filepath.Join(dataDir, "truss.pid"))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid
}

func HostVersionAt(addr string) string {
	return HostHealthAt(addr).Version
}

type HostHealth struct {
	Version string
	PID     int
	Alive   bool
}

// EntryStale 判断健康检查结果是否与注册记录冲突：无应答、pid 不一致或
// version 不一致都视为 stale。仅当注册记录与该地址的实时宿主矛盾时返回 true；
// 无 addr 的旧记录不做网络核对（由调用方决定兼容策略）。
func EntryStale(entry Instance, health HostHealth) bool {
	if !health.Alive {
		return true
	}
	if health.PID > 0 && entry.PID > 0 && health.PID != entry.PID {
		return true
	}
	if health.Version != "" && entry.Version != "" && health.Version != entry.Version {
		return true
	}
	return false
}

func HostHealthAt(addr string) HostHealth {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return HostHealth{}
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return HostHealth{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return HostHealth{}
	}
	var payload struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}
	if json.NewDecoder(resp.Body).Decode(&payload) != nil {
		return HostHealth{}
	}
	return HostHealth{Version: strings.TrimSpace(payload.Version), PID: payload.PID, Alive: true}
}

func RemoveInstanceRegistration(dataDir string) (string, bool, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return "", false, err
	}
	path, err := RegistryFile(InstanceID(filepath.Clean(abs)))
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
