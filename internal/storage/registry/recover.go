// 本文件（recover.go）：从 <root>/.plugin 的 manifest.json 恢复安装记录（011）。
//
// 触发条件：index.json 缺失或 records 为空，但 .plugin 下还有可用插件目录。
// 恢复只信任磁盘上的清单与产物：校验目录布局、清单结构、入口存在与清单声明的产物哈希，
// 跳过半装/损坏目录并记录原因；多个版本并存时保留最高版本。重建后原子写回 index.json。
//
// truss: v2.7.4-alpha

package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// RecoveryIssue 是恢复时跳过的一个目录或清单。
type RecoveryIssue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Recovery 是一次 Open 的恢复结果，供启动日志与测试读取。
type Recovery struct {
	Rebuilt   bool            `json:"rebuilt"`
	Recovered int             `json:"recovered"`
	Skipped   []RecoveryIssue `json:"skipped,omitempty"`
}

// Recovery 返回本次打开注册表时的恢复结果。
func (r *Registry) Recovery() Recovery {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.recovery
	out.Skipped = append([]RecoveryIssue(nil), r.recovery.Skipped...)
	return out
}

type recoveryCandidate struct {
	record  Record
	version manifest.Version
}

// recoverFromPlugins 扫描 .plugin 重建记录；没有可恢复插件时不写 index.json。
func (r *Registry) recoverFromPlugins() error {
	pluginsRoot := filepath.Join(r.root, pluginsDir)
	var issues []RecoveryIssue
	var candidates []recoveryCandidate

	err := filepath.WalkDir(pluginsRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if p == pluginsRoot {
				return walkErr
			}
			rel, rerr := filepath.Rel(pluginsRoot, p)
			if rerr != nil {
				rel = p
			}
			issues = append(issues, RecoveryIssue{
				Path:   path.Join(pluginsDir, filepath.ToSlash(rel)),
				Reason: "读取失败: " + walkErr.Error(),
			})
			return nil
		}
		if d.IsDir() || d.Name() != "manifest.json" {
			return nil
		}
		relDir, rerr := filepath.Rel(pluginsRoot, filepath.Dir(p))
		if rerr != nil {
			issues = append(issues, RecoveryIssue{
				Path:   path.Join(pluginsDir, d.Name()),
				Reason: "无法计算相对目录: " + rerr.Error(),
			})
			return nil
		}
		relSlash := filepath.ToSlash(relDir)
		rec, ver, reason := recoverOne(pluginsRoot, relSlash, p)
		if reason != "" {
			issues = append(issues, RecoveryIssue{
				Path:   path.Join(pluginsDir, relSlash),
				Reason: reason,
			})
			return nil
		}
		candidates = append(candidates, recoveryCandidate{record: rec, version: ver})
		return nil
	})
	if err != nil {
		return fmt.Errorf("registry: 扫描 %s 失败: %w", pluginsDir, err)
	}

	// 同一 publisher/name 是升级车道：崩溃可能留下多个版本目录，只保留最高版本。
	groups := map[string][]recoveryCandidate{}
	for _, c := range candidates {
		key := c.record.Publisher + "\x00" + c.record.Name
		groups[key] = append(groups[key], c)
	}
	records := make([]Record, 0, len(groups))
	for _, list := range groups {
		sort.Slice(list, func(i, j int) bool {
			if cmp := list[i].version.Compare(list[j].version); cmp != 0 {
				return cmp > 0
			}
			return list[i].record.Dir > list[j].record.Dir
		})
		chosen := list[0]
		records = append(records, chosen.record)
		for _, skipped := range list[1:] {
			issues = append(issues, RecoveryIssue{
				Path:   path.Join(pluginsDir, skipped.record.Dir),
				Reason: fmt.Sprintf("同一插件存在多个安装目录，已保留 %s，跳过 %s", chosen.record.Version, skipped.record.Version),
			})
		}
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].Publisher != records[j].Publisher {
			return records[i].Publisher < records[j].Publisher
		}
		if records[i].Name != records[j].Name {
			return records[i].Name < records[j].Name
		}
		return records[i].Version < records[j].Version
	})

	r.recovery = Recovery{Rebuilt: len(records) > 0, Recovered: len(records), Skipped: issues}
	if len(records) == 0 {
		return nil
	}
	r.records = records
	if err := r.saveLocked(); err != nil {
		return fmt.Errorf("registry: 重建索引写回失败: %w", err)
	}
	return nil
}

