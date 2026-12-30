// Package manifest 定义 Truss 插件清单（Manifest）的数据结构，并完成「结构级」校验。
//
// 职责边界很重要：
//
//   - 本包只看**单个** Manifest，回答「这份清单本身写得对不对」；
//   - 跨插件的规则（有没有环、依赖的插件是否存在、版本能不能满足）属于图规则，
//     在 internal/contract/gate 里做，本包不碰。
//
// 这样切分的原因是可测试性：结构规则是纯函数，几毫秒就能跑完几百个用例；
// 图规则需要构造多份清单，单独一层更好写、也更好替换算法。
//
// 规格定义见 docs/manifest.md，改动先从那里改起。
// 本文件（manifest.go）：定义 Manifest/Declared/Observed 等类型，实现 M-001~M-023 结构规则。
//
// truss: v2.0.0-alpha
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// APIVersionV1 是本包唯一支持的清单版本。
//
// 用显式版本号而不是省略，是为了将来加字段时不至于让老清单悄悄失效。
const APIVersionV1 = "truss/v1"

// Mode 是插件运行形态。
type Mode string

const (
	// ModeWasm 表示插件编译为 WASM，由 wazero 在宿主进程内加载。
	ModeWasm Mode = "wasm"

	// ModeExec 表示插件是独立子进程，通过 localhost HTTP 与框架通信。
	ModeExec Mode = "exec"

	// ModePython 表示插件是 Python 脚本：宿主用用户解释器启动，stdout 上报 TRUSS_ADDR，协议同 exec（M11）。
	ModePython Mode = "python"
)

// Manifest 是一份完整的插件清单。
//
// 顶层刻意分成 **declared** 和 **observed** 两段，因为它们性质不同：
// declared 是作者的声明，Gate 可以修改（这正是修复对象）；
// observed 是构建期观测到的事实，Gate 只能读——改了就是伪造证据。
type Manifest struct {
	APIVersion string    `json:"apiVersion"`
	Declared   Declared  `json:"declared"`
	Observed   *Observed `json:"observed,omitempty"`
}

// Declared 是插件作者声明的部分，五段式：身份 / 依赖 / 能力 / 工具 / 运行时。
type Declared struct {
	// ID 是全局唯一标识（UUIDv7）。
	//
	// 由**安装时**的框架分配，生成方自带的只作建议——LLM 生成 UUID 会重复、
	// 会编造。依赖引用仍以 name 为主，id 作为可选强约束（给了就必须匹配）。
	ID string `json:"id,omitempty"`

	Name    string `json:"name"`
	Version string `json:"version"`

	// Publisher 是发布者标识（反向域名或用户名）。
	//
	// 刻意不叫 author：「作者」暗示可信，而它只是清单里的一行字，
	// 在 v2 引入签名之前不可信。
	Publisher string `json:"publisher,omitempty"`

	License string `json:"license,omitempty"`

	// RequiresTruss 是本插件要求的最低框架版本。
	RequiresTruss string `json:"requiresTruss,omitempty"`

	Mode Mode `json:"mode"`

	// SDK 表示这份插件是否由 Truss SDK 开发（native）。
	// sdk 描述的是**作者身份**，mode 描述的是**运行形态**。
	SDK bool `json:"sdk,omitempty"`

	// Stage 是发布阶段：alpha / beta / rc / release。省略等价于 alpha。
	//
	// 它参与修复代价：删掉一个 release 插件的依赖，比删 alpha 的更贵——
	// 前者已经有用户在依赖，后者本来就不稳定。
	Stage Stage `json:"stage,omitempty"`

	// Codename 是版本名（个性化，可留空），只用于展示。
	Codename string `json:"codename,omitempty"`

	// Environments 是环境兼容性标签，如 ["windows/amd64", "linux"]。
	//
	// 省略表示不限。安装与启动前都会检查：跑不起来的插件不该被装进去。
	Environments []string     `json:"environments,omitempty"`
	Dependencies Dependencies `json:"dependencies"`
	Capabilities Capabilities `json:"capabilities"`
	// Config 是插件声明的配置项（M23）：键是配置名，值声明类型/默认值/说明。
	Config   ConfigSpec `json:"config,omitempty"`
	Cache    *Cache     `json:"cache,omitempty"`
	Tools    []Tool     `json:"tools"`
	UI       *UISpec    `json:"ui,omitempty"`
	Runtime  Runtime    `json:"runtime"`
	Metadata Metadata   `json:"metadata"`
	// Python 是 mode=python 插件的依赖声明（M11）：版本约束 + 每条 PEP 508 requirements 字符串。
	// 含 Dependencies 时宿主在启动前为该插件创建独立 venv 并安装；venv 路径按插件名+版本隔离。
	Python *PythonSpec `json:"python,omitempty"`
}

