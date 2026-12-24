// 本文件（store.go）：Round Store 的路径与 state 读写；项目根必须由调用方解析后传入。
//
// truss: v2.6.2-alpha

package round

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

// Store 固定一个项目的 canonical root 与当前 dataDir 下的状态目录。
// 后续 B 方案只改 journalDir，不改变调用方参数。
type Store struct {
	root       string
	stateDir   string
	journalDir string
}

// OpenStore 只接收已经解析好的项目根；不接受 "."、子目录或 truss.project 原始 dir。
func OpenStore(projectRoot, dataDir string) (*Store, error) {
	projectRoot = strings.TrimSpace(projectRoot)
	dataDir = strings.TrimSpace(dataDir)
	if projectRoot == "" {
		return nil, fmt.Errorf("OpenStore 需要已解析的项目根")
	}
	if dataDir == "" {
		return nil, fmt.Errorf("OpenStore 需要 dataDir")
	}
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("项目根不是目录: %s", root)
	}
	pjInfo, err := os.Stat(filepath.Join(root, project.DirName))
	if err != nil || !pjInfo.IsDir() {
		return nil, fmt.Errorf("OpenStore 需要已解析的项目根（缺 truss.project/）: %s", root)
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	pj := filepath.Join(root, project.DirName)
	if realPJ, err := filepath.EvalSymlinks(pj); err == nil {
		pj = realPJ
	}
	sum := sha256.Sum256([]byte(filepath.Clean(pj)))
	stateDir := filepath.Join(absData, "projects", hex.EncodeToString(sum[:8]))
	store := &Store{root: root, stateDir: stateDir, journalDir: filepath.Join(stateDir, "rounds")}
	if err := store.recoverCrashState(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) Root() string { return s.root }

// StateDir returns the per-project dataDir state directory (rounds.json and runs/ live here).
func (s *Store) StateDir() string { return s.stateDir }

func (s *Store) statePath() string { return filepath.Join(s.stateDir, "rounds.json") }

func (s *Store) journalPath(roundID string) string {
	return filepath.Join(s.journalDir, roundID+".json")
}

func (s *Store) lock() (func(), error) {
	return acquireRoundLock(s.stateDir)
}

// State reads the lifecycle index; a missing state file means a zero State.
func (s *Store) State() (State, error) {
	raw, err := os.ReadFile(s.statePath())
	if os.IsNotExist(err) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("rounds.json 非法: %w", err)
	}
	return st, nil
}

func (s *Store) saveState(st State) error {
	if err := os.MkdirAll(s.stateDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.stateDir, "rounds-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.statePath())
}
