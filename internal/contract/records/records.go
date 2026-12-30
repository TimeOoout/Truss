// 本文件（records.go）：Truss 标准记录契约（ROADMAP / devnote / CR round）解析与共享常量。
//
// truss: v2.5.8-alpha

package records

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	SchemaRoadmap = "truss.roadmap/v1"
	SchemaDevnote = "truss.devnote/v1"
	SchemaRound   = "truss.cr-round/v1"
)

var RequiredSections = []string{"背景", "备选方案", "决策", "后果"}

var DevnoteStatuses = map[string]bool{
	"draft": true, "accepted": true, "superseded": true, "rejected": true,
}

var FindingSeverities = map[string]bool{"P0": true, "P1": true, "P2": true, "P3": true}

var FindingStatuses = map[string]bool{
	"fixed": true, "deferred": true, "accepted": true, "rejected": true, "wontfix": true,
}

var RoundStatuses = map[string]bool{"open": true, "accepted": true, "closed": true}

type RoadmapMeta struct {
	Schema         string `json:"schema"`
	UpdatedAt      string `json:"updatedAt"`
	CurrentVersion string `json:"currentVersion"`
	LatestRound    string `json:"latestRound"`
	LatestCommit   string `json:"latestCommit"`
}

type DevnoteMeta struct {
	Schema       string   `json:"schema"`
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Date         string   `json:"date"`
	Status       string   `json:"status"`
	Milestones   []string `json:"milestones"`
	RoundID      string   `json:"roundId"`
	CRIds        []string `json:"crIds"`
	Supersedes   []string `json:"supersedes"`
	SupersededBy []string `json:"supersededBy"`
}

type Finding struct {
	ID          string   `json:"id"`
	Severity    string   `json:"severity"`
	Title       string   `json:"title"`
	Files       []string `json:"files"`
	Status      string   `json:"status"`
	Disposition string   `json:"disposition"`
	Evidence    string   `json:"evidence"`
	DevnoteID   string   `json:"devnoteId,omitempty"`
	Milestone   string   `json:"milestone,omitempty"`
}

type Acceptance struct {
	AcceptedByRole string `json:"acceptedByRole"`
	Outcome        string `json:"outcome"`
	Evidence       string `json:"evidence"`
	Date           string `json:"date"`
}

type Round struct {
	Schema     string      `json:"schema"`
	RoundID    string      `json:"roundId"`
	Date       string      `json:"date"`
	BaseCommit string      `json:"baseCommit"`
	HeadCommit string      `json:"headCommit"`
	Status     string      `json:"status"`
	Reviewer   string      `json:"reviewer"`
	Verifier   string      `json:"verifier"`
	NotesFile  string      `json:"notesFile"`
	Findings   []Finding   `json:"findings"`
	Acceptance *Acceptance `json:"acceptance,omitempty"`
}

func ExtractMeta(text string) ([]byte, error) {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	in := false
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if !in && t == "```truss-meta" {
			in = true
			continue
		}
		if in && t == "```" {
			return []byte(strings.Join(lines, "\n")), nil
		}
		if in {
			lines = append(lines, line)
		}
	}
	return nil, fmt.Errorf("缺少 truss-meta fenced JSON block")
}

func ParseRoadmapMeta(text string) (RoadmapMeta, error) {
	var m RoadmapMeta
	raw, err := ExtractMeta(text)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("ROADMAP truss-meta 非法: %w", err)
	}
	if m.Schema != SchemaRoadmap {
		return m, fmt.Errorf("ROADMAP truss-meta schema=%q，需要 %q", m.Schema, SchemaRoadmap)
	}
	if strings.TrimSpace(m.CurrentVersion) == "" {
		return m, fmt.Errorf("ROADMAP truss-meta 缺少 currentVersion")
	}
	return m, nil
}

var changelogDateRE = regexp.MustCompile(`^\|\s*(\d{4}-\d{2}-\d{2})\s*\|`)

// LatestChangelogDate returns the latest date (YYYY-MM-DD) among the rows of
// ROADMAP's "## 变更记录" table, or "" when the section has no dated rows.
func LatestChangelogDate(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	in := false
	latest := ""
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "## ") {
			in = t == "## 变更记录"
			continue
		}
		if !in {
			continue
		}
		if m := changelogDateRE.FindStringSubmatch(t); len(m) == 2 && m[1] > latest {
			latest = m[1]
		}
	}
	return latest
}

