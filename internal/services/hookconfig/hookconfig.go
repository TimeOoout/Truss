// 本文件（hookconfig.go）：0101 Hook 提示词模板配置（truss.hook-config/v1）。
//
// 只负责模板文本的校验、默认值、global/project 覆盖合并与原子存取；
// 不承载 hook 的 allow/block 决策，也不执行模板表达式。
//
// truss: v2.7.0-beta

package hookconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	Schema          = "truss.hook-config/v1"
	Version         = 1
	MaxTemplateSize = 16 << 10
	MaxFileSize     = 64 << 10
)

// Keys is the closed set of prompt sections.
var Keys = []string{
	"sessionStartIntro",
	"sessionStartWorkflows",
	"sessionStartOwnedRound",
	"sessionStartOtherWriteRound",
	"sessionStartReadRounds",
	"sessionStartGoal",
	"preToolNoRound",
	"preToolOtherOwner",
	"preToolGoalStageMismatch",
	"postToolVerify",
	"stopRoundOpen",
	"stopGoalBlocked",
	"stopGoalExhausted",
	"stopGoalDone",
	"stopGoalHalted",
	"stopGoalHostError",
}

// Params is the closed placeholder allowlist. Values are inserted literally
// as text only (never evaluated, included, or treated as shell syntax).
var Params = []string{
	"hook_event", "host", "tool", "project_name", "project_root",
	"workflow_ids", "active_round_id", "active_round_workflow", "active_round_node",
	"owner_session", "lease_expires_at", "read_rounds",
	"goal_id", "goal_text", "goal_stage", "goal_rounds", "goal_max_rounds",
	"goal_no_progress", "goal_instructions", "goal_last_error", "goal_reason",
	"stop_hook_active", "goal_status",
}

var placeholderRE = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

func keySet(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, k := range list {
		out[k] = true
	}
	return out
}

var keySetValue = keySet(Keys)
var paramSetValue = keySet(Params)

// Config is the on-disk truss.hook-config/v1 file.
type Config struct {
	Schema  string            `json:"schema"`
	Version int               `json:"version"`
	Prompts map[string]string `json:"prompts"`
}

// ScopeState is a raw config layer plus parse/validation diagnostics.
type ScopeState struct {
	Path    string            `json:"path"`
	Exists  bool              `json:"exists"`
	Prompts map[string]string `json:"prompts"`
	Error   string            `json:"error,omitempty"`
}

// Resolved is the read-only snapshot used by both hooks and the workbench.
type Resolved struct {
	Defaults    map[string]string `json:"defaults"`
	Global      ScopeState        `json:"global"`
	Project     ScopeState        `json:"project"`
	Effective   map[string]string `json:"effective"`
	Sources     map[string]string `json:"sources"`
	Warnings    []string          `json:"warnings"`
	Keys        []string          `json:"keys"`
	Params      []string          `json:"params"`
	ProjectRoot string            `json:"projectRoot,omitempty"`
	ProjectID   string            `json:"projectId,omitempty"`
	GlobalPath  string            `json:"globalPath"`
	ProjectPath string            `json:"projectPath,omitempty"`
}

