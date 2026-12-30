// 本文件（projectcatalog.go）：项目目录/摘要与项目 ID 参数解析（在线/离线共用模型）。
//
// 文件格式读写归 internal/storage/projectstore；这里只做投影与解析，不重复解析文件。
//
// truss: v2.7.9-alpha

package projectcatalog

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/storage/projectstore"
	"github.com/TimeOoout/truss/twc/project"
)

// ProjectSummary is the stable project-registration view shared by the admin API
// and `truss project list` (offline output uses the same field names).
type ProjectSummary struct {
	ID         string `json:"id"`
	Root       string `json:"root,omitempty"`
	PjDir      string `json:"pjDir,omitempty"`
	Registered bool   `json:"registered"`
	HasToken   bool   `json:"hasToken"`
	InMemory   bool   `json:"inMemory"`
	Runtime    bool   `json:"runtime"`
	Active     bool   `json:"active"`
	ActiveRuns int    `json:"activeRuns"`
}

// OfflineSummaries lists registered projects without a running host.
func OfflineSummaries(dataDir string) []ProjectSummary {
	regs := projectstore.ListProjectRegistrations(dataDir)
	out := make([]ProjectSummary, 0, len(regs))
	for _, reg := range regs {
		out = append(out, ProjectSummary{
			ID: reg.ID, Root: reg.Root, PjDir: reg.PjDir,
			Registered: true, HasToken: reg.HasToken,
		})
	}
	return out
}

// ResolveProjectIDArg accepts a 16-hex id, `project:<id>`, a project root dir,
// its truss.project dir, or any dir inside the project. The root may already be
// deleted: `<root>/truss.project` is then used to derive the id.
func ResolveProjectIDArg(arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Errorf("缺少项目 ID 或项目目录")
	}
	if strings.HasPrefix(arg, "project:") {
		id := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(arg, "project:")))
		if !projectstore.ValidProjectID(id) {
			return "", fmt.Errorf("非法项目 ID %q（需要 16 位十六进制）", id)
		}
		return id, nil
	}
	id := strings.ToLower(arg)
	if projectstore.ValidProjectID(id) {
		return id, nil
	}
	if pjDir, err := project.FindProjectRoot(arg); err == nil {
		return projectstore.ProjectIDFor(pjDir), nil
	}
	cand := filepath.Clean(arg)
	if filepath.Base(cand) != project.DirName {
		cand = filepath.Join(cand, project.DirName)
	}
	return projectstore.ProjectIDFor(cand), nil
}
