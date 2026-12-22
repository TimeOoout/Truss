// 本文件（journal.go）：0088 RoundJournal 初版（truss.round-journal/v1，dataDir projects/<id>/rounds/<roundId>.json）。
//
// truss: v2.5.8-alpha

package round

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type JournalDecision struct {
	Node   string `json:"node"`
	Actor  string `json:"actor,omitempty"`
	Prompt string `json:"prompt,omitempty"`
	Answer string `json:"answer"`
}

type JournalAction struct {
	Kind   string `json:"kind"`
	RunID  string `json:"runId,omitempty"`
	Status string `json:"status,omitempty"`
}

type Journal struct {
	Schema        string            `json:"schema"`
	RoundID       string            `json:"roundId"`
	Workflow      string            `json:"workflow"`
	Node          string            `json:"node"`
	Status        string            `json:"status"`
	Outcome       string            `json:"outcome,omitempty"`
	StartedAt     string            `json:"startedAt"`
	FinishedAt    string            `json:"finishedAt,omitempty"`
	RunIDs        []string          `json:"runIds,omitempty"`
	Decisions     []JournalDecision `json:"decisions,omitempty"`
	Actions       []JournalAction   `json:"actions,omitempty"`
	Artifacts     []string          `json:"artifacts,omitempty"`
	Summary       string            `json:"summary,omitempty"`
	Next          string            `json:"next,omitempty"`
	OpenQuestions []string          `json:"openQuestions,omitempty"`
}

func journalPath(projectDir, roundID string) string {
	return filepath.Join(filepath.Dir(statePath(projectDir)), "rounds", roundID+".json")
}

func journalRelPath(roundID string) string {
	return "rounds/" + roundID + ".json"
}

func writeJournal(projectDir string, j Journal) error {
	j.Schema = "truss.round-journal/v1"
	path := journalPath(projectDir, j.RoundID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "journal-*.tmp")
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

// ReadJournal reads the canonical RoundJournal for a project/round (dataDir-backed when SetDataDir is active).
func ReadJournal(projectDir, roundID string) (Journal, error) {
	var j Journal
	raw, err := os.ReadFile(journalPath(projectDir, roundID))
	if err != nil {
		return j, err
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return j, err
	}
	if err := ValidateJournal(j); err != nil {
		return j, err
	}
	return j, nil
}

// ValidateJournal checks the minimal schema/enums required by records-validate consumers.
func ValidateJournal(j Journal) error {
	if j.Schema != "truss.round-journal/v1" {
		return fmt.Errorf("journal schema=%q 非法", j.Schema)
	}
	if j.RoundID == "" || j.Workflow == "" || j.Node == "" {
		return fmt.Errorf("journal 缺少 roundId/workflow/node")
	}
	switch j.Status {
	case "started", "finished", "expired":
	default:
		return fmt.Errorf("journal status=%q 非法", j.Status)
	}
	if j.Status == "finished" && j.Outcome == "" {
		return fmt.Errorf("finished journal 缺少 outcome")
	}
	for _, d := range j.Decisions {
		if d.Node == "" {
			return fmt.Errorf("journal decision 缺少 node")
		}
	}
	for _, a := range j.Actions {
		if a.Kind == "" {
			return fmt.Errorf("journal action 缺少 kind")
		}
	}
	return nil
}

// ListJournalIDs returns sorted round IDs that have a journal file in the active state directory.
func ListJournalIDs(projectDir string) ([]string, error) {
	dir := filepath.Join(filepath.Dir(statePath(projectDir)), "rounds")
	ents, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			ids = append(ids, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// finishJournal preserves the accumulated runIds/decisions/actions and applies finish metadata.
func finishJournal(projectDir string, done Round, handoff Handoff, expired bool) error {
	j, err := ReadJournal(projectDir, done.ID)
	if err != nil {
		j = Journal{RoundID: done.ID, Workflow: done.Workflow, Node: done.Node, StartedAt: done.StartedAt.Format(time.RFC3339)}
	}
	if expired {
		j.Status = "expired"
		j.Outcome = "expired"
	} else {
		j.Status = "finished"
		j.Outcome = done.Outcome
		j.Summary = done.Summary
		j.Artifacts = handoff.Artifacts
		j.Next = handoff.Next
		j.OpenQuestions = handoff.OpenQuestions
	}
	if done.FinishedAt != nil {
		j.FinishedAt = done.FinishedAt.Format(time.RFC3339)
	}
	return writeJournal(projectDir, j)
}

// AppendRunEvent records a workflow run start/finish action in the active round journal.
func AppendRunEvent(projectDir, runID, status string) error {
	unlock, lerr := acquireRoundLock(projectDir)
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := load(projectDir)
	if err != nil || st.Round == nil {
		return err
	}
	j, err := ReadJournal(projectDir, st.Round.ID)
	if err != nil {
		return err
	}
	found := false
	for _, id := range j.RunIDs {
		if id == runID {
			found = true
			break
		}
	}
	if !found {
		j.RunIDs = append(j.RunIDs, runID)
	}
	j.Actions = append(j.Actions, JournalAction{Kind: "run", RunID: runID, Status: status})
	return writeJournal(projectDir, j)
}

// AppendDecision records a workflow decision answer in the active round journal.
func AppendDecision(projectDir, node, actor, prompt, answer string) error {
	unlock, lerr := acquireRoundLock(projectDir)
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := load(projectDir)
	if err != nil || st.Round == nil {
		return err
	}
	j, err := ReadJournal(projectDir, st.Round.ID)
	if err != nil {
		return err
	}
	j.Decisions = append(j.Decisions, JournalDecision{Node: node, Actor: actor, Prompt: prompt, Answer: answer})
	j.Actions = append(j.Actions, JournalAction{Kind: "decision", Status: node})
	return writeJournal(projectDir, j)
}