// Defaults returns the built-in templates equivalent to the pre-0101 prompts.
func Defaults() map[string]string {
	return map[string]string{
		"sessionStartIntro":           "[Truss hook] 本项目使用 Truss workflow 治理：不要自己反复重放检查步骤。\n修改后用 `truss run -workflow <id> .` 执行编排，失败时只读失败节点输出再修。\n",
		"sessionStartWorkflows":       "可用 workflow: {{workflow_ids}}\n纯问答/只读不需要 round，也不受项目 active write round 阻塞；准备修改项目文件时，再运行 `truss twc context -workflow <id> -node <入口节点>` + `truss twc round start -workflow <id> -node <节点> --access write`。\n",
		"sessionStartOwnedRound":      "当前活动 write round: {{active_round_id}}（workflow={{active_round_workflow}} node={{active_round_node}}，owner=当前会话）",
		"sessionStartOtherWriteRound": "另一个会话正在修改这个项目（round {{active_round_id}}，owner session {{owner_session}}，lease 到期 {{lease_expires_at}}），读取的文件可能正在变化；只读问答可继续，发现结果异常可等该 round finish 或 lease 过期后重试。",
		"sessionStartReadRounds":      "\n存在 active read round（只读，不占写锁、不作为写冲突）：{{read_rounds}}。",
		"sessionStartGoal":            "\n[goal] {{goal_id}}：{{goal_text}}（stage={{goal_stage}}，预算 {{goal_rounds}}/{{goal_max_rounds}} 轮，noProgress={{goal_no_progress}}）{{goal_instructions}}",
		"preToolNoRound":              "编辑前先走 Truss 检查点：运行 `truss twc context -workflow <id> -node <节点>` 并 `truss twc round start -workflow <id> -node <节点> --access write`，然后按该 workflow 执行（truss hook: no active write round）。",
		"preToolOtherOwner":           "当前项目的 active write round {{active_round_id}} 未绑定 owner session 或属于另一个 DSH 会话（owner session {{owner_session}}，lease 到 {{lease_expires_at}}）；只读问答可继续，编辑请等待该 round finish 或 lease 过期，不要抢占、不要自动开第二个。",
		"preToolGoalStageMismatch":    "当前 round {{active_round_id}} 不属于 goal {{goal_id}} 的阶段 {{goal_stage}}（应为 {{goal_reason}}）；运行 truss goal context 查看下一步。",
		"postToolVerify":              "修改后请用 `truss run -workflow <id> .` 验证；不要把已编排的检查手工重放一遍。",
		"stopRoundOpen":               "active round {{active_round_id}} 尚未 finish；先完成 truss run 并用 `truss twc round finish` 收口后再停止。",
		"stopGoalBlocked":             "goal {{goal_id}} 的阶段 {{goal_stage}} 尚未通过验收（轮次 {{goal_rounds}}/{{goal_max_rounds}}）。{{goal_last_error}}下一步：{{goal_instructions}}",
		"stopGoalExhausted":           "goal {{goal_id}} 停止自动推进：{{goal_reason}}（{{goal_rounds}}/{{goal_max_rounds}} 轮）。请人工查看 truss goal status。",
		"stopGoalDone":                "goal {{goal_id}} 全部阶段通过（{{goal_rounds}}/{{goal_max_rounds}} 轮）。",
		"stopGoalHalted":              "goal {{goal_id}} 已停止（{{goal_status}}），请人工查看 truss goal status。",
		"stopGoalHostError":           "goal {{goal_id}} 的确定性验收暂时无法执行（宿主不可达或检查出错：{{goal_last_error}}）；请先启动/检查 Truss 宿主，然后运行 truss goal status 或 truss goal check。",
	}
}

func GlobalPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return filepath.Join(dataDir, "hooks", "config.json")
}

func ProjectPath(projectRoot string) string {
	if strings.TrimSpace(projectRoot) == "" {
		return ""
	}
	return filepath.Join(projectRoot, "truss.project", "hooks.json")
}

func ValidatePrompts(prompts map[string]string) error {
	total := 0
	for key, value := range prompts {
		if !keySetValue[key] {
			return fmt.Errorf("未知模板 key %q", key)
		}
		if len(value) > MaxTemplateSize {
			return fmt.Errorf("模板 %s 超过 %d 字节", key, MaxTemplateSize)
		}
		total += len(value)
		for _, m := range placeholderRE.FindAllStringSubmatch(value, -1) {
			param := strings.TrimSpace(m[1])
			if !paramSetValue[param] || strings.ContainsAny(param, " \t\r\n") {
				return fmt.Errorf("模板 %s 使用了未知占位符 %s", key, m[0])
			}
		}
	}
	if total > MaxFileSize {
		return fmt.Errorf("提示词总大小超过 %d 字节", MaxFileSize)
	}
	return nil
}

