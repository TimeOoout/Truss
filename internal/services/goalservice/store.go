// 本文件（store.go）：goal 文件持久化与 active goal 查询（dataDir/projects/<id>/goals）。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Store 绑定一个项目的 goals 目录；所有路径由调用方显式给出。
type Store struct {
	dir string
}

func NewStore(dataDir, projectID string) *Store {
	return &Store{dir: filepath.Join(dataDir, "projects", projectID, "goals")}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Path(id string) string { return filepath.Join(s.dir, id+".json") }

func newGoalID() string {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(buf)
}

// Running returns every running goal state (sorted by file id), including stale goals left by a
// crashed host so startup recovery can reconcile them (CR-391). waiting_human has no writer and was
// removed from the state set.
func (s *Store) Running() ([]*GoalState, error) {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			ids = append(ids, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(ids)
	out := []*GoalState{}
	for _, id := range ids {
		raw, err := os.ReadFile(s.Path(id))
		if err != nil {
			continue
		}
		var g GoalState
		if json.Unmarshal(raw, &g) != nil {
			continue
		}
		if g.Status == "running" {
			cp := g
			out = append(out, &cp)
		}
	}
	return out, nil
}

// Active returns the newest running goal and its path.
func (s *Store) Active() (*GoalState, string, error) {
	running, err := s.Running()
	if err != nil {
		return nil, "", err
	}
	var latest *GoalState
	latestPath := ""
	for _, g := range running {
		if latest == nil || g.UpdatedAt.After(latest.UpdatedAt) {
			cp := *g
			latest = &cp
			latestPath = s.Path(g.ID)
		}
	}
	return latest, latestPath, nil
}

// Save atomically writes a goal state to its id-named file.
func (s *Store) Save(g *GoalState) error {
	return atomicWriteJSON(s.Path(g.ID), g)
}

func atomicWriteJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "goal-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
