// 本文件（builtin_bundles.go）：第一方内嵌插件 bundle 的名称、运行时 Python 打包（M31）。
//
// 单 exe 不带仓库 checkout 时，`truss plugin install --builtin <id>` 从内嵌源码现场组装
// 与 `truss build --target=python` 相同格式的插件 zip，再走宿主 /v1/plugins/install。
//
// truss: v2.5.1-alpha
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/platform/build"
	"github.com/TimeOoout/truss/sdk/python"
	firstparty "github.com/TimeOoout/truss/truss-plugins"
)

var builtinBundleDirs = map[string]string{
	"dev-workflow":  "timeooout-dev-workflow",
	"site-workflow": "timeooout-site-workflow",
	"cr-ledger":     "timeooout-cr-ledger",
}

func builtinBundleIDs() []string {
	out := make([]string, 0, len(builtinBundleDirs))
	for id := range builtinBundleDirs {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func builtinBundleZip(id string) ([]byte, error) {
	id = strings.TrimSpace(id)
	dir, ok := builtinBundleDirs[id]
	if !ok {
		return nil, fmt.Errorf("没有内嵌 bundle %q（可用: %s）", id, strings.Join(builtinBundleIDs(), ", "))
	}
	meta, err := firstparty.FS.ReadFile(dir + "/plugin.json")
	if err != nil {
		return nil, err
	}
	entry, err := firstparty.FS.ReadFile(dir + "/plugin.py")
	if err != nil {
		return nil, err
	}
	extra := map[string][]byte{}
	ents, err := fs.ReadDir(firstparty.FS, dir)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		if e.IsDir() || e.Name() == "plugin.py" || !strings.HasSuffix(e.Name(), ".py") {
			continue
		}
		raw, rerr := firstparty.FS.ReadFile(dir + "/" + e.Name())
		if rerr != nil {
			return nil, rerr
		}
		extra[e.Name()] = raw
	}
	if _, ok := extra["truss_sdk.py"]; !ok {
		extra["truss_sdk.py"] = pysdk.SDK
	}
	_, archive, err := build.AssembleWithFiles(meta, entry, build.TargetPython, "python", nil, extra)
	if err != nil {
		return nil, fmt.Errorf("打包内嵌 bundle %s 失败: %w", id, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["manifest.json"] || !names["plugin.py"] || !names["truss_sdk.py"] {
		return nil, fmt.Errorf("内嵌 bundle %s 的 zip 缺少 manifest.json/plugin.py/truss_sdk.py", id)
	}
	return archive, nil
}
