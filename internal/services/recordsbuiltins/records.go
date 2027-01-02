// 本文件（records.go）：标准记录通用 builtin（records-validate / index-build / index-check / cr-result）。
//
// 记录契约见 .devnote/0087-records-contract-and-workflow-order.md；模板来自 internal/contract/records。
//
// truss: v2.7.11-alpha

package recordsbuiltins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	twcround "github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

func parseRoadmapMilestones(text string) (map[string]bool, error) {
	out := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	in := false
	headerSeen := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "## ") {
			heading := strings.TrimSpace(strings.TrimPrefix(t, "## "))
			in = strings.Contains(heading, "里程碑")
			headerSeen = false
			continue
		}
		// 子标题（如按版本分组的 ### v2.7）开启一张新表：重置表头状态，
		// 但仍在同一个「里程碑」章节内。
		if strings.HasPrefix(t, "#") {
			headerSeen = false
			continue
		}
		if !in || !strings.HasPrefix(t, "|") {
			continue
		}
		cols := strings.Split(strings.Trim(t, "|"), "|")
		if len(cols) == 0 {
			continue
		}
		if !headerSeen {
			headerSeen = true
			continue
		}
		if strings.Contains(cols[0], "---") || strings.Contains(t, "---") || strings.TrimSpace(cols[0]) == "编号" {
			continue
		}
		id := strings.TrimSpace(cols[0])
		if id != "" && id != "id" {
			if out[id] {
				return nil, fmt.Errorf("ROADMAP 里程碑重复: %s", id)
			}
			out[id] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ROADMAP 没有可解析的 ## 里程碑 表")
	}
	return out, nil
}

func recordsValidate(projectRoot string) error {
	_, roadmapText, err := records.LoadRoadmap(projectRoot)
	if err != nil {
		return err
	}
	milestones, err := parseRoadmapMilestones(roadmapText)
	if err != nil {
		return err
	}
	devnotes, err := records.LoadDevnotes(projectRoot)
	if err != nil {
		return err
	}
	rounds, err := records.LoadRounds(projectRoot)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, d := range devnotes {
		if ids[d.ID] {
			return fmt.Errorf("devnote id 重复: %s", d.ID)
		}
		ids[d.ID] = true
	}
	findingOwner := map[string]string{}
	for _, r := range rounds {
		for _, f := range r.Findings {
			if prev, ok := findingOwner[f.ID]; ok {
				return fmt.Errorf("finding id 重复: %s（%s 与 %s）", f.ID, prev, r.RoundID)
			}
			findingOwner[f.ID] = r.RoundID
		}
	}
	for _, d := range devnotes {
		for _, m := range d.Milestones {
			if !milestones[m] {
				return fmt.Errorf("devnote %s 悬空 milestone 外键: %s", d.ID, m)
			}
		}
		for _, cr := range d.CRIds {
			if _, ok := findingOwner[cr]; !ok {
				return fmt.Errorf("devnote %s 悬空 crId 外键: %s", d.ID, cr)
			}
		}
		for _, ref := range append(append([]string{}, d.Supersedes...), d.SupersededBy...) {
			if ref != "" && !ids[ref] {
				return fmt.Errorf("devnote %s 悬空 supersedes/supersededBy 外键: %s", d.ID, ref)
			}
		}
	}
	for _, r := range rounds {
		notesFile := r.NotesFile
		if notesFile == "" {
			notesFile = "README.md"
		}
		notesPath := filepath.Join(projectRoot, ".codereview", r.RoundID, filepath.FromSlash(notesFile))
		notesRaw, err := os.ReadFile(notesPath)
		if err != nil || strings.TrimSpace(string(notesRaw)) == "" {
			return fmt.Errorf("round %s 缺少 notesFile %s", r.RoundID, notesFile)
		}
		if !strings.Contains(string(notesRaw), r.RoundID) {
			return fmt.Errorf("round %s 的 %s 未提及 roundId（视图不一致）", r.RoundID, notesFile)
		}
		for _, f := range r.Findings {
			if f.DevnoteID != "" && !ids[f.DevnoteID] {
				return fmt.Errorf("round %s finding %s 悬空 devnoteId 外键: %s", r.RoundID, f.ID, f.DevnoteID)
			}
			if f.Milestone != "" && !milestones[f.Milestone] {
				return fmt.Errorf("round %s finding %s 悬空 milestone 外键: %s", r.RoundID, f.ID, f.Milestone)
			}
			if !strings.Contains(string(notesRaw), f.ID) {
				return fmt.Errorf("round %s 的 %s 缺少 finding %s（视图与 round.json 不一致）", r.RoundID, notesFile, f.ID)
			}
		}
		if r.Status != "open" {
			resultPath := filepath.Join(projectRoot, ".codereview", r.RoundID, "RESULT.md")
			resultRaw, err := os.ReadFile(resultPath)
			if err != nil || strings.TrimSpace(string(resultRaw)) == "" {
				return fmt.Errorf("round %s status=%s 缺少 RESULT.md", r.RoundID, r.Status)
			}
			for _, f := range r.Findings {
				if !strings.Contains(string(resultRaw), f.ID) {
					return fmt.Errorf("round %s 的 RESULT.md 缺少 finding %s", r.RoundID, f.ID)
				}
			}
		}
	}
	return nil
}

