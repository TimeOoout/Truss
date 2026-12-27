// 本文件（plugin_ui.go）：0096 插件 Web UI 的实例列表、静态资源与项目实例路由。
//
// truss: v2.6.2-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/twc/project"
)

func (s *stack) findUIManifest(plugin string) (*manifest.Manifest, string, error) {
	var target *manifest.Manifest
	var best manifest.Version
	var dir string
	for _, rec := range s.reg.List() {
		m, _, err := manifest.Parse(rec.Manifest)
		if err != nil || m == nil || !pluginQueryMatches(m, plugin) {
			continue
		}
		if m.Declared.UI == nil {
			continue
		}
		v, verr := manifest.ParseVersion(m.Declared.Version)
		if verr != nil {
			continue
		}
		if target == nil || v.Compare(best) > 0 {
			target, best, dir = m, v, rec.Dir
		}
	}
	if target == nil {
		return nil, "", fmt.Errorf("未找到带 Web UI 的已安装插件 %q", plugin)
	}
	if err := target.Declared.UI.Validate(); err != nil {
		return nil, "", err
	}
	return target, dir, nil
}

func (s *stack) pluginUIInfo(plugin string) (httpapi.PluginUIInfo, error) {
	m, _, err := s.findUIManifest(plugin)
	if err != nil {
		return httpapi.PluginUIInfo{}, err
	}
	tools := make([]string, 0, len(m.Declared.Tools))
	for _, t := range m.Declared.Tools {
		if t.Name != "__truss_event" {
			tools = append(tools, t.Name)
		}
	}
	if len(m.Declared.UI.Tools) > 0 {
		tools = append([]string(nil), m.Declared.UI.Tools...)
	}
	// The UI grant, cookie path, asset lookup and bridge calls all use the same
	// publisher-qualified identity as config/project references.
	return httpapi.PluginUIInfo{Name: manifest.PluginID(m), Version: m.Declared.Version, AssetEntry: m.Declared.UI.RelEntry(), Instances: m.Declared.UI.Instances, Tools: tools}, nil
}

func (s *stack) pluginUIAsset(plugin, rel string) ([]byte, error) {
	m, dir, err := s.findUIManifest(plugin)
	if err != nil {
		return nil, err
	}
	rel = strings.TrimPrefix(rel, "/")
	archiveName := path.Join(m.Declared.UI.Dir(), rel)
	if rel == "" || !m.Declared.UI.AllowsFile(archiveName) {
		return nil, os.ErrNotExist
	}
	p := filepath.Join(s.reg.Root(), ".plugin", dir, filepath.FromSlash(archiveName))
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(p)
}

func (s *stack) pluginUIInstances() []httpapi.PluginUIInstance {
	out := []httpapi.PluginUIInstance{{ID: "standalone", Kind: "standalone", Label: "Standalone", Available: true}}
	seen := map[string]bool{}
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc == nil || pc.ID == "" || seen[pc.ID] {
			continue
		}
		label := pc.ID
		if pc.Spec != nil && pc.Spec.Name != "" {
			label = pc.Spec.Name
		}
		seen[pc.ID] = true
		out = append(out, httpapi.PluginUIInstance{ID: "project:" + pc.ID, Kind: "project", Label: label, Available: true})
	}
	s.projectReg().Unlock()
	if entries, err := os.ReadDir(filepath.Join(s.dataDir, "projects")); err == nil {
		for _, e := range entries {
			if !e.IsDir() || seen[e.Name()] {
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
			raw, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
			if err != nil {
				continue
			}
			spec, _ := project.ParseProjectSpec(raw)
			label := e.Name()
			if spec != nil && spec.Name != "" {
				label = spec.Name
			}
			seen[e.Name()] = true
			out = append(out, httpapi.PluginUIInstance{ID: "project:" + e.Name(), Kind: "project", Label: label, Available: spec != nil})
		}
	}
	return out
}

func (s *stack) uiProjectContext(id string) (*projectContext, error) {
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc != nil && pc.ID == id {
			s.projectReg().Unlock()
			return pc, nil
		}
	}
	s.projectReg().Unlock()
	raw, err := os.ReadFile(filepath.Join(s.dataDir, "projects", id, "root.txt"))
	if err != nil {
		return nil, fmt.Errorf("项目实例不存在或未注册: %s", id)
	}
	root := strings.TrimSpace(string(raw))
	pjDir := filepath.Join(root, "truss.project")
	if root == "" || host.ProjectIDFor(pjDir) != id {
		return nil, fmt.Errorf("项目实例 id 与注册路径不匹配: %s", id)
	}
	if _, err := s.ensureProjectApprovals(pjDir); err != nil {
		return nil, err
	}
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc != nil && pc.ID == id {
			s.projectReg().Unlock()
			return pc, nil
		}
	}
	s.projectReg().Unlock()
	return nil, fmt.Errorf("项目实例上下文不可用: %s", id)
}

