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

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func (s *stack) callStandalonePlugin(ctx context.Context, spec, tool string, input json.RawMessage) (any, error) {
	caller := httpapi.PluginCallerFromContext(ctx)
	if caller == "" {
		caller = "http"
	}
	return s.callDirectPlugin(ctx, spec, tool, input, caller)
}

// callDirectPlugin is the shared direct-call core for CLI/HTTP/MCP/UI. It records
// every attempt under runs/plugins (or the project runtime's sibling directory).
func (s *stack) callDirectPlugin(ctx context.Context, spec, tool string, input json.RawMessage, caller string) (out any, err error) {
	start := time.Now()
	name, version := spec, ""
	if i := strings.LastIndex(spec, "@"); i > 0 {
		name, version = spec[:i], spec[i+1:]
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(tool) == "" {
		return nil, fmt.Errorf("standalone 需要 plugin 与 tool")
	}
	rec := pluginCallRecord{
		Schema: "truss.plugin-call/v1", CallID: newPluginCallID(start), Plugin: name, Version: version,
		Tool: tool, Instance: s.pluginCallInstance(), Caller: caller, Status: "error", StartedAt: start.UTC(),
	}
	defer func() {
		end := time.Now()
		rec.FinishedAt = end.UTC()
		rec.DurationMs = end.Sub(start).Milliseconds()
		if err != nil {
			rec.Error = err.Error()
		} else {
			rec.Status = "ok"
		}
		if serr := s.savePluginCall(rec); serr != nil && s.logf != nil {
			s.logf("plugin.call_record.failed", map[string]any{"error": serr.Error(), "callId": rec.CallID})
		}
	}()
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
	rec.Version = target.Declared.Version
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
