// 本文件（workspace.go）：TWC L1 的 WorkspaceSpec（truss.workspace/workspace.json）与校验。
//
// 职责：定义工作区配置（名称、描述、项目引用、插件默认配置、默认权限），并校验它。
// 在全局：工作区是 v2 的可选项目清单/离线校验入口（.devnote/0019、0082）；
// `truss workspace check` 使用本包。生产运行时已按 0082 解绑，不读取工作区 permissions、
// pluginDefaults、twc.planner，也不配置 workspace: 逻辑根（CR-360）。
//
// 技术路线：与 twc/project 相同的严格 JSON 解析与诊断形状（复用 project.Violation），
// 规则号用 W- 前缀；引用的项目若存在，由 check.go 复用 project.CheckProjectDir 做级联检查。
//
// truss: v2.0.0-alpha

package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

// SchemaVersion 是工作区 schema 的版本，与项目契约共用 twc/v1。
const SchemaVersion = "twc/v1"

// DirName 是自描述工作区目录名（见 .devnote/0019）。
const DirName = "truss.workspace"

// Violation 与 project.Violation 同形（直接复用同一类型，保证诊断展示一致）。
type Violation = project.Violation

// ProjectRef 是工作区里的一个项目引用。
type ProjectRef struct {
	ID   string `json:"id"`
	Path string `json:"path"` // 相对工作区根目录，或绝对路径（外链）
}

// PluginDefault 是工作区级的旧插件默认配置字段（0019/M23 schema）。
// 0082 已将其与运行时解绑：仅保留 schema/离线校验，运行时忽略（CR-360）。
type PluginDefault struct {
	Config json.RawMessage `json:"config,omitempty"`
}

// Workspace 对应 truss.workspace/workspace.json。
type Workspace struct {
	SchemaVersion  string                   `json:"schemaVersion"`
	Name           string                   `json:"name"`
	Description    string                   `json:"description"`
	Projects       []ProjectRef             `json:"projects,omitempty"`
	PluginDefaults map[string]PluginDefault `json:"pluginDefaults,omitempty"`
	Permissions    []string                 `json:"permissions,omitempty"`
	TWC            *project.TWCConfig       `json:"twc,omitempty"`
}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// strictDecode 严格解码：未知字段拒绝、顶层不能为 null、结尾不能有多余 JSON。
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

func errV(rule, prefix, msg string) Violation {
	return Violation{RuleID: rule, Severity: project.SeverityError, Path: prefix, Message: msg}
}

func parseFail(prefix, msg string) Violation {
	return Violation{RuleID: "W-000", Severity: project.SeverityError, Path: prefix, Message: "解析失败: " + msg}
}

// Parse 解析并校验 workspace.json（单文件校验；不检查引用的项目）。
func Parse(raw []byte) (*Workspace, []Violation) {
	var ws Workspace
	if err := strictDecode(raw, &ws); err != nil {
		return nil, []Violation{parseFail("workspace.json", err.Error())}
	}
	return &ws, validate(&ws)
}

func validate(ws *Workspace) []Violation {
	var vs []Violation
	if ws.SchemaVersion != SchemaVersion {
		vs = append(vs, errV("W-001", "workspace.json#schemaVersion",
			fmt.Sprintf("schemaVersion 必须是 %s，实际 %q", SchemaVersion, ws.SchemaVersion)))
	}
	if ws.Name == "" || !slugRE.MatchString(ws.Name) {
		vs = append(vs, errV("W-002", "workspace.json#name", "name 必填，且只能是小写字母、数字、. _ -"))
	}
	if strings.TrimSpace(ws.Description) == "" {
		vs = append(vs, errV("W-003", "workspace.json#description", "description 必填（供 agent 理解工作区）"))
	}
	seen := map[string]bool{}
	for i, p := range ws.Projects {
		base := fmt.Sprintf("workspace.json#projects[%d]", i)
		if p.ID == "" || !slugRE.MatchString(p.ID) {
			vs = append(vs, errV("W-004", base+".id", "项目 id 必填，且只能是小写字母、数字、. _ -"))
		} else if seen[p.ID] {
			vs = append(vs, errV("W-004", base+".id", fmt.Sprintf("项目 id 重复: %q", p.ID)))
		} else {
			seen[p.ID] = true
		}
		if !validProjectPath(p.Path) {
			vs = append(vs, errV("W-004", base+".path",
				fmt.Sprintf("项目 path 必填；相对路径不能向上逃出工作区，外链请用绝对路径: %q", p.Path)))
		}
	}
	ids := make([]string, 0, len(ws.PluginDefaults))
	for id := range ws.PluginDefaults {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		def := ws.PluginDefaults[id]
		base := "workspace.json#pluginDefaults." + id
		if strings.TrimSpace(id) == "" || strings.HasPrefix(id, "/") || strings.Contains(id, "..") {
			vs = append(vs, errV("W-007", base, fmt.Sprintf("插件 id 非法: %q", id)))
		}
		if len(def.Config) > 0 {
			if err := project.ValidatePluginConfig(def.Config); err != nil {
				vs = append(vs, errV("W-007", base+".config", err.Error()))
			}
		}
	}
	for i, p := range ws.Permissions {
		if strings.TrimSpace(p) == "" {
			vs = append(vs, errV("W-008", fmt.Sprintf("workspace.json#permissions[%d]", i), "能力名不能为空"))
		}
	}
	if ws.TWC != nil {
		if strings.TrimSpace(ws.TWC.Planner) == "" || len(ws.TWC.Planner) > 256 || strings.ContainsAny(ws.TWC.Planner, " \t\r\n") {
			vs = append(vs, errV("W-009", "workspace.json#twc.planner", "twc.planner 必须是单个插件标识（非空、不含空白、≤256 字节）"))
		}
	}
	return vs
}

// validProjectPath 检查项目引用路径：相对路径不得向上逃出工作区；允许 "." 与绝对路径（外链）。
func validProjectPath(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	if filepath.IsAbs(p) {
		return true
	}
	clean := filepath.Clean(p)
	return !(clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)))
}
