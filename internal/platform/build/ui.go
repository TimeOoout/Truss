// 本文件（ui.go）：把插件声明的静态 Web UI 收集进同一个插件 zip（0096）。
//
// truss: v2.6.2-alpha

package build

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

const maxUIBytes = 32 << 20

func collectUIFiles(dir string, metaRaw []byte) (map[string][]byte, error) {
	var meta struct {
		UI *manifest.UISpec `json:"ui"`
	}
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		return nil, nil
	}
	if meta.UI == nil {
		return nil, nil
	}
	if err := meta.UI.Validate(); err != nil {
		return nil, fmt.Errorf("build: ui 配置非法: %w", err)
	}
	entry := filepath.Join(dir, filepath.FromSlash(meta.UI.Entry))
	st, err := os.Lstat(entry)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("build: ui.entry 不存在或不是普通文件: %s", meta.UI.Entry)
	}
	root := filepath.Join(dir, filepath.FromSlash(meta.UI.Dir()))
	files := map[string][]byte{}
	total := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("build: UI 目录不允许符号链接: %s", p)
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		name := filepath.ToSlash(rel)
		if !meta.UI.AllowsFile(name) {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		total += len(data)
		if total > maxUIBytes {
			return fmt.Errorf("build: UI 静态文件总量超过 %d 字节", maxUIBytes)
		}
		files[name] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, ok := files[meta.UI.Entry]; !ok {
		return nil, fmt.Errorf("build: ui.entry 未收集到: %s", meta.UI.Entry)
	}
	// Ensure the declared entry exists before accepting the bundle.
	if _, ok := files[strings.TrimPrefix(meta.UI.Entry, "./")]; !ok {
		return nil, fmt.Errorf("build: ui.entry 不存在: %s", meta.UI.Entry)
	}
	return files, nil
}
