// 本文件（runstore.go）：workflow run 记录与目录的持久化存储（run.json 原子替换/列表/查找）。
//
// 只负责数据：不持有 stack/Host，不管理活动 run 注册表或审批注入。
//
// truss: v2.7.10-alpha

package runstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/workflow"
)

var runIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// StatusSucceededWithSkips 标记部分成功的 run：workflow 未中断，但至少一个 onFailure=skip
// 节点失败、其依赖节点被跳过。它既不是干净成功（不能作为 Goal 验收依据），也不是整体 failed。
const StatusSucceededWithSkips = "succeeded_with_skips"

// Record 是一次 workflow 运行的持久化记录（JSON 字段保持既有 run.json 格式）。
type Record struct {
	RunID            string                     `json:"runId"`
	RoundID          string                     `json:"roundId,omitempty"`
	ProjectRoot      string                     `json:"projectRoot,omitempty"`
	Status           string                     `json:"status"` // starting / running / waiting / succeeded / succeeded_with_skips / failed
	StartedAt        time.Time                  `json:"startedAt"`
	FinishedAt       *time.Time                 `json:"finishedAt,omitempty"`
	Result           *workflow.Result           `json:"result,omitempty"`
	PendingDecision  *workflow.DecisionRequest  `json:"pendingDecision,omitempty"`
	PendingApprovals []capability.Approval      `json:"pendingApprovals,omitempty"`
	Error            string                     `json:"error,omitempty"`
	Inputs           map[string]json.RawMessage `json:"inputs,omitempty"`
}

// Store 的路径都由调用方显式提供：DataDir 用于扫描 dataDir/projects/<id> 下的全部项目 run，
// RunsDir 是当前 stack/项目 runtime 自己的 runs/workflows 目录。
type Store struct {
	DataDir string
	RunsDir string
}

// ValidRunID 只接受安全 slug，防止 run 目录路径穿越。
func ValidRunID(id string) bool {
	return runIDPattern.MatchString(id)
}

// ProjectRunsDir 返回项目在 dataDir 下的 run 记录目录。
func ProjectRunsDir(dataDir, projectID string) string {
	return filepath.Join(dataDir, "projects", projectID, "runs", "workflows")
}

// EnsureRunDir 为 run 建立 input/shared/output/tmp 隔离目录。
func EnsureRunDir(root, runID string) (string, error) {
	if !ValidRunID(runID) {
		return "", fmt.Errorf("非法 run id %q", runID)
	}
	runDir := filepath.Join(root, runID)
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if err := os.MkdirAll(filepath.Join(runDir, sub), 0o755); err != nil {
			return "", err
		}
	}
	return runDir, nil
}

// Root 返回当前 stack/runtime 自己的 runs 目录；未配置时为空。
func (s Store) Root() string {
	if s.RunsDir != "" {
		return s.RunsDir
	}
	return ""
}

// Roots 汇总当前 runs 目录与所有 dataDir 项目目录（去重，保持既有顺序）。
func (s Store) Roots() []string {
	var out []string
	seen := map[string]bool{}
	addRoot := func(root string) {
		if root == "" {
			return
		}
		root = filepath.Clean(root)
		if !seen[root] {
			seen[root] = true
			out = append(out, root)
		}
	}
	addRoot(s.Root())
	if s.DataDir != "" {
		if entries, err := os.ReadDir(filepath.Join(s.DataDir, "projects")); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				addRoot(ProjectRunsDir(s.DataDir, e.Name()))
			}
		}
	}
	return out
}

// Save 原子写入 rec.RunID 对应的 run.json；没有 runs 目录时保持旧行为无操作。
func (s Store) Save(rec Record) error {
	root := s.Root()
	if root == "" {
		return nil
	}
	dir := filepath.Join(root, rec.RunID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "run-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CR-308：原子替换，轮询永远读到完整 JSON。Windows 上并发 reader 可能短暂
	// 持有目标文件句柄使 Rename 返回 access denied，此时稍后重试同一替换。
	return renameRunRecord(tmpName, filepath.Join(dir, "run.json"))
}

func renameRunRecord(oldName, newName string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := os.Rename(oldName, newName)
		if err == nil {
			return nil
		}
		if runtime.GOOS != "windows" || !os.IsPermission(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func readRecordAt(root, id string) (Record, error) {
	var rec Record
	raw, err := readRecordFile(filepath.Join(root, id, "run.json"))
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return rec, fmt.Errorf("运行记录损坏: %w", err)
	}
	return rec, nil
}

// Windows 上 writer 正在原子替换 run.json 时，reader 可能短暂拿到 access denied；
// 对 permission 错误稍后重试同一读取，避免状态查询因替换瞬间失败。
func readRecordFile(path string) ([]byte, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		raw, err := os.ReadFile(path)
		// Windows replace 竞争可能返回 ERROR_SHARING_VIOLATION（os.IsPermission 不覆盖）。
		if err == nil || runtime.GOOS != "windows" || os.IsNotExist(err) || time.Now().After(deadline) {
			return raw, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ReadAt 读取指定 runs 目录下 run id 的记录；调用方给出安全的 run id。
func ReadAt(root, id string) (Record, error) {
	if !ValidRunID(id) {
		return Record{}, fmt.Errorf("非法 run id %q", id)
	}
	return readRecordAt(root, id)
}

// List 返回所有已知项目的运行记录（按开始时间倒序）；没有运行目录时返回空切片。
func (s Store) List() []Record {
	out := []Record{}
	seen := map[string]bool{}
	for _, root := range s.Roots() {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() || !ValidRunID(e.Name()) || seen[e.Name()] {
				continue
			}
			rec, rerr := readRecordAt(root, e.Name())
			if rerr == nil {
				seen[e.Name()] = true
				out = append(out, rec)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].RunID > out[j].RunID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

// Get 按 run id 在所有已知 runs 目录中查找一个运行记录。
func (s Store) Get(id string) (Record, error) {
	var rec Record
	if !ValidRunID(id) {
		return rec, fmt.Errorf("非法 run id %q", id)
	}
	roots := s.Roots()
	if len(roots) == 0 {
		return rec, errors.New("没有工作区，运行历史不可用")
	}
	var lastErr error
	found := false
	for _, root := range roots {
		r, err := readRecordAt(root, id)
		if err == nil {
			rec, found = r, true
			break
		}
		lastErr = err
	}
	if !found {
		return rec, lastErr
	}
	return rec, nil
}

// FindRoot 找到记录 run id 的 runs/workflows 目录（支持跨项目 decision answer）。
func (s Store) FindRoot(id string) (string, error) {
	if !ValidRunID(id) {
		return "", fmt.Errorf("非法 run id %q", id)
	}
	for _, root := range s.Roots() {
		if _, err := os.Stat(filepath.Join(root, id, "run.json")); err == nil {
			return root, nil
		}
	}
	return "", fmt.Errorf("未找到 run %q", id)
}
