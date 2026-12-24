// 本文件（hook_install.go）：`truss hook install`——Claude Code 写项目设置；
// DSH 安装一次性 profile 级全局 settings/bundle（安装 exe 同级 .truss），提示写到全局安装文件。
//
// 合并时保留已有键与用户自己的 hook；重复安装幂等。
//
// truss: v2.6.1-alpha

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// claudeHookMatcher includes both Claude Code tool names and DSH's lowercase edit tool names.
const claudeHookMatcher = "Write|Edit|MultiEdit|NotebookEdit|write|edit|apply_patch"

const (
	dshHookBridgeFallbackVersion = "0.3.0-rc.5"
)

type dshHookInstallResult struct {
	SettingsPath  string
	BundleDir     string
	PromptPath    string
	BridgeVersion string
	HooksAdded    int
}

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

func dshRouteHookCommand(exe, dataDir string) string {
	return fmt.Sprintf("%s hook --host claude-code --route-by-session --data %s", quoteHookArg(exe), quoteHookArg(dataDir))
}

func installClaudeHooks(projectDir, exe, dataDir string) (string, int, error) {
	settingsPath := filepath.Join(projectDir, ".claude", "settings.json")
	added, err := installHookSettings(settingsPath, hookCommand(exe, dataDir))
	if err != nil {
		return settingsPath, 0, err
	}
	return settingsPath, added, nil
}

// installHookSettings merges the six Truss hook events into an existing settings file.
// It returns the number of newly added events; existing Truss commands are updated in place.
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
	type spec struct {
		event   string
		matcher string
	}
	specs := []spec{
		{"SessionStart", ""},
		{"UserPromptSubmit", ""},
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

func dshHookPrompt(bundleDir, settingsPath, version string) string {
	block := `# Truss DSH hook 全局安装提示

这份 Truss hook 配置是 **DSH profile 级全局配置**，安装后对同一 profile 下的所有项目和会话生效；新项目不再需要单独安装。DSH 需要本地 bridge bundle 才能执行它。

- 本地 bridge bundle：%BUNDLE%
- 全局 hook 配置：%SETTINGS%
- 生成时匹配的 DSH bridge 版本：%VERSION%

请先检查 truss-dsh-hooks 是否已安装并生效；如果已经生效，告知用户并跳过以下步骤。如发现旧版 @local/dsh-truss-hooks-bundle 指向某个项目的 .claude/settings.json，或 @local/dsh-truss-claude-hooks / hooks-claude-code-truss 是旧验证残留，提醒用户先卸载旧 bundle（通过 plugin_manager 或 Plugins 面板，取得用户同意），不要修改其它 profile 插件。未安装时：
1. 核对当前 DSH 运行版本（可用 cordis_inspect 的 Runtime.getVersion）。若与本提示中的版本不同，只把 bundle 的 package.json 中 @deepseek-ai/dsh-hooks-claude-code 与 @deepseek-ai/dsh-hook-protocol 两个依赖改成精确匹配的 DSH 版本；不要使用 npm 的 latest 标签。
2. 只从官方 @deepseek-ai 包安装依赖到该 bundle 目录（在该目录运行 npm install 或等效命令）；如需下载或执行安装脚本，先说明并请求 DSH 的权限/审批。
3. 调用 plugin_manager 的 install_bundle，target 使用上面的 bundle 绝对路径。若当前 agent 没有 plugin_manager 工具，提示用户打开 DSH 的 Plugins → Add plugin 并选择该目录。
4. 安装成功后告知用户：这是 profile 级全局 hook，所有项目的 DSH 会话共用一份配置；hook 配置在 DSH 进程启动时读取，如未生效需要重载/重启 DSH 或新开会话。之后按 session_id 路由，没有 owner round 的编辑工具应被 Truss hook 拒绝。
5. 不要修改 DSH profile 中的其它插件；安装失败时保留本提示并说明原因。完成后可在告知用户后删除本提示文件。
`
	block = strings.ReplaceAll(block, "%BUNDLE%", bundleDir)
	block = strings.ReplaceAll(block, "%SETTINGS%", settingsPath)
	return strings.ReplaceAll(block, "%VERSION%", version)
}

func installDSHHooks(exe, dataDir, bridgeVersion string) (dshHookInstallResult, error) {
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
	hookDir := filepath.Join(absData, "dsh-hooks")
	settingsPath := filepath.Join(hookDir, "truss-claude-settings.json")
	added, err := installHookSettings(settingsPath, dshRouteHookCommand(absExe, absData))
	if err != nil {
		return out, err
	}
	bundleDir := filepath.Join(hookDir, "truss-claude-hooks-bundle")
	if err := writeDshHookBundle(bundleDir, settingsPath, version); err != nil {
		return out, err
	}
	promptPath := filepath.Join(hookDir, "truss-dsh-setup.md")
	if err := os.WriteFile(promptPath, []byte(dshHookPrompt(bundleDir, settingsPath, version)), 0o644); err != nil {
		return out, err
	}
	return dshHookInstallResult{
		SettingsPath: settingsPath, BundleDir: bundleDir, PromptPath: promptPath,
		BridgeVersion: version, HooksAdded: added,
	}, nil
}

func runHookInstall(args []string) int {
	fs := flag.NewFlagSet("truss hook install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	host := fs.String("host", "claude-code", "宿主适配（claude-code / dsh）")
	dir := fs.String("dir", ".", "项目目录（仅 --host claude-code）")
	exe := fs.String("exe", "", "hook 使用的 truss 可执行文件路径（默认当前进程）")
	dataDir := fs.String("data", "", "传递给 hook 的 Truss 数据目录（默认 defaultDataDir）")
	dshVersion := fs.String("dsh-version", "", "DSH bridge 依赖版本（默认读取 DSH_INSTALL_DIR/package.json 或 0.3.0-rc.5）")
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
	if *dataDir == "" {
		if hostName == "dsh" {
			absExe, absErr := filepath.Abs(*exe)
			if absErr != nil {
				fmt.Fprintln(os.Stderr, "truss hook install:", absErr)
				return 1
			}
			*dataDir = filepath.Join(filepath.Dir(absExe), ".truss")
		} else {
			*dataDir = defaultDataDir()
		}
	}
	if hostName == "dsh" {
		res, err := installDSHHooks(*exe, *dataDir, *dshVersion)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss hook install:", err)
			return 1
		}
		fmt.Printf("已生成 DSH 全局 hooks 配置：%s（新增 %d 个事件）\n", res.SettingsPath, res.HooksAdded)
		fmt.Printf("已生成 DSH bridge bundle：%s（bridge 依赖 %s）\n", res.BundleDir, res.BridgeVersion)
		fmt.Printf("已写入 DSH 全局安装提示：%s\n", res.PromptPath)
		fmt.Println("DSH hook 是 profile 级全局配置，数据目录固定为安装 exe 同级 .truss；本命令不修改 DSH profile，请把安装提示交给 DSH agent 用 plugin_manager 安装该 bundle。")
		return 0
	}
	path, added, err := installClaudeHooks(*dir, *exe, *dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss hook install:", err)
		return 1
	}
	fmt.Printf("已安装/确认 Claude Code hooks：%s（新增 %d 个事件，已有 Truss hook 保持不变）\n", path, added)
	return 0
}
