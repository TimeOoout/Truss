// 本文件（hook_install.go）：`truss hook install` 的 CLI 入口与薄包装。
//
// 安装文件/bundle/项目路由配置的实现在 internal/services/hookinstall；DSH 原生 hook 插件与 router JS 资产在此内嵌并传给服务。
//
// truss: v2.7.10-alpha

package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/services/hookinstall"
)

const claudeHookMatcher = hookinstall.ClaudeHookMatcher

//go:embed assets/dsh-router/index.js
var dshRouterIndexJS []byte

//go:embed assets/dsh-hooks/index.js
var dshHooksIndexJS []byte

func dshHookBridgeVersion(override string) string {
	return hookinstall.BridgeVersion(override)
}

func installClaudeHooks(projectDir, exe, dataDir string) (string, int, error) {
	return hookinstall.InstallClaudeHooks(projectDir, exe, dataDir)
}

func installDSHHooks(exe, dataDir, bridgeVersion, instanceDir string) (hookinstall.InstallResult, error) {
	return hookinstall.InstallDSHHooks(exe, dataDir, bridgeVersion, instanceDir, dshHooksIndexJS, dshRouterIndexJS)
}

func installDSHProjectConfig(dir, projectFlag, exe, dataDirFlag string) (hookinstall.ProjectInstallResult, error) {
	return hookinstall.InstallDSHProjectConfig(dir, projectFlag, exe, dataDirFlag)
}

func runHookInstall(args []string) int {
	fs := flag.NewFlagSet("truss hook install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	host := fs.String("host", "claude-code", "宿主适配（claude-code / dsh）")
	dir := fs.String("dir", "", "项目/工作区目录（--host claude-code 默认 .；--host dsh 显式给出时写显式路由配置）")
	projectFlag := fs.String("project", "", "DSH 工作区映射：Truss 项目目录（默认 -dir；无 truss.project 且只有一个子项目时自动识别）")
	exe := fs.String("exe", "", "hook 使用的 truss 可执行文件路径（默认当前进程）")
	dataDir := fs.String("data", "", "传递给 hook 的 Truss 数据目录（默认 defaultDataDir）")
	dshVersion := fs.String("dsh-version", "", "DSH 依赖版本（默认读取 DSH_INSTALL_DIR/package.json 或 0.4.0-rc.2；用于 router 的 mcp-client）")
	instanceDir := fs.String("instance-dir", "", "DSH 实例注册目录（默认 TRUSS_INSTANCE_DIR 或 ~/.truss/instances；写入 hook 命令与 router 配置）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	hostName := strings.TrimSpace(*host)
	if hostName != "claude-code" && hostName != "dsh" {
		fmt.Fprintln(os.Stderr, "truss hook install: --host 仅支持 claude-code 或 dsh")
		return 2
	}
	if *exe == "" {
		if p, err := os.Executable(); err == nil {
			*exe = p
		}
	}
	if *exe == "" {
		fmt.Fprintln(os.Stderr, "truss hook install: 无法确定当前可执行文件，请传 -exe")
		return 1
	}
	if hostName == "dsh" {
		if strings.TrimSpace(*dir) != "" {
			res, err := installDSHProjectConfig(*dir, *projectFlag, *exe, *dataDir)
			if err != nil {
				fmt.Fprintln(os.Stderr, "truss hook install:", err)
				return 1
			}
			kind := "项目"
			if res.WorkspaceMapped {
				kind = "工作区映射"
			}
			fmt.Printf("已写入 DSH %s路由配置：%s\n", kind, res.ConfigPath)
			fmt.Printf("  工作区根：%s\n  项目根：%s\n", res.BaseDir, res.ProjectDir)
			fmt.Printf("  truss exe：%s\n  dataDir：%s\n", res.TrussExe, res.DataDir)
			fmt.Printf("  MCP：enabled=%t allowWrite=%t\n", res.MCPEnabled, res.MCPAllowWrite)
			fmt.Println("显式路由配置优先于实例注册表；通常无需写。原生 hook 插件与 MCP router 仍需先运行一次不带 -dir 的 truss hook install --host dsh，并在 DSH 中安装两个 bundle。")
			return 0
		}
		if strings.TrimSpace(*projectFlag) != "" {
			fmt.Fprintln(os.Stderr, "truss hook install: -project 只能与 -dir 一起用于 DSH 工作区映射")
			return 2
		}
		if strings.TrimSpace(*dataDir) == "" {
			absExe, absErr := filepath.Abs(*exe)
			if absErr != nil {
				fmt.Fprintln(os.Stderr, "truss hook install:", absErr)
				return 1
			}
			*dataDir = filepath.Join(filepath.Dir(absExe), ".truss")
		}
		res, err := installDSHHooks(*exe, *dataDir, *dshVersion, *instanceDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss hook install:", err)
			return 1
		}
		fmt.Printf("已生成 DSH 原生 hook 插件 bundle：%s（无 npm 依赖）\n", res.BundleDir)
		fmt.Printf("已生成 DSH session MCP router bundle：%s（mcp-client 依赖 %s）\n", res.RouterBundleDir, res.BridgeVersion)
		fmt.Printf("实例注册目录：%s\n", res.RegistryDir)
		fmt.Printf("已写入 DSH 全局安装提示：%s\n", res.PromptPath)
		fmt.Println("DSH 原生 hook 插件与 MCP router 是 profile 级共享配置；安装 exe 同级 .truss 是未命中路由时的 hook 兜底 dataDir。本命令不修改 DSH profile；请按安装提示安装/更新两个 bundle 并重载/重启 DSH，用 truss instance list/register 确认各实例注册。")
		return 0
	}
	if strings.TrimSpace(*projectFlag) != "" {
		fmt.Fprintln(os.Stderr, "truss hook install: -project 仅用于 --host dsh -dir <工作区>")
		return 2
	}
	if strings.TrimSpace(*dir) == "" {
		*dir = "."
	}
	if strings.TrimSpace(*dataDir) == "" {
		*dataDir = defaultDataDir()
	}
	path, added, err := installClaudeHooks(*dir, *exe, *dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss hook install:", err)
		return 1
	}
	fmt.Printf("已安装/确认 Claude Code hooks：%s（新增 %d 个事件，已有 Truss hook 保持不变）\n", path, added)
	return 0
}
