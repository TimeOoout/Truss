// 本文件（hook_install.go）：`truss hook install`——Claude Code 写项目设置；
// DSH 安装一次性 profile 级全局 hook dispatcher + 按会话 MCP router bundle；
// 显式 `-dir` 则写项目/工作区路由覆盖。提示写到全局安装文件。
//
// 合并时保留已有键与用户自己的 hook；重复安装幂等。
//
// truss: v2.7.7-alpha

package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

// claudeHookMatcher includes both Claude Code tool names and DSH's lowercase edit tool names.
const claudeHookMatcher = "Write|Edit|MultiEdit|NotebookEdit|write|edit|apply_patch"

const (
	dshHookBridgeFallbackVersion = "0.4.0-rc.1"
)

type dshHookInstallResult struct {
	SettingsPath    string
	BundleDir       string
	RouterBundleDir string
	PromptPath      string
	BridgeVersion   string
	RegistryDir     string
	HooksAdded      int
}

//go:embed assets/dsh-router/index.js
var dshRouterIndexJS []byte

func quoteHookArg(s string) string {
	// 路径没有空白时不加引号：PowerShell 会把 `"exe" hook ...` 解析成意外 token，
	// 而 DSH 的 Claude Code hook bridge 在 Windows 上用 PowerShell 执行命令。
	s = filepath.ToSlash(s)
	if strings.ContainsAny(s, " \t\"'") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

func hookCommand(exe, dataDir string) string {
	return fmt.Sprintf("%s hook --host claude-code --data %s", quoteHookArg(exe), quoteHookArg(dataDir))
}

func dshRouteHookCommand(exe, dataDir, instanceDir string) string {
	return fmt.Sprintf("%s hook --host claude-code --route-by-project --data %s --instance-dir %s", quoteHookArg(exe), quoteHookArg(dataDir), quoteHookArg(instanceDir))
}

func installClaudeHooks(projectDir, exe, dataDir string) (string, int, error) {
	settingsPath := filepath.Join(projectDir, ".claude", "settings.json")
	added, err := installHookSettings(settingsPath, hookCommand(exe, dataDir))
	if err != nil {
		return settingsPath, 0, err
	}
	return settingsPath, added, nil
}

// installHookSettings merges the five Truss hook events into an existing settings file.
// It returns the number of newly added events; existing Truss commands are updated in place.
//
// UserPromptSubmit is intentionally not installed for either host: DSH's bridge maps it
// to agent/pre-step (once per LLM step), so the same context was injected many times per
// user turn. The static guidance is already provided by SessionStart and AGENTS.md.
// Legacy Truss UserPromptSubmit entries are pruned on install while user-defined hooks
// on that event are preserved.
func installHookSettings(settingsPath, cmd string) (int, error) {
	root := map[string]any{}
	if raw, err := os.ReadFile(settingsPath); err == nil {
		if strings.TrimSpace(string(raw)) != "" {
			if err := json.Unmarshal(raw, &root); err != nil {
				return 0, fmt.Errorf("已有 hook settings 文件 %s 不是合法 JSON: %w", settingsPath, err)
			}
		}
	} else if !os.IsNotExist(err) {
		return 0, err
	}
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		root["hooks"] = hooks
	}
	hooks = pruneTrussHookEvent(hooks, "UserPromptSubmit")
	type spec struct {
		event   string
		matcher string
	}
	specs := []spec{
		{"SessionStart", ""},
		{"PreToolUse", claudeHookMatcher},
		{"PostToolUse", claudeHookMatcher},
		{"Stop", ""},
		{"SubagentStop", ""},
	}
	added := 0
	for _, s := range specs {
		eventHooks, _ := hooks[s.event].([]any)
		found := false
		for _, groupRaw := range eventHooks {
			group, _ := groupRaw.(map[string]any)
			inner, _ := group["hooks"].([]any)
			for _, hookRaw := range inner {
				h, _ := hookRaw.(map[string]any)
				c, _ := h["command"].(string)
				if strings.Contains(c, "hook --host claude-code") {
					found = true
					h["command"] = cmd
					if s.matcher != "" {
						group["matcher"] = s.matcher
					} else {
						delete(group, "matcher")
					}
				}
			}
		}
		if found {
			continue
		}
		group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": cmd}}}
		if s.matcher != "" {
			group["matcher"] = s.matcher
		}
		eventHooks = append(eventHooks, group)
		hooks[s.event] = eventHooks
		added++
	}
	raw, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(settingsPath), "settings-*.tmp")
	if err != nil {
		return 0, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(name, settingsPath); err != nil {
		return 0, err
	}
	return added, nil
}

