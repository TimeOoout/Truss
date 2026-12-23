// 本文件（plugin_standalone.go）：0089 project-less standalone 插件直调（主 stack scheduler）。
//
// truss: v2.5.8-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func (s *stack) callStandalonePlugin(ctx context.Context, spec, tool string, input json.RawMessage) (any, error) {
	start := time.Now()
	name, version := spec, ""
	if i := strings.LastIndex(spec, "@"); i > 0 {
		name, version = spec[:i], spec[i+1:]
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(tool) == "" {
		return nil, fmt.Errorf("standalone 需要 plugin 与 tool")
	}
	if tool == "__truss_event" {
		return nil, fmt.Errorf("工具 %q 不可直接调用", tool)
	}
	if !json.Valid(input) {
		return nil, fmt.Errorf("input 不是合法 JSON")
	}
	var target *manifest.Manifest
	var best manifest.Version
	for _, rec := range s.reg.List() {
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr != nil || m == nil || !strings.EqualFold(m.Declared.Name, name) {
			continue
		}
		if version != "" && m.Declared.Version != version {
			continue
		}
		if version != "" {
			target = m
			break
		}
		v, verr := manifest.ParseVersion(m.Declared.Version)
		if verr != nil {
			continue
		}
		if target == nil || v.Compare(best) > 0 {
			target, best = m, v
		}
	}
	if target == nil {
		if version != "" {
			return nil, fmt.Errorf("未找到已安装插件 %s@%s", name, version)
		}
		return nil, fmt.Errorf("未找到已安装插件 %s", name)
	}
	var avail []string
	found := false
	for _, t := range target.Declared.Tools {
		avail = append(avail, t.Name)
		if t.Name == tool {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("插件 %s 未声明工具 %q；可用工具: %s", name, tool, strings.Join(avail, ", "))
	}
	id := manifest.NodeID(target.Declared.Name, target.Declared.Version)
	sched := s.schedNow()
	if sched == nil {
		return nil, fmt.Errorf("宿主 scheduler 未就绪")
	}
	data, callErr := func() (json.RawMessage, error) {
		if err := sched.Open(ctx, id); err != nil {
			return nil, err
		}
		return sched.Call(ctx, id, tool, input)
	}()
	status := "ok"
	if callErr != nil {
		status = "error"
	}
	if s.logf != nil {
		s.logf("plugin.standalone_call", map[string]any{
			"plugin": name, "version": target.Declared.Version, "tool": tool,
			"status": status, "durationMs": time.Since(start).Milliseconds(),
		})
	}
	if callErr != nil {
		return nil, callErr
	}
	return map[string]any{"plugin": name, "version": target.Declared.Version, "data": data}, nil
}
