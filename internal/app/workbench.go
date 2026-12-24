// 本文件（workbench.go）：0099 只读工作台快照——项目、run、round、插件等聚合。
//
// truss: v2.6.2-alpha

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/twc/project"
)

func (s *stack) workbenchSnapshot() (any, error) {
	projects := map[string]map[string]any{}
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc == nil || pc.ID == "" {
			continue
		}
		name := pc.ID
		if pc.Spec != nil && pc.Spec.Name != "" {
			name = pc.Spec.Name
		}
		projects[pc.ID] = map[string]any{"id": pc.ID, "name": name, "root": pc.Root, "source": "runtime"}
	}
	s.projectReg().Unlock()
	if entries, err := os.ReadDir(filepath.Join(s.dataDir, "projects")); err == nil {
		for _, e := range entries {
			if !e.IsDir() || projects[e.Name()] != nil {
				continue
			}
			rootRaw, err := os.ReadFile(filepath.Join(s.dataDir, "projects", e.Name(), "root.txt"))
			if err != nil {
				continue
			}
			root := strings.TrimSpace(string(rootRaw))
			pjDir := filepath.Join(root, "truss.project")
			if root == "" || host.ProjectIDFor(pjDir) != e.Name() {
				continue
			}
			name := e.Name()
			if raw, err := os.ReadFile(filepath.Join(pjDir, "project.json")); err == nil {
				if spec, _ := project.ParseProjectSpec(raw); spec != nil && spec.Name != "" {
					name = spec.Name
				}
			}
			projects[e.Name()] = map[string]any{"id": e.Name(), "name": name, "root": root, "source": "registered"}
		}
	}
	projectList := make([]map[string]any, 0, len(projects))
	for _, p := range projects {
		projectList = append(projectList, p)
	}
	rounds := []map[string]any{}
	if entries, err := os.ReadDir(filepath.Join(s.dataDir, "projects")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(s.dataDir, "projects", e.Name(), "rounds.json"))
			if err != nil {
				continue
			}
			var st any
			if json.Unmarshal(raw, &st) == nil {
				rounds = append(rounds, map[string]any{"projectId": e.Name(), "state": st})
			}
		}
	}
	plugins := []map[string]any{}
	for _, rec := range s.reg.List() {
		hasUI := false
		if m, _, err := manifest.Parse(rec.Manifest); err == nil && m != nil && m.Declared.UI != nil {
			hasUI = true
		}
		plugins = append(plugins, map[string]any{
			"id": rec.ID, "name": rec.Name, "version": rec.Version, "publisher": rec.Publisher,
			"installedAt": rec.InstalledAt, "hash": rec.Hash, "hasUi": hasUI,
		})
	}
	runs := s.listRuns()
	if len(runs) > 200 {
		runs = runs[:200]
	}
	return map[string]any{
		"projects": projectList, "rounds": rounds, "plugins": plugins, "runs": runs,
		"goals": []any{}, "approvals": []any{},
	}, nil
}
