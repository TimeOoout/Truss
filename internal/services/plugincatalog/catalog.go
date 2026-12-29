// 本文件（catalog.go）：已安装插件的发现视图（016）——列表摘要、工具 schema 详情与选择器解析。
//
// HTTP /v1/plugins、/v1/plugins/{id}/describe、MCP plugin_list/plugin_describe 与
// CLI `truss plugin list|describe` 共用这一份模型，保证三端字段、状态与选择语义一致。
// 这里只读取安装记录与内存状态，不启动插件、不改注册表。
//
// truss: v2.7.6-alpha

package plugincatalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

var (
	// ErrPluginNotFound 表示没有匹配的已安装插件。
	ErrPluginNotFound = errors.New("未找到已安装插件")
	// ErrPluginSelectorAmbiguous 表示短名等选择器命中多条安装记录。
	ErrPluginSelectorAmbiguous = errors.New("插件选择器匹配到多个已安装记录")
)

// PluginRuntimeStatus 是插件在宿主调度器中的稳定状态；离线时 State 为 unknown。
type PluginRuntimeStatus struct {
	State string `json:"state"`
	Layer int    `json:"layer,omitempty"`
	Error string `json:"error,omitempty"`
	Note  string `json:"note,omitempty"`
}

// PluginIdentity 是插件身份与安装元数据（列表与详情共用）。
type PluginIdentity struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Publisher   string    `json:"publisher,omitempty"`
	Plugin      string    `json:"plugin"`
	Version     string    `json:"version"`
	NodeID      string    `json:"nodeId"`
	Mode        string    `json:"mode,omitempty"`
	Hash        string    `json:"hash"`
	InstalledAt time.Time `json:"installedAt"`
}

