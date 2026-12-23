// 本文件（hook_install.go）：`truss hook install`——把 Truss hook 合并写入 Claude Code 项目设置；
// `--host dsh` 额外生成稳定的本地 bridge bundle，并把首装提示写入项目 AGENTS.md 交给 DSH agent。
//
// 只处理项目级 .claude/settings.json，保留已有键与用户自己的 hook；重复安装幂等。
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
	dshHookPromptBegin           = "<!-- BEGIN TRUSS DSH HOOK SETUP -->"
	dshHookPromptEnd             = "<!-- END TRUSS DSH HOOK SETUP -->"
)

type dshHookInstallResult struct {
	SettingsPath  string
	BundleDir     string
	AgentsPath    string
	BridgeVersion string
	HooksAdded    int
	PromptUpdated bool
}

func hookCommand(exe, dataDir string) string {
	// 路径没有空白时不加引号：PowerShell 会把 `"exe" hook ...` 解析成意外 token，
	// 而 DSH 的 Claude Code hook bridge 在 Windows 上用 PowerShell 执行命令。
	quote := func(s string) string {
		s = filepath.ToSlash(s)
		if strings.ContainsAny(s, " \t\"'") {
			return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
		}
		return s
	}
	return fmt.Sprintf("%s hook --host claude-code --data %s", quote(exe), quote(dataDir))
}

func installClaudeHooks(projectDir, exe, dataDir string) (string, int, error) {
	settingsPath := filepath.Join(projectDir, ".claude", "settings.json")
	root := map[string]any{}
	if raw, err := os.ReadFile(settingsPath); err == nil {
		if strings.TrimSpace(string(raw)) != "" {
			if err := json.Unmarshal(raw, &root); err != nil {
				return settingsPath, 0, fmt.Errorf("已有 .claude/settings.json 不是合法 JSON: %w", err)
			}
		}
	} else if !os.IsNotExist(err) {
		return settingsPath, 0, err
	}
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		root["hooks"] = hooks
	}
	cmd := hookCommand(exe, dataDir)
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
		return settingsPath, 0, err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		return settingsPath, 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(settingsPath), "settings-*.tmp")
	if err != nil {
		return settingsPath, 0, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return settingsPath, 0, err
	}
	if err := tmp.Close(); err != nil {
		return settingsPath, 0, err
	}
	if err := os.Rename(name, settingsPath); err != nil {
		return settingsPath, 0, err
	}
	return settingsPath, added, nil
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

