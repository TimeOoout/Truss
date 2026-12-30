// 本文件（projectstore.go）：项目注册文件（<data>/projects/<id>/{root.txt,project.token}）的唯一读写实现。
//
// 注册只表示“项目由宿主登记过”，不是项目源码的一部分：移除只删这两个注册文件，
// 保留 rounds/runs/插件数据与项目源码/工作区；目录仅在变空时删除。
//
// truss: v2.7.9-alpha

package projectstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/platform/datadir"
	"github.com/TimeOoout/truss/twc/project"
)

var (
	// ErrInvalidProjectID 表示项目 ID 不是 16 位小写十六进制。
	ErrInvalidProjectID = errors.New("非法项目 ID")
	// ErrProjectNotRegistered 表示项目没有注册记录（或已被注销）。
	ErrProjectNotRegistered = errors.New("项目未注册")
	// ErrProjectBusy 表示项目仍有活动/启动中的 run，拒绝注销。
	ErrProjectBusy = errors.New("项目有活动运行")
)

var projectIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ValidProjectID reports whether id is a safe 16-hex project id
// (sha256 prefix of the canonical truss.project path).
func ValidProjectID(id string) bool {
	return projectIDPattern.MatchString(id)
}

// ProjectRegistration is the offline view of one project's registration files.
type ProjectRegistration struct {
	ID       string
	Root     string
	PjDir    string
	HasToken bool
}

// ProjectIDFor is the dataDir/projects/<id> id (first 16 hex of the canonical truss.project path).
func ProjectIDFor(pjDir string) string {
	sum := sha256.Sum256([]byte(project.CanonicalProjectDir(pjDir)))
	return hex.EncodeToString(sum[:8])
}

// ProjectRegistrationDir returns <data>/projects/<id> for a valid project id.
func ProjectRegistrationDir(dataDir, projectID string) string {
	return filepath.Join(dataDir, "projects", projectID)
}

// ReadProjectRegistration reads the registration files for a valid project id.
// ok is false when neither root.txt nor a non-empty project.token exists.
func ReadProjectRegistration(dataDir, projectID string) (ProjectRegistration, bool) {
	reg := ProjectRegistration{ID: projectID}
	dataDir = strings.TrimSpace(dataDir)
	if !ValidProjectID(projectID) || dataDir == "" {
		return reg, false
	}
	dir := ProjectRegistrationDir(dataDir, projectID)
	rootRaw, rootErr := os.ReadFile(filepath.Join(dir, "root.txt"))
	tokRaw, tokErr := os.ReadFile(filepath.Join(dir, "project.token"))
	root := strings.TrimSpace(string(rootRaw))
	hasRoot := rootErr == nil && root != ""
	hasToken := tokErr == nil && strings.TrimSpace(string(tokRaw)) != ""
	if !hasRoot && !hasToken {
		return reg, false
	}
	if hasRoot {
		reg.Root = root
		reg.PjDir = filepath.Join(root, project.DirName)
	}
	reg.HasToken = hasToken
	return reg, true
}

// ListProjectRegistrations scans <data>/projects for directories that carry a
// registration (root.txt or project.token); rounds/runs-only directories are skipped.
func ListProjectRegistrations(dataDir string) []ProjectRegistration {
	out := []ProjectRegistration{}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return out
	}
	ents, err := os.ReadDir(filepath.Join(dataDir, "projects"))
	if err != nil {
		return out
	}
	for _, e := range ents {
		if !e.IsDir() || !ValidProjectID(e.Name()) {
			continue
		}
		if reg, ok := ReadProjectRegistration(dataDir, e.Name()); ok {
			out = append(out, reg)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// WriteProjectRegistration writes projects/<id>/{project.token,root.txt} under dataDir.
func WriteProjectRegistration(dataDir, projectID, token, root string) error {
	dir := filepath.Join(dataDir, "projects", projectID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return datadir.AddHint(fmt.Errorf("创建项目数据目录失败: %w", err), dataDir)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.token"), []byte(token+"\n"), 0o600); err != nil {
		return datadir.AddHint(fmt.Errorf("写项目 token 失败: %w", err), dataDir)
	}
	_ = os.WriteFile(filepath.Join(dir, "root.txt"), []byte(root+"\n"), 0o644)
	return nil
}

// RemoveProjectRegistration removes only root.txt and project.token under
// <data>/projects/<id>. Rounds/runs/plugin data are preserved; the directory is
// removed only when it becomes empty. Already-absent files are not an error.
func RemoveProjectRegistration(dataDir, projectID string) error {
	if !ValidProjectID(projectID) {
		return fmt.Errorf("%w: %q（需要 16 位小写十六进制）", ErrInvalidProjectID, projectID)
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return nil
	}
	dir := ProjectRegistrationDir(dataDir, projectID)
	for _, name := range []string{"root.txt", "project.token"} {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return datadir.AddHint(fmt.Errorf("删除项目注册文件 %s 失败: %w", path, err), dataDir)
		}
	}
	// os.Remove 只删除空目录：有 rounds/runs/插件数据时保留证据。
	_ = os.Remove(dir)
	return nil
}
