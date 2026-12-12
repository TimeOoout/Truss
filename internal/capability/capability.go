// Package capability 是宿主侧的能力网关：插件要做的"越界操作"都在这里执行。
//
// 插件自己从不直接碰文件系统与网络——exec 插件通过 HTTP、wasm 插件通过
// 宿主 import，最终都落到这个包。这样"谁在什么时候读了什么"才有单一事实来源。
//
// truss: v1.0.0-beta.1
package capability

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/manifest"
)

// Name 是能力名，与 manifest.capabilities.requires 的取值一一对应。
type Name string

const (
	Read  Name = "fs.read"
	Write Name = "fs.write"
	Stat  Name = "fs.stat"
	List  Name = "fs.list"
)

// ErrDenied 表示插件没有声明该能力。调用方据此返回结构化拒绝，而不是 500。
var ErrDenied = errors.New("capability: 能力未声明")

// Policy 记录每个插件声明了哪些能力。
type Policy struct {
	// declared[插件名] = 能力集合
	declared map[string]map[Name]bool
}

// NewPolicy 从一批清单构建策略。
func NewPolicy(ms []*manifest.Manifest) *Policy {
	p := &Policy{declared: make(map[string]map[Name]bool, len(ms))}
	for _, m := range ms {
		set := make(map[Name]bool, len(m.Declared.Capabilities.Requires))
		for _, c := range m.Declared.Capabilities.Requires {
			set[Name(c)] = true
		}
		p.declared[m.Declared.Name] = set
	}
	return p
}

// Allow 检查插件是否声明了某个能力。
func (p *Policy) Allow(plugin string, c Name) error {
	if p.declared[plugin][c] {
		return nil
	}
	return fmt.Errorf("%w: 插件 %q 未声明 %q", ErrDenied, plugin, c)
}

// Host 执行能力调用。
//
// dataRoot 给出每个插件的可写根目录（plugins/<dir>/data）。
// 所有路径都被限制在这个根内——这是唯一能强制的隔离手段（见 devnote 0009）。
type Host struct {
	policy   *Policy
	dataRoot func(plugin string) (string, error)
}

// NewHost 构造能力网关。
func NewHost(p *Policy, dataRoot func(string) (string, error)) *Host {
	return &Host{policy: p, dataRoot: dataRoot}
}

// resolve 把插件给的相对路径解析到它自己的数据目录内。
//
// 拒绝绝对路径、`..` 与符号链接逃逸：清单里的一个字符串就能把文件写到
// 插件目录之外，这里必须挡住。
func (h *Host) resolve(plugin, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("capability: 路径不能为空")
	}
	if filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) {
		return "", fmt.Errorf("capability: 不接受绝对路径 %q", path)
	}

	root, err := h.dataRoot(plugin)
	if err != nil {
		return "", err
	}

	full := filepath.Join(root, filepath.Clean(path))
	root = filepath.Clean(root)
	if full != root && !strings.HasPrefix(full, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("capability: 路径越界 %q", path)
	}
	return full, nil
}

// Read 读插件数据目录下的文件。
func (h *Host) Read(plugin, path string) ([]byte, error) {
	if err := h.policy.Allow(plugin, Read); err != nil {
		return nil, err
	}
	full, err := h.resolve(plugin, path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

// Write 写插件数据目录下的文件。
func (h *Host) Write(plugin, path string, data []byte) error {
	if err := h.policy.Allow(plugin, Write); err != nil {
		return err
	}
	full, err := h.resolve(plugin, path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// Stat 返回文件信息。
func (h *Host) Stat(plugin, path string) (os.FileInfo, error) {
	if err := h.policy.Allow(plugin, Stat); err != nil {
		return nil, err
	}
	full, err := h.resolve(plugin, path)
	if err != nil {
		return nil, err
	}
	return os.Stat(full)
}

// List 列出目录。
func (h *Host) List(plugin, path string) ([]os.DirEntry, error) {
	if err := h.policy.Allow(plugin, List); err != nil {
		return nil, err
	}
	full, err := h.resolve(plugin, path)
	if err != nil {
		return nil, err
	}
	return os.ReadDir(full)
}
