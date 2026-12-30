// 本文件（template.go）：`truss template export|import` 的 CLI 薄包装。
//
// 归档格式、导出/导入核心与导入编排在 internal/services/projecttemplates；
// 这里只装配 CLI 文件系统安全 helper 与校验入口。
//
// truss: v2.7.9-alpha

package main

import (
	"github.com/TimeOoout/truss/internal/services/projecttemplates"
)

func runTemplate(args []string) int {
	return projecttemplates.RunTemplate(args, templateHelperDeps())
}

func runTemplateExport(args []string) int {
	return projecttemplates.RunTemplateExport(args)
}

func runTemplateImport(args []string) int {
	return projecttemplates.RunTemplateImport(args, templateHelperDeps())
}

func importTemplateArchive(source, abs string, force bool, customAgents []byte, hasAgents bool) error {
	return projecttemplates.ImportTemplateArchive(source, abs, force, customAgents, hasAgents, templateHelperDeps())
}

func loadTemplateArchive(source string) (projecttemplates.TemplateManifest, map[string][]byte, error) {
	return projecttemplates.LoadTemplateArchive(source)
}

func parameterizeLeadingName(text, name string) string {
	return projecttemplates.ParameterizeLeadingName(text, name)
}

func templateHelperDeps() projecttemplates.Deps {
	return projecttemplates.Deps{
		TargetPrecheck:        targetPrecheck,
		WriteNewFiles:         writeNewFiles,
		SafeReadExistingFile:  safeReadExistingFile,
		SafeWriteExistingTree: safeWriteExistingTree,
		SafeRemoveIfSafe:      safeRemoveIfSafe,
		CheckRoadmapDir:       checkRoadmapDir,
	}
}
