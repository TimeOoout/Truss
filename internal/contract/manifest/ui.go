// 本文件（ui.go）：插件可选 Web UI 的清单类型与路径校验（0096）。
//
// truss: v2.6.2-alpha

package manifest

import (
	"fmt"
	"path"
	"strings"
)

// UISpec 是插件 zip 内可选静态 Web UI 的声明。
type UISpec struct {
	Entry     string   `json:"entry"`
	Instances bool     `json:"instances,omitempty"`
	Tools     []string `json:"tools,omitempty"`
}

// Validate 只接受入口位于单独子目录中的规范相对路径，避免把插件根/源码暴露为 UI 静态目录。
func (u *UISpec) Validate() error {
	if u == nil {
		return nil
	}
	entry := strings.TrimSpace(u.Entry)
	if entry == "" {
		return fmt.Errorf("ui.entry 不能为空")
	}
	if strings.Contains(entry, `\`) || strings.HasPrefix(entry, "/") || strings.Contains(entry, ":") {
		return fmt.Errorf("ui.entry 必须是包内正斜杠相对路径: %q", entry)
	}
	clean := path.Clean(entry)
	if clean != entry || clean == "." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return fmt.Errorf("ui.entry 不能含路径穿越或非规范段: %q", entry)
	}
	if path.Dir(clean) == "." {
		return fmt.Errorf("ui.entry 必须位于独立子目录（如 ui/index.html）: %q", entry)
	}
	return nil
}

// Dir 返回入口所在的包内子目录（slash 路径）。
func (u *UISpec) Dir() string {
	if u == nil {
		return ""
	}
	return path.Dir(path.Clean(strings.TrimSpace(u.Entry)))
}

// RelEntry 返回入口相对于 UI 静态目录的路径。
func (u *UISpec) RelEntry() string {
	if u == nil {
		return ""
	}
	entry := path.Clean(strings.TrimSpace(u.Entry))
	return strings.TrimPrefix(entry, u.Dir()+"/")
}

// AllowsFile 报告包内文件是否位于 ui.entry 所属静态目录内。
func (u *UISpec) AllowsFile(name string) bool {
	if u == nil || u.Validate() != nil {
		return false
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return false
	}
	clean := path.Clean(name)
	if clean != name || strings.Contains(clean, "/../") || strings.HasPrefix(clean, "../") {
		return false
	}
	return strings.HasPrefix(clean, u.Dir()+"/")
}