// PythonSpec 是 Python 插件的运行时依赖声明（M11）。
type PythonSpec struct {
	// RequiresPython 是逗号分隔的简单版本约束（如 ">=3.11,<4"）；空表示不限制。
	RequiresPython string `json:"requiresPython,omitempty"`
	// Dependencies 是传给 pip/uv 的 requirements 项（PEP 508 / 本地 wheel 路径）。
	Dependencies []string `json:"dependencies,omitempty"`
}

// 发布阶段。空值按 alpha 处理（最不稳定）。
type Stage string

const (
	StageAlpha   Stage = "alpha"
	StageBeta    Stage = "beta"
	StageRC      Stage = "rc"
	StageRelease Stage = "release"
)

// Penalty 返回删边类操作在该阶段上的额外代价。
//
// 稳定阶段的插件已经有人依赖，删掉它的依赖代价更高；alpha 阶段不加价。
// 省略 stage 时按 0 处理，保持既有样本的代价不变。
func (s Stage) Penalty() int {
	switch s {
	case StageBeta:
		return 1
	case StageRC:
		return 2
	case StageRelease:
		return 3
	default:
		return 0
	}
}

// Supported 判断清单声明的环境是否覆盖当前平台。
//
// 标签格式：`os` 或 `os/arch`（如 windows、linux/amd64）。空列表表示不限。
func (d *Declared) Supported(goos, goarch string) bool {
	if len(d.Environments) == 0 {
		return true
	}
	for _, env := range d.Environments {
		if env == goos || env == goos+"/"+goarch {
			return true
		}
	}
	return false
}

// isBareCommand 判断命令是否只是"插件目录里的一个文件名"。
//
// 不允许任何路径成分：安装期用 Base(command) 定位产物，运行期用 command 执行，
// 两者只要可能不同，哈希就不再描述真正跑起来的二进制。
func isBareCommand(cmd string) bool {
	if cmd == "" || cmd == "." || cmd == ".." {
		return false
	}
	if strings.ContainsAny(cmd, `/\`) {
		return false
	}
	if filepath.IsAbs(cmd) || filepath.VolumeName(cmd) != "" {
		return false
	}
	return true
}

// CacheMode 是插件的缓存使用方式。
type CacheMode string

const (
	// CacheShared 表示参与内容寻址的共享缓存（默认）。
	CacheShared CacheMode = "shared"

	// CacheOff 表示该插件的请求不走缓存、不写盘。
	// 用于处理敏感数据的插件：宁可重复下载，也不把内容留在磁盘上。
	CacheOff CacheMode = "off"
)

// 缓存规格的全局边界。
//
// 插件只能收紧，不能放宽——存储位置、总配额、淘汰策略由宿主决定，
// 否则一个插件就能把磁盘写满。
const (
	// MaxCacheEntryBytes 是单条缓存的上限（8 MiB），超出即收紧。
	MaxCacheEntryBytes int64 = 8 << 20

	// DefaultCacheTTL 是默认新鲜期，也是插件可声明的上限。
	DefaultCacheTTL = 24 * time.Hour
)

// Cache 是插件的缓存偏好，整段可选，缺省等价于 shared。
type Cache struct {
	Mode CacheMode `json:"mode,omitempty"`

	// TTL 是插件希望的新鲜期，如 "1h"。只能比全局默认更短。
	TTL string `json:"ttl,omitempty"`

	// MaxEntryBytes 是插件的单条上限，只能比全局上限更小。
	MaxEntryBytes int64 `json:"maxEntryBytes,omitempty"`

	// AcceptStale 表示断网时是否接受过期内容。
	AcceptStale bool `json:"acceptStale,omitempty"`
}

// Dependencies 把依赖分成硬、软两类。
//
// 分开不是为了好看：硬依赖缺失会直接导致启动失败，软依赖缺失只是功能降级。
// 这个区别直接进入修复代价模型——删硬边比删软边贵得多。
type Dependencies struct {
	Hard []Dependency `json:"hard"`
	Soft []Dependency `json:"soft"`
}

// Dependency 是一条依赖声明，对应依赖图上的一条边。
type Dependency struct {
	// Name 是被依赖插件的名字。
	Name string `json:"name"`

	// VersionRange 只支持两种写法：精确的 "1.2.3"，或下界 ">=1.2.0"。
	// 刻意不支持 ^ / ~ / 区间——本项目插件规模小，用不上，解析成本却是实打实的。
	VersionRange string `json:"versionRange"`

	// OnFailure 声明依赖不满足时的行为：abort（中止安装）| degrade（降级运行）| ignore（忽略）。
	OnFailure string `json:"onFailure"`
}

// Capabilities 是能力网关鉴权的依据。
//
// Provides 是本插件对外提供的能力；Requires 是本插件可以调用的宿主能力。
// 二者在运行时会被 Bus 检查——没声明就用，直接拒绝。
type Capabilities struct {
	Provides []string `json:"provides"`
	Requires []string `json:"requires"`
}

// ConfigSpec 是插件配置声明（M23）：配置名 → 类型 / 默认值 / 说明。
// 运行时合并后的配置通过 TRUSS_PLUGIN_CONFIG 传给插件（sdk.Config() 读取）。
type ConfigSpec map[string]ConfigParam

// ConfigParam 描述一个配置项。
type ConfigParam struct {
	Type        string          `json:"type"`
	Description string          `json:"description,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
	Required    bool            `json:"required,omitempty"`
}

// configTypes 是配置项允许的类型。
var configTypes = map[string]bool{
	"string": true, "number": true, "boolean": true, "object": true, "array": true,
}

// configTypeMatches 判断默认值 JSON 是否与声明类型一致。
func configTypeMatches(raw json.RawMessage, typ string) bool {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return false
	}
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(float64)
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

// Tool 是插件对外暴露的一个方法，也是「插件即对象」里那个对象的唯一可见接口。
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`

	// InputSchema / OutputSchema 保留原始 JSON，不解析成具体类型：
	// 一方面避免把 JSON Schema 的全部表达力压进结构体，
	// 另一方面原样透传给调用方，schema 不会被中间层改坏。
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`

	// Capabilities 是这个工具用到的能力，必须被 Provides 覆盖（规则 M-008）。
	Capabilities []string `json:"capabilities"`
}

