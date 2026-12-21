// 本文件（devnote_builtins.go）：devnote/cr 确定性记录门禁与 devnote 索引编制。
//
// 职责：devnote-check 验证 devnote 命名/标题/元数据/新格式模板；devnote-index 从文件头重建 .devnote/README.md 索引表；
// cr-format 验证最新 CR 轮次的 README/RESULT 存在与基础 Markdown 格式。
//
// truss: v2.5.8-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

var (
	devnoteNameRE  = regexp.MustCompile(`^(\d{4})-.+\.md$`)
	devnoteTitleRE = regexp.MustCompile(`^#\s+(\d{4})(?:\s+|[·:：\-]\s*)(.+?)\s*$`)
)

type devnoteEntry struct {
	num       string
	file      string
	date      string
	title     string
	status    string
	milestone string
}

func parseDevnoteEntry(name, text string) (devnoteEntry, error) {
	e := devnoteEntry{file: name}
	nm := devnoteNameRE.FindStringSubmatch(name)
	if nm == nil {
		return e, fmt.Errorf("%s: 文件名必须为 NNNN-标题.md", name)
	}
	e.num = nm[1]
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	first := ""
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			first = strings.TrimSpace(l)
			break
		}
	}
	tm := devnoteTitleRE.FindStringSubmatch(first)
	if tm == nil {
		return e, fmt.Errorf("%s: 第一行必须是 '# %s 标题'", name, e.num)
	}
	if tm[1] != e.num {
		return e, fmt.Errorf("%s: 标题编号 %s 与文件编号 %s 不一致", name, tm[1], e.num)
	}
	e.title = strings.TrimSpace(tm[2])
	e.title = strings.TrimSpace(strings.TrimLeft(e.title, "·:：- "))
	head := strings.Join(lines[:min(len(lines), 15)], "\n")
	if m := regexp.MustCompile(`日期\s*[:：]\s*(\d{4}-\d{2}-\d{2})`).FindStringSubmatch(head); m != nil {
		e.date = m[1]
	} else if m := regexp.MustCompile(`(20\d{2}-\d{2}-\d{2})`).FindStringSubmatch(head); m != nil {
		e.date = m[1]
	}
	if m := regexp.MustCompile(`状态\s*[:：]\s*([^\n·]+)`).FindStringSubmatch(head); m != nil {
		s := strings.TrimSpace(m[1])
		s = strings.Trim(s, "*` ")
		if i := strings.IndexAny(s, "、，,（(；;"); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
		e.status = s
	}
	if m := regexp.MustCompile(`(?:对应里程碑|对应范围|里程碑)\s*[:：]\s*([^\n]+)`).FindStringSubmatch(head); m != nil {
		e.milestone = strings.TrimSpace(m[1])
	}
	return e, nil
}

func runDevnoteCheck(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir := filepath.Join(env.ProjectRoot, ".devnote")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("devnote-check: 读取 .devnote 失败: %w", err)
	}
	var problems []string
	checked := 0
	for _, ent := range ents {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".md") || ent.Name() == "README.md" || strings.HasPrefix(ent.Name(), "_") {
			continue
		}
		checked++
		raw, rerr := os.ReadFile(filepath.Join(dir, ent.Name()))
		if rerr != nil {
			problems = append(problems, ent.Name()+": 读取失败")
			continue
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if _, perr := parseDevnoteEntry(ent.Name(), text); perr != nil {
			problems = append(problems, perr.Error())
			continue
		}
		num := 0
		_, _ = fmt.Sscanf(ent.Name()[:4], "%d", &num)
		lines := strings.Split(text, "\n")
		head := strings.Join(lines[:min(len(lines), 15)], "\n")
		if num >= 72 && !regexp.MustCompile(`状态\s*[:：]`).MatchString(head) {
			problems = append(problems, ent.Name()+": 缺少 状态： 元数据")
		}
		if num >= 85 {
			for _, sec := range []string{"背景", "备选方案", "决策", "后果"} {
				re := regexp.MustCompile(`(?m)^##\s+` + regexp.QuoteMeta(sec) + `\s*$`)
				loc := re.FindStringIndex(text)
				if loc == nil {
					problems = append(problems, fmt.Sprintf("%s: 缺少 ## %s", ent.Name(), sec))
					continue
				}
				rest := text[loc[1]:]
				if next := regexp.MustCompile(`(?m)^##\s+`).FindStringIndex(rest); next != nil {
					rest = rest[:next[0]]
				}
				if strings.TrimSpace(rest) == "" {
					problems = append(problems, fmt.Sprintf("%s: ## %s 为空", ent.Name(), sec))
				}
			}
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("devnote-check 失败 (%d 项): %s", len(problems), strings.Join(problems, "; "))
	}
	return json.Marshal(map[string]any{"ok": true, "checked": checked})
}

