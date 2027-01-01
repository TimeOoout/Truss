// 本文件（journal.go）：0088 RoundJournal（truss.round-journal/v1，dataDir projects/<id>/rounds/<roundId>.json）。
//
// truss: v2.7.10-alpha

package round

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/records"
)

type JournalDecision struct {
	ID        string   `json:"id"`
	Source    string   `json:"source"`
	Node      string   `json:"node,omitempty"`
	RunID     string   `json:"runId,omitempty"`
	Actor     string   `json:"actor,omitempty"`
	Question  string   `json:"question"`
	Options   []string `json:"options,omitempty"`
	Choice    string   `json:"choice"`
	Rationale string   `json:"rationale,omitempty"`
	At        string   `json:"at"`
}

type JournalAction struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Result string `json:"result"`
	At     string `json:"at"`
}

type JournalArtifact struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

type JournalCheck struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Passed     bool   `json:"passed"`
	Violations int    `json:"violations"`
	Evidence   string `json:"evidence"`
	RunID      string `json:"runId,omitempty"`
	At         string `json:"at"`
}

type JournalHandoff struct {
	Summary       string   `json:"summary"`
	Next          []string `json:"next,omitempty"`
	OpenQuestions []string `json:"openQuestions,omitempty"`
}

// RunCheckInput is the check-class node result passed by the workflow host.
type RunCheckInput struct {
	Kind       string
	Passed     bool
	Violations int
	Evidence   string
}

type Journal struct {
	Schema         string            `json:"schema"`
	RoundID        string            `json:"roundId"`
	Workflow       string            `json:"workflow"`
	Node           string            `json:"node"`
	OwnerSessionID string            `json:"ownerSessionId,omitempty"`
	Access         string            `json:"access,omitempty"`
	Actor          string            `json:"actor,omitempty"`
	Goal           string            `json:"goal,omitempty"`
	BaseVersion    int               `json:"baseVersion"`
	StartedAt      string            `json:"startedAt"`
	FinishedAt     string            `json:"finishedAt,omitempty"`
	Outcome        string            `json:"outcome,omitempty"`
	RunIDs         []string          `json:"runIds"`
	Decisions      []JournalDecision `json:"decisions"`
	Actions        []JournalAction   `json:"actions"`
	Artifacts      []JournalArtifact `json:"artifacts"`
	Checks         []JournalCheck    `json:"checks"`
	Handoff        *JournalHandoff   `json:"handoff,omitempty"`
}

func journalRelPath(roundID string) string {
	return "rounds/" + roundID + ".json"
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) writeJournal(j Journal) error {
	j.Schema = "truss.round-journal/v1"
	if j.RunIDs == nil {
		j.RunIDs = []string{}
	}
	if j.Decisions == nil {
		j.Decisions = []JournalDecision{}
	}
	if j.Actions == nil {
		j.Actions = []JournalAction{}
	}
	if j.Artifacts == nil {
		j.Artifacts = []JournalArtifact{}
	}
	if j.Checks == nil {
		j.Checks = []JournalCheck{}
	}
	if err := ValidateJournal(j); err != nil {
		return fmt.Errorf("journal 校验失败，拒绝写入: %w", err)
	}
	path := s.journalPath(j.RoundID)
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
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Journal reads the canonical RoundJournal for a round from this Store.
func (s *Store) Journal(roundID string) (Journal, error) {
	var j Journal
	if err := validateRoundID(roundID); err != nil {
		return j, err
	}
	raw, err := os.ReadFile(s.journalPath(roundID))
	if err != nil {
		return j, err
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return j, err
	}
	normalizeJournalSlices(&j)
	if err := ValidateJournal(j); err != nil {
		return j, err
	}
	return j, nil
}

func normalizeJournalSlices(j *Journal) {
	if j.RunIDs == nil {
		j.RunIDs = []string{}
	}
	if j.Decisions == nil {
		j.Decisions = []JournalDecision{}
	}
	if j.Actions == nil {
		j.Actions = []JournalAction{}
	}
	if j.Artifacts == nil {
		j.Artifacts = []JournalArtifact{}
	}
	if j.Checks == nil {
		j.Checks = []JournalCheck{}
	}
}

// validateRoundID only permits the safe slug alphabet used by generated round IDs.
func validateRoundID(roundID string) error {
	if roundID == "" {
		return fmt.Errorf("round id 不能为空")
	}
	if len(roundID) > 128 {
		return fmt.Errorf("round id 过长")
	}
	for _, r := range roundID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return fmt.Errorf("round id 含非法字符: %q", roundID)
	}
	return nil
}