func runRecordsValidate(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := recordsValidate(env.ProjectRoot); err != nil {
		return nil, fmt.Errorf("records-validate 失败: %w", err)
	}
	journals := 0
	if strings.TrimSpace(env.DataDir) != "" {
		store, oerr := twcround.OpenStore(env.ProjectRoot, env.DataDir)
		if oerr != nil {
			return nil, fmt.Errorf("records-validate journal 失败: %w", oerr)
		}
		var jerr error
		journals, jerr = validateRoundJournals(store)
		if jerr != nil {
			return nil, fmt.Errorf("records-validate journal 失败: %w", jerr)
		}
	}
	d, _ := records.LoadDevnotes(env.ProjectRoot)
	r, _ := records.LoadRounds(env.ProjectRoot)
	return json.Marshal(map[string]any{"ok": true, "devnotes": len(d), "rounds": len(r), "journals": journals})
}

// terminalRunStatus reports whether a run.json status is terminal for round-journal bookkeeping.
// succeeded_with_skips is a partial run: terminal (not active) but not a clean success (CR-387).
func terminalRunStatus(status string) bool {
	return status == "succeeded" || status == "failed" || status == runstore.StatusSucceededWithSkips
}

// expectedRunActionResult maps run.json status to the journal run-action result. A partial run
// (succeeded_with_skips) records a failed run action so journals/handoffs don't treat it as clean ok.
func expectedRunActionResult(status string) (string, bool) {
	switch status {
	case "succeeded":
		return "ok", true
	case "failed", runstore.StatusSucceededWithSkips:
		return "failed", true
	}
	return "", false
}

