// 本文件（fsutil.go）：模板/skeleton 生成共用的安全文件系统与 workspace helper（0112 收尾）。
//
// truss: v2.7.9-alpha

package projecttemplates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

func nearestExistingDir(abs string) string {
	cur := abs
	for {
		if info, err := os.Stat(cur); err == nil && info.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}

type existingWorkspace struct {
	cfgDir string
	root   string
}

// findExistingWorkspace 在目标不存在时从最近存在的父目录开始寻找 truss.workspace。
func findExistingWorkspace(abs string) *existingWorkspace {
	start := nearestExistingDir(abs)
	cfg, err := workspace.FindWorkspaceRoot(start)
	if err != nil {
		return nil
	}
	root := workspace.RootDir(cfg)
	if filepath.Clean(root) == filepath.Clean(abs) {
		return nil
	}
	return &existingWorkspace{cfgDir: cfg, root: root}
}

func registerInWorkspace(ws *existingWorkspace, abs, id string) ([]byte, error) {
	cfgPath := filepath.Join(ws.cfgDir, "workspace.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	spec, vs := workspace.Parse(raw)
	if spec == nil {
		return nil, fmt.Errorf("workspace.json 非法: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("workspace.json 非法: %v", v)
		}
	}
	rel, err := filepath.Rel(ws.root, abs)
	if err != nil {
		return nil, err
	}
	path := filepath.ToSlash(rel)
	if strings.HasPrefix(path, "../") || path == ".." {
		path = abs
	}
	for _, p := range spec.Projects {
		if p.ID == id || p.Path == path {
			if p.ID == id && p.Path == path {
				return raw, nil
			}
			if p.ID == id {
				return nil, fmt.Errorf("workspace 中已存在项目 id %q", id)
			}
			return nil, fmt.Errorf("workspace 已引用路径 %q", path)
		}
	}
	spec.Projects = append(spec.Projects, workspace.ProjectRef{ID: id, Path: path})
	out, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return nil, err
	}
	_, cvs := workspace.Parse(out)
	for _, v := range cvs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("新 workspace 配置非法: %v", v)
		}
	}
	return append(out, '\n'), nil
}

// commitNewDir 把已校验临时目录移入目标；目标不存在用 rename，已存在且允许时逐文件写入。
func commitNewDir(tmp, abs string, force bool, files map[string][]byte, write func(string, map[string][]byte) error) error {
	_, err := os.Stat(abs)
	if os.IsNotExist(err) {
		return os.Rename(tmp, abs)
	}
	if err != nil {
		return err
	}
	if !force {
		ents, rerr := os.ReadDir(abs)
		if rerr != nil {
			return rerr
		}
		if len(ents) > 0 {
			return fmt.Errorf("目标目录非空: %s", abs)
		}
	}
	return write(abs, files)
}

func templateProjectName(base string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(base)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-._")
	if name == "" {
		return "project"
	}
	return name
}