// Runtime 描述怎么把插件跑起来。
type Runtime struct {
	// Entry 是 wasm 插件的产物相对路径。
	Entry string `json:"entry,omitempty"`

	// Command 是 exec 插件的启动命令。
	Command string `json:"command,omitempty"`

	Args   []string `json:"args,omitempty"`
	Health Health   `json:"health"`
}

// Health 描述健康检查方式。
type Health struct {
	// Type 取 call（调用某个工具探活）、tcp（连端口）、none（不做检查）。
	Type string `json:"type"`

	// Tool 是 Type == call 时要调用的工具名。
	Tool string `json:"tool,omitempty"`

	// TimeoutMs 是单次检查的超时，0 表示用框架默认值。
	TimeoutMs int `json:"timeoutMs,omitempty"`
}

// Metadata 是辅助信息，不参与任何校验决策。
type Metadata struct {
	SDKVersion string `json:"sdkVersion,omitempty"`
	Author     string `json:"author,omitempty"`
	Homepage   string `json:"homepage,omitempty"`
}

// Observed 是构建期写入的观测事实，安装期只读。
//
// 存在的意义：发现「隐藏依赖」（代码里用了、清单里没声明）和「过度声明」
// （清单里写了、代码里没用）。这两类偏差只靠静态读清单是看不出来的。
//
// exec 插件没有构建步骤，这一整段可以为 nil，此时 Gate 会跳过相关规则
// 并在诊断中标 unverified——诚实地承认「没校验」，而不是假装校验过。
type Observed struct {
	// Source 说明这份观测数据从哪来，决定它的可信度。
	//
	//	build          由 truss build 在构建期写入，最可信
	//	runtime        运行期采集
	//	self-reported  插件自述（LLM 手写），不可信
	//
	// 省略时**按 self-reported 处理**：不能因为不写字段就白得一份"可信"。
	Source string `json:"source,omitempty"`

	// Toolchain 记录构建用的工具链版本，便于复现。
	Toolchain string `json:"toolchain,omitempty"`

	// PluginRefs 是代码里静态引用到的**插件**名字（通过 SDK 的跨插件调用 API）。
	PluginRefs []string `json:"pluginRefs"`

	// CapabilitiesUsed 是代码里实际用到的宿主能力。
	CapabilitiesUsed []string `json:"capabilitiesUsed"`

	// Imports 是代码里实际 import 的第三方包，用于排查依赖污染。
	Imports []string `json:"imports,omitempty"`

	// BuiltAt 是构建时间，RFC3339 格式。
	BuiltAt string `json:"builtAt,omitempty"`

	// Artifact 描述产物，用于校验「清单和二进制是不是一对」。
	Artifact Artifact `json:"artifact"`
}

