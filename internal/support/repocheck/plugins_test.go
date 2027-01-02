// 本文件（plugins_test.go）：校验仓库 project.json 声明的插件版本与 truss-plugins/ 源清单一致。
//
// 背景：宿主实际加载的是已安装插件副本；源码升级后如果只改源码、不升 plugin.json/project.json，
// default workflow 可能用到旧副本。这里先保证仓库内的声明与源清单本身就是同步的。
//
// truss: v2.7.11-alpha

package repocheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRepoProjectPluginVersionsMatchSources(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Plugins map[string]struct {
			Version string `json:"version"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatalf("truss.project/project.json 非法: %v", err)
	}
	sources := map[string]string{}
	dirs, err := os.ReadDir(filepath.Join(root, "truss-plugins"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		manifestPath := filepath.Join(root, "truss-plugins", dir.Name(), "plugin.json")
		manifestRaw, rerr := os.ReadFile(manifestPath)
		if rerr != nil {
			continue
		}
		var manifest struct {
			Name      string `json:"name"`
			Version   string `json:"version"`
			Publisher string `json:"publisher"`
		}
		if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
			t.Errorf("%s: plugin.json 非法: %v", manifestPath, err)
			continue
		}
		if manifest.Name == "" || manifest.Version == "" || manifest.Publisher == "" {
			t.Errorf("%s: plugin.json 缺 name/version/publisher", manifestPath)
			continue
		}
		sources[manifest.Publisher+"/"+manifest.Name] = manifest.Version
	}
	for pluginID, declared := range project.Plugins {
		sourceVersion, ok := sources[pluginID]
		if !ok {
			t.Errorf("project.json 声明了 %s，但 truss-plugins/ 下找不到对应 plugin.json", pluginID)
			continue
		}
		if declared.Version != sourceVersion {
			t.Errorf("%s: project.json 版本=%q 与源 plugin.json 版本=%q 不一致", pluginID, declared.Version, sourceVersion)
		}
	}
}