func runDevnoteIndex(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir := filepath.Join(env.ProjectRoot, ".devnote")
	readmePath := filepath.Join(dir, "README.md")
	oldRaw, err := os.ReadFile(readmePath)
	if err != nil {
		return nil, fmt.Errorf("devnote-index: 读取 .devnote/README.md 失败: %w", err)
	}
	oldText := strings.ReplaceAll(string(oldRaw), "\r\n", "\n")
	oldMile := map[string]string{}
	oldStatus := map[string]string{}
	oldDate := map[string]string{}
	oldTitle := map[string]string{}
	for _, l := range strings.Split(oldText, "\n") {
		if !strings.HasPrefix(l, "| ") || !strings.Contains(l, "](0") {
			continue
		}
		cols := strings.Split(l, "|")
		if len(cols) >= 6 {
			num := ""
			if m := regexp.MustCompile(`\[(\d{4})\]`).FindStringSubmatch(cols[2]); m != nil {
				num = m[1]
			}
			if num != "" {
				oldDate[num] = strings.TrimSpace(cols[1])
				oldTitle[num] = strings.TrimSpace(cols[3])
				oldStatus[num] = strings.TrimSpace(cols[4])
				oldMile[num] = strings.TrimSpace(cols[5])
			}
		}
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var entries []devnoteEntry
	for _, ent := range ents {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".md") || ent.Name() == "README.md" || strings.HasPrefix(ent.Name(), "_") {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, ent.Name()))
		if rerr != nil {
			continue
		}
		e, perr := parseDevnoteEntry(ent.Name(), string(raw))
		if perr != nil {
			continue
		}
		if e.date == "" {
			e.date = oldDate[e.num]
		}
		if e.date == "" {
			e.date = "—"
		}
		if e.title == "" {
			e.title = oldTitle[e.num]
		}
		if e.status == "" {
			e.status = oldStatus[e.num]
		}
		if e.status == "" {
			e.status = "见正文"
		}
		if e.milestone == "" {
			e.milestone = oldMile[e.num]
		}
		if prev := oldStatus[e.num]; prev != "" && strings.HasPrefix(prev, e.status) {
			e.status = prev
		}
		if e.milestone == "" {
			e.milestone = "—"
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].date != entries[j].date {
			return entries[i].date > entries[j].date
		}
		return entries[i].num > entries[j].num
	})
	var b strings.Builder
	b.WriteString("| 日期 | 编号 | 标题 | 状态 | 对应里程碑 |\n|---|---|---|---|---|\n")
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ") }
	for _, e := range entries {
		fmt.Fprintf(&b, "| %s | [%s](%s) | %s | %s | %s |\n", e.date, e.num, e.file, esc(e.title), esc(e.status), esc(e.milestone))
	}
	head := "## 索引（按时间）"
	sec := strings.Index(oldText, head)
	if sec < 0 {
		return nil, fmt.Errorf("devnote-index: .devnote/README.md 缺少「## 索引（按时间）」小节")
	}
	rest := oldText[sec+len(head):]
	suffix := ""
	if next := strings.Index(rest, "\n## "); next >= 0 {
		suffix = rest[next:]
	}
	newText := oldText[:sec] + head + "\n\n" + strings.TrimSuffix(b.String(), "\n")
	if suffix != "" {
		newText += "\n" + suffix
	}
	changed := newText != oldText
	if changed {
		tmp, terr := os.CreateTemp(dir, "README-*.tmp")
		if terr != nil {
			return nil, terr
		}
		name := tmp.Name()
		defer os.Remove(name)
		if _, werr := tmp.WriteString(newText); werr != nil {
			_ = tmp.Close()
			return nil, werr
		}
		if cerr := tmp.Close(); cerr != nil {
			return nil, cerr
		}
		if rerr := os.Rename(name, readmePath); rerr != nil {
			return nil, rerr
		}
	}
	return json.Marshal(map[string]any{"ok": true, "count": len(entries), "changed": changed})
}

func runCRFormatCheck(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, id, err := latestCRDir(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	roundDir := filepath.Join(base, id)
	var problems []string
	for _, required := range []string{"README.md", "RESULT.md"} {
		raw, rerr := os.ReadFile(filepath.Join(roundDir, required))
		if rerr != nil || strings.TrimSpace(string(raw)) == "" {
			problems = append(problems, fmt.Sprintf("最新 CR 轮次 %s 缺少 %s", id, required))
		}
	}
	ents, rerr := os.ReadDir(roundDir)
	if rerr != nil {
		return nil, rerr
	}
	mdCount := 0
	for _, ent := range ents {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".md") {
			continue
		}
		mdCount++
		raw, rerr := os.ReadFile(filepath.Join(roundDir, ent.Name()))
		if rerr != nil {
			problems = append(problems, fmt.Sprintf("最新 CR 轮次 %s 的 %s 读取失败", id, ent.Name()))
			continue
		}
		text := strings.TrimPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\ufeff")
		lines := strings.Split(text, "\n")
		hasHeading := false
		for _, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "# ") {
				hasHeading = true
				break
			}
		}
		if !hasHeading || len(strings.TrimSpace(text)) < 20 {
			problems = append(problems, fmt.Sprintf("最新 CR 轮次 %s 的 %s 缺少一级标题或内容过短", id, ent.Name()))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("cr-format 失败: %s", strings.Join(problems, "; "))
	}
	return json.Marshal(map[string]any{"ok": true, "crDir": id, "markdownFiles": mdCount})
}