// pruneTrussHookEvent removes Truss hook commands from one event while preserving
// user-defined groups and commands. The event key is dropped when no hooks remain.
func pruneTrussHookEvent(hooks map[string]any, event string) map[string]any {
	eventHooks, ok := hooks[event].([]any)
	if !ok {
		return hooks
	}
	keptGroups := make([]any, 0, len(eventHooks))
	for _, groupRaw := range eventHooks {
		group, _ := groupRaw.(map[string]any)
		inner, _ := group["hooks"].([]any)
		keptHooks := make([]any, 0, len(inner))
		removed := false
		for _, hookRaw := range inner {
			h, _ := hookRaw.(map[string]any)
			c, _ := h["command"].(string)
			if strings.Contains(c, "hook --host claude-code") {
				removed = true
				continue
			}
			keptHooks = append(keptHooks, hookRaw)
		}
		if !removed {
			keptGroups = append(keptGroups, groupRaw)
			continue
		}
		if len(keptHooks) == 0 {
			continue
		}
		group["hooks"] = keptHooks
		keptGroups = append(keptGroups, group)
	}
	if len(keptGroups) == 0 {
		delete(hooks, event)
	} else {
		hooks[event] = keptGroups
	}
	return hooks
}

// dshHookBridgeVersion returns the exact DSH bridge package version. Using the
// runtime's own version matters: npm's "latest" dist-tag is not the 0.3 line.
func dshHookBridgeVersion(override string) string {
	if v := strings.TrimSpace(override); v != "" {
		return v
	}
	if dir := strings.TrimSpace(os.Getenv("DSH_INSTALL_DIR")); dir != "" {
		if raw, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var p struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &p) == nil && strings.TrimSpace(p.Version) != "" {
				return strings.TrimSpace(p.Version)
			}
		}
	}
	return dshHookBridgeFallbackVersion
}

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
func writeDshRouterBundle(bundleDir, exe, version, instanceDir string) error {
	if len(dshRouterIndexJS) == 0 {
		return fmt.Errorf("内嵌 DSH session router 脚本为空")
	}
	files := map[string][]byte{
		"index.js": dshRouterIndexJS,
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
1. 每个 Truss 宿主启动时自动在实例注册目录写注册文件（<dataDir-id>.json，含 exe/dataDir/workspace）。旧宿主可用 'truss instance register -data <dataDir> -exe <该实例 truss.exe>' 补登记，用 'truss instance list' 查看。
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
6. hook 配置和 bridge 在 DSH 启动时读取；'--route-by-project' 命令与 router bundle 的完整生效可能需要重载/重启 DSH 或新开会话。新 exe 对旧的 '--route-by-session' 命令也会做隐式项目路由，便于已打开会话在重启前先用起来。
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

func installDSHHooks(exe, dataDir, bridgeVersion, instanceDir string) (dshHookInstallResult, error) {
	var out dshHookInstallResult
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return out, err
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return out, err
	}
	version := dshHookBridgeVersion(bridgeVersion)
	registryDir, err := resolveInstanceRegistryDir(instanceDir)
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
	if err := writeDshRouterBundle(routerBundleDir, absExe, version, registryDir); err != nil {
		return out, err
	}
	promptPath := filepath.Join(hookDir, "truss-dsh-setup.md")
	if err := os.WriteFile(promptPath, []byte(dshHookPrompt(bundleDir, routerBundleDir, settingsPath, absExe, version, registryDir)), 0o644); err != nil {
		return out, err
	}
	return dshHookInstallResult{
		SettingsPath: settingsPath, BundleDir: bundleDir, RouterBundleDir: routerBundleDir, PromptPath: promptPath,
		BridgeVersion: version, RegistryDir: registryDir, HooksAdded: added,
	}, nil
}

type dshProjectInstallResult struct {
	ConfigPath      string
	BaseDir         string
	ProjectDir      string
	TrussExe        string
	DataDir         string
	MCPEnabled      bool
	MCPAllowWrite   bool
	WorkspaceMapped bool
}

func dirHasTrussProject(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, project.DirName))
	return err == nil && info.IsDir()
}

