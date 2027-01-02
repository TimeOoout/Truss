// Package plugincheck 实现 0116 框架模式的插件规范检查（v2-26 切片 3）。
//
// 检查产出稳定的规则 ID，供 `truss explain`、workflow 错误文本与 agent 修复循环引用：
//
//   - SCHEMA-001（error）：插件清单的 tool 缺非空 description、inputSchema/outputSchema
//     顶层结构非法（缺失/null/非对象/缺 type:"object"），以及 schema 的 properties 字段
//     缺非空 description/合法 type 或 required 引用不存在的属性/格式非法；
//   - SCHEMA-002（error）：项目级 config 覆盖值类型与插件声明不符（读取 plugin.json#config
//     与 truss.project/project.json#plugins.<id>.config，按 publisher/name 或 name 大小写不敏感
//     匹配；只校验已声明键，number 仅接受 JSON 数字；未声明键/无 manifest 时跳过）；
//   - DOC-001（warning）：Go 导出符号缺 doc comment；
//   - SIZE-001（warning）：源码文件超过 800 行或 25KB（拆分触发线，不硬性禁止）。
//
// 检查范围：项目根（仅当根本身有 plugin.json 时）、根下 plugins/ 与 truss-plugins/、以及
// Options.PluginDirs 指定的目录；跳过隐藏目录、vendor、node_modules、dist、goSDK、testdata、
// fixtures、__pycache__ 与静态站点生成目录 site。SCHEMA-001/002 只读取 plugin.json 与
// truss.project/project.json，不依赖构建/安装状态；DOC-001 只扫描项目内非测试 Go 文件（跳过生成代码）；
// SIZE-001 扫描常见源码扩展名（跳过 site 与 *.min.js/*.bundle.js 等生成物）。
//
// schema 检查覆盖 JSON Schema 子集：type/properties/required/description。嵌套 properties 递归检查；
// items、additionalProperties 与 config 声明本身不在本包范围（config 声明结构由 manifest M-023 校验）。
// SCHEMA-002 只做项目覆盖值的顶层键类型比对；config 对象形状、未声明键与 required 仍由 project check /
// pluginconfig.Resolve 在运行期兜底。
//
// 检查是只读的、结果确定（违规按 Path/RuleID/Message 排序）。错误级违规让 plugin-check builtin
// 失败并返回包含全部 error 的可操作文本；只有 warning 时返回成功 JSON（含 warnings 数组）。
//
// truss: v2.7.12-alpha
package plugincheck

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

// 规则 ID。与 docs/twc-schemas.md 的规则表保持一致，不重排、不复用。
const (
	// RuleSchema 标记插件清单/schema 描述问题（SCHEMA-001）：tool 缺 description、
	// inputSchema/outputSchema 顶层结构非法，以及 properties 字段缺 description/合法 type
	// 或 required 悬空/格式非法。
	RuleSchema = "SCHEMA-001"

	// RuleConfigOverride 标记项目级 config 覆盖值类型与插件声明不符（SCHEMA-002）。
	RuleConfigOverride = "SCHEMA-002"

	// RuleDocComment 标记 Go 导出符号缺 doc comment（warning）。
	RuleDocComment = "DOC-001"

	// RuleFileSize 标记源码文件超过拆分触发线（warning）。
	RuleFileSize = "SIZE-001"
)

// 文件拆分触发线（0116 §4.3）：超过任一阈值即提示，不阻塞。
const (
	maxFileLines = 800
	maxFileBytes = 25 * 1024
)

// Severity 是违规级别。error 阻塞 plugin-check；warning 只提示。
type Severity string

const (
	// SeverityError 表示必须修复的错误级违规。
	SeverityError Severity = "error"

	// SeverityWarning 表示不阻塞但建议修复的警告级违规。
	SeverityWarning Severity = "warning"
)

// Violation 是一条结构化违规，字段足以让 agent 精确定位并修复。
//
// Path 约定：plugin.json 的违规写成「相对路径#JSON 路径」（如
// truss-plugins/demo/plugin.json#tools[0].description）；Go doc 违规写成「相对路径:行号」；
// 文件大小违规写成相对路径。Fix 给出可执行的修复动作。
type Violation struct {
	RuleID   string   `json:"ruleId"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix,omitempty"`
}

// String 把一条违规渲染为单行诊断（供错误文本与日志使用）。
func (v Violation) String() string {
	return fmt.Sprintf("[%s] %s %s: %s", v.RuleID, v.Severity, v.Path, v.Message)
}

// Stats 汇总一次检查的扫描覆盖范围，便于确认检查确实跑了而不是空转。
type Stats struct {
	// Manifests 是读取并检查过的 plugin.json 数量。
	Manifests int `json:"manifests"`

	// GoFiles 是解析过的非测试 Go 文件数量。
	GoFiles int `json:"goFiles"`

	// SourceFiles 是做过 SIZE-001 阈值检查的源码文件数量。
	SourceFiles int `json:"sourceFiles"`
}

