// 本文件（dsh_bundle.go）：0112 拆分自 hookinstall.go。
//
// truss: v2.7.10-alpha

package hookinstall

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/services/instanceregistry"
)

func yamlPath(s string) string {
	// paths are emitted in POSIX form; double single quotes per YAML scalar rules
	return "'" + strings.ReplaceAll(filepath.ToSlash(s), "'", "''") + "'"
}

// writeDshHookBundle 生成 Truss 原生 DSH hook 插件 bundle。
//
// 插件源码（hookJS）内嵌在 truss.exe 中，直接监听 DSH 扩展点并读取
// agent.session.header.parentSession/origin，不再依赖官方 Claude Code 桥与
// truss-claude-settings.json。bundle 没有 npm 依赖，安装时不需要 pnpm install。
func writeDshHookBundle(bundleDir, exe, dataDir, registryDir string, hookJS []byte) error {
	if len(hookJS) == 0 {
		return fmt.Errorf("内嵌 DSH 原生 hook 插件脚本为空")
	}
	files := map[string][]byte{
		"index.js": hookJS,
		"cordis.patch.yml": []byte("- insert:\n" +
			"    - id: truss-dsh-hooks\n" +
			"      name: '@local/dsh-truss-hooks-bundle'\n" +
			"      config:\n" +
			"        trussExe: " + yamlPath(exe) + "\n" +
			"        dataDir: " + yamlPath(dataDir) + "\n" +
			"        instanceDir: " + yamlPath(registryDir) + "\n" +
			"        defaultTimeoutMs: 900000\n"),
		"locale/en.json": []byte(`{"meta":{"title":"Truss native DSH hooks","description":"Runs Truss round/update hooks natively on DeepSeek Harness agent and tool seams, including subagent write-round inheritance."}}` + "\n"),
		"locale/zh.json": []byte(`{"meta":{"title":"Truss 原生 DSH 钩子","description":"在 DeepSeek Harness 的代理与工具接缝上原生运行 Truss 检查点钩子，并支持子会话继承父会话的 write round。"}}` + "\n"),
		"icon.svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="12" fill="#123b4a"/><path d="M16 22h32M16 32h32M16 42h20" stroke="#7de2d1" stroke-width="4" stroke-linecap="round"/><circle cx="45" cy="42" r="5" fill="#f4c95d"/></svg>` + "\n"),
	}
	pkg := map[string]any{
		"name":        "@local/dsh-truss-hooks-bundle",
		"version":     "1.0.0",
		"private":     true,
		"type":        "module",
		"description": "Run Truss round/update hooks natively on DeepSeek Harness agent and tool seams.",
		"exports": map[string]any{
			".":               "./index.js",
			"./locale/*.json": "./locale/*.json",
			"./icon":          "./icon.svg",
		},
		"files": []string{"index.js", "cordis.patch.yml", "locale/*.json", "icon.svg"},
		"dsh": map[string]any{
			"bundle": map[string]any{"patch": "./cordis.patch.yml"},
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

func dshHookPrompt(bundleDir, routerBundleDir, exe, version, registryDir string) string {
	block := `# Truss DSH 原生 hook 插件 + MCP 会话路由安装提示

这次安装生成两份 **DSH profile 级共享配置**：
- hook 插件 bundle：%BUNDLE%（Truss 原生 DSH hook 插件，无 npm 依赖）
- session MCP router bundle：%ROUTER%（依赖 @deepseek-ai/dsh-mcp-client）
- 默认 Truss exe：%EXE%
- 实例注册目录：%REGISTRY%
- 生成时匹配的 DSH 包版本：%VERSION%

## 如何构建 / 刷新插件（给 agent）

hook 插件不是外部 npm 包：源码在 Truss 仓库 'cmd/truss/assets/dsh-hooks/index.js'，由 'truss hook install --host dsh' 嵌入并写入上面的 bundle 目录（index.js + cordis.patch.yml + package.json）。它直接监听 DSH 的 'agent/created'、'tools/pre-execute'、'tools/post-execute'、'agent/turn-stopping'、'subagent/start' 事件，再把 Truss 原生事件转发给 'truss hook --host generic'；因此能读取 agent.session.header.parentSession/origin 做子会话 write round 继承。
- 只需要安装/更新：本命令已经重新生成 bundle 文件；按下面第 3 步重装 bundle 并重载 DSH 即可。hook bundle 不需要 pnpm install。
- 需要改插件源码并重新构建：在 Truss 仓库根执行
    . .\env.ps1
    go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=<truss version>" -o bin\truss.exe ./cmd/truss
  （或运行 'scripts/release.ps1 -Tag <tag>' 做完整校验/打包）；随后重新运行 'truss hook install --host dsh' 生成新 bundle，再按第 3、4 步重装并重载 DSH。插件事件/决策协议与路由规则见 'truss docs dsh-plugin' 和 'docs/agent-hooks.md'。
- router bundle 仍依赖 '@deepseek-ai/dsh-mcp-client'；修改其版本后需要在该 bundle 目录执行 pnpm install。

路由规则：
1. 每个 Truss 宿主启动时自动在实例注册目录写注册文件（<dataDir-id>.json，含 exe/dataDir/workspace/addr/pid/version）。旧宿主可用 'truss instance register -data <dataDir> -exe <该实例 truss.exe> -addr <地址>' 补登记，用 'truss instance list' 查看；无 addr 或 /healthz 不匹配的记录不参与路由。
2. hook 插件调用 'truss hook --host generic --route-by-project --data <兜底 dataDir> --instance-dir <注册目录>'；dispatcher 与 MCP router 先看显式配置：'<项目>/truss.project/hook.json' 或 '<工作区>/.truss/hook.json'（用 projectDir 指向子项目）；没有显式配置时，按各实例 '<dataDir>/projects/*/root.txt' 的动态项目清单匹配会话 cwd。
3. cwd 位于已注册项目内时取最深的项目根；cwd 位于实例 workspace 内且该 workspace 只有一个注册项目时（实例的 dataDir 名为 '.truss' 时，其父目录是 workspace）也会匹配。workspace 下有多个项目时需写 hook.json 的 projectDir 消歧。
4. MCP router 只为匹配到路由的 Agent 挂载 'serverName: truss' 的 MCP；没有路由的会话不会得到 Truss MCP。hook 未命中路由时保留 dispatcher 自己的兜底 dataDir。
5. 旧版全局 'truss-mcp' row（固定指向一个实例）会在每个会话上与 router 的同名 'truss' 冲突。启用 router 前必须停用/移除该旧 row；只处理 Truss 相关 row，不要改其它 profile 插件。

请先检查 truss-dsh-hooks 与 truss-dsh-session-router 是否已安装并生效；已生效的对应步骤跳过。旧的 hook bridge bundle（曾加载 @deepseek-ai/dsh-hooks-claude-code 并读取 truss-claude-settings.json）已不再使用：本安装会删除旧的 truss-claude-settings.json；升级时生成同包名的新 bundle（包名仍为 @local/dsh-truss-hooks-bundle），但行的模块名从 @deepseek-ai/dsh-hooks-claude-code 变成 @local/dsh-truss-hooks-bundle，需要按第 3 步重装该 bundle 才能把行切到原生插件，并提醒用户重载/重启 DSH。如发现旧的 @local/dsh-truss-claude-hooks 或 hooks-claude-code-truss，请先卸载旧 bundle（通过 plugin_manager 或 Plugins 面板，取得用户同意），不要修改其它 profile 插件。安装/更新步骤：
1. 核对当前 DSH 运行版本（可用 cordis_inspect 的 Runtime.getVersion）。若与本提示中的版本不同：router bundle 的 package.json 中 @deepseek-ai/dsh-mcp-client 改成精确匹配的 DSH 版本，不要使用 npm 的 latest；hook bundle 无官方依赖，无需改版本（提示里的版本仅用于记录/核对）。
2. router bundle 安装依赖：在其目录运行 'pnpm install --config.node-linker=hoisted'（或等效 npm install）。hook bundle 没有 npm 依赖，无需执行 pnpm install。
3. 调用 plugin_manager 的 install_bundle 安装/更新两个 bundle，target 使用上面的绝对路径。若 hook bundle 已存在且 install_bundle 返回 already-installed，先用 set_plugin（target 为 include:truss-dsh-hooks，enabled=true）尝试重载；若 set_plugin 返回 unaddressable（旧桥行模块名与当前 bundle 不一致时常见），则调用 remove_bundle（target 为 @local/dsh-truss-hooks-bundle）后再 install_bundle 上面的 hook bundle 目录；只移除/重装 hook bundle，不要动 router。随后用 list_plugins 确认 include:truss-dsh-hooks 的 moduleName 为 @local/dsh-truss-hooks-bundle、enabled=true 且 fiberPhase=active（或按第 6 步请用户重启 DSH）。没有 plugin_manager 工具时，提示用户打开 DSH 的 Plugins → Add plugin 并选择目录。
4. 停用/移除旧的全局 'truss-mcp' row（serverName 为 truss、固定 dataDir/addr 的那条），避免与 router 的同名工具冲突；若用户依赖旧的固定实例工具，先说明 router 将接管为按会话路由。
5. 用 'truss instance list' 确认两个 Truss 实例已注册；缺失时执行 'truss instance register -data <dataDir> -exe <truss.exe>'。随后验证两个会话：MCP 的 status/plugin_list 分别指向各自实例，hook 按各自项目 round 校验，互不冲突。hook 按 payload 的 session_id 校验 active write round owner；子会话（DSH origin=subagent）继承父会话的 write round 编辑权限，但不能 finish/renew 该 round；session_id/来源由原生插件直接提供。hook 路由在下一次 hook 事件即生效；MCP 路由在 Agent 创建时决定，现有 Agent 在 router 激活时会补挂，改项目注册或配置后请新开会话或重载 router。
6. hook 插件与 router bundle 均在 DSH 启动/重载时加载；安装、更新或替换 bundle 后必须重载/重启 DSH。若 plugin_manager 返回 application=restart-required 或行仍 inactive，请让用户重载/重启 DSH；原生插件的 SessionStart 注入只在会话创建/恢复时触发，已有会话重载后先参与 pre-tool/post-tool/stop 校验，不会补发 SessionStart。'truss hook install --host dsh' 只生成 bundle 文件，不修改 profile；不要手工编辑 bundle 目录内的生成文件（重新运行命令即可覆盖）。
7. 通常不需要写项目级配置；只有 workspace 下有多个项目、项目未注册、或想显式指定 exe/dataDir 时，才运行 'truss hook install --host dsh -dir <项目或工作区> [-project <子项目>] [-exe ...] [-data ...]' 写 hook.json 覆盖。
8. 安装失败时保留本提示并说明原因；不要修改 DSH profile 中的其它插件。验证完成后可在告知用户后删除本提示文件。

需要自行编写/修改 DSH 插件或 bundle（包结构、cordis.patch.yml、Cordis 模块契约、Agent scope、依赖与排查）时，先运行 'truss docs dsh-plugin' 查看内嵌指南；路由与实例注册表细节见 'truss docs agent-hooks'。
`
	block = strings.ReplaceAll(block, "%BUNDLE%", bundleDir)
	block = strings.ReplaceAll(block, "%ROUTER%", routerBundleDir)
	block = strings.ReplaceAll(block, "%EXE%", exe)
	block = strings.ReplaceAll(block, "%VERSION%", version)
	return strings.ReplaceAll(block, "%REGISTRY%", registryDir)
}

// InstallDSHHooks 生成 DSH profile 级原生 hook 插件 bundle 与 MCP 会话 router bundle。
// hookJS/routerJS 由调用方从内嵌资源传入；hook 插件无 npm 依赖，router 依赖按
// bridgeVersion 精确锁定 @deepseek-ai/dsh-mcp-client。
func InstallDSHHooks(exe, dataDir, bridgeVersion, instanceDir string, hookJS, routerJS []byte) (InstallResult, error) {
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
	bundleDir := filepath.Join(hookDir, "truss-claude-hooks-bundle")
	if err := writeDshHookBundle(bundleDir, absExe, absData, registryDir, hookJS); err != nil {
		return out, err
	}
	// 旧 Claude Code hook bridge 的全局 settings 已不再使用；清理旧生成物，
	// 避免误以为它仍在生效（旧 profile bundle 会在重载后被原生插件替换）。
	_ = os.Remove(filepath.Join(hookDir, "truss-claude-settings.json"))
	routerBundleDir := filepath.Join(hookDir, "truss-session-router-bundle")
	if err := writeDshRouterBundle(routerBundleDir, absExe, version, registryDir, routerJS); err != nil {
		return out, err
	}
	promptPath := filepath.Join(hookDir, "truss-dsh-setup.md")
	if err := os.WriteFile(promptPath, []byte(dshHookPrompt(bundleDir, routerBundleDir, absExe, version, registryDir)), 0o644); err != nil {
		return out, err
	}
	out = InstallResult{
		BundleDir: bundleDir, RouterBundleDir: routerBundleDir, PromptPath: promptPath,
		BridgeVersion: version, RegistryDir: registryDir,
	}
	return out, nil
}