func sameCleanPath(a, b string) bool {
	return pathWithin(a, b) && pathWithin(b, a)
}

// resolveDSHProjectInstallScope 决定写哪个显式配置：
//   - 普通项目：<project>/truss.project/hook.json，且不写 projectDir；
//   - 工作区映射：<workspace>/.truss/hook.json，写 projectDir 指向子项目。
func resolveDSHProjectInstallScope(dir, projectFlag string) (baseDir, projectDir, configPath string, workspaceMapped bool, err error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	dirAbs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", "", false, err
	}
	dirAbs = filepath.Clean(dirAbs)
	info, err := os.Stat(dirAbs)
	if err != nil {
		return "", "", "", false, fmt.Errorf("目录不可用 %s: %w", dirAbs, err)
	}
	if !info.IsDir() {
		return "", "", "", false, fmt.Errorf("-dir 不是目录: %s", dirAbs)
	}
	rootOfDir, rootErr := project.FindProjectRoot(dirAbs)
	rootOfDirAbs := ""
	if rootErr == nil {
		rootOfDirAbs, _ = filepath.Abs(filepath.Dir(filepath.Clean(rootOfDir)))
		rootOfDirAbs = filepath.Clean(rootOfDirAbs)
	}
	if strings.TrimSpace(projectFlag) != "" {
		rawProject := strings.TrimSpace(projectFlag)
		if !filepath.IsAbs(rawProject) {
			rawProject = filepath.Join(dirAbs, rawProject)
		}
		projectAbs, err := filepath.Abs(rawProject)
		if err != nil {
			return "", "", "", false, err
		}
		projectAbs = filepath.Clean(projectAbs)
		projectRoot, findErr := project.FindProjectRoot(projectAbs)
		if findErr != nil {
			return "", "", "", false, fmt.Errorf("-project %s 不是 Truss 项目（找不到 truss.project）", projectAbs)
		}
		projectRootAbs, err := filepath.Abs(filepath.Dir(filepath.Clean(projectRoot)))
		if err != nil {
			return "", "", "", false, err
		}
		projectRootAbs = filepath.Clean(projectRootAbs)
		if rootOfDirAbs != "" && !sameCleanPath(rootOfDirAbs, projectRootAbs) {
			return "", "", "", false, fmt.Errorf("-dir %s 位于 Truss 项目 %s 内，不能把该目录当作映射到另一个项目 %s 的工作区；请把 -dir 指向外层非项目目录", dirAbs, rootOfDirAbs, projectRootAbs)
		}
		if sameCleanPath(dirAbs, projectRootAbs) || sameCleanPath(rootOfDirAbs, projectRootAbs) {
			base := projectRootAbs
			if rootOfDirAbs != "" {
				base = rootOfDirAbs
			}
			return base, projectRootAbs, filepath.Join(base, project.DirName, dshHookProjectFile), false, nil
		}
		return dirAbs, projectRootAbs, filepath.Join(dirAbs, ".truss", dshHookProjectFile), true, nil
	}
	if rootOfDirAbs != "" {
		return rootOfDirAbs, rootOfDirAbs, filepath.Join(rootOfDirAbs, project.DirName, dshHookProjectFile), false, nil
	}
	ents, err := os.ReadDir(dirAbs)
	if err != nil {
		return "", "", "", false, err
	}
	var children []string
	for _, ent := range ents {
		if !ent.IsDir() {
			continue
		}
		child := filepath.Join(dirAbs, ent.Name())
		if dirHasTrussProject(child) {
			children = append(children, child)
		}
	}
	switch len(children) {
	case 0:
		return "", "", "", false, fmt.Errorf("从 %s 向上找不到 truss.project，其直接子目录中也没有 Truss 项目；请用 -dir 指向项目或工作区根，或用 -project 指定子项目", dirAbs)
	case 1:
		return dirAbs, children[0], filepath.Join(dirAbs, ".truss", dshHookProjectFile), true, nil
	default:
		return "", "", "", false, fmt.Errorf("工作区 %s 下有多个 Truss 项目：%s；请用 -project 指定要路由的项目", dirAbs, strings.Join(children, ", "))
	}
}