// ValidateJournal checks schema/enums/IDs/references for journal consumers.
func ValidateJournal(j Journal) error {
	if j.Schema != "truss.round-journal/v1" {
		return fmt.Errorf("journal schema=%q 非法", j.Schema)
	}
	if j.RoundID == "" || j.Workflow == "" || j.Node == "" {
		return fmt.Errorf("journal 缺少 roundId/workflow/node")
	}
	if err := validateRoundID(j.RoundID); err != nil {
		return fmt.Errorf("journal roundId 非法: %w", err)
	}
	if j.BaseVersion < 0 {
		return fmt.Errorf("journal baseVersion 不能为负")
	}
	startedAt, err := time.Parse(time.RFC3339, j.StartedAt)
	if err != nil {
		return fmt.Errorf("journal startedAt 非法: %w", err)
	}
	var finishedAt time.Time
	hasFinished := false
	if j.Outcome != "" {
		switch j.Outcome {
		case "ok", "failed", "expired":
		default:
			return fmt.Errorf("journal outcome=%q 非法", j.Outcome)
		}
		if j.FinishedAt == "" {
			return fmt.Errorf("journal outcome 存在时 finishedAt 必填")
		}
		finishedAt, err = time.Parse(time.RFC3339, j.FinishedAt)
		if err != nil {
			return fmt.Errorf("journal finishedAt 非法: %w", err)
		}
		hasFinished = true
		if finishedAt.Before(startedAt) {
			return fmt.Errorf("journal finishedAt 早于 startedAt")
		}
	} else if j.FinishedAt != "" {
		return fmt.Errorf("journal 未结束时不应设置 finishedAt")
	}
	if j.Actor != "" && j.Actor != "human" && j.Actor != "agent" && j.Actor != "system" {
		return fmt.Errorf("journal actor=%q 非法", j.Actor)
	}
	if j.Outcome == "ok" || j.Outcome == "failed" {
		if j.Handoff == nil || strings.TrimSpace(j.Handoff.Summary) == "" {
			return fmt.Errorf("journal handoff.summary 必填")
		}
	}
	if j.Handoff != nil {
		for _, item := range j.Handoff.Next {
			if strings.TrimSpace(item) == "" {
				return fmt.Errorf("journal handoff.next 含空项")
			}
		}
		for _, item := range j.Handoff.OpenQuestions {
			if strings.TrimSpace(item) == "" {
				return fmt.Errorf("journal handoff.openQuestions 含空项")
			}
		}
	}
	runSet := map[string]bool{}
	for _, id := range j.RunIDs {
		if id == "" || runSet[id] {
			return fmt.Errorf("journal runIds 为空或重复")
		}
		runSet[id] = true
	}
	decSet := map[string]bool{}
	for _, d := range j.Decisions {
		if !validJournalID('D', d.ID) {
			return fmt.Errorf("journal decision id=%q 非法（应为 D<n>）", d.ID)
		}
		if decSet[d.ID] {
			return fmt.Errorf("journal decision id=%q 重复", d.ID)
		}
		decSet[d.ID] = true
		switch d.Source {
		case "decision-node", "human", "agent":
		default:
			return fmt.Errorf("journal decision %s source=%q 非法", d.ID, d.Source)
		}
		if strings.TrimSpace(d.Question) == "" || strings.TrimSpace(d.Choice) == "" || d.At == "" {
			return fmt.Errorf("journal decision %s 缺少 question/choice/at", d.ID)
		}
		for _, option := range d.Options {
			if strings.TrimSpace(option) == "" {
				return fmt.Errorf("journal decision %s options 含空项", d.ID)
			}
		}
		if d.Rationale != "" && strings.TrimSpace(d.Rationale) == "" {
			return fmt.Errorf("journal decision %s rationale 不能为空白", d.ID)
		}
		if d.Actor != "" && d.Actor != "human" && d.Actor != "agent" && d.Actor != "system" {
			return fmt.Errorf("journal decision %s actor=%q 非法", d.ID, d.Actor)
		}
		at, err := time.Parse(time.RFC3339, d.At)
		if err != nil {
			return fmt.Errorf("journal decision %s at 非法: %w", d.ID, err)
		}
		if at.Before(startedAt) || (hasFinished && at.After(finishedAt)) {
			return fmt.Errorf("journal decision %s at 超出 round 时间范围", d.ID)
		}
		if d.Source == "decision-node" {
			if d.Node == "" || d.RunID == "" || !runSet[d.RunID] {
				return fmt.Errorf("journal decision-node %s 缺少 node/合法 runId", d.ID)
			}
		}
	}
	checkSet := map[string]bool{}
	checkByID := map[string]JournalCheck{}
	for _, c := range j.Checks {
		if !validJournalID('C', c.ID) {
			return fmt.Errorf("journal check id=%q 非法（应为 C<n>）", c.ID)
		}
		if checkSet[c.ID] {
			return fmt.Errorf("journal check id=%q 重复", c.ID)
		}
		checkSet[c.ID] = true
		checkByID[c.ID] = c
		switch c.Kind {
		case "project-check", "records-validate", "index-build", "doc-sync", "test", "vet", "build", "other":
		default:
			return fmt.Errorf("journal check %s kind=%q 非法", c.ID, c.Kind)
		}
		if c.Violations < 0 {
			return fmt.Errorf("journal check %s violations 不能为负", c.ID)
		}
		if c.Passed && c.Violations != 0 {
			return fmt.Errorf("journal check %s passed=true 但 violations=%d", c.ID, c.Violations)
		}
		if strings.TrimSpace(c.Evidence) == "" || c.At == "" {
			return fmt.Errorf("journal check %s 缺少 evidence/at", c.ID)
		}
		at, err := time.Parse(time.RFC3339, c.At)
		if err != nil || at.Before(startedAt) || (hasFinished && at.After(finishedAt)) {
			return fmt.Errorf("journal check %s at 非法或超出 round 时间范围", c.ID)
		}
		if c.RunID != "" && !runSet[c.RunID] {
			return fmt.Errorf("journal check %s runId %q 未登记", c.ID, c.RunID)
		}
	}
	actionSet := map[string]bool{}
	pairSet := map[string]bool{}
	for _, a := range j.Actions {
		if !validJournalID('A', a.ID) {
			return fmt.Errorf("journal action id=%q 非法（应为 A<n>）", a.ID)
		}
		if actionSet[a.ID] {
			return fmt.Errorf("journal action id=%q 重复", a.ID)
		}
		actionSet[a.ID] = true
		key := a.Kind + ":" + a.Ref
		if pairSet[key] {
			return fmt.Errorf("journal action (%s,%s) 重复", a.Kind, a.Ref)
		}
		pairSet[key] = true
		switch a.Kind {
		case "run":
			if !runSet[a.Ref] {
				return fmt.Errorf("journal action %s 引用未登记 runId", a.ID)
			}
		case "decision":
			if !decSet[a.Ref] {
				return fmt.Errorf("journal action %s 引用未登记 decision", a.ID)
			}
		case "check":
			if !checkSet[a.Ref] {
				return fmt.Errorf("journal action %s 引用未登记 check", a.ID)
			}
		default:
			return fmt.Errorf("journal action %s kind=%q 非法", a.ID, a.Kind)
		}
		if a.Result != "ok" && a.Result != "failed" {
			return fmt.Errorf("journal action %s result=%q 非法", a.ID, a.Result)
		}
		if a.At == "" {
			return fmt.Errorf("journal action %s 缺少 at", a.ID)
		}
		at, err := time.Parse(time.RFC3339, a.At)
		if err != nil || at.Before(startedAt) || (hasFinished && at.After(finishedAt)) {
			return fmt.Errorf("journal action %s at 非法或超出 round 时间范围", a.ID)
		}
		switch a.Kind {
		case "decision":
			if a.Result != "ok" {
				return fmt.Errorf("journal decision action %s result 必须为 ok", a.ID)
			}
		case "check":
			want := "failed"
			if checkByID[a.Ref].Passed {
				want = "ok"
			}
			if a.Result != want {
				return fmt.Errorf("journal check action %s result=%s 与 check %s 不一致", a.ID, a.Result, a.Ref)
			}
		}
	}
	if j.Outcome == "ok" || j.Outcome == "failed" {
		for _, rid := range j.RunIDs {
			if !pairSet["run:"+rid] {
				return fmt.Errorf("journal run %q 终态缺少 run action", rid)
			}
		}
	}
	artifactSet := map[string]bool{}
	for _, a := range j.Artifacts {
		if a.Path == "" || artifactSet[a.Path] {
			return fmt.Errorf("journal artifact path 为空或重复")
		}
		artifactSet[a.Path] = true
		if strings.ContainsRune(a.Path, '\\') || path.IsAbs(a.Path) || path.Clean(a.Path) != a.Path || a.Path == ".." || strings.HasPrefix(a.Path, "../") {
			return fmt.Errorf("journal artifact path=%q 必须是项目内 POSIX 相对路径", a.Path)
		}
		switch a.Kind {
		case "devnote", "cr-round", "acceptance", "evidence", "other":
		default:
			return fmt.Errorf("journal artifact %s kind=%q 非法", a.Path, a.Kind)
		}
	}
	return nil
}

