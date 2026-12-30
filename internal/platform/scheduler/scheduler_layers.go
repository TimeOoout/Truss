// 本文件（scheduler_layers.go）：0112 拆分自 scheduler.go。
//
// truss: v2.7.9-alpha

package scheduler

import (
	"fmt"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func blockedByDeps(ms []*manifest.Manifest) map[string]string {
	blocked := map[string]string{}
	type cand struct {
		id  string
		ver manifest.Version
	}
	byName := map[string][]cand{}
	for _, m := range ms {
		v, err := manifest.ParseVersion(m.Declared.Version)
		if err != nil {
			continue
		}
		id := manifest.NodeIDFor(m)
		byName[m.Declared.Name] = append(byName[m.Declared.Name], cand{id: id, ver: v})
		if pid := manifest.PluginID(m); pid != m.Declared.Name {
			byName[pid] = append(byName[pid], cand{id: id, ver: v})
		}
	}
	for {
		changed := false
		for _, m := range ms {
			id := manifest.NodeIDFor(m)
			if _, ok := blocked[id]; ok {
				continue
			}
			for _, dep := range m.Declared.Dependencies.Hard {
				r, err := manifest.ParseRange(dep.VersionRange)
				if err != nil {
					continue
				}
				ok := false
				for _, c := range byName[dep.Name] {
					if !r.Contains(c.ver) {
						continue
					}
					if _, b := blocked[c.id]; b {
						continue
					}
					ok = true
					break
				}
				if !ok {
					blocked[id] = fmt.Sprintf("激活检查失败：硬依赖 %q（%s）未安装或版本不满足", dep.Name, dep.VersionRange)
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	return blocked
}

// findByNodeID 在清单集合里找 id 对应的那一份。
func findByNodeID(ms []*manifest.Manifest, id string) *manifest.Manifest {
	for _, m := range ms {
		if manifest.NodeIDFor(m) == id {
			return m
		}
	}
	return nil
}
