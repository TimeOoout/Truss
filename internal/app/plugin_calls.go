// 本文件（plugin_calls.go）：0096 直接插件调用的 runs/plugins 持久记录与查询。
//
// truss: v2.6.2-alpha

package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type pluginCallRecord struct {
	Schema     string    `json:"schema"`
	CallID     string    `json:"callId"`
	Plugin     string    `json:"plugin"`
	Version    string    `json:"version,omitempty"`
	Tool       string    `json:"tool"`
	Instance   string    `json:"instance"`
	Caller     string    `json:"caller"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	DurationMs int64     `json:"durationMs"`
	Error      string    `json:"error,omitempty"`
}

func newPluginCallID(t time.Time) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return t.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

func (s *stack) pluginCallInstance() string {
	if s.ownContext != nil {
		return "project:" + s.ownContext.ID
	}
	return "standalone"
}

func (s *stack) savePluginCall(rec pluginCallRecord) error {
	root := s.reg.Root()
	var dir string
	if s.ownContext != nil {
		dir = filepath.Join(root, "projects", s.ownContext.ID, "runs", "plugins", rec.CallID)
	} else {
		dir = filepath.Join(root, "runs", "plugins", rec.CallID)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "call-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, "call.json")); err != nil {
		return err
	}
	// Keep direct-call history bounded; workflow runs are never touched.
	base := filepath.Dir(dir)
	if entries, err := os.ReadDir(base); err == nil && len(entries) > 500 {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries[:len(entries)-500] {
			if strings.TrimSpace(e.Name()) != "" {
				_ = os.RemoveAll(filepath.Join(base, e.Name()))
			}
		}
	}
	return nil
}

func listPluginCalls(dir, plugin, instance string) ([]pluginCallRecord, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []pluginCallRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
	out := []pluginCallRecord{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name(), "call.json"))
		if rerr != nil {
			continue
		}
		var rec pluginCallRecord
		if json.Unmarshal(raw, &rec) != nil || rec.Schema != "truss.plugin-call/v1" {
			continue
		}
		if plugin != "" && rec.Plugin != plugin {
			continue
		}
		if instance != "" && rec.Instance != instance {
			continue
		}
		out = append(out, rec)
		if len(out) >= 100 {
			break
		}
	}
	return out, nil
}

func (s *stack) listPluginUICalls(plugin, instance string) (any, error) {
	if instance == "" {
		instance = "standalone"
	}
	var dir string
	if strings.HasPrefix(instance, "project:") {
		id := strings.TrimPrefix(instance, "project:")
		if id == "" || strings.ContainsAny(id, `/\`) {
			return nil, fmt.Errorf("非法 instance")
		}
		allowed := false
		for _, inst := range s.pluginUIInstances() {
			if inst.ID == instance && inst.Available {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, fmt.Errorf("实例不存在、未注册或不可用: %s", instance)
		}
		dir = filepath.Join(s.reg.Root(), "projects", id, "runs", "plugins")
	} else if instance == "standalone" {
		dir = filepath.Join(s.reg.Root(), "runs", "plugins")
	} else {
		return nil, fmt.Errorf("未知 instance %q", instance)
	}
	return listPluginCalls(dir, plugin, instance)
}

// listWorkbenchPluginCalls aggregates recent direct plugin calls across standalone
// and every registered project runs/plugins directory (newest first, bounded).
func (s *stack) listWorkbenchPluginCalls() []pluginCallRecord {
	root := s.reg.Root()
	out := []pluginCallRecord{}
	if recs, err := listPluginCalls(filepath.Join(root, "runs", "plugins"), "", ""); err == nil {
		out = append(out, recs...)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "projects")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if recs, rerr := listPluginCalls(filepath.Join(root, "projects", e.Name(), "runs", "plugins"), "", ""); rerr == nil {
				out = append(out, recs...)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].CallID > out[j].CallID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}
