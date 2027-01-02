// 本文件（agents_assets.go）：内嵌 AGENTS.md 公共底座与模式 overlay 资产的读取 helper（0116 §三）。
//
// 资产由 newproject.go 的 go:embed（assets/agents/*.md）统一内嵌；组合、托管块包裹与合并由
// internal/services/projecttemplates 的纯函数完成，CLI 只负责选择模式与写文件。
//
// truss: v2.7.12-alpha

package main

import (
	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
)

func agentAssetText(name string) string {
	raw, err := newAssets.ReadFile(name)
	if err != nil {
		panic("missing embedded agents asset " + name + ": " + err.Error())
	}
	return string(raw)
}

// embeddedAgentTemplates 读取 base 与三种模式 overlay，交给 projecttemplates 组合。
func embeddedAgentTemplates() projecttemplates.AgentTemplates {
	return projecttemplates.AgentTemplates{
		Base: agentAssetText("assets/agents/base.md"),
		Overlays: map[string]string{
			project.DevelopmentModeFramework:  agentAssetText("assets/agents/framework.md"),
			project.DevelopmentModeEmbedded:   agentAssetText("assets/agents/embedded.md"),
			project.DevelopmentModeGovernance: agentAssetText("assets/agents/governance.md"),
		},
	}
}

// agentBaseTemplate 返回 AGENTS.md 公共底座模板。
func agentBaseTemplate() string {
	return embeddedAgentTemplates().Base
}

// agentOverlayTemplate 返回指定模式的 overlay；未知模式返回空字符串。
func agentOverlayTemplate(mode string) string {
	return embeddedAgentTemplates().Overlays[project.NormalizeDevelopmentMode(mode)]
}