func validateRoundJournals(store *twcround.Store) (int, error) {
	root := store.Root()
	ids, err := store.ListJournalIDs()
	if err != nil {
		return 0, err
	}
	devnotes, derr := records.LoadDevnotes(root)
	if derr != nil {
		return 0, derr
	}
	rounds, rerr := records.LoadRounds(root)
	if rerr != nil {
		return 0, rerr
	}
	devByID := map[string]records.DevnoteMeta{}
	for _, d := range devnotes {
		devByID[d.ID] = d
	}
	roundByID := map[string]records.Round{}
	for _, r := range rounds {
		roundByID[r.RoundID] = r
	}
	state, stateErr := store.State()
	if stateErr != nil {
		return 0, stateErr
	}
	stateDir := store.StateDir()
	runRound := map[string]string{}
	runStatus := map[string]string{}
	runs := (runstore.Store{RunsDir: filepath.Join(stateDir, "runs", "workflows")}).List()
	for _, rr := range runs {
		if rr.RunID == "" {
			continue
		}
		runRound[rr.RunID] = rr.RoundID
		runStatus[rr.RunID] = rr.Status
	}
	for _, id := range ids {
		j, err := store.Journal(id)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		if j.RoundID != id {
			return 0, fmt.Errorf("%s: journal roundId=%q 与文件名不一致", id, j.RoundID)
		}
		if j.Outcome == "" {
			if state.Round == nil || state.Round.ID != id {
				return 0, fmt.Errorf("%s: active journal 未对应 rounds.json 当前 round", id)
			}
		} else if state.Round != nil && state.Round.ID == id {
			return 0, fmt.Errorf("%s: rounds.json 当前 round 仍为 started，但 journal 已终态", id)
		}
		if state.Last != nil && state.Last.ID == id && state.Last.Outcome != j.Outcome {
			return 0, fmt.Errorf("%s: journal outcome=%q 与 rounds.json last.outcome=%q 不一致", id, j.Outcome, state.Last.Outcome)
		}
		seenRuns := map[string]bool{}
		for _, rid := range j.RunIDs {
			if rid == "" || seenRuns[rid] {
				return 0, fmt.Errorf("%s: runIds 为空或重复", id)
			}
			seenRuns[rid] = true
		}
		runAction := map[string]bool{}
		for _, a := range j.Actions {
			if a.Kind == "run" && a.Ref != "" && !seenRuns[a.Ref] {
				return 0, fmt.Errorf("%s: action 引用未登记 runId %q", id, a.Ref)
			}
			if a.Kind == "run" && a.Ref != "" {
				runAction[a.Ref] = true
				if st, ok := runStatus[a.Ref]; ok {
					if want, known := expectedRunActionResult(st); known && a.Result != want {
						return 0, fmt.Errorf("%s: run action %s result=%q 与 run.json %s 不一致（应为 %q）", id, a.ID, a.Result, st, want)
					}
				}
			}
		}
		for _, rid := range j.RunIDs {
			rrRound, ok := runRound[rid]
			if !ok {
				// runs 缓存可淘汰旧 run.json；此时接受已有终态 run action 的降级校验（active 或 finished round 均可）。
				if runAction[rid] {
					continue
				}
				return 0, fmt.Errorf("%s: journal runId %q 无对应 run.json 且无已归档 run action", id, rid)
			}
			if rrRound != j.RoundID {
				return 0, fmt.Errorf("%s: run %q roundId=%q 与 journal 不一致", id, rid, rrRound)
			}
			if st, ok := runStatus[rid]; ok && terminalRunStatus(st) && !runAction[rid] {
				return 0, fmt.Errorf("%s: 终态 run %q 缺少 run action", id, rid)
			}
			if j.Outcome != "" && (runStatus[rid] == "running" || runStatus[rid] == "waiting") {
				return 0, fmt.Errorf("%s: finish 后的 round 仍绑定未终态 run %q", id, rid)
			}
		}
		for rid, rrRound := range runRound {
			if rrRound == id && !seenRuns[rid] {
				return 0, fmt.Errorf("%s: run %q 绑定本 round 但 journal runIds 缺失", id, rid)
			}
		}
		for _, a := range j.Artifacts {
			if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(a.Path))); serr != nil {
				return 0, fmt.Errorf("%s: artifact %q 不存在: %w", id, a.Path, serr)
			}
			switch a.Kind {
			case "devnote":
				if !strings.HasPrefix(a.Path, ".devnote/") || !strings.HasSuffix(a.Path, ".md") {
					return 0, fmt.Errorf("%s: devnote artifact %q 路径非法", id, a.Path)
				}
				base := filepath.Base(a.Path)
				if len(base) < 4 {
					return 0, fmt.Errorf("%s: devnote artifact %q 无编号", id, a.Path)
				}
				meta, ok := devByID[base[:4]]
				if !ok || meta.RoundID != j.RoundID {
					return 0, fmt.Errorf("%s: devnote artifact %q roundId 不匹配", id, a.Path)
				}
			case "cr-round":
				want := ".codereview/" + j.RoundID + "/round.json"
				if a.Path != want {
					return 0, fmt.Errorf("%s: cr-round artifact %q 应为 %q", id, a.Path, want)
				}
				if rr, ok := roundByID[j.RoundID]; !ok || rr.RoundID != j.RoundID {
					return 0, fmt.Errorf("%s: cr-round artifact %q 无匹配 CR round", id, a.Path)
				}
			case "acceptance":
				if !strings.HasPrefix(a.Path, ".codereview/"+j.RoundID+"/") {
					return 0, fmt.Errorf("%s: acceptance artifact %q 不在本轮 .codereview 目录", id, a.Path)
				}
			}
		}
	}
	return len(ids), nil
}

func recordsBlock(text, start, end string, block string) (string, error) {
	i := strings.Index(text, start)
	j := strings.Index(text, end)
	if i < 0 || j < 0 || j < i {
		return "", fmt.Errorf("缺少记录索引标记 %q/%q", start, end)
	}
	return text[:i] + start + "\n" + block + end + text[j+len(end):], nil
}

func mdList(items []string) string {
	if len(items) == 0 {
		return "—"
	}
	return strings.Join(items, ", ")
}

