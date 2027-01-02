// 本文件（project.go）：TWC L1 的四份 schema 与离线校验。
//
// 本文件定义 twc/v1 的 ProjectSpec / WorkflowDAG / GapPluginSpec / TemplateContract，
// 解析方式沿用 manifest：JSON + 严格解码（未知字段拒绝）+ 显式版本号。
// 在全局：它是 TWC L1（确定性契约层）的第一块——所有候选项目/工作流在进入
// TrussGate 与调度之前先过这里；不依赖 LLM、不依赖已安装插件（跨文件引用校验在 check.go）。
//
// 技术路线：只用标准库 encoding/json；诊断结构与 manifest.Violation 同形
// （ruleId / severity / path / message），方便 TWC / MCP / 页面复用同一套展示。
//
// truss: v2.7.12-alpha

package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion 是当前 TWC L1 schema 的版本。
// 与插件清单的 truss/v1 是两套契约：一个描述项目，一个描述插件。
const SchemaVersion = "twc/v1"

// DirName 是自描述项目目录名（见 .devnote/0019）。
const DirName = "truss.project"

// 开发模式取值（0116）：developmentMode 合法值固定为三种；空值按 governance 兼容旧项目。
// 比较前统一做大小写/空白规范化，写入时使用小写标准值。
const (
	DevelopmentModeFramework  = "framework"
	DevelopmentModeEmbedded   = "embedded"
	DevelopmentModeGovernance = "governance"
)

// DevelopmentModes 返回全部合法开发模式（固定顺序，供提示与校验复用）。
func DevelopmentModes() []string {
	return []string{DevelopmentModeFramework, DevelopmentModeEmbedded, DevelopmentModeGovernance}
}

// NormalizeDevelopmentMode 对模式做大小写与首尾空白规范化；未知值同样返回规范化后的原文，
// 便于调用方在报错信息里展示用户输入。
func NormalizeDevelopmentMode(mode string) string {
	return strings.ToLower(strings.TrimSpace(mode))
}

// IsValidDevelopmentMode 判断模式是否在合法集合内；空字符串合法（旧项目缺省，按 governance）。
func IsValidDevelopmentMode(mode string) bool {
	switch NormalizeDevelopmentMode(mode) {
	case "", DevelopmentModeFramework, DevelopmentModeEmbedded, DevelopmentModeGovernance:
		return true
	default:
		return false
	}
}

