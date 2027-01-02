// 本文件（workbench.go）：0099 只读工作台快照——项目、run、round、插件等聚合。
//
// truss: v2.6.2-alpha

package app

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/services/pluginconfig"
	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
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
				entry := map[string]any{"projectId": e.Name(), "state": st}
				if p := projects[e.Name()]; p != nil {
					entry["projectRoot"] = p["root"]
				}
				readRounds := []round.Round{}
				if rawReads, rerr := os.ReadFile(filepath.Join(s.dataDir, "projects", e.Name(), "read_rounds.json")); rerr == nil {
					var rf struct {
						Rounds []round.Round `json:"rounds"`
					}
					if json.Unmarshal(rawReads, &rf) == nil {
						now := time.Now().UTC()
						for _, rr := range rf.Rounds {
							if rr.Status == "started" && now.Before(rr.LeaseExpiresAt) {
								readRounds = append(readRounds, rr)
							}
						}
					}
				}
				entry["readRounds"] = readRounds
				rounds = append(rounds, entry)
			}
		}
	}
	plugins := []map[string]any{}
	runtimeStates := map[string]string{}
	runtimeErrors := map[string]string{}
	for _, stt := range s.statuses() {
		runtimeStates[stt.ID] = string(stt.State)
		if stt.Error != "" {
			runtimeErrors[stt.ID] = stt.Error
		}
	}
	installedByConfigID := map[string]*manifest.Manifest{}
	for _, rec := range s.reg.List() {
		hasUI := false
		m, _, _ := manifest.Parse(rec.Manifest)
		if m != nil && m.Declared.UI != nil {
			hasUI = true
		}
		entry := map[string]any{
			"id": rec.ID, "name": rec.Name, "version": rec.Version, "publisher": rec.Publisher,
			"installedAt": rec.InstalledAt, "hash": rec.Hash, "hasUi": hasUI,
		}
		if m != nil {
			nodeID := manifest.NodeIDFor(m)
			entry["runtimeState"] = runtimeStates[nodeID]
			if runtimeStates[nodeID] == "" {
				entry["runtimeState"] = "stopped"
			}
			entry["runtimeError"] = runtimeErrors[nodeID]
			entry["provides"] = m.Declared.Capabilities.Provides
			entry["requires"] = m.Declared.Capabilities.Requires
			configID := pluginconfig.PluginID(m)
			entry["configId"] = configID
			installedByConfigID[strings.ToLower(configID)] = m
			keys := make([]string, 0, len(m.Declared.Config))
			for k := range m.Declared.Config {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			schema := make([]map[string]any, 0, len(keys))
			for _, k := range keys {
				param := m.Declared.Config[k]
				schema = append(schema, map[string]any{
					"key": k, "type": param.Type, "description": param.Description, "required": param.Required,
					"default": maskConfigValue(k, param.Default),
				})
			}
			entry["configSchema"] = schema
		}
		plugins = append(plugins, entry)
	}
	pluginConfigs := []map[string]any{}
	for id, p := range projects {
		root, _ := p["root"].(string)
		if root == "" {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
		if rerr != nil {
			continue
		}
		spec, _ := project.ParseProjectSpec(raw)
		if spec == nil {
			continue
		}
		for key, ref := range spec.Plugins {
			m := installedByConfigID[strings.ToLower(key)]
			if m == nil {
				continue
			}
			effective, rerr := pluginconfig.Resolve(m, spec)
			if rerr != nil {
				continue
			}
			var values map[string]any
			if json.Unmarshal(effective, &values) != nil {
				continue
			}
			pluginConfigs = append(pluginConfigs, map[string]any{
				"projectId": id, "plugin": key, "config": maskConfigAny("", values),
				"hasProjectOverrides": len(ref.Config) > 0 && strings.TrimSpace(string(ref.Config)) != "",
			})
		}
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
					if json.Unmarshal(raw, &wf) != nil {
						continue
					}
					wfID := strings.TrimSuffix(e.Name(), ".json")
					// description 优先取 workflow 文件；为空（或旧文件没有该字段）时回退
					// 内置默认说明，仍未命中则保持空字符串，由前端提示“未填写用途说明”。
					desc := ""
					if dag, _ := project.ParseWorkflowDAG(raw); dag != nil {
						desc = strings.TrimSpace(dag.Description)
					} else if m, ok := wf.(map[string]any); ok {
						// 文件 schema 暂不合法但仍有可读的 description 时，不因校验失败丢失用途说明。
						if s, ok := m["description"].(string); ok {
							desc = strings.TrimSpace(s)
						}
					}
					if desc == "" {
						desc = projecttemplates.WorkflowDescription(wfID)
					}
					workflows = append(workflows, map[string]any{
						"projectId": id, "project": p["name"], "id": wfID, "workflow": wf,
						"description": desc,
					})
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
					goals = append(goals, map[string]any{"projectId": id, "projectRoot": p["root"], "goal": goal})
				}
			}
		}
	}
	return map[string]any{
		"projects": projectList, "rounds": rounds, "plugins": plugins, "runs": runs,
		"goals": goals, "approvals": approvals, "workflows": workflows, "buildSources": buildSources,
		"pluginConfigs": pluginConfigs, "pluginCalls": s.listWorkbenchPluginCalls(),
	}, nil
}

func maskConfigValue(key string, raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return maskConfigAny(key, v)
}

func maskConfigAny(key string, v any) any {
	lower := strings.ToLower(key)
	for _, s := range []string{"secret", "token", "password", "passwd", "credential", "private"} {
		if strings.Contains(lower, s) {
			return "***"
		}
	}
	if strings.HasSuffix(lower, "key") || strings.HasSuffix(lower, "apikey") {
		return "***"
	}
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			t[k] = maskConfigAny(k, child)
		}
		return t
	case []any:
		for i, child := range t {
			t[i] = maskConfigAny("", child)
		}
		return t
	default:
		return v
	}
}
