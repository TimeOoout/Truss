// 本文件（workbench_hooks.go）：0101 Slice 4 workbench Hook 提示词配置适配。
//
// 只做项目 ID → canonical root（uiProjectContext 已有注册/可用校验）与共享
// hookconfig 包之间的转接；模板校验/合并/原子写均在 hookconfig。
//
// truss: v2.7.0-beta

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/services/hookconfig"
)

type workbenchHooksView struct {
	hookconfig.Resolved
	Install map[string]any `json:"install"`
}

func (s *stack) workbenchHooks(projectID string) (any, error) {
	projectID = strings.TrimSpace(projectID)
	root := ""
	if projectID != "" {
		pc, err := s.uiProjectContext(projectID)
		if err != nil {
			return nil, err
		}
		root = pc.Root
	}
	res := hookconfig.Load(s.dataDir, root)
	res.ProjectID = projectID
	return workbenchHooksView{Resolved: res, Install: s.hookInstallStatus(root)}, nil
}

func (s *stack) hookInstallStatus(root string) map[string]any {
	claudePath := ""
	if root != "" {
		claudePath = filepath.Join(root, ".claude", "settings.json")
	}
	claudeInstalled := false
	if claudePath != "" {
		if raw, err := os.ReadFile(claudePath); err == nil {
			claudeInstalled = strings.Contains(string(raw), "hook --host claude-code")
		}
	}
	dshDir := filepath.Join(s.dataDir, "dsh-hooks")
	dshSettings := filepath.Join(dshDir, "truss-claude-settings.json")
	dshPrompt := filepath.Join(dshDir, "truss-dsh-setup.md")
	_, settingsErr := os.Stat(dshSettings)
	_, promptErr := os.Stat(dshPrompt)
	return map[string]any{
		"claudeCode": map[string]any{"path": claudePath, "installed": claudeInstalled},
		"dsh": map[string]any{
			"settingsPath": dshSettings, "settingsPresent": settingsErr == nil,
			"promptPath": dshPrompt, "promptPresent": promptErr == nil,
		},
	}
}

func (s *stack) saveWorkbenchHooks(scope, projectID string, prompts map[string]string) (any, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	switch scope {
	case "global":
		if err := hookconfig.SaveFile(hookconfig.GlobalPath(s.dataDir), prompts); err != nil {
			return nil, err
		}
	case "project":
		projectID = strings.TrimSpace(projectID)
		if projectID == "" {
			return nil, fmt.Errorf("project scope 需要 project id")
		}
		pc, err := s.uiProjectContext(projectID)
		if err != nil {
			return nil, err
		}
		if err := hookconfig.SaveFile(hookconfig.ProjectPath(pc.Root), prompts); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("未知 hooks scope %q", scope)
	}
	return s.workbenchHooks(projectID)
}

func (s *stack) resetWorkbenchHooks(scope, projectID string) (any, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	switch scope {
	case "global":
		if err := hookconfig.ResetFile(hookconfig.GlobalPath(s.dataDir)); err != nil {
			return nil, err
		}
	case "project":
		projectID = strings.TrimSpace(projectID)
		if projectID == "" {
			return nil, fmt.Errorf("project scope 需要 project id")
		}
		pc, err := s.uiProjectContext(projectID)
		if err != nil {
			return nil, err
		}
		if err := hookconfig.ResetFile(hookconfig.ProjectPath(pc.Root)); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("未知 hooks scope %q", scope)
	}
	return s.workbenchHooks(projectID)
}
