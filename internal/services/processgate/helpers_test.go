// 本文件（helpers_test.go）：processgate 测试夹具——临时 git 仓库、架构/项目/ROADMAP 基线、CR/devnote 构造与断言。
//
// truss: v2.7.12-alpha

package processgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
	twcround "github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

const defaultProjectJSON = `{
  "schemaVersion": "twc/v1",
  "name": "gate-test",
  "description": "process gate test project",
  "acceptance": ["go test ./..."],
  "developmentMode": "framework"
}
`

const defaultWorkflowJSON = `{
  "schemaVersion": "twc/v1",
  "nodes": [
    {"id": "check", "builtin": "project-check"},
    {"id": "decision-gate", "builtin": "decision-gate", "after": ["check"]},
    {"id": "review-gate", "builtin": "review-gate", "after": ["check"]}
  ]
}
`

// gateRepo 是一个临时 git 仓库项目夹具。
type gateRepo struct {
	t       *testing.T
	root    string
	dataDir string
}

// newGateRepo 创建临时仓库并设置本地 git 身份（不依赖全局 git 配置）。
func newGateRepo(t *testing.T) *gateRepo {
	t.Helper()
	root := t.TempDir()
	r := &gateRepo{t: t, root: root, dataDir: t.TempDir()}
	r.git("init", "-q")
	r.git("config", "user.name", "Process Gate Test")
	r.git("config", "user.email", "processgate@example.test")
	r.git("config", "core.autocrlf", "false")
	r.git("config", "commit.gpgsign", "false")
	r.git("config", "tag.gpgsign", "false")
	return r
}

// gitAt 在任意目录执行 git 并返回修剪后的输出；失败直接终止测试。
func gitAt(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %s 失败: %v\n%s", dir, strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *gateRepo) git(args ...string) string {
	r.t.Helper()
	return gitAt(r.t, r.root, args...)
}

func (r *gateRepo) write(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatalf("写入 %s 失败: %v", rel, err)
	}
}

func (r *gateRepo) remove(rel string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.root, filepath.FromSlash(rel))); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.t.Fatalf("删除 %s 失败: %v", rel, err)
	}
}

