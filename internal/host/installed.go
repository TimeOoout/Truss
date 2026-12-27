// 本文件（installed.go）：Host 读取已安装插件清单与产物哈希校验（CR-206）。
//
// truss: v2.5.8-alpha
package host

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

// LoadInstalled 读出全部已安装插件，并建立 publisher/name → 数据/产物目录 的映射。
func LoadInstalled(reg *registry.Registry) (
	[]*manifest.Manifest, map[string]string, map[string]string, error,
) {
	recs := reg.List()
	manifests := make([]*manifest.Manifest, 0, len(recs))
	dirs := make(map[string]string, len(recs))
	pluginDirs := make(map[string]string, len(recs))

	for _, rec := range recs {
		var m manifest.Manifest
		if err := json.Unmarshal(rec.Manifest, &m); err != nil {
			return nil, nil, nil, fmt.Errorf("清单 %s 损坏: %w", rec.ID, err)
		}
		pluginBase := filepath.Join(reg.Root(), ".plugin", rec.Dir)
		if rec.Hash != "" {
			raw, herr := os.ReadFile(filepath.Join(pluginBase, rec.Entry))
			if herr != nil {
				return nil, nil, nil, fmt.Errorf("读取已安装产物 %s 失败: %w", rec.Name, herr)
			}
			sum := sha256.Sum256(raw)
			if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, rec.Hash) {
				return nil, nil, nil, fmt.Errorf("已安装产物 %s 哈希不匹配（可能被替换）: got %s want %s", rec.Name, got, rec.Hash)
			}
		}
		for name, want := range rec.FileHashes {
			raw, herr := os.ReadFile(filepath.Join(pluginBase, name))
			if herr != nil {
				return nil, nil, nil, fmt.Errorf("读取已安装文件 %s/%s 失败: %w", rec.Name, name, herr)
			}
			sum := sha256.Sum256(raw)
			if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, want) {
				return nil, nil, nil, fmt.Errorf("已安装文件 %s/%s 哈希不匹配（可能被替换）", rec.Name, name)
			}
		}
		manifests = append(manifests, &m)
		key := manifest.PluginID(&m)
		dirs[key] = reg.DataDir(rec)
		pluginDirs[key] = filepath.Join(reg.Root(), ".plugin", rec.Dir)
	}
	return manifests, dirs, pluginDirs, nil
}