// Severity 与 manifest.Severity 的取值保持一致。
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Violation 与 manifest.Violation 同形，便于统一展示 / 机读。
type Violation struct {
	RuleID   string   `json:"ruleId"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Message  string   `json:"message"`
}

func (v Violation) String() string {
	return fmt.Sprintf("%s %s at %s: %s", v.Severity, v.RuleID, v.Path, v.Message)
}

// Slot 描述项目 / 节点的一个输入输出槽位。
type Slot struct {
	Name string `json:"name"`
	Type string `json:"type"` // string / number / boolean / object / array / file
}

// PluginRef 是项目引用的一个插件及其配置。
type PluginRef struct {
	Version string          `json:"version"`
	Config  json.RawMessage `json:"config,omitempty"`
}

// WorkspaceSlots 是工作区槽位的读写声明（input/shared/output/tmp）。
type WorkspaceSlots struct {
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

// TWCConfig 是 TWC 的宿主配置（目前仅 planner provider；workspace 是默认，project 覆盖）。
type TWCConfig struct {
	Planner string `json:"planner,omitempty"`
}

// ProjectSpec 对应 truss.project/project.json。
type ProjectSpec struct {
	SchemaVersion string               `json:"schemaVersion"`
	Name          string               `json:"name"`
	Description   string               `json:"description"`
	Plugins       map[string]PluginRef `json:"plugins,omitempty"`
	Acceptance    []string             `json:"acceptance,omitempty"`
	Permissions   []string             `json:"permissions,omitempty"`
	FailurePolicy string               `json:"failurePolicy,omitempty"` // abort / skip / retry
	TWC           *TWCConfig           `json:"twc,omitempty"`
	// RunsCacheMaxBytes 是 runs/workflows 的缓存字节上限；0 表示不自动清理。
	// 清理会保留活动 run，以及当前 active round 的 RoundJournal 已登记 run。
	RunsCacheMaxBytes int64           `json:"runsCacheMaxBytes,omitempty"`
	Approvals         *ApprovalConfig `json:"approvals,omitempty"`
	// DevelopmentMode 是开发范式声明：framework / embedded / governance。
	// 可选；缺省或空字符串按 governance 兼容（旧项目无需迁移）。见 .devnote/0116。
	DevelopmentMode string `json:"developmentMode,omitempty"`
}

// EffectiveDevelopmentMode 返回规范化后的有效开发模式；缺省/空值按 governance。
func (s *ProjectSpec) EffectiveDevelopmentMode() string {
	if s == nil {
		return DevelopmentModeGovernance
	}
	mode := NormalizeDevelopmentMode(s.DevelopmentMode)
	if mode == "" {
		return DevelopmentModeGovernance
	}
	return mode
}

// ApprovalConfig 是 M32 运行时权限申请策略（默认关闭；approver 可为 agent / human）。
type ApprovalConfig struct {
	Enabled  bool   `json:"enabled"`
	Approver string `json:"approver,omitempty"`
}

// WorkflowNode 是 WorkflowDAG 的一个节点。
type WorkflowNode struct {
	ID             string                     `json:"id"`
	Plugin         string                     `json:"plugin,omitempty"`
	Tool           string                     `json:"tool,omitempty"`
	Builtin        string                     `json:"builtin,omitempty"`  // 宿主内置任务名（dev-workflow）；与 plugin+tool 二选一
	Decision       *WorkflowDecision          `json:"decision,omitempty"` // agent/human 中途决策节点；与 builtin/plugin+tool 三选一
	After          []string                   `json:"after,omitempty"`
	Inputs         map[string]json.RawMessage `json:"inputs,omitempty"`
	Capabilities   []string                   `json:"capabilities,omitempty"`
	TimeoutSeconds int                        `json:"timeoutSeconds,omitempty"`
	OnFailure      string                     `json:"onFailure,omitempty"` // abort / skip
}

// WorkflowDecision 是 workflow 的中途决策节点：run 暂停，等待 agent 或人回答后继续。
type WorkflowDecision struct {
	Actor   string   `json:"actor"`             // agent / human
	Prompt  string   `json:"prompt"`            // 给回答者的问题
	Options []string `json:"options,omitempty"` // 可选项；空表示自由回答
}

// WorkflowDAG 对应 truss.project/workflows/<id>.json。
// Description 是可选的面向上游调用方/工作台用户的用途说明（什么时候用、做什么），
// 不参与执行语义；旧 workflow 文件省略该字段仍然合法。
type WorkflowDAG struct {
	SchemaVersion string                   `json:"schemaVersion"`
	Description   string                   `json:"description,omitempty"`
	Inputs        map[string]WorkflowInput `json:"inputs,omitempty"`
	Nodes         []WorkflowNode           `json:"nodes"`
}

// WorkflowInput is the caller/agent -> workflow input declaration (0088).
type WorkflowInput struct {
	Type        string          `json:"type"`
	Required    bool            `json:"required,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
	Description string          `json:"description,omitempty"`
}

// GapPluginSpec 对应 truss.project/gap-plugins/<id>.json。
type GapPluginSpec struct {
	SchemaVersion       string   `json:"schemaVersion"`
	ID                  string   `json:"id"`
	Description         string   `json:"description"`
	Inputs              []Slot   `json:"inputs,omitempty"`
	Outputs             []Slot   `json:"outputs,omitempty"`
	CapabilityWhitelist []string `json:"capabilityWhitelist,omitempty"`
	Template            string   `json:"template,omitempty"`
}