func validJournalID(prefix byte, id string) bool {
	if len(id) < 2 || id[0] != prefix || id[1] == '0' {
		return false
	}
	for i := 1; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return true
}

// ListJournalIDs returns sorted round IDs that have a journal file in the active state directory.
func (s *Store) ListJournalIDs() ([]string, error) {
	ents, err := os.ReadDir(s.journalDir)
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

func nextDecisionID(j *Journal) string {
	used := map[string]bool{}
	for _, d := range j.Decisions {
		used[d.ID] = true
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("D%d", i)
		if !used[id] {
			return id
		}
	}
}

func nextActionID(j *Journal) string {
	used := map[string]bool{}
	for _, a := range j.Actions {
		used[a.ID] = true
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("A%d", i)
		if !used[id] {
			return id
		}
	}
}

func nextCheckID(j *Journal) string {
	used := map[string]bool{}
	for _, c := range j.Checks {
		used[c.ID] = true
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("C%d", i)
		if !used[id] {
			return id
		}
	}
}

func addCheck(j *Journal, kind string, passed bool, violations int, evidence, runID string, at time.Time) string {
	id := nextCheckID(j)
	if evidence == "" {
		evidence = kind
	}
	j.Checks = append(j.Checks, JournalCheck{ID: id, Kind: kind, Passed: passed, Violations: violations, Evidence: evidence, RunID: runID, At: at.UTC().Format(time.RFC3339)})
	result := "failed"
	if passed {
		result = "ok"
	}
	j.Actions = append(j.Actions, JournalAction{ID: nextActionID(j), Kind: "check", Ref: id, Result: result, At: at.UTC().Format(time.RFC3339)})
	return id
}

func artifactKindFor(roundID, path string) string {
	p := filepath.ToSlash(path)
	if strings.HasPrefix(p, ".devnote/") {
		return "devnote"
	}
	if p == ".codereview/"+roundID+"/round.json" {
		return "cr-round"
	}
	if strings.HasPrefix(p, ".codereview/"+roundID+"/") {
		return "acceptance"
	}
	return "other"
}

func (s *Store) validateJournalArtifacts(j Journal) error {
	var devnotes []records.DevnoteMeta
	var rounds []records.Round
	loadedDevnotes, loadedRounds := false, false
	for _, a := range j.Artifacts {
		full := filepath.Join(s.root, filepath.FromSlash(a.Path))
		st, err := os.Stat(full)
		if err != nil {
			return fmt.Errorf("artifact %q 不存在: %w", a.Path, err)
		}
		if st.IsDir() {
			return fmt.Errorf("artifact %q 是目录", a.Path)
		}
		switch a.Kind {
		case "devnote":
			if !loadedDevnotes {
				devnotes, err = records.LoadDevnotes(s.root)
				if err != nil {
					return err
				}
				loadedDevnotes = true
			}
			base := filepath.Base(a.Path)
			if len(base) < 4 || !strings.HasSuffix(base, ".md") || !strings.HasPrefix(a.Path, ".devnote/") {
				return fmt.Errorf("devnote artifact %q 路径非法", a.Path)
			}
			found := false
			for _, d := range devnotes {
				if d.ID == base[:4] {
					if d.RoundID != j.RoundID {
						return fmt.Errorf("devnote artifact %q roundId=%q 与本轮不一致", a.Path, d.RoundID)
					}
					found = true
				}
			}
			if !found {
				return fmt.Errorf("devnote artifact %q 无对应记录", a.Path)
			}
		case "cr-round":
			if !loadedRounds {
				rounds, err = records.LoadRounds(s.root)
				if err != nil {
					return err
				}
				loadedRounds = true
			}
			want := ".codereview/" + j.RoundID + "/round.json"
			if a.Path != want {
				return fmt.Errorf("cr-round artifact %q 应为 %q", a.Path, want)
			}
			found := false
			for _, rr := range rounds {
				if rr.RoundID == j.RoundID {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("cr-round artifact %q 无匹配 CR round", a.Path)
			}
		case "acceptance":
			if !strings.HasPrefix(a.Path, ".codereview/"+j.RoundID+"/") {
				return fmt.Errorf("acceptance artifact %q 不在本轮 .codereview 目录", a.Path)
			}
		}
	}
	return nil
}

// buildFinishJournal preserves accumulated data, applies finish metadata, and validates before any write.
func (s *Store) buildFinishJournal(done Round, handoff Handoff, expired bool, opts FinishOptions) (Journal, error) {
	j, err := s.Journal(done.ID)
	if err != nil {
		return Journal{}, fmt.Errorf("读取 journal 失败（不会覆盖已有记录）: %w", err)
	}
	if done.FinishedAt != nil {
		j.FinishedAt = done.FinishedAt.UTC().Format(time.RFC3339)
	}
	at := time.Now().UTC()
	if done.FinishedAt != nil {
		at = done.FinishedAt.UTC()
	}
	if expired {
		j.Outcome = "expired"
		j.Handoff = nil
	} else {
		if j.Actor == "" && opts.Actor != "" {
			j.Actor = opts.Actor
		}
		if j.Goal == "" && opts.Goal != "" {
			j.Goal = opts.Goal
		}
		j.Outcome = done.Outcome
		j.Handoff = &JournalHandoff{Summary: done.Summary, OpenQuestions: append([]string(nil), handoff.OpenQuestions...)}
		if len(handoff.Next) > 0 {
			j.Handoff.Next = append([]string(nil), handoff.Next...)
		}
		artifacts := make([]JournalArtifact, 0, len(handoff.Artifacts))
		for _, p := range handoff.Artifacts {
			artifacts = append(artifacts, JournalArtifact{Path: filepath.ToSlash(p), Kind: artifactKindFor(done.ID, p)})
		}
		j.Artifacts = artifacts
		for _, d := range opts.Decisions {
			source := strings.TrimSpace(d.Source)
			if source != "human" && source != "agent" {
				return Journal{}, fmt.Errorf("手工 decision source 只能是 human 或 agent")
			}
			if strings.TrimSpace(d.Question) == "" || strings.TrimSpace(d.Choice) == "" {
				return Journal{}, fmt.Errorf("手工 decision 需要非空 question/choice")
			}
			actor := strings.TrimSpace(d.Actor)
			if actor == "" {
				actor = opts.Actor
			}
			if actor != "" && actor != "human" && actor != "agent" && actor != "system" {
				return Journal{}, fmt.Errorf("手工 decision actor=%q 非法", actor)
			}
			id := nextDecisionID(&j)
			j.Decisions = append(j.Decisions, JournalDecision{ID: id, Source: source, Actor: actor, Question: d.Question, Choice: d.Choice, Rationale: d.Rationale, At: at.UTC().Format(time.RFC3339)})
			j.Actions = append(j.Actions, JournalAction{ID: nextActionID(&j), Kind: "decision", Ref: id, Result: "ok", At: at.UTC().Format(time.RFC3339)})
		}
		addCheck(&j, "project-check", done.ChecksPassed, done.CheckViolations, fmt.Sprintf("round finish project-check: %d violation(s)", done.CheckViolations), "", at)
	}
	if !expired {
		if err := s.validateJournalArtifacts(j); err != nil {
			return Journal{}, err
		}
	}
	if err := ValidateJournal(j); err != nil {
		return Journal{}, err
	}
	return j, nil
}

// finishJournal preserves accumulated runIds/decisions/actions and applies finish metadata.
func (s *Store) finishJournal(done Round, handoff Handoff, expired bool, opts FinishOptions) error {
	j, err := s.buildFinishJournal(done, handoff, expired, opts)
	if err != nil {
		return err
	}
	return s.writeJournal(j)
}

func runActionOutcome(status string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "succeeded", "success", "finished", "ok":
		return "ok", true
	case "failed", "fail", "error":
		return "failed", true
	case "succeeded_with_skips":
		// CR-387：partial run 在 journal 中记为 failed run action（journal 结果只有 ok/failed）。
		return "failed", true
	default:
		return "", false
	}
}

func addOrUpdateRunAction(j *Journal, runID, result string) bool {
	for i := range j.Actions {
		if j.Actions[i].Kind == "run" && j.Actions[i].Ref == runID {
			if j.Actions[i].Result == result {
				return false
			}
			j.Actions[i].Result = result
			return true
		}
	}
	j.Actions = append(j.Actions, JournalAction{ID: nextActionID(j), Kind: "run", Ref: runID, Result: result, At: nowRFC3339()})
	return true
}

// AppendRunEvent binds a run to the active round journal. On terminal status it upserts one run action.
func (s *Store) AppendRunEvent(runID, status string) error {
	unlock, lerr := s.lock()
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil || st.Round == nil || st.Round.Status != "started" || !time.Now().UTC().Before(st.Round.LeaseExpiresAt) {
		return err
	}
	j, err := s.Journal(st.Round.ID)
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
	changed := !found
	if result, terminal := runActionOutcome(status); terminal {
		if addOrUpdateRunAction(&j, runID, result) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.writeJournal(j)
}

// RecordRun is the idempotent run lifecycle entry point.
func (s *Store) RecordRun(runID, status string) error { return s.AppendRunEvent(runID, status) }

// ReconcileRuns adds missing active-round runIds and terminal run actions from
// the project's persisted run records. Existing matching actions are a no-op.
func (s *Store) ReconcileRuns(statuses map[string]string) error {
	unlock, lerr := s.lock()
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil || st.Round == nil || st.Round.Status != "started" || !time.Now().UTC().Before(st.Round.LeaseExpiresAt) {
		return err
	}
	j, err := s.Journal(st.Round.ID)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(statuses))
	for id := range statuses {
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	changed := false
	for _, id := range ids {
		found := false
		for _, rid := range j.RunIDs {
			if rid == id {
				found = true
				break
			}
		}
		if !found {
			j.RunIDs = append(j.RunIDs, id)
			changed = true
		}
		if result, terminal := runActionOutcome(statuses[id]); terminal {
			if addOrUpdateRunAction(&j, id, result) {
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return s.writeJournal(j)
}

// AppendChecks records check-class workflow node results for the active round.
func (s *Store) AppendChecks(runID string, checks []RunCheckInput) error {
	if len(checks) == 0 {
		return nil
	}
	unlock, lerr := s.lock()
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil || st.Round == nil || st.Round.Status != "started" || !time.Now().UTC().Before(st.Round.LeaseExpiresAt) {
		return err
	}
	j, err := s.Journal(st.Round.ID)
	if err != nil {
		return err
	}
	at := time.Now().UTC()
	for _, c := range checks {
		addCheck(&j, c.Kind, c.Passed, c.Violations, c.Evidence, runID, at)
	}
	return s.writeJournal(j)
}

// AppendDecision records a workflow decision-node answer in the active round journal.
func (s *Store) AppendDecision(node, actor, prompt, answer, runID string, options []string) error {
	unlock, lerr := s.lock()
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil || st.Round == nil || st.Round.Status != "started" || !time.Now().UTC().Before(st.Round.LeaseExpiresAt) {
		return err
	}
	j, err := s.Journal(st.Round.ID)
	if err != nil {
		return err
	}
	at := nowRFC3339()
	id := nextDecisionID(&j)
	j.Decisions = append(j.Decisions, JournalDecision{ID: id, Source: "decision-node", Node: node, RunID: runID, Actor: actor, Question: prompt, Options: append([]string(nil), options...), Choice: answer, At: at})
	j.Actions = append(j.Actions, JournalAction{ID: nextActionID(&j), Kind: "decision", Ref: id, Result: "ok", At: at})
	return s.writeJournal(j)
}