func escCell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func writeIfChanged(path string, raw []byte) (bool, error) {
	old, err := os.ReadFile(path)
	if err == nil && string(old) == string(raw) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// indexOutput 是一个由记录生成的索引/元数据文件及其预期内容。
type indexOutput struct {
	path     string
	expected []byte
}

// buildIndexOutputs 计算 index-build 的目标内容；只读，不写盘。
// 生成对象：.devnote/README.md 的 devnote 索引、.codereview/README.md 的轮次索引，
// 以及 ROADMAP.md 的 truss-meta、决策索引与轮次表。
func buildIndexOutputs(root string) ([]indexOutput, int, int, error) {
	devnotes, err := records.LoadDevnotes(root)
	if err != nil {
		return nil, 0, 0, err
	}
	rounds, err := records.LoadRounds(root)
	if err != nil {
		return nil, 0, 0, err
	}
	// devnote index needs filenames for links.
	nameByID := map[string]string{}
	ents, _ := os.ReadDir(filepath.Join(root, ".devnote"))
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			nameByID[strings.SplitN(e.Name(), "-", 2)[0]] = e.Name()
		}
	}
	sort.SliceStable(devnotes, func(i, j int) bool {
		if devnotes[i].Date != devnotes[j].Date {
			return devnotes[i].Date > devnotes[j].Date
		}
		return devnotes[i].ID > devnotes[j].ID
	})
	sort.SliceStable(rounds, func(i, j int) bool { return rounds[i].RoundID > rounds[j].RoundID })
	var devRows, roadmapDevRows, roundRows strings.Builder
	for _, d := range devnotes {
		ref := d.ID
		if n := nameByID[d.ID]; n != "" {
			ref = "[" + d.ID + "](" + n + ")"
		}
		fmt.Fprintf(&devRows, "| %s | %s | %s | %s | %s | %s | %s |\n", ref, d.Date, escCell(d.Title), d.Status, mdList([]string{d.RoundID}), mdList(d.CRIds), mdList(d.Milestones))
		roadRef := d.ID
		if n := nameByID[d.ID]; n != "" {
			roadRef = "[" + d.ID + "](.devnote/" + n + ")"
		}
		fmt.Fprintf(&roadmapDevRows, "| %s | %s | %s | %s | %s | %s | %s |\n", roadRef, d.Date, escCell(d.Title), d.Status, mdList([]string{d.RoundID}), mdList(d.CRIds), mdList(d.Milestones))
	}
	for _, r := range rounds {
		var crs, devs []string
		seenDev := map[string]bool{}
		for _, f := range r.Findings {
			crs = append(crs, f.ID)
			if f.DevnoteID != "" && !seenDev[f.DevnoteID] {
				seenDev[f.DevnoteID] = true
				devs = append(devs, f.DevnoteID)
			}
		}
		evidence := "—"
		if r.Acceptance != nil && r.Acceptance.Evidence != "" {
			evidence = r.Acceptance.Evidence
		}
		fmt.Fprintf(&roundRows, "| %s | %s | %s | %s | %s | %s | %s |\n", r.RoundID, r.Date, r.Status, mdList(crs), mdList(devs), escCell(evidence), "—")
	}
	devHeader := "| devnoteId | date | title | status | roundId | crIds | milestones |\n|---|---|---|---|---|---|---|\n"
	roundHeader := "| roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges |\n|---|---|---|---|---|---|---|\n"
	devBlock := devHeader + devRows.String()
	roadmapDevBlock := devHeader + roadmapDevRows.String()
	roundBlock := roundHeader + roundRows.String()
	var outputs []indexOutput
	devReadme := filepath.Join(root, ".devnote", "README.md")
	if raw, rerr := os.ReadFile(devReadme); rerr != nil {
		return nil, 0, 0, rerr
	} else if out, e := recordsBlock(string(raw), records.DevnoteIndexStart, records.DevnoteIndexEnd, devBlock); e != nil {
		return nil, 0, 0, e
	} else {
		outputs = append(outputs, indexOutput{path: devReadme, expected: []byte(out)})
	}
	crReadme := filepath.Join(root, ".codereview", "README.md")
	if raw, rerr := os.ReadFile(crReadme); rerr != nil {
		return nil, 0, 0, rerr
	} else if out, e := recordsBlock(string(raw), records.RoundIndexStart, records.RoundIndexEnd, roundBlock); e != nil {
		return nil, 0, 0, e
	} else {
		outputs = append(outputs, indexOutput{path: crReadme, expected: []byte(out)})
	}
	roadmapPath := filepath.Join(root, "ROADMAP.md")
	raw, err := os.ReadFile(roadmapPath)
	if err != nil {
		return nil, 0, 0, err
	}
	roadText := string(raw)
	meta, err := records.ParseRoadmapMeta(roadText)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(rounds) > 0 {
		meta.LatestRound = rounds[0].RoundID
		if rounds[0].HeadCommit != "" {
			meta.LatestCommit = rounds[0].HeadCommit
		}
		if rounds[0].Date > meta.UpdatedAt {
			meta.UpdatedAt = rounds[0].Date
		}
	}
	// updatedAt 表示 ROADMAP 最近一次变化日期，不能被较旧的 CR 轮次日期回退；
	// 变更记录（含未发版修复）通常比最近一次 CR 轮次更新。
	if latest := records.LatestChangelogDate(roadText); latest > meta.UpdatedAt {
		meta.UpdatedAt = latest
	}
	metaRaw, _ := json.MarshalIndent(meta, "", "  ")
	start := strings.Index(roadText, "```truss-meta")
	end := -1
	if start >= 0 {
		if rel := strings.Index(roadText[start+len("```truss-meta"):], "```"); rel >= 0 {
			end = start + len("```truss-meta") + rel
		}
	}
	if start < 0 || end < 0 {
		return nil, 0, 0, fmt.Errorf("ROADMAP 缺少 truss-meta block")
	}
	roadText = roadText[:start] + "```truss-meta\n" + string(metaRaw) + "\n```" + roadText[end+3:]
	if out, e := recordsBlock(roadText, records.RoadmapDecisionsStart, records.RoadmapDecisionsEnd, roadmapDevBlock); e != nil {
		return nil, 0, 0, e
	} else {
		roadText = out
	}
	if out, e := recordsBlock(roadText, records.RoadmapRoundsStart, records.RoadmapRoundsEnd, roundBlock); e != nil {
		return nil, 0, 0, e
	} else {
		roadText = out
	}
	outputs = append(outputs, indexOutput{path: roadmapPath, expected: []byte(roadText)})
	return outputs, len(devnotes), len(rounds), nil
}