func ParseDevnote(name, text string) (DevnoteMeta, error) {
	var m DevnoteMeta
	if !strings.HasSuffix(name, ".md") || !strings.HasPrefix(name, "") {
		return m, fmt.Errorf("%s 不是 devnote Markdown", name)
	}
	raw, err := ExtractMeta(text)
	if err != nil {
		return m, fmt.Errorf("%s: %w", name, err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s: devnote truss-meta 非法: %w", name, err)
	}
	if m.Schema != SchemaDevnote {
		return m, fmt.Errorf("%s: schema=%q，需要 %q", name, m.Schema, SchemaDevnote)
	}
	if len(m.ID) != 4 {
		return m, fmt.Errorf("%s: devnote id=%q 必须四位数字", name, m.ID)
	}
	if !strings.HasPrefix(name, m.ID+"-") {
		return m, fmt.Errorf("%s: 文件名必须以 %s- 开头", name, m.ID)
	}
	if strings.TrimSpace(m.Title) == "" {
		return m, fmt.Errorf("%s: title 不能为空", name)
	}
	if !DevnoteStatuses[m.Status] {
		return m, fmt.Errorf("%s: status=%q 非法（draft/accepted/superseded/rejected）", name, m.Status)
	}
	if _, err := time.Parse("2006-01-02", m.Date); err != nil {
		return m, fmt.Errorf("%s: date=%q 必须 YYYY-MM-DD", name, m.Date)
	}
	first := ""
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			first = strings.TrimSpace(l)
			break
		}
	}
	if !strings.HasPrefix(first, "# "+m.ID) {
		return m, fmt.Errorf("%s: 第一行必须 '# %s 标题'", name, m.ID)
	}
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	for _, sec := range RequiredSections {
		head := "## " + sec
		idx := strings.Index(norm, head)
		if idx < 0 {
			return m, fmt.Errorf("%s: 缺少 ## %s", name, sec)
		}
		body := norm[idx+len(head):]
		if next := strings.Index(body, "\n## "); next >= 0 {
			body = body[:next]
		}
		if strings.TrimSpace(body) == "" {
			return m, fmt.Errorf("%s: ## %s 为空", name, sec)
		}
	}
	return m, nil
}

func ParseRound(raw []byte) (Round, error) {
	var r Round
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, fmt.Errorf("round.json 非法: %w", err)
	}
	if r.Schema != SchemaRound {
		return r, fmt.Errorf("round schema=%q，需要 %q", r.Schema, SchemaRound)
	}
	if strings.TrimSpace(r.RoundID) == "" {
		return r, fmt.Errorf("roundId 不能为空")
	}
	if _, err := time.Parse("2006-01-02", r.Date); err != nil {
		return r, fmt.Errorf("round %s date=%q 必须 YYYY-MM-DD", r.RoundID, r.Date)
	}
	if !RoundStatuses[r.Status] {
		return r, fmt.Errorf("round %s status=%q 非法（open/accepted/closed）", r.RoundID, r.Status)
	}
	for _, f := range r.Findings {
		if strings.TrimSpace(f.ID) == "" || !strings.HasPrefix(f.ID, "CR-") {
			return r, fmt.Errorf("round %s finding id=%q 必须 CR-xxx", r.RoundID, f.ID)
		}
		if !FindingSeverities[f.Severity] {
			return r, fmt.Errorf("round %s finding %s severity=%q 非法", r.RoundID, f.ID, f.Severity)
		}
		if !FindingStatuses[f.Status] {
			return r, fmt.Errorf("round %s finding %s status=%q 非法", r.RoundID, f.ID, f.Status)
		}
		if strings.TrimSpace(f.Title) == "" {
			return r, fmt.Errorf("round %s finding %s 缺少 title", r.RoundID, f.ID)
		}
		if r.Status != "open" && (strings.TrimSpace(f.Disposition) == "" || strings.TrimSpace(f.Evidence) == "") {
			return r, fmt.Errorf("round %s finding %s 缺 disposition/evidence", r.RoundID, f.ID)
		}
	}
	if r.Status != "open" {
		if r.Acceptance == nil || strings.TrimSpace(r.Acceptance.Outcome) == "" || strings.TrimSpace(r.Acceptance.Evidence) == "" {
			return r, fmt.Errorf("round %s status=%s 缺 acceptance/evidence", r.RoundID, r.Status)
		}
	}
	return r, nil
}

func LoadRoadmap(projectRoot string) (RoadmapMeta, string, error) {
	raw, err := os.ReadFile(filepath.Join(projectRoot, "ROADMAP.md"))
	if err != nil {
		return RoadmapMeta{}, "", err
	}
	m, err := ParseRoadmapMeta(string(raw))
	return m, string(raw), err
}

func LoadDevnotes(projectRoot string) ([]DevnoteMeta, error) {
	dir := filepath.Join(projectRoot, ".devnote")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []DevnoteMeta
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			return nil, rerr
		}
		m, perr := ParseDevnote(e.Name(), string(raw))
		if perr != nil {
			return nil, perr
		}
		out = append(out, m)
	}
	return out, nil
}

func LoadRounds(projectRoot string) ([]Round, error) {
	base := filepath.Join(projectRoot, ".codereview")
	ents, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var out []Round
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "20") {
			continue
		}
		path := filepath.Join(base, e.Name(), "round.json")
		raw, rerr := os.ReadFile(path)
		if os.IsNotExist(rerr) {
			continue
		}
		if rerr != nil {
			return nil, rerr
		}
		r, perr := ParseRound(raw)
		if perr != nil {
			return nil, fmt.Errorf("%s: %w", path, perr)
		}
		if r.RoundID != e.Name() {
			return nil, fmt.Errorf("round %s: roundId=%q 与目录 %q 不一致", path, r.RoundID, e.Name())
		}
		out = append(out, r)
	}
	return out, nil
}
