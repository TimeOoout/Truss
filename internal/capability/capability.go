// Package capability 是宿主侧的能力网关：插件要做的"越界操作"都在这里执行。
//
// 插件自己从不直接碰文件系统与网络——exec 插件通过 HTTP、wasm 插件通过
// 宿主 import，最终都落到这个包。这样"谁在什么时候读了什么"才有单一事实来源。
//
// 本文件（capability.go）：宿主能力网关：策略校验与数据目录内的文件操作。
//
// truss: v2.0.0-alpha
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

// maxIOSize 是单次读写的上限。插件是不可信代码，
// 不能让它一次读走/写入一个 GB 级文件。
const maxIOSize = 16 << 20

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

// checkAncestor 检查最近的已存在祖先目录是否仍在数据目录内。
//
// 写入新文件时目标还不存在，EvalSymlinks 无从解析；但父目录可能是
// junction / 符号链接，必须先解析它。
func (h *Host) checkAncestor(plugin, dir string) error {
	for {
		if _, err := os.Lstat(dir); err == nil {
			return h.checkReal(plugin, dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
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
	if err := h.checkReal(plugin, full); err != nil {
		return nil, err
	}

	fi, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxIOSize {
		return nil, fmt.Errorf("capability: 文件超过 %d 字节上限", maxIOSize)
	}
	return os.ReadFile(full)
}

// Write 写插件数据目录下的文件。
func (h *Host) Write(plugin, path string, data []byte) error {
	if err := h.policy.Allow(plugin, Write); err != nil {
		return err
	}
	if len(data) > maxIOSize {
		return fmt.Errorf("capability: 写入超过 %d 字节上限", maxIOSize)
	}
	full, err := h.resolve(plugin, path)
	if err != nil {
		return err
	}
	// 建目录之前先检查已存在的最近祖先：否则 MkdirAll 会顺着 junction 在外部建目录。
	if err := h.checkAncestor(plugin, filepath.Dir(full)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// 目录建好之后再查一次：父目录本身可能就是链接；
	// 目标文件若是符号链接，也要在这里被拦住（CR-055）。
	if err := h.checkReal(plugin, filepath.Dir(full)); err != nil {
		return err
	}
	if err := h.checkReal(plugin, full); err != nil {
		return err
	}
	// 检查与写入之间存在 TOCTOU 窗口（审计 B4）：exec 插件与宿主同用户，
	// 无法靠标准库消除；这里只保证"检查时刻合法"，不是内核级强制。
	// 真正的强制隔离由 wasm 运行时承担（M10）。
	return os.WriteFile(full, data, 0o644)
}

// checkReal 解析符号链接后重新确认仍在插件数据目录内。
//
// 只做字符串前缀检查挡不住 `data/link -> /etc`：路径本身合法，
// 解析之后才跑出根目录。
func (h *Host) checkReal(plugin, full string) error {
	root, err := h.dataRoot(plugin)
	if err != nil {
		return err
	}
	// 逐段检查：任何一级是符号链接 / junction 都拒绝。
	//
	// 不用 EvalSymlinks 判：Windows 上 ERROR_PATH_NOT_FOUND 会被映射成
	// fs.ErrNotExist，junction 恰好走"不存在就放行"的分支（验收实测）。
	rel, err := filepath.Rel(root, full)
	// 只有"真的往上走"才算越界；`..hidden.txt` 这种文件名是合法的（CR-055）。
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("capability: 路径不在数据目录内: %q", full)
	}

	cur := root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // 尾部还不存在，前面的段都已确认过
			}
			return fmt.Errorf("capability: 无法检查 %q: %w", cur, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("capability: 路径经过符号链接 %q", cur)
		}
		// Windows 的 junction 不是 ModeSymlink，只能问 Win32 的重解析点属性。
		if rp, err := hasReparsePoint(cur); err != nil {
			return fmt.Errorf("capability: 无法检查 %q 的重解析点: %w", cur, err)
		} else if rp {
			return fmt.Errorf("capability: 路径经过重解析点（junction / symlink）%q", cur)
		}
	}
	return nil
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
	if err := h.checkReal(plugin, full); err != nil {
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
	if err := h.checkReal(plugin, full); err != nil {
		return nil, err
	}
	return os.ReadDir(full)
}
