// 本文件（hook_install.go）：`truss hook install`——把 Truss hook 合并写入 Claude Code 项目设置。
//
// 只处理项目级 .claude/settings.json，保留已有键与用户自己的 hook；重复安装幂等。
//
// truss: v2.5.8-alpha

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

func runHookInstall(args []string) int {
	fs := flag.NewFlagSet("truss hook install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	host := fs.String("host", "claude-code", "宿主适配（当前仅 claude-code）")
	dir := fs.String("dir", ".", "项目目录")
	exe := fs.String("exe", "", "hook 使用的 truss 可执行文件路径（默认当前进程）")
	dataDir := fs.String("data", "", "传递给 hook 的 Truss 数据目录（默认 defaultDataDir）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*host) != "claude-code" {
		fmt.Fprintln(os.Stderr, "truss hook install: 当前仅支持 --host claude-code")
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
	path, added, err := installClaudeHooks(*dir, *exe, *dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss hook install:", err)
		return 1
	}
	fmt.Printf("已安装/确认 Claude Code hooks：%s（新增 %d 个事件，已有 Truss hook 保持不变）\n", path, added)
	return 0
}
