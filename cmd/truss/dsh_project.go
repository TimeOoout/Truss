// 本文件（dsh_project.go）：DSH 路由配置解析的 CLI 兼容包装（实现在 internal/services/dshroute）。
//
// truss: v2.7.9-alpha

package main

import "github.com/TimeOoout/truss/internal/services/dshroute"

const (
	dshHookProjectSchema = dshroute.HookProjectSchema
	dshHookProjectFile   = dshroute.HookProjectFile
)

type dshProjectConfig = dshroute.ProjectConfig
type dshProjectMCPConfig = dshroute.MCPConfig
type dshProjectRoute = dshroute.Route

func pathWithin(base, target string) bool {
	return dshroute.PathWithin(base, target)
}

func readDSHProjectRoute(configPath, baseDir, defaultProjectDir string) (dshProjectRoute, error) {
	return dshroute.ReadProjectRoute(configPath, baseDir, defaultProjectDir)
}

func discoverDSHProjectRoute(start string) (*dshProjectRoute, error) {
	return dshroute.DiscoverRoute(start)
}

func readExistingDSHProjectMCP(configPath string) (*dshProjectMCPConfig, error) {
	return dshroute.ReadExistingMCP(configPath)
}

func routeConfigValue(baseDir, target string) string {
	return dshroute.RouteConfigValue(baseDir, target)
}