// Report 是一次 plugincheck 检查的结果。
//
// OK 仅由 error 级违规决定：warnings-only 仍然 OK=true（符合 0116「先提示、补齐后再收紧」）。
// Root 与 Violation.Path 都以 / 分隔，保证 Windows 与 Unix 上输出形态一致。
type Report struct {
	OK         bool        `json:"ok"`
	Root       string      `json:"root,omitempty"`
	Violations []Violation `json:"violations,omitempty"`
	Stats      Stats       `json:"stats"`
}

// Errors 返回 error 级违规（保持 Report.Violations 的确定性顺序）。
func (r Report) Errors() []Violation {
	out := make([]Violation, 0)
	for _, v := range r.Violations {
		if v.Severity == SeverityError {
			out = append(out, v)
		}
	}
	return out
}

// Warnings 返回 warning 级违规（保持 Report.Violations 的确定性顺序）。
func (r Report) Warnings() []Violation {
	out := make([]Violation, 0)
	for _, v := range r.Violations {
		if v.Severity == SeverityWarning {
			out = append(out, v)
		}
	}
	return out
}

// Options 控制额外扫描目录。
type Options struct {
	// PluginDirs 是额外扫描 plugin.json 的目录（递归）。相对路径相对被检查的 root 解析。
	// 配置的目录必须存在，否则 Check 返回错误；默认的 plugins/ 与 truss-plugins/ 是可选的。
	PluginDirs []string
}

// Builtins 返回本包拥有的 workflow builtin（lead 在 devbuiltins 中合并）。
func Builtins() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{
		"plugin-check": runPluginCheck,
	}
}

// formatFailure 组装 builtin 失败文本：列出全部 error（含规则 ID、路径与修复建议），
// 并附带 warning 清单，方便一次修完；首行给出计数，末行给出重跑方式。
func formatFailure(errs, warns []Violation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "plugin-check 失败：%d 个 error、%d 个 warning（error 级违规必须修复）", len(errs), len(warns))
	for _, v := range errs {
		b.WriteString("\n" + formatViolation(v))
	}
	if len(warns) > 0 {
		b.WriteString("\nwarning（不阻塞，建议一并修复）：")
		for _, v := range warns {
			b.WriteString("\n" + formatViolation(v))
		}
	}
	b.WriteString("\n修复后重跑对应 workflow（如 truss run -workflow default .）；规则说明见 truss explain <规则ID>。")
	return b.String()
}

func formatViolation(v Violation) string {
	s := fmt.Sprintf("[%s] %s: %s", v.RuleID, v.Path, v.Message)
	if v.Fix != "" {
		s += "\n  修复: " + v.Fix
	}
	return s
}

// pluginCheckOutput 是 plugin-check builtin 成功时的输出（只有 warning 或全绿）。
type pluginCheckOutput struct {
	OK       bool        `json:"ok"`
	Root     string      `json:"root,omitempty"`
	Errors   []Violation `json:"errors"`
	Warnings []Violation `json:"warnings"`
	Stats    Stats       `json:"stats"`
}

// runPluginCheck 是 plugin-check builtin：读取工作流的可选 pluginDirs 输入后执行 Check。
//
// 存在 error 时返回包含全部 error（含规则 ID、路径与修复建议）的 error，节点失败；
// 只有 warning 时返回成功 JSON（ok=true、errors=[]、warnings=[...]）。
func runPluginCheck(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts, err := optionsFromInputs(env.Inputs)
	if err != nil {
		return nil, fmt.Errorf("plugin-check: %w", err)
	}
	if strings.TrimSpace(env.ProjectRoot) == "" {
		return nil, fmt.Errorf("plugin-check: workflow Env.ProjectRoot 为空，无法定位项目根目录")
	}
	rep, err := CheckWithOptions(env.ProjectRoot, opts)
	if err != nil {
		return nil, fmt.Errorf("plugin-check: %w", err)
	}
	errs, warns := rep.Errors(), rep.Warnings()
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", formatFailure(errs, warns))
	}
	out := pluginCheckOutput{
		OK:       true,
		Root:     rep.Root,
		Errors:   []Violation{},
		Warnings: warns,
		Stats:    rep.Stats,
	}
	if out.Warnings == nil {
		out.Warnings = []Violation{}
	}
	raw, merr := json.Marshal(out)
	if merr != nil {
		return nil, fmt.Errorf("plugin-check: 序列化结果失败: %w", merr)
	}
	return raw, nil
}

// optionsFromInputs 解析可选的 workflow input `pluginDirs`（字符串数组）。
// 缺省/null 表示只扫默认目录；类型不对时返回可操作错误，不静默忽略。
func optionsFromInputs(inputs map[string]json.RawMessage) (Options, error) {
	raw, ok := inputs["pluginDirs"]
	if !ok {
		return Options{}, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return Options{}, nil
	}
	var dirs []string
	if err := json.Unmarshal(trimmed, &dirs); err != nil {
		return Options{}, fmt.Errorf("workflow input pluginDirs 必须是字符串数组（例如 [\"plugins-extra\"]）: %w", err)
	}
	for _, d := range dirs {
		if strings.TrimSpace(d) == "" {
			return Options{}, fmt.Errorf("workflow input pluginDirs 不能包含空目录项")
		}
	}
	return Options{PluginDirs: dirs}, nil
}
