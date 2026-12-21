// 本文件（twc_apply.go）：TWC planner 候选的宿主写回（apply）实现（v2.1.0-alpha）。
//
// 只在候选已通过 L1 检查、且调用方显式 apply=true 时执行；写前把要覆盖的文件备份到系统临时目录，
// 写后重新跑 project.CheckProjectDir；失败用备份回滚。返回备份目录供人工恢复/审阅。
// 不做 gate.Check / activate 检查；不删除候选之外已存在的旧 gap-plugins。
//
// truss: v2.1.0-alpha
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
)

type savedProjectFile struct {
	path    string
	backup  string
	existed bool
}

// applyTWCCandidate 把已通过 L1 的候选写入 dir 的项目（dir 为空用启动项目根）；返回写回信息。
func (s *stack) applyTWCCandidate(dir string, c planner.Candidate) (map[string]any, error) {
	root := strings.TrimSpace(dir)
	if root == "" {
		root = s.projectRootDir()
	}
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("写回需要 dir（项目目录），且宿主没有启动项目根")
	}
	pjDir, err := project.FindProjectRoot(root)
	if err != nil {
		return nil, err
	}
	for _, v := range s.validateTWCCandidateFull(c) {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("候选未通过 L1 检查，拒绝写回: %v", v)
		}
	}
	backupDir, err := os.MkdirTemp("", "truss-twc-backup-*")
	if err != nil {
		return nil, err
	}
	var saved []savedProjectFile
	save := func(path string) error {
		sp := savedProjectFile{path: path}
		if _, err := os.Stat(path); err == nil {
			sp.existed = true
			sp.backup = filepath.Join(backupDir, fmt.Sprintf("%d-%s", len(saved), filepath.Base(path)))
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			if werr := os.WriteFile(sp.backup, raw, 0o644); werr != nil {
				return werr
			}
		}
		saved = append(saved, sp)
		return nil
	}
	restore := func() error {
		var rerrs []error
		for i := len(saved) - 1; i >= 0; i-- {
			sp := saved[i]
			if sp.existed {
				raw, rerr := os.ReadFile(sp.backup)
				if rerr == nil {
					rerr = os.WriteFile(sp.path, raw, 0o644)
				}
				if rerr != nil {
					rerrs = append(rerrs, rerr)
				}
			} else if rm := os.Remove(sp.path); rm != nil && !os.IsNotExist(rm) {
				rerrs = append(rerrs, rm)
			}
		}
		if len(rerrs) > 0 {
			return fmt.Errorf("%v（备份在 %s）", rerrs, backupDir)
		}
		return nil
	}

	projPath := filepath.Join(pjDir, "project.json")
	wfID := strings.TrimSpace(c.WorkflowID)
	if wfID == "" {
		wf, rerr := project.ResolveWorkflowForWrite(pjDir, "")
		if rerr != nil {
			return nil, rerr
		}
		wfID = wf.ID
	}
	relWorkflow, werr := project.WorkflowRelPath(wfID)
	if werr != nil {
		return nil, werr
	}
	dagPath := filepath.Join(pjDir, filepath.FromSlash(relWorkflow))
	for _, target := range []string{projPath, dagPath} {
		if err := ensureNoSymlinkPath(pjDir, target); err != nil {
			return nil, err
		}
	}
	if err := save(projPath); err != nil {
		return nil, err
	}
	if err := save(dagPath); err != nil {
		return nil, err
	}
	gapDir := filepath.Join(pjDir, "gap-plugins")
	for i := range c.GapPlugins {
		gp := filepath.Join(gapDir, fmt.Sprintf("gap-%d.json", i))
		if err := ensureNoSymlinkPath(pjDir, gp); err != nil {
			return nil, err
		}
		if err := save(gp); err != nil {
			return nil, err
		}
	}
	writeErr := os.WriteFile(projPath, c.Project, 0o644)
	if writeErr == nil {
		writeErr = os.MkdirAll(filepath.Dir(dagPath), 0o755)
	}
	if writeErr == nil {
		writeErr = os.WriteFile(dagPath, c.Workflow, 0o644)
	}
	if writeErr == nil && len(c.GapPlugins) > 0 {
		if mkErr := os.MkdirAll(gapDir, 0o755); mkErr != nil {
			writeErr = mkErr
		} else {
			for i, g := range c.GapPlugins {
				if werr := os.WriteFile(filepath.Join(gapDir, fmt.Sprintf("gap-%d.json", i)), g, 0o644); werr != nil {
					writeErr = werr
					break
				}
			}
		}
	}
	if writeErr != nil {
		if rerr := restore(); rerr != nil {
			return nil, fmt.Errorf("写入失败: %w；回滚也失败: %v", writeErr, rerr)
		}
		return nil, fmt.Errorf("写入失败（已回滚）: %w", writeErr)
	}
	rep := project.CheckProjectDir(pjDir)
	if !rep.OK {
		if rerr := restore(); rerr != nil {
			return nil, fmt.Errorf("写后校验失败: %v；回滚也失败: %v（备份 %s）", rep.Violations, rerr, backupDir)
		}
		return nil, fmt.Errorf("写后校验失败（已回滚）: %v", rep.Violations)
	}
	return map[string]any{"projectDir": pjDir, "backupDir": backupDir}, nil
}

// ensureNoSymlinkPath 拒绝目标或其路径组件是 symlink（含 junction 在 Go 中的 ModeSymlink 表现）的写入。
func ensureNoSymlinkPath(root, target string) error {
	if info, err := os.Lstat(root); err != nil {
		return err
	} else if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("twc apply: 项目根不是普通目录: %s", root)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("twc apply: 写入目标逃出项目目录: %s", target)
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, serr := os.Lstat(cur)
		if os.IsNotExist(serr) {
			return nil // 后续路径尚不存在；MkdirAll 只会创建普通目录
		}
		if serr != nil {
			return serr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("twc apply: 拒绝通过 symlink 写入: %s", cur)
		}
		if rp, rerr := capability.HasReparsePoint(cur); rerr != nil {
			return fmt.Errorf("twc apply: 无法检查重解析点 %s: %w", cur, rerr)
		} else if rp {
			return fmt.Errorf("twc apply: 拒绝通过 junction/重解析点写入: %s", cur)
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return fmt.Errorf("twc apply: 路径组件不是目录: %s", cur)
			}
		} else if !info.Mode().IsRegular() {
			return fmt.Errorf("twc apply: 写入目标不是普通文件: %s", cur)
		}
	}
	return nil
}