func writeDshHookBundle(bundleDir, settingsPath, projectDir, version string) error {
	files := map[string][]byte{
		"index.js": []byte("export const name = 'dsh-truss-hooks-bundle'\n"),
		"cordis.patch.yml": []byte("- insert:\n" +
			"    - id: truss-dsh-hooks\n" +
			"      name: '@deepseek-ai/dsh-hooks-claude-code'\n" +
			"      config:\n" +
			"        configPath: " + yamlPath(settingsPath) + "\n" +
			"        projectDir: " + yamlPath(projectDir) + "\n" +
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
	block := dshHookPromptBegin + `
## Truss DSH hook 首次安装（DSH agent 执行）

本项目的 Truss hook 配置已生成，但 DSH 需要本地 bridge bundle 才能执行它。

- 本地 bridge bundle：%BUNDLE%
- hook 配置：%SETTINGS%
- 生成时匹配的 DSH bridge 版本：%VERSION%

请先检查 truss-dsh-hooks 是否已安装并生效；如果已经生效，告知用户并跳过以下步骤。如发现旧版 @local/dsh-truss-claude-hooks / hooks-claude-code-truss 或指向 .cache 的验证残留，提醒用户先卸载旧 bundle（通过 plugin_manager 或 Plugins 面板，取得用户同意），不要修改其它 profile 插件。未安装时：
1. 核对当前 DSH 运行版本（可用 cordis_inspect 的 Runtime.getVersion）。若与本提示中的版本不同，只把 bundle 的 package.json 中 @deepseek-ai/dsh-hooks-claude-code 与 @deepseek-ai/dsh-hook-protocol 两个依赖改成精确匹配的 DSH 版本；不要使用 npm 的 latest 标签。
2. 只从官方 @deepseek-ai 包安装依赖到该 bundle 目录（在该目录运行 npm install 或等效命令）；如需下载或执行安装脚本，先说明并请求 DSH 的权限/审批。
3. 调用 plugin_manager 的 install_bundle，target 使用上面的 bundle 绝对路径。若当前 agent 没有 plugin_manager 工具，提示用户打开 DSH 的 Plugins → Add plugin 并选择该目录。
4. 安装成功后告知用户：hook 配置在 DSH 进程启动时读取，需要重载 DSH 或新开会话；之后没有 active round 的编辑工具应被 Truss hook 拒绝。
5. 不要修改 DSH profile 中的其它插件；安装失败时保留本提示并说明原因。全部完成后可在告知用户后删除本提示块。
` + dshHookPromptEnd
	block = strings.ReplaceAll(block, "%BUNDLE%", bundleDir)
	block = strings.ReplaceAll(block, "%SETTINGS%", settingsPath)
	return strings.ReplaceAll(block, "%VERSION%", version)
}

func writeAgentsPrompt(path, block string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	old := string(raw)
	start := strings.Index(old, dshHookPromptBegin)
	end := strings.Index(old, dshHookPromptEnd)
	var next string
	switch {
	case start >= 0 && end >= start:
		next = old[:start] + block + old[end+len(dshHookPromptEnd):]
	case start >= 0:
		next = old[:start] + block + "\n"
	default:
		next = old
		if strings.TrimSpace(next) != "" {
			next += "\n\n"
		}
		next += block + "\n"
	}
	if next == old {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func installDSHHooks(projectDir, exe, dataDir, bridgeVersion string) (dshHookInstallResult, error) {
	var out dshHookInstallResult
	absProject, err := filepath.Abs(projectDir)
	if err != nil {
		return out, err
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return out, err
	}
	version := dshHookBridgeVersion(bridgeVersion)
	settingsPath, added, err := installClaudeHooks(absProject, exe, absData)
	if err != nil {
		return out, err
	}
	bundleDir := filepath.Join(absData, "dsh-hooks", "truss-claude-hooks-bundle")
	if err := writeDshHookBundle(bundleDir, settingsPath, absProject, version); err != nil {
		return out, err
	}
	agentsPath := filepath.Join(absProject, "AGENTS.md")
	changed, err := writeAgentsPrompt(agentsPath, dshHookPrompt(bundleDir, settingsPath, version))
	if err != nil {
		return out, err
	}
	return dshHookInstallResult{
		SettingsPath: settingsPath, BundleDir: bundleDir, AgentsPath: agentsPath,
		BridgeVersion: version, HooksAdded: added, PromptUpdated: changed,
	}, nil
}

func runHookInstall(args []string) int {
	fs := flag.NewFlagSet("truss hook install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	host := fs.String("host", "claude-code", "宿主适配（claude-code / dsh）")
	dir := fs.String("dir", ".", "项目目录")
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
		*dataDir = defaultDataDir()
	}
	if hostName == "dsh" {
		res, err := installDSHHooks(*dir, *exe, *dataDir, *dshVersion)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss hook install:", err)
			return 1
		}
		fmt.Printf("已安装/确认 DSH hooks 配置：%s（新增 %d 个事件）\n", res.SettingsPath, res.HooksAdded)
		fmt.Printf("已生成 DSH bridge bundle：%s（bridge 依赖 %s）\n", res.BundleDir, res.BridgeVersion)
		fmt.Printf("已写入 agent 安装提示：%s（%s 标记块）\n", res.AgentsPath, dshHookPromptBegin)
		fmt.Println("本命令不修改 DSH profile；请重载并新开 DSH 会话，让 agent 按 AGENTS.md 提示用 plugin_manager 安装该 bundle。")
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
