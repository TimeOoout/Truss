// 本文件（hookinstall.go）：0112 拆分自 hookinstall.go。
//
// truss: v2.7.9-alpha

package hookinstall

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ClaudeHookMatcher = "Write|Edit|MultiEdit|NotebookEdit|write|edit|apply_patch"

const (
	dshHookBridgeFallbackVersion = "0.4.0-rc.1"
)

type InstallResult struct {
	SettingsPath    string
	BundleDir       string
	RouterBundleDir string
	PromptPath      string
	BridgeVersion   string
	RegistryDir     string
	HooksAdded      int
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

func dshRouteHookCommand(exe, dataDir, instanceDir string) string {
	return fmt.Sprintf("%s hook --host claude-code --route-by-project --data %s --instance-dir %s", quoteHookArg(exe), quoteHookArg(dataDir), quoteHookArg(instanceDir))
}

func InstallClaudeHooks(projectDir, exe, dataDir string) (string, int, error) {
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
		{"PreToolUse", ClaudeHookMatcher},
		{"PostToolUse", ClaudeHookMatcher},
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

// BridgeVersion returns the exact DSH bridge package version. Using the
// runtime's own version matters: npm's "latest" dist-tag is not the 0.3 line.
func BridgeVersion(override string) string {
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
