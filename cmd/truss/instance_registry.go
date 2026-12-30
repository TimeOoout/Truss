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
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/services/dshroute"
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

func resolveInstanceRoute(start string) (*dshProjectRoute, error) {
	syncInstanceRegistryOverride()
	return dshroute.ResolveInstanceRoute(start)
}
