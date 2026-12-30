// 本文件（dsh_bundle.go）：0112 拆分自 hookinstall.go。
//
// truss: v2.7.9-alpha

package hookinstall

import (
	"encoding/json"
	"fmt"
	"github.com/TimeOoout/truss/internal/services/instanceregistry"
	"os"
	"path/filepath"
	"strings"
)

func yamlPath(s string) string {
	// paths are emitted in POSIX form; double single quotes per YAML scalar rules
	return "'" + strings.ReplaceAll(filepath.ToSlash(s), "'", "''") + "'"
}

func writeDshHookBundle(bundleDir, settingsPath, version string) error {
	files := map[string][]byte{
		"index.js": []byte("export const name = 'dsh-truss-hooks-bundle'\n"),
		"cordis.patch.yml": []byte("- insert:\n" +
			"    - id: truss-dsh-hooks\n" +
			"      name: '@deepseek-ai/dsh-hooks-claude-code'\n" +
			"      config:\n" +
			"        configPath: " + yamlPath(settingsPath) + "\n" +
			"        defaultTimeoutMs: 900000\n"),
		"locale/en.json": []byte(`{"meta":{"title":"Truss Claude Code hooks bridge","description":"Runs the Truss Claude Code hook config on DeepSeek Harness tool and agent seams."}}` + "\n"),
		"locale/zh.json": []byte(`{"meta":{"title":"Truss Claude Code 钩子桥","description":"在 DeepSeek Harness 的工具与代理事件接缝上运行 Truss Claude Code hook 配置。"}}` + "\n"),
		"icon.svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="12" fill="#123b4a"/><path d="M16 22h32M16 32h32M16 42h20" stroke="#7de2d1" stroke-width="4" stroke-linecap="round"/><circle cx="45" cy="42" r="5" fill="#f4c95d"/></svg>` + "\n"),
	}
	pkg := map[string]any{
		"name":        "@local/dsh-truss-hooks-bundle",
		"version":     "1.0.0",
		"private":     true,
		"type":        "module",
		"description": "Run the Truss Claude Code hook config on DeepSeek Harness tool/agent seams.",
		"exports": map[string]any{
			".":               "./index.js",
			"./locale/*.json": "./locale/*.json",
			"./icon":          "./icon.svg",
		},
		"files": []string{"index.js", "cordis.patch.yml", "locale/*.json", "icon.svg"},
		"dsh": map[string]any{
			"bundle": map[string]any{"patch": "./cordis.patch.yml"},
		},
		"dependencies": map[string]string{
			"@deepseek-ai/dsh-hooks-claude-code": version,
			"@deepseek-ai/dsh-hook-protocol":     version,
		},
	}
	raw, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return err
	}
	files["package.json"] = append(raw, '\n')
	if err := os.MkdirAll(filepath.Join(bundleDir, "locale"), 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(bundleDir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// writeDshRouterBundle 生成按 Agent 会话挂载 Truss MCP 的本地 DSH bundle。
func writeDshRouterBundle(bundleDir, exe, version, instanceDir string, routerJS []byte) error {
	if len(routerJS) == 0 {
		return fmt.Errorf("内嵌 DSH session router 脚本为空")
	}
	files := map[string][]byte{
		"index.js": routerJS,
		"cordis.patch.yml": []byte("- insert:\n" +
			"    - id: truss-dsh-session-router\n" +
			"      name: '@local/dsh-truss-session-router'\n" +
			"      config:\n" +
			"        defaultTrussExe: " + yamlPath(exe) + "\n" +
			"        registryDir: " + yamlPath(instanceDir) + "\n" +
			"        serverName: 'truss'\n" +
			"        toolLoading: 'on-demand'\n" +
			"        allowWriteByDefault: true\n"),
		"locale/en.json": []byte(`{"meta":{"title":"Truss per-session MCP router","description":"Mounts the Truss MCP server matching each DSH Agent session cwd, using project config or the user-level Truss instance registry."}}` + "\n"),
		"locale/zh.json": []byte(`{"meta":{"title":"Truss 按会话 MCP 路由","description":"按每个 DSH Agent 会话的 cwd，用项目配置或用户级 Truss 实例注册表挂载对应的 Truss MCP 服务。"}}` + "\n"),
		"icon.svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="12" fill="#173c33"/><circle cx="18" cy="32" r="7" fill="#7de2d1"/><circle cx="46" cy="18" r="6" fill="#f4c95d"/><circle cx="46" cy="46" r="6" fill="#f4c95d"/><path d="M24 29l16-8M24 35l16 8" stroke="#eafaf4" stroke-width="3" stroke-linecap="round"/></svg>` + "\n"),
	}
	pkg := map[string]any{
		"name":        "@local/dsh-truss-session-router",
		"version":     "1.0.0",
		"private":     true,
		"type":        "module",
		"description": "Mount the Truss MCP server matching each DSH Agent session cwd.",
		"exports": map[string]any{
			".":               "./index.js",
			"./locale/*.json": "./locale/*.json",
			"./icon":          "./icon.svg",
		},
		"files": []string{"index.js", "cordis.patch.yml", "locale/*.json", "icon.svg"},
		"dsh": map[string]any{
			"bundle": map[string]any{"patch": "./cordis.patch.yml"},
		},
		"dependencies": map[string]string{
			"@deepseek-ai/dsh-mcp-client": version,
		},
	}
	raw, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return err
	}
	files["package.json"] = append(raw, '\n')
	if err := os.MkdirAll(filepath.Join(bundleDir, "locale"), 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(bundleDir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func dshHookPrompt(bundleDir, routerBundleDir, settingsPath, exe, version, registryDir string) string {
	block := `# Truss DSH hook + MCP 会话路由安装提示

这次安装生成两份 **DSH profile 级共享配置**：一份全局 hook dispatcher，和一份按 Agent 会话挂载的 Truss MCP router。它们只安装一次，之后所有项目和会话按 cwd/项目自动路由。

- hook bridge bundle：%BUNDLE%
- session MCP router bundle：%ROUTER%
- 全局 hook 配置：%SETTINGS%
- 默认 Truss exe：%EXE%
- 实例注册目录：%REGISTRY%
- 生成时匹配的 DSH 包版本：%VERSION%

路由规则：
1. 每个 Truss 宿主启动时自动在实例注册目录写注册文件（<dataDir-id>.json，含 exe/dataDir/workspace/addr/pid/version）。旧宿主可用 'truss instance register -data <dataDir> -exe <该实例 truss.exe> -addr <地址>' 补登记，用 'truss instance list' 查看；无 addr 或 /healthz 不匹配的记录不参与路由。
2. hook dispatcher 与 MCP router 先看显式配置：'<项目>/truss.project/hook.json' 或 '<工作区>/.truss/hook.json'（用 projectDir 指向子项目）；没有显式配置时，按各实例 '<dataDir>/projects/*/root.txt' 的动态项目清单匹配会话 cwd。
3. cwd 位于已注册项目内时取最深的项目根；cwd 位于实例 workspace 内且该 workspace 只有一个注册项目时（实例的 dataDir 名为 '.truss' 时，其父目录是 workspace）也会匹配。workspace 下有多个项目时需写 hook.json 的 projectDir 消歧。
4. MCP router 只为匹配到路由的 Agent 挂载 'serverName: truss' 的 MCP；没有路由的会话不会得到 Truss MCP。hook 未命中路由时保留 dispatcher 自己的兜底 dataDir。
5. 旧版全局 'truss-mcp' row（固定指向一个实例）会在每个会话上与 router 的同名 'truss' 冲突。启用 router 前必须停用/移除该旧 row；只处理 Truss 相关 row，不要改其它 profile 插件。

请先检查 truss-dsh-hooks 与 truss-dsh-session-router 是否已安装并生效；已生效的对应步骤跳过。如发现旧版 @local/dsh-truss-hooks-bundle 指向某个项目的 .claude/settings.json，或 @local/dsh-truss-claude-hooks / hooks-claude-code-truss 是旧验证残留，提醒用户先卸载旧 bundle（通过 plugin_manager 或 Plugins 面板，取得用户同意），不要修改其它 profile 插件。安装/更新步骤：
1. 核对当前 DSH 运行版本（可用 cordis_inspect 的 Runtime.getVersion）。若与本提示中的版本不同，把两个 bundle 的 package.json 中官方依赖改成精确匹配的 DSH 版本：hook bundle 改 @deepseek-ai/dsh-hooks-claude-code 与 @deepseek-ai/dsh-hook-protocol；router bundle 改 @deepseek-ai/dsh-mcp-client。不要使用 npm 的 latest 标签。MCP 按 Agent 隔离挂载需要 DSH >= 0.4.0-rc.1。
2. 只从官方 @deepseek-ai 包安装依赖到两个 bundle 目录：分别在目录运行 'pnpm install --config.node-linker=hoisted'（或等效 npm install）。如需下载或执行安装脚本，先说明并请求 DSH 的权限/审批。
3. 调用 plugin_manager 的 install_bundle 安装/更新两个 bundle，target 使用上面的绝对路径。hook bundle 若已安装需要更新；router bundle 是新增。没有 plugin_manager 工具时，提示用户打开 DSH 的 Plugins → Add plugin 并选择目录。
4. 停用/移除旧的全局 'truss-mcp' row（serverName 为 truss、固定 dataDir/addr 的那条），避免与 router 的同名工具冲突；若用户依赖旧的固定实例工具，先说明 router 将接管为按会话路由。
5. 用 'truss instance list' 确认两个 Truss 实例已注册；缺失时执行 'truss instance register -data <dataDir> -exe <truss.exe>'。随后验证两个会话：MCP 的 status/plugin_list 分别指向各自实例，hook 按各自项目 round 校验，互不冲突。hook 仍按 payload 的 session_id 校验 active write round owner，没有 owner round 的编辑应被拒绝。hook 路由在下一次 hook 事件即生效；MCP 路由在 Agent 创建时决定，现有 Agent 在 router 激活时会补挂，改项目注册或配置后请新开会话或重载 router。
6. hook 配置和 bridge 在 DSH 启动时读取；'--route-by-project' 命令与 router bundle 的完整生效可能需要重载/重启 DSH 或新开会话。旧版仅带 '--route-by-session' 的全局命令不再做隐式项目路由，必须使用 '--route-by-project'（重载/重启 DSH 后生效）；'--route-by-session' 只保留 session_id 的 active round owner 校验。
7. 通常不需要写项目级配置；只有 workspace 下有多个项目、项目未注册、或想显式指定 exe/dataDir 时，才运行 'truss hook install --host dsh -dir <项目或工作区> [-project <子项目>] [-exe ...] [-data ...]' 写 hook.json 覆盖。
8. 安装失败时保留本提示并说明原因；不要修改 DSH profile 中的其它插件。验证完成后可在告知用户后删除本提示文件。

需要自行编写/修改 DSH 插件或 bundle（包结构、cordis.patch.yml、Cordis 模块契约、Agent scope、依赖与排查）时，先运行 'truss docs dsh-plugin' 查看内嵌指南；路由与实例注册表细节见 'truss docs agent-hooks'。
`
	block = strings.ReplaceAll(block, "%BUNDLE%", bundleDir)
	block = strings.ReplaceAll(block, "%ROUTER%", routerBundleDir)
	block = strings.ReplaceAll(block, "%SETTINGS%", settingsPath)
	block = strings.ReplaceAll(block, "%EXE%", exe)
	block = strings.ReplaceAll(block, "%REGISTRY%", registryDir)
	return strings.ReplaceAll(block, "%VERSION%", version)
}

func InstallDSHHooks(exe, dataDir, bridgeVersion, instanceDir string, routerJS []byte) (InstallResult, error) {
	var out InstallResult
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return out, err
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return out, err
	}
	version := BridgeVersion(bridgeVersion)
	registryDir, err := instanceregistry.ResolveRegistryDir(instanceDir)
	if err != nil {
		return out, err
	}
	hookDir := filepath.Join(absData, "dsh-hooks")
	settingsPath := filepath.Join(hookDir, "truss-claude-settings.json")
	added, err := installHookSettings(settingsPath, dshRouteHookCommand(absExe, absData, registryDir))
	if err != nil {
		return out, err
	}
	bundleDir := filepath.Join(hookDir, "truss-claude-hooks-bundle")
	if err := writeDshHookBundle(bundleDir, settingsPath, version); err != nil {
		return out, err
	}
	routerBundleDir := filepath.Join(hookDir, "truss-session-router-bundle")
	if err := writeDshRouterBundle(routerBundleDir, absExe, version, registryDir, routerJS); err != nil {
		return out, err
	}
	promptPath := filepath.Join(hookDir, "truss-dsh-setup.md")
	if err := os.WriteFile(promptPath, []byte(dshHookPrompt(bundleDir, routerBundleDir, settingsPath, absExe, version, registryDir)), 0o644); err != nil {
		return out, err
	}
	return InstallResult{
		SettingsPath: settingsPath, BundleDir: bundleDir, RouterBundleDir: routerBundleDir, PromptPath: promptPath,
		BridgeVersion: version, RegistryDir: registryDir, HooksAdded: added,
	}, nil
}
