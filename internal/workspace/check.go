// 本文件（check.go）：truss.workspace 目录的发现与离线 workspace check。
//
// 职责：读取 workspace.json、校验工作区配置，并对引用的项目做级联 project check。
// 在全局：`truss workspace check` 与后续运行时共用；项目路径相对工作区根目录（truss.workspace/ 的父目录）
// 解析，绝对路径视为外链（0019 §1）。
//
// 技术路线：缺 workspace.json 是 W-000；引用的项目目录缺失/未初始化是 W-005 警告（允许先声明后创建），
// 项目存在则复用 project.CheckProjectDir，其诊断路径加 `projects/<id>/` 前缀。
//
// truss: v2.0.0-alpha

package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/project"
)

// Report 是一次 workspace check 的结果。
type Report struct {
	Dir        string      `json:"dir"`
	Files      []string    `json:"files,omitempty"`
	Violations []Violation `json:"violations,omitempty"`
	OK         bool        `json:"ok"`
}

func warnV(rule, prefix, msg string) Violation {
	return Violation{RuleID: rule, Severity: project.SeverityWarning, Path: prefix, Message: msg}
}

// FindWorkspaceRoot 从 start 向上查找 truss.workspace 目录（类似 git 找 .git）。
func FindWorkspaceRoot(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	if filepath.Base(abs) == DirName {
		if fi, statErr := os.Stat(abs); statErr == nil && fi.IsDir() {
			return abs, nil
		}
	}
	for {
		cand := filepath.Join(abs, DirName)
		if fi, statErr := os.Stat(cand); statErr == nil && fi.IsDir() {
			return cand, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("找不到 %s 目录（从 %q 向上查）", DirName, start)
		}
		abs = parent
	}
}

// CheckDir 检查一个 truss.workspace 目录（传 FindWorkspaceRoot 的返回值）。
func CheckDir(wsDir string) Report {
	rep := Report{Dir: wsDir}

	raw, err := os.ReadFile(filepath.Join(wsDir, "workspace.json"))
	if err != nil {
		rep.Violations = append(rep.Violations, errV("W-000", "workspace.json", readMsg(err)))
		rep.OK = false
		return rep
	}
	rep.Files = append(rep.Files, "workspace.json")
	ws, vs := Parse(raw)
	rep.Violations = append(rep.Violations, vs...)
	if ws == nil {
		rep.OK = false
		return rep
	}

	// 工作区根目录 = truss.workspace/ 的父目录；项目 path 相对它解析。
	rootDir := filepath.Dir(wsDir)
	for i, p := range ws.Projects {
		if !validProjectPath(p.Path) {
			continue // 已由 W-004 报出
		}
		resolved := p.Path
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(rootDir, resolved)
		}
		resolved = filepath.Clean(resolved)
		projDir := filepath.Join(resolved, project.DirName)

		prefix := fmt.Sprintf("projects/%s/", p.ID)
		if p.ID == "" {
			prefix = fmt.Sprintf("projects[%d]/", i)
		}

		if fi, statErr := os.Stat(projDir); statErr != nil || !fi.IsDir() {
			rep.Violations = append(rep.Violations, warnV("W-005",
				fmt.Sprintf("workspace.json#projects[%d].path", i),
				fmt.Sprintf("项目不存在或未初始化（缺 %s/）: %s", project.DirName, resolved)))
			continue
		}

		pr := project.CheckProjectDir(projDir)
		for _, v := range pr.Violations {
			v.Path = prefix + v.Path
			rep.Violations = append(rep.Violations, v)
		}
		for _, f := range pr.Files {
			rep.Files = append(rep.Files, prefix+f)
		}
	}

	rep.OK = true
	for _, v := range rep.Violations {
		if v.Severity == project.SeverityError {
			rep.OK = false
			break
		}
	}
	return rep
}

func readMsg(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "文件不存在（必需）"
	}
	return "读取失败: " + err.Error()
}