func writeFileAtomic(path string, data []byte, pattern string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func installDSHProjectConfig(dir, projectFlag, exe, dataDirFlag string) (dshProjectInstallResult, error) {
	var out dshProjectInstallResult
	baseDir, projectDir, configPath, workspaceMapped, err := resolveDSHProjectInstallScope(dir, projectFlag)
	if err != nil {
		return out, err
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return out, err
	}
	absExe = filepath.Clean(absExe)
	dataDir := ""
	if strings.TrimSpace(dataDirFlag) != "" {
		dataDir, err = filepath.Abs(dataDirFlag)
		if err != nil {
			return out, err
		}
		dataDir = filepath.Clean(dataDir)
	} else {
		dataDir = filepath.Join(baseDir, ".truss")
	}
	existingMCP, err := readExistingDSHProjectMCP(configPath)
	if err != nil {
		return out, err
	}
	cfg := dshProjectConfig{
		Schema:   dshHookProjectSchema,
		TrussExe: routeConfigValue(baseDir, absExe),
		DataDir:  routeConfigValue(baseDir, dataDir),
		MCP:      existingMCP,
	}
	if workspaceMapped {
		cfg.ProjectDir = routeConfigValue(baseDir, projectDir)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return out, err
	}
	raw = append(raw, '\n')
	if err := writeFileAtomic(configPath, raw, "hook-*.tmp"); err != nil {
		return out, err
	}
	defaultProjectDir := baseDir
	if workspaceMapped {
		defaultProjectDir = ""
	}
	route, err := readDSHProjectRoute(configPath, baseDir, defaultProjectDir)
	if err != nil {
		return out, err
	}
	out = dshProjectInstallResult{
		ConfigPath:      configPath,
		BaseDir:         baseDir,
		ProjectDir:      route.ProjectDir,
		TrussExe:        route.TrussExe,
		DataDir:         route.DataDir,
		MCPEnabled:      route.MCPEnabled,
		MCPAllowWrite:   route.MCPAllowWrite,
		WorkspaceMapped: workspaceMapped,
	}
	return out, nil
}

func runHookInstall(args []string) int {
	fs := flag.NewFlagSet("truss hook install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	host := fs.String("host", "claude-code", "宿主适配（claude-code / dsh）")
	dir := fs.String("dir", "", "项目/工作区目录（--host claude-code 默认 .；--host dsh 显式给出时写显式路由配置）")
	projectFlag := fs.String("project", "", "DSH 工作区映射：Truss 项目目录（默认 -dir；无 truss.project 且只有一个子项目时自动识别）")
	exe := fs.String("exe", "", "hook 使用的 truss 可执行文件路径（默认当前进程）")
	dataDir := fs.String("data", "", "传递给 hook 的 Truss 数据目录（默认 defaultDataDir）")
	dshVersion := fs.String("dsh-version", "", "DSH 依赖版本（默认读取 DSH_INSTALL_DIR/package.json 或 0.4.0-rc.1）")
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
			fmt.Println("显式路由配置优先于实例注册表；通常无需写。全局 hook dispatcher 与 MCP router 仍需先运行一次不带 -dir 的 truss hook install --host dsh，并在 DSH 中安装两个 bundle。")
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
		fmt.Printf("已生成 DSH 全局 hooks 配置：%s（新增 %d 个事件）\n", res.SettingsPath, res.HooksAdded)
		fmt.Printf("已生成 DSH bridge bundle：%s（bridge 依赖 %s）\n", res.BundleDir, res.BridgeVersion)
		fmt.Printf("已生成 DSH session MCP router bundle：%s（mcp-client 依赖 %s）\n", res.RouterBundleDir, res.BridgeVersion)
		fmt.Printf("实例注册目录：%s\n", res.RegistryDir)
		fmt.Printf("已写入 DSH 全局安装提示：%s\n", res.PromptPath)
		fmt.Println("DSH hook 与 MCP router 是 profile 级共享配置；安装 exe 同级 .truss 是未命中路由时的 hook 兜底 dataDir。本命令不修改 DSH profile；请按安装提示安装/更新两个 bundle，并用 truss instance list/register 确认各实例注册。")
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