// ParamSpec 是模板参数声明。
type ParamSpec struct {
	Type        string          `json:"type"`
	Description string          `json:"description,omitempty"`
	Required    bool            `json:"required,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
}

// TemplateContract 对应 truss.project/templates/<id>.json。
type TemplateContract struct {
	SchemaVersion string               `json:"schemaVersion"`
	ID            string               `json:"id"`
	Version       string               `json:"version"`
	Description   string               `json:"description,omitempty"`
	Compatible    string               `json:"compatible"`
	Params        map[string]ParamSpec `json:"params,omitempty"`
}

var (
	nameRE   = regexp.MustCompile(nameREPattern)
	nodeIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

const nameREPattern = `^[a-z0-9][a-z0-9._-]*$`

var slotTypes = map[string]bool{
	"string": true, "number": true, "boolean": true, "object": true, "array": true, "file": true,
}

var workspaceRoots = map[string]bool{"input": true, "shared": true, "output": true, "tmp": true}

// strictDecode 严格解码：未知字段拒绝、顶层不能是 null、结尾不能有多余 JSON。
func strictDecode(raw []byte, dst any) error {
	if strings.TrimSpace(string(raw)) == "null" {
		return errors.New("顶层必须是对象，不能是 null")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("JSON 结尾有多余内容")
	}
	return nil
}

func parseFail(prefix, msg string) []Violation {
	return []Violation{{RuleID: "P-000", Severity: SeverityError, Path: prefix, Message: "解析失败: " + msg}}
}

func errV(rule, prefix, msg string) Violation {
	return Violation{RuleID: rule, Severity: SeverityError, Path: prefix, Message: msg}
}

// ParseProjectSpec 解析并校验 project.json。
func ParseProjectSpec(raw []byte) (*ProjectSpec, []Violation) {
	var spec ProjectSpec
	if err := strictDecode(raw, &spec); err != nil {
		return nil, parseFail("project.json", err.Error())
	}
	// 比较前统一规范化；合法值在解析后即为小写标准值，非法值由 validateProjectSpec 报 MODE-001。
	spec.DevelopmentMode = NormalizeDevelopmentMode(spec.DevelopmentMode)
	return &spec, validateProjectSpec(&spec)
}

func validateProjectSpec(s *ProjectSpec) []Violation {
	var vs []Violation
	if s.SchemaVersion != SchemaVersion {
		vs = append(vs, errV("P-001", "project.json#schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q", SchemaVersion, s.SchemaVersion)))
	}
	if s.Name == "" || !nameRE.MatchString(s.Name) {
		vs = append(vs, errV("P-002", "project.json#name", "name 必填，且只能是小写字母、数字、. _ -"))
	}
	if strings.TrimSpace(s.Description) == "" {
		vs = append(vs, errV("P-003", "project.json#description", "description 必填（供 agent 理解项目）"))
	}

	if len(s.Acceptance) == 0 {
		vs = append(vs, errV("P-006", "project.json#acceptance", "至少需要一条 acceptance（验收标准）"))
	} else {
		for i, a := range s.Acceptance {
			if strings.TrimSpace(a) == "" {
				vs = append(vs, errV("P-006", fmt.Sprintf("project.json#acceptance[%d]", i), "acceptance 不能为空字符串"))
			}
		}
	}
	switch s.FailurePolicy {
	case "", "abort", "skip", "retry":
	default:
		vs = append(vs, errV("P-007", "project.json#failurePolicy",
			fmt.Sprintf("failurePolicy 只能是 abort / skip / retry，实际 %q", s.FailurePolicy)))
	}
	for i, perm := range s.Permissions {
		if strings.TrimSpace(perm) == "" {
			vs = append(vs, errV("P-019", fmt.Sprintf("project.json#permissions[%d]", i), "能力名不能为空"))
		}
	}
	if s.TWC != nil {
		if err := validateTWCConfig(s.TWC); err != nil {
			vs = append(vs, errV("P-020", "project.json#twc.planner", err.Error()))
		}
	}
	if s.RunsCacheMaxBytes < 0 {
		vs = append(vs, errV("P-025", "project.json#runsCacheMaxBytes", "runsCacheMaxBytes 不能为负数"))
	}
	if s.Approvals != nil && s.Approvals.Approver != "" && s.Approvals.Approver != "agent" && s.Approvals.Approver != "human" {
		vs = append(vs, errV("P-027", "project.json#approvals.approver", "approvals.approver 只能是 agent / human"))
	}
	if mode := NormalizeDevelopmentMode(s.DevelopmentMode); mode != "" {
		switch mode {
		case DevelopmentModeFramework, DevelopmentModeEmbedded, DevelopmentModeGovernance:
		default:
			vs = append(vs, errV("MODE-001", "project.json#developmentMode",
				fmt.Sprintf("developmentMode 只能是 framework / embedded / governance（缺省按 governance），实际 %q；修复：改为合法值，或运行 truss project mode <mode>", s.DevelopmentMode)))
		}
	}

	// map 遍历顺序不稳定：排序后再校验，保证诊断顺序确定。
	ids := make([]string, 0, len(s.Plugins))
	for id := range s.Plugins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ref := s.Plugins[id]
		base := "project.json#plugins." + id
		if strings.TrimSpace(id) == "" || strings.Contains(id, "..") || strings.HasPrefix(id, "/") {
			vs = append(vs, errV("P-005", base, fmt.Sprintf("插件 id 非法: %q", id)))
		}
		if strings.TrimSpace(ref.Version) == "" {
			vs = append(vs, errV("P-005", base+".version", "引用的插件必须写明 version"))
		}
		if len(ref.Config) > 0 {
			if err := ValidatePluginConfig(ref.Config); err != nil {
				vs = append(vs, errV("P-005", base+".config", err.Error()))
			}
		}
	}
	return vs
}

// validateTWCConfig 校验 twc.planner（M22 后续）：非空短名或 publisher/name 标识，不含空白，≤256 字节。
func validateTWCConfig(c *TWCConfig) error {
	p := strings.TrimSpace(c.Planner)
	if p == "" {
		return fmt.Errorf("twc.planner 不能为空")
	}
	if len(p) > 256 || strings.ContainsAny(p, " \t\r\n") {
		return fmt.Errorf("twc.planner 必须是单个插件标识（不含空白，≤256 字节）")
	}
	return nil
}

// ValidatePluginConfig 校验插件配置对象（M23）：必须是 JSON 对象，且不能包含疑似密钥字段。
// 密钥 / 令牌应走宿主 secret 或环境变量（.devnote/0019 §1）。
func ValidatePluginConfig(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("config 必须是 JSON 对象")
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return errors.New("config 必须是 JSON 对象")
	}
	if key, ok := findSecretKey(obj); ok {
		return fmt.Errorf("config 不能包含疑似密钥字段 %q（密钥 / 令牌走宿主 secret 或环境变量）", key)
	}
	return nil
}

// findSecretKey 递归查找疑似密钥字段（大小写与 _ - 不敏感）。
func findSecretKey(v any) (string, bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSecretKey(k) {
				return k, true
			}
			if kk, ok := findSecretKey(val); ok {
				return kk, true
			}
		}
	case []any:
		for _, e := range t {
			if kk, ok := findSecretKey(e); ok {
				return kk, true
			}
		}
	}
	return "", false
}

func isSecretKey(k string) bool {
	norm := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(k))
	return strings.Contains(norm, "secret") || strings.Contains(norm, "password") ||
		strings.HasSuffix(norm, "token") || strings.Contains(norm, "apikey") || strings.HasSuffix(norm, "privatekey")
}

// validateSlots 校验输入/输出槽位：名字非空且不重复、类型在枚举内。
func validateSlots(inputs, outputs []Slot, prefix string) []Violation {
	var vs []Violation
	seen := map[string]bool{}
	check := func(slots []Slot, field string) {
		for i, sl := range slots {
			base := fmt.Sprintf("%s#%s[%d]", prefix, field, i)
			if sl.Name == "" {
				vs = append(vs, errV("P-004", base+".name", "槽位 name 必填"))
			} else if seen[sl.Name] {
				vs = append(vs, errV("P-004", base+".name", fmt.Sprintf("槽位名重复: %q", sl.Name)))
			} else {
				seen[sl.Name] = true
			}
			if !slotTypes[sl.Type] {
				vs = append(vs, errV("P-004", base+".type",
					fmt.Sprintf("槽位类型只能是 string/number/boolean/object/array/file，实际 %q", sl.Type)))
			}
		}
	}
	check(inputs, "inputs")
	check(outputs, "outputs")
	return vs
}

func validateWorkspaceSlots(ws WorkspaceSlots, prefix string) []Violation {
	var vs []Violation
	check := func(list []string, field string) {
		for i, s := range list {
			if !workspaceRoots[s] {
				vs = append(vs, errV("P-008", fmt.Sprintf("%s.%s[%d]", prefix, field, i),
					fmt.Sprintf("工作区槽位只能是 input/shared/output/tmp，实际 %q", s)))
			}
		}
	}
	check(ws.Read, "read")
	check(ws.Write, "write")
	return vs
}

// ParseWorkflowDAG 解析并校验 workflow.json。
func ParseWorkflowDAG(raw []byte) (*WorkflowDAG, []Violation) {
	var dag WorkflowDAG
	if err := strictDecode(raw, &dag); err != nil {
		return nil, parseFail("workflow.json", err.Error())
	}
	return &dag, validateWorkflowDAG(&dag)
}

func validateWorkflowDAG(d *WorkflowDAG) []Violation {
	var vs []Violation
	if d.SchemaVersion != SchemaVersion {
		vs = append(vs, errV("P-001", "workflow.json#schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q", SchemaVersion, d.SchemaVersion)))
	}
	if len(d.Nodes) == 0 {
		vs = append(vs, errV("P-010", "workflow.json#nodes", "workflow 至少需要一个节点"))
		return vs
	}
	inputTypes := map[string]bool{"string": true, "number": true, "boolean": true, "object": true, "array": true}
	for name, in := range d.Inputs {
		if !nameRE.MatchString(name) {
			vs = append(vs, errV("P-030", "workflow.json#inputs."+name,
				fmt.Sprintf("input 名必须匹配 %s（小写字母/数字开头，只含 a-z 0-9 . _ -；例如 display_name，不接受 camelCase）", nameREPattern)))
		}
		if !inputTypes[in.Type] {
			vs = append(vs, errV("P-030", "workflow.json#inputs."+name+".type", "input type 只能是 string/number/boolean/object/array"))
		}
		if in.Required && len(in.Default) > 0 && strings.TrimSpace(string(in.Default)) != "null" {
			vs = append(vs, errV("P-030", "workflow.json#inputs."+name+".default", "required=true 与 default 互斥"))
		}
		if len(in.Default) > 0 && strings.TrimSpace(string(in.Default)) != "null" {
			var v any
			dec := json.NewDecoder(strings.NewReader(string(in.Default)))
			dec.UseNumber()
			if dec.Decode(&v) != nil || !workflowInputTypeOK(in.Type, v) {
				vs = append(vs, errV("P-031", "workflow.json#inputs."+name+".default", "default 不匹配 input type"))
			}
		}
	}

	ids := map[string]bool{}
	for i, n := range d.Nodes {
		base := fmt.Sprintf("workflow.json#nodes[%d]", i)
		if n.ID == "" || !nodeIDRE.MatchString(n.ID) {
			vs = append(vs, errV("P-011", base+".id", "节点 id 必填，且只能是小写字母、数字、. _ -"))
		} else if ids[n.ID] {
			vs = append(vs, errV("P-011", base+".id", fmt.Sprintf("节点 id 重复: %q", n.ID)))
		} else {
			ids[n.ID] = true
		}
		// 节点是三选一：宿主内置任务（builtin）、插件工具（plugin + tool）或中途决策（decision）。
		hasBuiltin := strings.TrimSpace(n.Builtin) != ""
		if n.Decision != nil {
			if hasBuiltin || strings.TrimSpace(n.Plugin) != "" || strings.TrimSpace(n.Tool) != "" {
				vs = append(vs, errV("P-026", base+".decision", "decision 节点不能再写 builtin / plugin / tool"))
			}
			if n.Decision.Actor != "agent" && n.Decision.Actor != "human" {
				vs = append(vs, errV("P-026", base+".decision.actor", "decision.actor 只能是 agent / human"))
			}
			if strings.TrimSpace(n.Decision.Prompt) == "" {
				vs = append(vs, errV("P-026", base+".decision.prompt", "decision.prompt 必填"))
			}
			seenOpt := map[string]bool{}
			for j, opt := range n.Decision.Options {
				opt = strings.TrimSpace(opt)
				if opt == "" || seenOpt[opt] {
					vs = append(vs, errV("P-026", fmt.Sprintf("%s.decision.options[%d]", base, j), "decision.options 不能有空值或重复"))
				}
				seenOpt[opt] = true
			}
		} else if hasBuiltin {
			if n.Plugin != "" || n.Tool != "" {
				vs = append(vs, errV("P-012", base+".builtin", "builtin 节点不能再写 plugin / tool"))
			}
			if !nameRE.MatchString(n.Builtin) {
				vs = append(vs, errV("P-012", base+".builtin", "builtin 名只能是小写字母、数字、. _ -"))
			}
		} else {
			if strings.TrimSpace(n.Plugin) == "" {
				vs = append(vs, errV("P-012", base+".plugin", "节点必须声明 plugin+tool，或 builtin"))
			}
			if strings.TrimSpace(n.Tool) == "" {
				vs = append(vs, errV("P-012", base+".tool", "节点必须声明 tool（或改用 builtin）"))
			}
		}
		switch n.OnFailure {
		case "", "abort", "skip":
		default:
			vs = append(vs, errV("P-015", base+".onFailure",
				fmt.Sprintf("onFailure 只能是 abort / skip，实际 %q", n.OnFailure)))
		}
		if n.TimeoutSeconds < 0 {
			vs = append(vs, errV("P-016", base+".timeoutSeconds", "timeoutSeconds 不能为负"))
		}
		if n.Builtin != "" || n.Decision != nil {
			if len(n.Inputs) > 0 {
				vs = append(vs, errV("P-032", base+".inputs", "只有 plugin+tool 节点可以写 inputs"))
			}
		}
	}

	// after 引用与环检测（Kahn）。
	indeg := map[string]int{}
	adj := map[string][]string{}
	afterDeps := map[string][]string{}
	for _, n := range d.Nodes {
		indeg[n.ID] = indeg[n.ID]
	}
	for i, n := range d.Nodes {
		for j, dep := range n.After {
			if dep == n.ID || !ids[dep] {
				vs = append(vs, errV("P-013", fmt.Sprintf("workflow.json#nodes[%d].after[%d]", i, j),
					fmt.Sprintf("after 引用了未定义或自身的节点: %q", dep)))
				continue
			}
			adj[dep] = append(adj[dep], n.ID)
			afterDeps[n.ID] = append(afterDeps[n.ID], dep)
			indeg[n.ID]++
		}
	}
	queue := make([]string, 0)
	for id := range ids {
		if indeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	visited := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visited++
		for _, next := range adj[cur] {
			indeg[next]--
			if indeg[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if visited != len(ids) {
		vs = append(vs, errV("P-014", "workflow.json#nodes", "workflow 的 after 关系存在环"))
	}
	// 每个节点的 after 传递闭包（可达上游），用于校验 ${<node>.output} 的引用拓扑。
	upstream := make(map[string]map[string]bool, len(d.Nodes))
	for _, n := range d.Nodes {
		if _, ok := upstream[n.ID]; !ok {
			upstream[n.ID] = afterUpstream(n.ID, afterDeps)
		}
	}
	for i, n := range d.Nodes {
		for key, raw := range n.Inputs {
			var v string
			if json.Unmarshal(raw, &v) != nil {
				continue
			}
			if !strings.HasPrefix(v, "${") {
				continue
			}
			if !strings.HasSuffix(v, "}") {
				vs = append(vs, errV("P-033", fmt.Sprintf("workflow.json#nodes[%d].inputs.%s", i, key), "引用必须整体为 ${...}"))
				continue
			}
			inner := strings.TrimSuffix(strings.TrimPrefix(v, "${"), "}")
			if strings.HasPrefix(inner, "inputs.") {
				name := strings.TrimPrefix(inner, "inputs.")
				if _, ok := d.Inputs[name]; !ok {
					vs = append(vs, errV("P-033", fmt.Sprintf("workflow.json#nodes[%d].inputs.%s", i, key), "引用了未声明的 input: "+name))
				}
			} else if inner != "project.root" {
				target := strings.TrimSuffix(inner, ".output")
				if !strings.HasSuffix(inner, ".output") || !ids[target] {
					vs = append(vs, errV("P-033", fmt.Sprintf("workflow.json#nodes[%d].inputs.%s", i, key), "只支持 ${inputs.name} / ${project.root} / ${<node>.output}"))
					continue
				}
				if !upstream[n.ID][target] {
					vs = append(vs, errV("P-033", fmt.Sprintf("workflow.json#nodes[%d].inputs.%s", i, key),
						fmt.Sprintf("引用的节点 %q 不是 after 可达上游（需在节点 %q 的 after 传递闭包内）", target, n.ID)))
				}
			}
		}
	}
	return vs
}

// afterUpstream 返回 start 节点沿 after 边可达的全部上游节点（不含 start 自身，
// 除非存在把 start 绕回来的环）。只遍历已校验存在的 after 依赖；环另行报 P-014。
func afterUpstream(start string, deps map[string][]string) map[string]bool {
	seen := map[string]bool{}
	stack := append([]string(nil), deps[start]...)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		stack = append(stack, deps[cur]...)
	}
	return seen
}

func workflowInputTypeOK(t string, v any) bool {
	switch t {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	}
	return false
}

// ParseGapPluginSpec 解析并校验 gap-plugins/<id>.json。
func ParseGapPluginSpec(raw []byte) (*GapPluginSpec, []Violation) {
	var g GapPluginSpec
	if err := strictDecode(raw, &g); err != nil {
		return nil, parseFail("gap-plugin.json", err.Error())
	}
	return &g, validateGapPluginSpec(&g, "gap-plugin.json")
}

func validateGapPluginSpec(g *GapPluginSpec, prefix string) []Violation {
	var vs []Violation
	if g.SchemaVersion != SchemaVersion {
		vs = append(vs, errV("P-001", prefix+"#schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q", SchemaVersion, g.SchemaVersion)))
	}
	if g.ID == "" || !nameRE.MatchString(g.ID) {
		vs = append(vs, errV("P-034", prefix+"#id", "缺口 id 必填，且只能是小写字母、数字、. _ -"))
	}
	if strings.TrimSpace(g.Description) == "" {
		vs = append(vs, errV("P-034", prefix+"#description", "缺口 description 必填"))
	}
	vs = append(vs, validateSlots(g.Inputs, g.Outputs, prefix)...)
	for i, c := range g.CapabilityWhitelist {
		if strings.TrimSpace(c) == "" {
			vs = append(vs, errV("P-035", fmt.Sprintf("%s#capabilityWhitelist[%d]", prefix, i), "能力名不能为空"))
		}
	}
	return vs
}

// ParseTemplateContract 解析并校验 templates/<id>.json。
func ParseTemplateContract(raw []byte) (*TemplateContract, []Violation) {
	var tc TemplateContract
	if err := strictDecode(raw, &tc); err != nil {
		return nil, parseFail("template.json", err.Error())
	}
	return &tc, validateTemplateContract(&tc, "template.json")
}

func validateTemplateContract(tc *TemplateContract, prefix string) []Violation {
	var vs []Violation
	if tc.SchemaVersion != SchemaVersion {
		vs = append(vs, errV("P-001", prefix+"#schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q", SchemaVersion, tc.SchemaVersion)))
	}
	if tc.ID == "" || !nameRE.MatchString(tc.ID) {
		vs = append(vs, errV("P-021", prefix+"#id", "模板 id 必填，且只能是小写字母、数字、. _ -"))
	}
	if strings.TrimSpace(tc.Version) == "" {
		vs = append(vs, errV("P-021", prefix+"#version", "模板 version 必填"))
	}
	if strings.TrimSpace(tc.Compatible) == "" {
		vs = append(vs, errV("P-021", prefix+"#compatible", "compatible（兼容的 schema 版本）必填"))
	}
	names := make([]string, 0, len(tc.Params))
	for name := range tc.Params {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := tc.Params[name]
		base := fmt.Sprintf("%s#params.%s", prefix, name)
		if name == "" {
			vs = append(vs, errV("P-022", base, "参数名不能为空"))
		}
		if !slotTypes[p.Type] {
			vs = append(vs, errV("P-022", base+".type",
				fmt.Sprintf("参数类型只能是 string/number/boolean/object/array/file，实际 %q", p.Type)))
		}
	}
	return vs
}
