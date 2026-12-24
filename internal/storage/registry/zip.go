// 本文件（zip.go）：解析插件包（zip），提取清单与产物。
//
// 只按已知文件名读取、不解压到磁盘，同时拒绝 ../ 与绝对路径——将来若改成解压，这些名字就是 zip-slip 漏洞。
//
// truss: v1.0.9-beta.5

package registry

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// 安装包的大小上限。zip 炸弹的原理是「压缩后很小、解压后极大」，
// 所以限制的是**解压后**读取的字节数，而不只是压缩包大小。
const (
	maxArchiveBytes = 64 << 20 // 压缩包本身
	maxEntryBytes   = 32 << 20 // 单个文件解压后
)

// ErrBadPackage 表示安装包结构不合法。
//
// 单独定义一个错误，是为了让 HTTP 层能把它映射成 400（请求问题），
// 而不是 500（服务端问题）。
var ErrBadPackage = errors.New("registry: 安装包不合法")

// InstallZip 解析插件包并安装。
//
// v1 的包结构很简单，一个包只装一个插件：
//
//	manifest.json   必需，插件清单
//	<产物>          文件名由清单的 runtime 决定（native 取 entry，external 取 command 的 basename）
//
// 组件包（一个包装多个插件）是 M13 的事，这里不预留复杂度。
func (r *Registry) InstallZip(raw []byte) ([]Record, error) {
	pkg, err := parsePackage(raw)
	if err != nil {
		return nil, err
	}
	return r.Install([]Package{pkg})
}

// parsePackage 从 zip 字节里解析出一个安装包。
func parsePackage(raw []byte) (Package, error) {
	if len(raw) == 0 {
		return Package{}, fmt.Errorf("%w: 空文件", ErrBadPackage)
	}
	if len(raw) > maxArchiveBytes {
		return Package{}, fmt.Errorf("%w: 压缩包超过 %d 字节", ErrBadPackage, maxArchiveBytes)
	}

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return Package{}, fmt.Errorf("%w: 不是合法的 zip: %v", ErrBadPackage, err)
	}

	// 第一遍：只读 manifest.json。
	// 产物文件名要等清单解析完才知道，所以得扫两遍。
	var manifestRaw []byte
	for _, f := range zr.File {
		if err := checkZipName(f.Name); err != nil {
			return Package{}, err
		}
		if f.Name != "manifest.json" {
			continue
		}
		manifestRaw, err = readZipFile(f, maxEntryBytes)
		if err != nil {
			return Package{}, err
		}
	}
	if manifestRaw == nil {
		return Package{}, fmt.Errorf("%w: 缺少 manifest.json", ErrBadPackage)
	}

	m, _, err := manifest.Parse(manifestRaw)
	if err != nil {
		// 解析失败也是一类"可自修"的问题：带上规则 ID 与结构化诊断（CR-064）。
		return Package{}, &RejectedError{Violations: []manifest.Violation{{
			RuleID:   manifest.RuleParse,
			Severity: manifest.SeverityError,
			Path:     "manifest.json",
			Message:  err.Error(),
		}}}
	}

	entryName, err := entryPath(m)
	if err != nil {
		return Package{}, err
	}

	// 第二遍：读产物。
	var entry []byte
	for _, f := range zr.File {
		if f.Name != entryName {
			continue
		}
		entry, err = readZipFile(f, maxEntryBytes)
		if err != nil {
			return Package{}, err
		}
	}
	if entry == nil {
		return Package{}, fmt.Errorf("%w: 缺少产物文件 %q", ErrBadPackage, entryName)
	}

	pkg := Package{Manifest: m, Entry: entry, Files: map[string][]byte{}}
	if m.Declared.Mode == manifest.ModePython {
		// Python 插件可带同目录的附加脚本（如 sdk 文件 truss_sdk.py）：只接受 flat 单层 .py，总量限 32 MiB。
		total := 0
		for _, f := range zr.File {
			if f.Name == "manifest.json" || f.Name == entryName || !strings.HasSuffix(f.Name, ".py") || strings.Contains(f.Name, "/") {
				continue
			}
			data, err := readZipFile(f, maxEntryBytes)
			if err != nil {
				return Package{}, err
			}
			total += len(data)
			if total > maxEntryBytes {
				return Package{}, fmt.Errorf("%w: python 附加脚本总量超过 %d 字节", ErrBadPackage, maxEntryBytes)
			}
			pkg.Files[f.Name] = data
		}
	}
	if m.Declared.UI != nil {
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || !m.Declared.UI.AllowsFile(f.Name) {
				continue
			}
			data, err := readZipFile(f, maxEntryBytes)
			if err != nil {
				return Package{}, err
			}
			pkg.Files[f.Name] = data
		}
		if _, ok := pkg.Files[m.Declared.UI.Entry]; !ok {
			return Package{}, fmt.Errorf("%w: 缺少 ui.entry 文件 %q", ErrBadPackage, m.Declared.UI.Entry)
		}
	}
	return pkg, nil
}

// checkZipName 拦截路径穿越与绝对路径。
//
// 即便当前实现只按名字精确读取、不会真的解压到磁盘，也要在这里拦——
// 将来如果有人改成"解压到目录"，这些名字就是 zip-slip 漏洞。
func checkZipName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: 空的文件名", ErrBadPackage)
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return fmt.Errorf("%w: 非法路径 %q", ErrBadPackage, name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return fmt.Errorf("%w: 路径穿越 %q", ErrBadPackage, name)
		}
	}
	return nil
}

// readZipFile 限长读取一个 zip 条目。
func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: 打开 %q 失败: %v", ErrBadPackage, f.Name, err)
	}
	defer rc.Close()

	// 多读一个字节用来判断是否超限。
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 %q 失败: %v", ErrBadPackage, f.Name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %q 解压后超过 %d 字节", ErrBadPackage, f.Name, limit)
	}
	return data, nil
}
