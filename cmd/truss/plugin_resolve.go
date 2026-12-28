// 本文件（plugin_resolve.go）：`truss plugin open|close|uninstall` 的插件标识解析。
//
// 宿主 API 仍以安装记录 UUID 为主键；CLI 在调用前用 `/v1/plugins` 解析
// `publisher/name`、唯一短名和可选的 `@version`，避免用户只拿到 UUID 才能操作。
//
// truss: v2.7.2-alpha

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

type pluginListEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
}

func fetchPluginList(ctx context.Context, client *hostHTTP) ([]pluginListEntry, error) {
	status, raw, err := client.request(ctx, http.MethodGet, "/v1/plugins", nil, "")
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("读取插件列表失败: HTTP %d %s", status, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Plugins []pluginListEntry `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析插件列表失败: %w", err)
	}
	return out.Plugins, nil
}

func pluginSelectorKey(p pluginListEntry) string {
	if strings.TrimSpace(p.Publisher) != "" {
		return strings.TrimSpace(p.Publisher) + "/" + strings.TrimSpace(p.Name)
	}
	return strings.TrimSpace(p.Name)
}

// resolvePluginSelector 把 UUID / publisher/name / 唯一短名 / name@version 解析成安装记录 ID。
func resolvePluginSelector(plugins []pluginListEntry, arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Errorf("插件标识不能为空")
	}
	for _, p := range plugins {
		if p.ID == arg {
			return p.ID, nil
		}
	}
	key, version := arg, ""
	if i := strings.LastIndex(arg, "@"); i > 0 {
		key, version = arg[:i], arg[i+1:]
	}
	var matches []pluginListEntry
	for _, p := range plugins {
		if version != "" && p.Version != version {
			continue
		}
		if strings.EqualFold(pluginSelectorKey(p), key) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		for _, p := range plugins {
			if version != "" && p.Version != version {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(p.Name), key) {
				matches = append(matches, p)
			}
		}
	}
	if len(matches) == 1 {
		return matches[0].ID, nil
	}
	if len(matches) > 1 {
		labels := make([]string, 0, len(matches))
		for _, p := range matches {
			labels = append(labels, pluginSelectorKey(p)+"@"+p.Version+" ("+p.ID+")")
		}
		sort.Strings(labels)
		return "", fmt.Errorf("插件 %q 匹配到多个已安装记录，请使用 UUID 或 publisher/name@version: %s", arg, strings.Join(labels, ", "))
	}
	return "", fmt.Errorf("未找到已安装插件 %q（可用 truss plugin list 查看）", arg)
}
