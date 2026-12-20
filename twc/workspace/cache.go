// 本文件（cache.go）：runs 缓存容量清理（runsCacheMaxBytes）。
//
// 只清理 runs/workflows/<run-id> 或 runs/rounds/<round-id> 的直接子目录，按 ModTime 从旧到新删；
// 活动 run/round 由调用方放进 preserve 集合，不删除非本命名空间的目录。
//
// truss: v2.4.0-beta.1
package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// CleanRunCache 把 dir 下各直接子目录的总字节压到 maxBytes 以内。maxBytes<=0 表示禁用。
// 返回删除目录数、释放字节数；剩余超限且全部是 preserve 项时正常返回（不删活动目录）。
func CleanRunCache(dir string, maxBytes int64, preserve map[string]bool) (removed int, freed int64, err error) {
	if maxBytes <= 0 {
		return 0, 0, nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	type candidate struct {
		name string
		size int64
		mod  time.Time
	}
	var list []candidate
	var total int64
	for _, e := range ents {
		info, ierr := e.Info()
		if ierr != nil {
			return removed, freed, ierr
		}
		if !e.IsDir() {
			continue
		}
		size, serr := runDirSize(filepath.Join(dir, e.Name()))
		if serr != nil {
			return removed, freed, serr
		}
		total += size
		list = append(list, candidate{name: e.Name(), size: size, mod: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].mod.Equal(list[j].mod) {
			return list[i].name < list[j].name
		}
		return list[i].mod.Before(list[j].mod)
	})
	cutoff := time.Now().Add(-5 * time.Minute)
	for total > maxBytes {
		picked := -1
		for i, c := range list {
			if preserve[c.name] || c.mod.After(cutoff) {
				continue
			}
			picked = i
			break
		}
		if picked < 0 {
			break // 只剩活动目录；不删正在使用的 run/round
		}
		c := list[picked]
		if rerr := os.RemoveAll(filepath.Join(dir, c.name)); rerr != nil {
			return removed, freed, rerr
		}
		total -= c.size
		removed++
		freed += c.size
		list = append(list[:picked], list[picked+1:]...)
	}
	return removed, freed, nil
}

func runDirSize(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		total += info.Size()
		return nil
	})
	return total, err
}