// recoverOne 从单个插件目录的 manifest.json 重建 Record；reason 非空表示跳过。
func recoverOne(pluginsRoot, relDir, manifestPath string) (Record, manifest.Version, string) {
	var zero manifest.Version
	pluginDir := filepath.Join(pluginsRoot, filepath.FromSlash(relDir))
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return Record{}, zero, fmt.Sprintf("读取清单失败: %v", err)
	}
	m, vs, err := manifest.Parse(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if err != nil {
		return Record{}, zero, fmt.Sprintf("清单无法解析: %v", err)
	}
	if m == nil {
		return Record{}, zero, "清单为空"
	}
	for _, v := range vs {
		if v.Severity == manifest.SeverityError {
			return Record{}, zero, fmt.Sprintf("清单不合法: [%s] %s", v.RuleID, v.Message)
		}
	}

	pub := strings.ToLower(strings.TrimSpace(m.Declared.Publisher))
	expected := pluginDirName(pub, m.Declared.Name, m.Declared.Version)
	if !strings.EqualFold(path.Clean(relDir), expected) {
		return Record{}, zero, fmt.Sprintf("目录布局与清单不一致（期望 %s/%s）", pluginsDir, expected)
	}

	entry, err := entryPath(m)
	if err != nil {
		return Record{}, zero, err.Error()
	}
	entryPathOnDisk := filepath.Join(pluginDir, entry)
	info, err := os.Stat(entryPathOnDisk)
	if err != nil {
		return Record{}, zero, fmt.Sprintf("缺少入口产物 %s: %v", entry, err)
	}
	if info.IsDir() {
		return Record{}, zero, fmt.Sprintf("入口产物 %s 不是文件", entry)
	}
	entryRaw, err := os.ReadFile(entryPathOnDisk)
	if err != nil {
		return Record{}, zero, fmt.Sprintf("读取入口产物失败: %v", err)
	}
	sum := hashHex(entryRaw)
	if obs := m.Observed; obs != nil && obs.Artifact.SHA256 != "" && !strings.EqualFold(obs.Artifact.SHA256, sum) {
		return Record{}, zero, fmt.Sprintf("产物哈希与清单声明不一致（清单 %s，实际 %s）", obs.Artifact.SHA256, sum)
	}
	ver, err := manifest.ParseVersion(m.Declared.Version)
	if err != nil {
		return Record{}, zero, err.Error()
	}

	hashes := map[string]string{entry: sum, "manifest.json": hashHex(raw)}
	// Python 的附加脚本是 flat .py；__pycache__ 等运行期产物不纳入校验。
	if m.Declared.Mode == manifest.ModePython {
		ents, rerr := os.ReadDir(pluginDir)
		if rerr == nil {
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				if name == entry || !strings.HasSuffix(strings.ToLower(name), ".py") {
					continue
				}
				body, ferr := os.ReadFile(filepath.Join(pluginDir, name))
				if ferr != nil {
					return Record{}, zero, fmt.Sprintf("读取附加脚本 %s 失败: %v", name, ferr)
				}
				hashes[name] = hashHex(body)
			}
		}
	}
	// UI 静态目录下的文件属于安装包内容；缺失/不可读时不阻塞恢复（entry 已单独校验）。
	if ui := m.Declared.UI; ui != nil && ui.Validate() == nil {
		uiRoot := filepath.Join(pluginDir, filepath.FromSlash(ui.Dir()))
		_ = filepath.WalkDir(uiRoot, func(fp string, d fs.DirEntry, werr error) error {
			if werr != nil || d == nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(pluginDir, fp)
			if rerr != nil {
				return nil
			}
			body, rerr := os.ReadFile(fp)
			if rerr != nil {
				return nil
			}
			hashes[filepath.ToSlash(rel)] = hashHex(body)
			return nil
		})
	}

	installedAt := time.Now().UTC()
	if st, serr := os.Stat(manifestPath); serr == nil {
		installedAt = st.ModTime().UTC()
	}
	id, err := newUUIDv7(time.Now())
	if err != nil {
		return Record{}, zero, err.Error()
	}
	return Record{
		ID:          id,
		Name:        m.Declared.Name,
		Version:     m.Declared.Version,
		Publisher:   pub,
		Dir:         relDir,
		Entry:       entry,
		Hash:        sum,
		FileHashes:  hashes,
		InstalledAt: installedAt,
		Manifest:    json.RawMessage(append([]byte(nil), raw...)),
	}, ver, ""
}