func runIndexBuild(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	outputs, devnotes, rounds, err := buildIndexOutputs(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	changed := 0
	for _, o := range outputs {
		c, werr := writeIfChanged(o.path, o.expected)
		if werr != nil {
			return nil, werr
		}
		if c {
			changed++
		}
	}
	return json.Marshal(map[string]any{"ok": true, "changed": changed, "devnotes": devnotes, "rounds": rounds})
}

// runIndexCheck 是 index-build 的只检查不写入模式：按当前记录重建预期内容，
// 与实际文件逐项比较；任何索引/元数据过期都返回错误，绝不修改文件。
func runIndexCheck(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	outputs, devnotes, rounds, err := buildIndexOutputs(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	stale := []string{}
	for _, o := range outputs {
		raw, rerr := os.ReadFile(o.path)
		if rerr != nil {
			return nil, fmt.Errorf("index-check 读取 %s 失败: %w", o.path, rerr)
		}
		have := strings.ReplaceAll(string(raw), "\r\n", "\n")
		want := strings.ReplaceAll(string(o.expected), "\r\n", "\n")
		if have != want {
			rel, relErr := filepath.Rel(env.ProjectRoot, o.path)
			if relErr != nil {
				rel = o.path
			}
			stale = append(stale, filepath.ToSlash(rel))
		}
	}
	if len(stale) > 0 {
		return nil, fmt.Errorf("index-build 检查失败：记录索引过期: %s（运行 index-build 重建，devnote/cr workflow 会执行生成）", strings.Join(stale, ", "))
	}
	return json.Marshal(map[string]any{
		"ok": true, "check": true, "changed": 0, "devnotes": devnotes, "rounds": rounds, "stale": stale,
	})
}

func runCRResult(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rounds, err := records.LoadRounds(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	if len(rounds) == 0 {
		return nil, fmt.Errorf("cr-result: 没有 CR round.json")
	}
	sort.SliceStable(rounds, func(i, j int) bool { return rounds[i].RoundID > rounds[j].RoundID })
	r := rounds[0]
	if r.Status == "open" {
		return nil, fmt.Errorf("cr-result: 最新 round %s 仍为 open；请 human decision 写 disposition/acceptance 后把 status 落定", r.RoundID)
	}
	return json.Marshal(map[string]any{"ok": true, "roundId": r.RoundID, "status": r.Status, "findings": len(r.Findings)})
}