// PluginToolSummary 是列表里展示的工具简述。
type PluginToolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// PluginToolInfo 是 plugin_describe 返回的完整工具契约。
type PluginToolInfo struct {
	Name         string          `json:"name"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema json.RawMessage `json:"outputSchema,omitempty"`
	Capabilities []string        `json:"capabilities,omitempty"`
}

// PluginSummary 是插件列表条目：身份 + 运行状态 + 工具名/简述。
type PluginSummary struct {
	PluginIdentity
	Status PluginRuntimeStatus `json:"status"`
	Tools  []PluginToolSummary `json:"tools"`
}

// PluginDetail 是单个插件的完整发现视图：身份 + 运行状态 + 每个工具的 schema。
type PluginDetail struct {
	PluginIdentity
	Status PluginRuntimeStatus `json:"status"`
	Tools  []PluginToolInfo    `json:"tools"`
}

func normalizePluginRuntimeStatus(st PluginRuntimeStatus) PluginRuntimeStatus {
	if strings.TrimSpace(st.State) == "" {
		st.State = "unknown"
	}
	return st
}

// pluginIdentityAndManifest 从安装记录解析身份；清单损坏时仍返回记录里的基础身份与 nil manifest。
func pluginIdentityAndManifest(rec registry.Record) (PluginIdentity, *manifest.Manifest) {
	plugin := manifest.PluginIDFrom(rec.Publisher, rec.Name)
	id := PluginIdentity{
		ID: rec.ID, Name: rec.Name, Publisher: rec.Publisher,
		Plugin: plugin, Version: rec.Version, NodeID: manifest.NodeID(plugin, rec.Version),
		Hash: rec.Hash, InstalledAt: rec.InstalledAt,
	}
	m, _, err := manifest.Parse(rec.Manifest)
	if err != nil || m == nil {
		return id, nil
	}
	id.Name = m.Declared.Name
	id.Publisher = m.Declared.Publisher
	id.Plugin = manifest.PluginID(m)
	id.Version = m.Declared.Version
	id.NodeID = manifest.NodeIDFor(m)
	id.Mode = string(m.Declared.Mode)
	return id, m
}

func pluginRuntimeStatusFor(rec registry.Record, id PluginIdentity, statuses map[string]PluginRuntimeStatus) PluginRuntimeStatus {
	st, ok := statuses[id.NodeID]
	if !ok {
		st, ok = statuses[rec.ID]
	}
	if !ok {
		st, ok = statuses[id.Plugin]
	}
	if !ok {
		st = PluginRuntimeStatus{}
	}
	return normalizePluginRuntimeStatus(st)
}

func pluginSummaryFor(rec registry.Record, statuses map[string]PluginRuntimeStatus) PluginSummary {
	id, m := pluginIdentityAndManifest(rec)
	st := pluginRuntimeStatusFor(rec, id, statuses)
	tools := make([]PluginToolSummary, 0)
	if m != nil {
		for _, t := range m.Declared.Tools {
			if t.Name == "" || t.Name == "__truss_event" {
				continue
			}
			tools = append(tools, PluginToolSummary{Name: t.Name, Description: t.Description})
		}
	}
	return PluginSummary{PluginIdentity: id, Status: st, Tools: tools}
}

// PluginCatalogSummaries builds the list view for all installed records.
// Malformed manifests are still listed with empty tools so one bad plugin does
// not hide the rest of the catalog.
func PluginCatalogSummaries(records []registry.Record, statuses map[string]PluginRuntimeStatus) []PluginSummary {
	out := make([]PluginSummary, 0, len(records))
	for _, rec := range records {
		out = append(out, pluginSummaryFor(rec, statuses))
	}
	return out
}

// PluginCatalogDetail builds the describe view for one record. Unlike the list,
// a missing/corrupt manifest is an error because input schemas are required.
func PluginCatalogDetail(rec registry.Record, statuses map[string]PluginRuntimeStatus) (PluginDetail, error) {
	id, m := pluginIdentityAndManifest(rec)
	if m == nil {
		return PluginDetail{}, fmt.Errorf("插件清单缺失或损坏: %s (%s)", id.Plugin, rec.ID)
	}
	st := pluginRuntimeStatusFor(rec, id, statuses)
	tools := make([]PluginToolInfo, 0, len(m.Declared.Tools))
	for _, t := range m.Declared.Tools {
		if t.Name == "" || t.Name == "__truss_event" {
			continue
		}
		tools = append(tools, PluginToolInfo{
			Name:         t.Name,
			Description:  t.Description,
			InputSchema:  cloneRawJSON(t.InputSchema),
			OutputSchema: cloneRawJSON(t.OutputSchema),
			Capabilities: append([]string(nil), t.Capabilities...),
		})
	}
	return PluginDetail{PluginIdentity: id, Status: st, Tools: tools}, nil
}

func cloneRawJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	return append(json.RawMessage(nil), raw...)
}

// ResolvePluginRecord resolves a selector to one installed record:
// installation UUID, publisher/name[@version], name[@version], or a unique short name.
// It mirrors plugin_call's selector semantics while also accepting installation UUIDs.
func ResolvePluginRecord(records []registry.Record, selector string) (registry.Record, *manifest.Manifest, error) {
	sel := strings.TrimSpace(selector)
	if sel == "" {
		return registry.Record{}, nil, fmt.Errorf("%w: 需要安装记录 id、publisher/name、name 或 name@version", ErrPluginNotFound)
	}
	for _, rec := range records {
		if strings.EqualFold(rec.ID, sel) {
			m, _, err := manifest.Parse(rec.Manifest)
			if err != nil || m == nil {
				return registry.Record{}, nil, fmt.Errorf("插件清单缺失或损坏: %s (%s)", rec.Name, rec.ID)
			}
			return rec, m, nil
		}
	}
	key, version := sel, ""
	if i := strings.LastIndex(sel, "@"); i > 0 {
		key = strings.TrimSpace(sel[:i])
		version = strings.TrimSpace(sel[i+1:])
	}
	matches := []registry.Record{}
	for _, rec := range records {
		if version != "" && rec.Version != version {
			continue
		}
		if strings.EqualFold(manifest.PluginIDFrom(rec.Publisher, rec.Name), key) {
			matches = append(matches, rec)
		}
	}
	if len(matches) == 0 {
		for _, rec := range records {
			if version != "" && rec.Version != version {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(rec.Name), key) {
				matches = append(matches, rec)
			}
		}
	}
	if len(matches) == 0 {
		return registry.Record{}, nil, fmt.Errorf("%w: %q（用 plugin_list 或 truss plugin list 查看插件选择器）", ErrPluginNotFound, selector)
	}
	if len(matches) > 1 {
		labels := make([]string, 0, len(matches))
		for _, rec := range matches {
			labels = append(labels, fmt.Sprintf("%s@%s (%s)", manifest.PluginIDFrom(rec.Publisher, rec.Name), rec.Version, rec.ID))
		}
		sort.Strings(labels)
		return registry.Record{}, nil, fmt.Errorf("%w: %q 匹配到多条记录，请使用安装记录 id 或 publisher/name@version: %s", ErrPluginSelectorAmbiguous, selector, strings.Join(labels, ", "))
	}
	rec := matches[0]
	m, _, err := manifest.Parse(rec.Manifest)
	if err != nil || m == nil {
		return registry.Record{}, nil, fmt.Errorf("插件清单缺失或损坏: %s (%s)", rec.Name, rec.ID)
	}
	return rec, m, nil
}