func (s *stack) callUIPlugin(ctx context.Context, plugin, instance, tool string, input json.RawMessage) (any, error) {
	s.uiMu.Lock()
	if s.uiActive == nil {
		s.uiActive = map[string]int{}
	}
	if s.uiActive[instance] >= 4 {
		s.uiMu.Unlock()
		return nil, &httpapi.UIError{Status: 429, Code: "too_many_requests", Message: "该实例同时进行的 UI 调用过多，请稍后重试", RetryAfter: 1}
	}
	s.uiActive[instance]++
	s.uiMu.Unlock()
	defer func() {
		s.uiMu.Lock()
		s.uiActive[instance]--
		s.uiMu.Unlock()
	}()
	if instance == "standalone" {
		return s.callDirectPlugin(ctx, plugin, tool, input, "ui")
	}
	if !strings.HasPrefix(instance, "project:") {
		return nil, &httpapi.UIError{Status: 404, Code: "unknown_instance", Message: fmt.Sprintf("未知 instance %q", instance)}
	}
	id := strings.TrimPrefix(instance, "project:")
	if id == "" || strings.ContainsAny(id, `/\`) {
		return nil, &httpapi.UIError{Status: 400, Code: "invalid_instance", Message: "非法 instance"}
	}
	pc, err := s.uiProjectContext(id)
	if err != nil {
		return nil, &httpapi.UIError{Status: 404, Code: "unknown_instance", Message: err.Error()}
	}
	if !pc.RunMu.TryLock() {
		return nil, &httpapi.UIError{Status: 409, Code: "runtime_busy", Message: "项目 workflow 正在运行，请稍后重试", RetryAfter: 2}
	}
	pc.RunMu.Unlock()
	s.projectReg().Lock()
	hasRuntime := pc.Runtime != nil
	s.projectReg().Unlock()
	if !hasRuntime {
		s.startUIProjectRuntime(pc)
		return nil, &httpapi.UIError{Status: 503, Code: "starting", Message: "项目 runtime 正在启动，请稍后重试", RetryAfter: 1}
	}
	before := map[string]bool{}
	if pc.Approvals != nil {
		for _, ap := range pc.Approvals.List("pending") {
			before[ap.ID] = true
		}
	}
	rt, err := s.projectRuntime(ctx, pc)
	if err != nil {
		return nil, &httpapi.UIError{Status: 503, Code: "starting_failed", Message: "项目 runtime 启动失败: " + err.Error(), RetryAfter: 2}
	}
	data, callErr := rt.callDirectPlugin(ctx, plugin, tool, input, "ui")
	if pc.Approvals != nil {
		for _, ap := range pc.Approvals.List("pending") {
			if !before[ap.ID] {
				// A successful tool that merely registered a pending approval must
				// still return its data. Only replace an errored call with the
				// approval-required status (the plugin can also return the approval
				// object itself as part of its normal result).
				if callErr != nil {
					return nil, &httpapi.UIError{Status: 409, Code: "approval_required", Message: "该调用需要审批，请到工作台批准后重试", ApprovalID: ap.ID}
				}
				if m, ok := data.(map[string]any); ok {
					m["approvalRequired"] = true
					m["approvalId"] = ap.ID
					return m, nil
				}
				return map[string]any{"data": data, "approvalRequired": true, "approvalId": ap.ID}, nil
			}
		}
	}
	return data, callErr
}

func (s *stack) startUIProjectRuntime(pc *projectContext) {
	s.uiMu.Lock()
	if s.uiStarting == nil {
		s.uiStarting = map[string]bool{}
	}
	if s.uiStarting[pc.ID] {
		s.uiMu.Unlock()
		return
	}
	s.uiStarting[pc.ID] = true
	s.uiMu.Unlock()
	go func() {
		defer func() {
			s.uiMu.Lock()
			delete(s.uiStarting, pc.ID)
			s.uiMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := s.projectRuntime(ctx, pc); err != nil && s.logf != nil {
			s.logf("plugin.ui.project_runtime.start_failed", map[string]any{"projectId": pc.ID, "error": err.Error()})
		}
	}()
}