// observed.source 的取值。空值按 self-reported 处理。
const (
	ObservedBuild        = "build"
	ObservedRuntime      = "runtime"
	ObservedSelfReported = "self-reported"
)

// Trusted 表示观测数据是否来自构建期（唯一可信的来源）。
//
// v1 只是一个标记：没有签名时，任何"可信"都是自述。等 truss build 落地后，
// 构建期写入的 observed 才有实际约束力；v2 再加签名。
func (o *Observed) Trusted() bool {
	return o != nil && o.Source == ObservedBuild
}

// Artifact 记录产物指纹。
type Artifact struct {
	SHA256 string `json:"sha256,omitempty"`
	Size   int64  `json:"size,omitempty"`
}

// Severity 是诊断级别。
type Severity string

const (
	SeverityError   Severity = "error"   // 必须修，否则拒绝安装
	SeverityWarning Severity = "warning" // 可以装，但需要提示
)

// Violation 是一条结构化诊断。
//
// 结构化（而不是拼一段字符串）是 Gate 的关键设计：LLM 拿到规则 ID 和定位路径，
// 能精确地改对应字段；人拿到也能直接定位。这直接支撑「结构化反馈驱动收敛」。
type Violation struct {
	RuleID   string   `json:"ruleId"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"` // JSON 路径，如 declared.tools[0].name
	Message  string   `json:"message"`
}

func (v Violation) String() string {
	return fmt.Sprintf("%s %s at %s: %s", v.Severity, v.RuleID, v.Path, v.Message)
}

// Parse 解析并做**结构级**校验。
//
// 用 DisallowUnknownFields 是刻意的：LLM 生成清单时最常见的错误之一是把字段名
// 拼错（depedencies / version_range）。宽松解析会让这类错误静默通过，
// 然后在运行期以更难查的形式爆出来。宁可在这里直接拒绝。
func Parse(data []byte) (*Manifest, []Violation, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var m *Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("解析 manifest: %w", err)
	}
	if m == nil {
		return nil, nil, fmt.Errorf("解析 manifest: 顶层必须是对象，不能是 null")
	}

	// 拒绝尾随内容：一个文件里塞了两份 JSON 是明显的生成错误，
	// 而 json.Decoder 默认会静默忽略后面的部分。
	// dec.More() 在顶层并不可靠（`{...}]` 能过）；用 Token 读到 EOF 才算干净（CR-084）。
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("解析 manifest: 文件包含多余内容（JSON 之后还有数据）")
	}

	return m, m.Validate(), nil
}

// RuleParse 表示清单无法解析（JSON 语法错误、未知字段、顶层不是对象）。
//
// 它不属于 M-001~M-022 的字段校验：那些规则的前提是"已经解析出一个对象"。
// 单独编号是为了让调用方拿到可行动的规则 ID，而不是一句自由文本（CR-064）。
const RuleParse = "M-000"

var (
	// namePattern 限制插件名：小写字母、数字、连字符。
	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

	// uuidV7Pattern 只接受 v7 版本的 UUID（第 13 位固定为 7，变体位为 8/9/a/b）。
	uuidV7Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	// publisherPattern 接受反向域名或用户名形态，允许斜杠（如 github.com/TimeOoout）。
	// 允许大写：GitHub 用户名不区分大小写，比较时由框架统一转小写。
	publisherPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9./-]*$`)

	// licensePattern 是 SPDX 标识符的宽松形态（如 MIT、Apache-2.0、GPL-3.0+）。
	licensePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]*$`)

	// envPattern 匹配环境标签：os 或 os/arch。
	envPattern = regexp.MustCompile(`^[a-z0-9]+(/[a-z0-9]+)?$`)
)

// Validate 做结构级校验，返回全部违规项（不短路，便于一次性把问题报全）。
//
// 规则编号与 docs/manifest.md 的 4.1 节一一对应。
