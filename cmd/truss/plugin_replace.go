// 本文件（plugin_replace.go）：`truss plugin install --replace` 的同版本重装。
//
// 注册表把“同一 publisher/name@version 再次安装”视为重复（M-016）。
// 本地迭代需要覆盖同版本包时，显式 `--replace` 才先卸载已安装记录再重试，
// 不做隐式覆盖；数据目录保留（卸载默认不清数据）。
//
// truss: v2.7.2-alpha

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type zipPluginIdentity struct {
	Publisher string
	Name      string
	Version   string
}

func readZipPluginIdentity(raw []byte) (zipPluginIdentity, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return zipPluginIdentity{}, fmt.Errorf("不是合法 zip: %w", err)
	}
	for _, f := range zr.File {
		if f.Name != "manifest.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return zipPluginIdentity{}, err
		}
		data, rerr := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		if rerr != nil {
			return zipPluginIdentity{}, rerr
		}
		var m struct {
			Declared struct {
				Publisher string `json:"publisher"`
				Name      string `json:"name"`
				Version   string `json:"version"`
			} `json:"declared"`
		}
		if err := json.Unmarshal(trimUTF8BOM(data), &m); err != nil {
			return zipPluginIdentity{}, fmt.Errorf("manifest.json 解析失败: %w", err)
		}
		if m.Declared.Name == "" || m.Declared.Version == "" {
			return zipPluginIdentity{}, fmt.Errorf("manifest.json 缺少 name/version")
		}
		return zipPluginIdentity{Publisher: strings.ToLower(strings.TrimSpace(m.Declared.Publisher)), Name: m.Declared.Name, Version: m.Declared.Version}, nil
	}
	return zipPluginIdentity{}, fmt.Errorf("zip 中缺少 manifest.json")
}

// replaceSameVersion 只删除与待安装 zip 同 publisher/name/version 的那条记录，
// 然后重新走正常安装路径（仍会重新过 Gate、激活与响应处理）。
func replaceSameVersion(ctx context.Context, client *hostHTTP, rawZip []byte) (int, []byte, error) {
	info, err := readZipPluginIdentity(rawZip)
	if err != nil {
		return 0, nil, err
	}
	plugins, err := fetchPluginList(ctx, client)
	if err != nil {
		return 0, nil, err
	}
	var match *pluginListEntry
	for i := range plugins {
		p := &plugins[i]
		if p.Name != info.Name || p.Version != info.Version || !strings.EqualFold(strings.TrimSpace(p.Publisher), info.Publisher) {
			continue
		}
		if match != nil {
			return 0, nil, fmt.Errorf("找到多条同版本记录，请先使用 UUID 卸载后重装")
		}
		match = p
	}
	if match == nil {
		return 0, nil, fmt.Errorf("未找到已安装的 %s@%s，无法执行 --replace", pluginSelectorKey(pluginListEntry{Name: info.Name, Publisher: info.Publisher}), info.Version)
	}
	delStatus, delRaw, err := client.request(ctx, http.MethodDelete, "/v1/plugins/"+url.PathEscape(match.ID), nil, "")
	if err != nil {
		return 0, nil, fmt.Errorf("卸载旧记录失败: %w", err)
	}
	if delStatus < 200 || delStatus >= 300 {
		return 0, nil, fmt.Errorf("卸载旧记录失败: HTTP %d %s", delStatus, strings.TrimSpace(string(delRaw)))
	}
	return client.request(ctx, http.MethodPost, "/v1/plugins/install", rawZip, "application/zip")
}