func (r *gateRepo) commit(msg string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

func (r *gateRepo) head() string {
	r.t.Helper()
	return r.git("rev-parse", "HEAD")
}

// sideCommit 创建一个不在当前 HEAD 历史上的悬空提交（用于“非祖先”测试）。
func (r *gateRepo) sideCommit() string {
	r.t.Helper()
	tree := r.git("rev-parse", "HEAD^{tree}")
	return r.git("commit-tree", tree, "-m", "side commit")
}

// testArchMap 返回与 0116 §4.1 示例一致的默认架构配置（测试可修改后序列化）。
func testArchMap() map[string]any {
	return map[string]any{
		"schemaVersion": "twc/v1",
		"mode":          "framework",
		"sensitivePaths": []any{
			"truss.project/architecture.json", "truss.project/project.json", "truss.project/workflows/**",
			"cmd/**", "internal/**", "sdk/**", "twc/**",
		},
		"decisionPaths": []any{
			"truss.project/architecture.json", "truss.project/workflows/**",
			"sdk/**", "internal/contract/**", "twc/**",
		},
		"guards": map[string]any{
			"review": map[string]any{
				"baselineRef":        "",
				"maxFiles":           10,
				"maxChangedLines":    500,
				"excludePaths":       []any{".codereview/**", ".devnote/**", "docs/**", "ROADMAP.md", "README.md", "dist/**", ".truss/**"},
				"requireOnMilestone": true,
			},
			"decision": map[string]any{"requireOnMilestone": true},
		},
	}
}

func reviewGuardMap(m map[string]any) map[string]any {
	return m["guards"].(map[string]any)["review"].(map[string]any)
}

func decisionGuardMap(m map[string]any) map[string]any {
	return m["guards"].(map[string]any)["decision"].(map[string]any)
}

// archJSON 序列化默认架构配置并允许测试按需修改。
func archJSON(t *testing.T, mutate func(m map[string]any)) string {
	t.Helper()
	m := testArchMap()
	if mutate != nil {
		mutate(m)
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("序列化架构配置失败: %v", err)
	}
	return string(raw) + "\n"
}

// simpleArchJSON 返回只含 sensitivePaths/decisionPaths、省略 guards 的配置（用于验证默认值）。
func simpleArchJSON(sensitive, decision []string) string {
	m := map[string]any{
		"schemaVersion":  "twc/v1",
		"mode":           "framework",
		"sensitivePaths": sensitive,
		"decisionPaths":  decision,
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	return string(raw) + "\n"
}

// roadmapMarkdown 生成含 ## 里程碑 表的 ROADMAP；statuses 为 里程碑 → 状态。
func roadmapMarkdown(statuses map[string]string) string {
	ids := make([]string, 0, len(statuses))
	for id := range statuses {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	b.WriteString("# ROADMAP — gate test\n\n")
	b.WriteString("## 里程碑\n\n")
	b.WriteString("| 里程碑 | 归属 | 状态 | 成果 / 验收 |\n|---|---|---|---|\n")
	for _, id := range ids {
		fmt.Fprintf(&b, "| %s | v2 后续 | %s | test milestone |\n", id, statuses[id])
	}
	return b.String()
}

func defaultRoadmap() string {
	return roadmapMarkdown(map[string]string{"v2-24": "已完成", "v2-25": "未开始", "v2-26": "未开始"})
}

// baseline 写入默认 project.json/workflow/ROADMAP/src 并提交，返回基线提交。
func (r *gateRepo) baseline(arch string) string {
	r.t.Helper()
	return r.baselineWith(arch, defaultProjectJSON, defaultRoadmap())
}

// baselineWith 允许测试自定义 project.json 与 ROADMAP（空值使用默认）。
func (r *gateRepo) baselineWith(arch, projectJSON, roadmap string) string {
	r.t.Helper()
	if arch == "" {
		arch = archJSON(r.t, nil)
	}
	if projectJSON == "" {
		projectJSON = defaultProjectJSON
	}
	if roadmap == "" {
		roadmap = defaultRoadmap()
	}
	r.write("truss.project/project.json", projectJSON)
	r.write("truss.project/architecture.json", arch)
	r.write("truss.project/workflows/default.json", defaultWorkflowJSON)
	r.write("ROADMAP.md", roadmap)
	r.write("src/app.go", "package src\n\nfunc App() string { return \"v1\" }\n")
	return r.commit("baseline")
}

// startRound 通过 twc/round 开启一个 active write round 并返回 round ID。
func (r *gateRepo) startRound() string {
	r.t.Helper()
	store, err := twcround.OpenStore(r.root, r.dataDir)
	if err != nil {
		r.t.Fatalf("OpenStore 失败: %v", err)
	}
	res, err := store.StartWithWorkflow("default", "check")
	if err != nil {
		r.t.Fatalf("round start 失败: %v", err)
	}
	if res.Round.ID == "" {
		r.t.Fatal("round ID 为空")
	}
	return res.Round.ID
}

// runGate 在指定项目根/dataDir 上直接调用 Builtins() 里的门禁。
func runGate(t *testing.T, gate, root, dataDir string) (gateReport, error) {
	t.Helper()
	return runGateCtx(t, context.Background(), gate, root, dataDir)
}

func runGateCtx(t *testing.T, ctx context.Context, gate, root, dataDir string) (gateReport, error) {
	t.Helper()
	fn, ok := Builtins()[gate]
	if !ok || fn == nil {
		t.Fatalf("builtin %q 未注册", gate)
	}
	raw, err := fn(ctx, workflow.Env{ProjectRoot: root, DataDir: dataDir})
	var rep gateReport
	if len(raw) > 0 {
		if jerr := json.Unmarshal(raw, &rep); jerr != nil {
			t.Fatalf("门禁输出不是合法 JSON: %v\n%s", jerr, raw)
		}
	}
	return rep, err
}

func (r *gateRepo) run(gate string) (gateReport, error) {
	r.t.Helper()
	return runGate(r.t, gate, r.root, r.dataDir)
}

// requirePass 断言门禁成功返回。
func requirePass(t *testing.T, rep gateReport, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("期望门禁通过，实际失败: %v\nreport=%+v", err, rep)
	}
	if !rep.OK {
		t.Fatalf("通过时 ok 应为 true: %+v", rep)
	}
	if rep.RuleID != "" {
		t.Fatalf("通过时不应有 ruleId，实际 %q", rep.RuleID)
	}
}

// requireRuleError 断言门禁以指定规则失败，错误文本包含规则 ID、修复步骤与给定关键字。
func requireRuleError(t *testing.T, rep gateReport, err error, rule string, substrings ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 %s 失败，实际通过: %+v", rule, rep)
	}
	msg := err.Error()
	if !strings.Contains(msg, rule) {
		t.Fatalf("错误文本缺少规则 ID %s: %s", rule, msg)
	}
	if !strings.Contains(msg, "修复：") {
		t.Fatalf("错误文本缺少修复步骤: %s", msg)
	}
	if rep.RuleID != rule {
		t.Fatalf("report.ruleId=%q，期望 %q（错误：%s）", rep.RuleID, rule, msg)
	}
	if rep.OK {
		t.Fatalf("失败时 report.ok 应为 false")
	}
	for _, sub := range substrings {
		if !strings.Contains(msg, sub) {
			t.Fatalf("错误文本缺少 %q: %s", sub, msg)
		}
	}
}

func triggerKinds(rep gateReport) []string {
	out := make([]string, 0, len(rep.Triggers))
	for _, tr := range rep.Triggers {
		out = append(out, tr.Kind)
	}
	return out
}

func hasTrigger(rep gateReport, kind string) bool {
	for _, tr := range rep.Triggers {
		if tr.Kind == kind {
			return true
		}
	}
	return false
}

func triggerDetails(rep gateReport, kind string) []string {
	out := make([]string, 0)
	for _, tr := range rep.Triggers {
		if tr.Kind == kind {
			out = append(out, tr.Detail)
		}
	}
	return out
}

// validRound 返回一份满足 0116 §4.8 要求的最小 accepted CR round。
func validRound(roundID, date, base, head string) records.Round {
	return records.Round{
		Schema:     records.SchemaRound,
		RoundID:    roundID,
		Date:       date,
		BaseCommit: base,
		HeadCommit: head,
		Status:     "accepted",
		Reviewer:   "independent reviewer",
		Verifier:   "independent verifier",
		NotesFile:  "README.md",
		Findings:   []records.Finding{},
		Acceptance: &records.Acceptance{
			AcceptedByRole: "verifier",
			Outcome:        "accepted",
			Evidence:       "acceptance.md",
			Date:           date,
		},
	}
}

func (r *gateRepo) writeRoundRaw(dir, raw string) string {
	r.t.Helper()
	rel := ".codereview/" + dir + "/round.json"
	r.write(rel, raw)
	return rel
}

func (r *gateRepo) writeRound(round records.Round) string {
	r.t.Helper()
	if strings.TrimSpace(round.RoundID) == "" {
		r.t.Fatal("writeRound 需要 RoundID；测试异常记录请用 writeRoundRaw")
	}
	raw, err := json.MarshalIndent(round, "", "  ")
	if err != nil {
		r.t.Fatalf("序列化 round 失败: %v", err)
	}
	return r.writeRoundRaw(round.RoundID, string(raw)+"\n")
}

// devnoteSpec 构造满足 records.ParseDevnote 的测试 devnote；OmitSection 可省略四节之一。
type devnoteSpec struct {
	ID          string
	Title       string
	Date        string
	Status      string
	RoundID     string
	Milestones  []string
	OmitSection string
}

func (s devnoteSpec) markdown(t *testing.T) string {
	t.Helper()
	if s.ID == "" {
		s.ID = "0120"
	}
	if s.Title == "" {
		s.Title = "门禁测试决策"
	}
	if s.Date == "" {
		s.Date = "2027-01-02"
	}
	if s.Status == "" {
		s.Status = "accepted"
	}
	milestones := s.Milestones
	if milestones == nil {
		milestones = []string{}
	}
	meta := map[string]any{
		"schema":       records.SchemaDevnote,
		"id":           s.ID,
		"title":        s.Title,
		"date":         s.Date,
		"status":       s.Status,
		"milestones":   milestones,
		"roundId":      s.RoundID,
		"crIds":        []string{},
		"supersedes":   []string{},
		"supersededBy": []string{},
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		t.Fatalf("序列化 devnote meta 失败: %v", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s %s\n\n", s.ID, s.Title)
	b.WriteString("```truss-meta\n")
	b.Write(raw)
	b.WriteString("\n```\n\n")
	sections := []struct{ name, body string }{
		{"背景", "门禁测试需要决定记录。"},
		{"备选方案", "A：不记录；B：写 accepted devnote（采用）。"},
		{"决策", "按 B 执行。"},
		{"后果", "需要维护索引与记录。"},
	}
	for _, sec := range sections {
		if sec.name == s.OmitSection {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", sec.name, sec.body)
	}
	return b.String()
}

// writeDevnote 写入 .devnote/<id>-gate-test.md 并返回相对路径。
func (r *gateRepo) writeDevnote(spec devnoteSpec) string {
	r.t.Helper()
	if spec.ID == "" {
		spec.ID = "0120"
	}
	rel := ".devnote/" + spec.ID + "-gate-test.md"
	r.write(rel, spec.markdown(r.t))
	return rel
}

// repeatLines 生成 n 行内容（每行 "<prefix>-<i>"，行尾换行）。
func repeatLines(n int, prefix string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s-%d\n", prefix, i)
	}
	return b.String()
}
