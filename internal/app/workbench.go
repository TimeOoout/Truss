// 本文件（workbench.go）：0099 只读工作台快照——项目、run、round、插件等聚合。
//
// truss: v2.6.2-alpha

package app

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	goals := []map[string]any{}
	approvals := []map[string]any{}
	workflows := []map[string]any{}
	buildSources := []map[string]any{}
	if entries, err := os.ReadDir(filepath.Join(s.dataDir, "src")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(s.dataDir, "src", e.Name())
			files := 0
			var latest time.Time
			_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				files++
				if info, ierr := d.Info(); ierr == nil && info.ModTime().After(latest) {
					latest = info.ModTime()
				}
				return nil
			})
			buildSources = append(buildSources, map[string]any{"name": e.Name(), "files": files, "updatedAt": latest.UTC().Format(time.RFC3339)})
		}
	}
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc == nil || pc.Approvals == nil {
			continue
		}
		for _, ap := range pc.Approvals.List("") {
			raw, _ := json.Marshal(ap)
			var m map[string]any
			if json.Unmarshal(raw, &m) == nil {
				m["projectId"] = pc.ID
				m["projectRoot"] = pc.Root
				approvals = append(approvals, m)
			}
		}
	}
	s.projectReg().Unlock()
	for id, p := range projects {
		if rawDir, ok := p["root"].(string); ok && rawDir != "" {
			wfDir := filepath.Join(rawDir, "truss.project", "workflows")
			if ents, err := os.ReadDir(wfDir); err == nil {
				for _, e := range ents {
					if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
						continue
					}
					raw, rerr := os.ReadFile(filepath.Join(wfDir, e.Name()))
					if rerr != nil {
						continue
					}
					var wf any
					if json.Unmarshal(raw, &wf) == nil {
						workflows = append(workflows, map[string]any{"projectId": id, "project": p["name"], "id": strings.TrimSuffix(e.Name(), ".json"), "workflow": wf})
					}
				}
			}
		}
		if ents, err := os.ReadDir(filepath.Join(s.dataDir, "projects", id, "goals")); err == nil {
			for _, e := range ents {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				raw, rerr := os.ReadFile(filepath.Join(s.dataDir, "projects", id, "goals", e.Name()))
				if rerr != nil {
					continue
				}
				var goal any
				if json.Unmarshal(raw, &goal) == nil {
					goals = append(goals, map[string]any{"projectId": id, "goal": goal})
				}
			}
		}
	}
	return map[string]any{
		"projects": projectList, "rounds": rounds, "plugins": plugins, "runs": runs,
		"goals": goals, "approvals": approvals, "workflows": workflows, "buildSources": buildSources,
	}, nil
}