func parseScope(raw []byte) (map[string]string, error) {
	if len(raw) > MaxFileSize {
		return nil, fmt.Errorf("文件超过 %d 字节", MaxFileSize)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f Config
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("JSON 非法: %w", err)
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("schema 应为 %s", Schema)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("version 应为 %d", Version)
	}
	if f.Prompts == nil {
		f.Prompts = map[string]string{}
	}
	if err := ValidatePrompts(f.Prompts); err != nil {
		return nil, err
	}
	return f.Prompts, nil
}

func readScope(path string) ScopeState {
	st := ScopeState{Path: path, Prompts: map[string]string{}}
	if path == "" {
		return st
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st
	}
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Exists = true
	func() {
		defer func() {
			if r := recover(); r != nil {
				st.Error = fmt.Sprint(r)
			}
		}()
		prompts, perr := parseScope(raw)
		if perr != nil {
			st.Error = perr.Error()
			return
		}
		st.Prompts = prompts
	}()
	return st
}

// Load merges default < global < project per key. Invalid layers are ignored
// (warning recorded) so a hand-edited broken file never crashes a hook.
func Load(dataDir, projectRoot string) Resolved {
	r := Resolved{
		Defaults: Defaults(), Effective: map[string]string{}, Sources: map[string]string{},
		Warnings: []string{}, Keys: append([]string(nil), Keys...), Params: append([]string(nil), Params...),
		ProjectRoot: projectRoot, GlobalPath: GlobalPath(dataDir),
	}
	r.Global = readScope(r.GlobalPath)
	if strings.TrimSpace(projectRoot) != "" {
		r.ProjectPath = ProjectPath(projectRoot)
		r.Project = readScope(r.ProjectPath)
	} else {
		r.Project.Prompts = map[string]string{}
	}
	for _, key := range Keys {
		value := r.Defaults[key]
		source := "default"
		if v, ok := r.Global.Prompts[key]; ok {
			value, source = v, "global"
		}
		if v, ok := r.Project.Prompts[key]; ok {
			value, source = v, "project"
		}
		r.Effective[key] = value
		r.Sources[key] = source
	}
	if r.Global.Error != "" {
		r.Warnings = append(r.Warnings, "global: "+r.Global.Error)
	}
	if r.Project.Error != "" {
		r.Warnings = append(r.Warnings, "project: "+r.Project.Error)
	}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	return r
}

// Render substitutes only allowlisted placeholders. Unknown placeholders are
// left untouched (validation forbids them from saved templates).
func Render(template string, params map[string]string) string {
	return placeholderRE.ReplaceAllStringFunc(template, func(raw string) string {
		m := placeholderRE.FindStringSubmatch(raw)
		if len(m) != 2 {
			return raw
		}
		key := strings.TrimSpace(m[1])
		if !paramSetValue[key] {
			return raw
		}
		return params[key]
	})
}

func marshalFile(prompts map[string]string) ([]byte, error) {
	if prompts == nil {
		prompts = map[string]string{}
	}
	if err := ValidatePrompts(prompts); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(Config{Schema: Schema, Version: Version, Prompts: prompts}, "", "  ")
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if len(raw) > MaxFileSize {
		return nil, fmt.Errorf("配置文件超过 %d 字节", MaxFileSize)
	}
	return raw, nil
}

// SaveFile validates and atomically writes one scope override file.
func SaveFile(path string, prompts map[string]string) error {
	if path == "" {
		return fmt.Errorf("配置路径为空")
	}
	raw, err := marshalFile(prompts)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "hook-config-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ResetFile removes a scope override; inherited/default templates immediately apply.
func ResetFile(path string) error {
	if path == "" {
		return nil
	}
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// SortedKeys returns a stable copy useful for APIs and UIs.
func SortedKeys() []string {
	out := append([]string(nil), Keys...)
	sort.Strings(out)
	return out
}
