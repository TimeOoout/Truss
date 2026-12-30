// 本文件（validate.go）：Manifest 结构规则 M-001~M-023 的 Validate 实现（0112 拆分自 manifest.go）。
//
// truss: v2.7.9-alpha

package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

func (m *Manifest) Validate() []Violation {
	var out []Violation
	add := func(id, path, msg string) {
		out = append(out, Violation{RuleID: id, Severity: SeverityError, Path: path, Message: msg})
	}
	// warn 用于「可以装，但需要提示」的情况。缓存参数超出上限走这里：
	// 自动收紧即可，没必要因为一个参数让整个插件装不上。
	warn := func(id, path, msg string) {
		out = append(out, Violation{RuleID: id, Severity: SeverityWarning, Path: path, Message: msg})
	}

	// M-001 版本标记
	if m.APIVersion != APIVersionV1 {
		add("M-001", "apiVersion", fmt.Sprintf("必须是 %q，实际是 %q", APIVersionV1, m.APIVersion))
	}

	d := &m.Declared

	// M-002 名字
	if !namePattern.MatchString(d.Name) {
		add("M-002", "declared.name", "名字必须非空且只含小写字母、数字、连字符")
	}

	// M-003 版本号
	if _, err := ParseVersion(d.Version); err != nil {
		add("M-003", "declared.version", err.Error())
	}

	// M-004 模式
	if d.Mode != ModeWasm && d.Mode != ModeExec && d.Mode != ModePython {
		add("M-004", "declared.mode", fmt.Sprintf("必须是 %q、%q 或 %q", ModeWasm, ModeExec, ModePython))
	}

	// M-005 模式与运行时匹配
	switch d.Mode {
	case ModeWasm:
		if strings.TrimSpace(d.Runtime.Entry) == "" {
			add("M-005", "declared.runtime.entry", "wasm 插件必须指定 wasm 入口文件")
		}
	case ModeExec, ModePython:
		cmd := strings.TrimSpace(d.Runtime.Command)
		if cmd == "" {
			add("M-005", "declared.runtime.command", "exec/python 插件必须指定启动命令（python 为脚本文件名）")
		} else if !isBareCommand(cmd) {
			// 安装期按 Base(command) 校验产物哈希，运行期按 command 原文执行。
			// 允许路径形态等于允许两者指向不同文件（可执行目录外程序，CR-063）。
			add("M-005", "declared.runtime.command",
				"runtime.command 必须是插件目录内的文件名，不能含路径分隔符、盘符或 ..")
		}
	}

	// M-006 工具名唯一
	seenTool := make(map[string]bool, len(d.Tools))
	for i, t := range d.Tools {
		path := fmt.Sprintf("declared.tools[%d].name", i)
		if t.Name == "" {
			add("M-006", path, "工具名不能为空")
			continue
		}
		if seenTool[t.Name] {
			add("M-006", path, fmt.Sprintf("工具名 %q 重复", t.Name))
		}
		seenTool[t.Name] = true
	}
	if d.UI != nil {
		if err := d.UI.Validate(); err != nil {
			add("M-UI-001", "declared.ui.entry", err.Error())
		}
		seenUITool := map[string]bool{}
		for i, name := range d.UI.Tools {
			path := fmt.Sprintf("declared.ui.tools[%d]", i)
			if name == "" || name == "__truss_event" || !seenTool[name] {
				add("M-UI-002", path, fmt.Sprintf("ui.tools 必须引用已声明的普通工具: %q", name))
			}
			if seenUITool[name] {
				add("M-UI-003", path, fmt.Sprintf("ui.tools 重复工具 %q", name))
			}
			seenUITool[name] = true
		}
	}

	// M-007 schema 合法性（浅校验：必须是 JSON 对象且带 type 字段）
	for i, t := range d.Tools {
		if !looksLikeSchema(t.InputSchema) {
			add("M-007", fmt.Sprintf("declared.tools[%d].inputSchema", i), "inputSchema 不是合法的 JSON Schema")
		}
		if !looksLikeSchema(t.OutputSchema) {
			add("M-007", fmt.Sprintf("declared.tools[%d].outputSchema", i), "outputSchema 不是合法的 JSON Schema")
		}
	}

	// M-008 工具能力必须被 provides 覆盖
	provides := toSet(d.Capabilities.Provides)
	for i, t := range d.Tools {
		for _, c := range t.Capabilities {
			if !provides[c] {
				add("M-008", fmt.Sprintf("declared.tools[%d].capabilities", i),
					fmt.Sprintf("能力 %q 未在 declared.capabilities.provides 中声明", c))
			}
		}
	}

	// M-009 requires 里不能有空串
	for i, c := range d.Capabilities.Requires {
		if strings.TrimSpace(c) == "" {
			add("M-009", fmt.Sprintf("declared.capabilities.requires[%d]", i), "能力名不能为空")
		}
	}

	// M-010 依赖不能指向自己；M-011 版本范围语法
	checkDeps := func(kind string, deps []Dependency) {
		for i, dep := range deps {
			path := fmt.Sprintf("declared.dependencies.%s[%d]", kind, i)
			if dep.Name == d.Name {
				add("M-010", path+".name", "插件不能依赖自己")
			}
			if _, err := ParseRange(dep.VersionRange); err != nil {
				add("M-011", path+".versionRange", err.Error())
			}

			// M-017：Kind 与 onFailure 必须自洽。
			//
			// 权威来源是 Kind（D1）：hard 表示"没有它不能启动"，soft 表示"可选"。
			// onFailure 只负责细化 soft 的处理方式，不能反过来推翻 Kind。
			// 否则会出现 hard+ignore（说必须、又说没有也行）这种自相矛盾，
			// 而调度层只按 Kind 分层，最终"声明"与"行为"对不上。
			switch kind {
			case "hard":
				if dep.OnFailure != "" && dep.OnFailure != "abort" {
					add("M-017", path+".onFailure",
						fmt.Sprintf("硬依赖只能 abort（缺失即无法启动），实际是 %q；如果允许缺失请改成软依赖", dep.OnFailure))
				}
			case "soft":
				switch dep.OnFailure {
				case "", "degrade", "ignore":
					// 合法：省略等价于 degrade
				case "abort":
					add("M-017", path+".onFailure",
						"软依赖不能 abort（它本来就允许缺失）；如果缺失必须中止，请改成硬依赖")
				default:
					add("M-017", path+".onFailure",
						fmt.Sprintf("必须是 degrade 或 ignore，实际是 %q", dep.OnFailure))
				}
			}
		}
	}
	checkDeps("hard", d.Dependencies.Hard)
	checkDeps("soft", d.Dependencies.Soft)

	// M-012 全局唯一标识（可缺省，安装时由框架分配）
	if d.ID != "" && !uuidV7Pattern.MatchString(d.ID) {
		add("M-012", "declared.id", "id 必须是 UUIDv7 形式（小写十六进制，第三段以 7 开头）")
	}

	// M-013 发布者标识
	if d.Publisher != "" {
		if !publisherPattern.MatchString(d.Publisher) {
			add("M-013", "declared.publisher", "publisher 只能含字母、数字、点、斜杠与连字符（大小写不敏感）")
		}
		// publisher 会拼进数据目录，必须挡住路径穿越。
		for _, seg := range strings.Split(d.Publisher, "/") {
			if seg == "" || seg == "." || seg == ".." {
				add("M-013", "declared.publisher", "publisher 的每一段都不能为空、. 或 ..")
				break
			}
		}
	}

	// M-014 许可证
	if d.License != "" && (!licensePattern.MatchString(d.License) || len(d.License) > 64) {
		add("M-014", "declared.license", "license 不是合法的 SPDX 标识符")
	}

	// M-015 最低框架版本
	if d.RequiresTruss != "" {
		if _, err := ParseVersion(d.RequiresTruss); err != nil {
			add("M-015", "declared.requiresTruss", err.Error())
		}
	}

	// M-018 observed 来源必须合法。
	//
	// 这条规则不解决"数据可伪造"（那是签名的事），但至少让"这份观测是
	// 构建期统计的还是插件自己写的"变成显式信息，Gate 才能据此决定严重级别。
	if m.Observed != nil {
		switch m.Observed.Source {
		case "", ObservedBuild, ObservedRuntime, ObservedSelfReported:
		default:
			add("M-018", "observed.source",
				fmt.Sprintf("必须是 build / runtime / self-reported 之一，实际是 %q", m.Observed.Source))
		}
	}

	// C-001 ~ C-003 缓存偏好：只能收紧，不能放宽
	if d.Cache != nil {
		switch d.Cache.Mode {
		case "", CacheShared, CacheOff:
			// 合法；空串等价于 shared
		case "private":
			add("C-001", "declared.cache.mode", "v1 不支持 private 缓存（需要命名空间隔离，计划 v2）")
		default:
			add("C-001", "declared.cache.mode",
				fmt.Sprintf("mode 必须是 shared 或 off，实际是 %q", d.Cache.Mode))
		}

		if d.Cache.TTL != "" {
			ttl, err := time.ParseDuration(d.Cache.TTL)
			switch {
			case err != nil:
				add("C-002", "declared.cache.ttl", "ttl 不是合法的时间长度（如 1h、30m）")
			case ttl <= 0:
				add("C-002", "declared.cache.ttl", "ttl 必须大于 0")
			case ttl > DefaultCacheTTL:
				warn("C-002", "declared.cache.ttl",
					fmt.Sprintf("ttl %s 超过全局默认 %s，运行时会收紧到 %s",
						ttl, DefaultCacheTTL, DefaultCacheTTL))
			}
		}

		switch {
		case d.Cache.MaxEntryBytes < 0:
			add("C-003", "declared.cache.maxEntryBytes", "maxEntryBytes 不能为负")
		case d.Cache.MaxEntryBytes > MaxCacheEntryBytes:
			warn("C-003", "declared.cache.maxEntryBytes",
				fmt.Sprintf("maxEntryBytes %d 超过全局上限 %d，运行时会收紧",
					d.Cache.MaxEntryBytes, MaxCacheEntryBytes))
		}
	}

	// M-020 wasm 形式的插件必须由 SDK 开发。
	//
	// 手写的 WASI 导出可以做成 wasm，但不在支持范围内：sdk 提供了
	// 导出函数与协议约定，绕开它等于绕开了整个能力网关。
	if d.Mode == ModeWasm && !d.SDK {
		add("M-020", "declared.sdk", "mode=wasm 的插件必须由 Truss SDK 开发（sdk 应为 true）")
	}
	// M-021 发布阶段与版本名。
	switch d.Stage {
	case "", StageAlpha, StageBeta, StageRC, StageRelease:
	default:
		add("M-021", "declared.stage",
			fmt.Sprintf("stage 必须是 alpha / beta / rc / release 之一，实际是 %q", d.Stage))
	}
	if utf8.RuneCountInString(d.Codename) > 32 {
		add("M-021", "declared.codename", "codename 最长 32 个字符（按字符计，不是字节）")
	}

	// M-022 环境标签格式。
	for i, env := range d.Environments {
		if !envPattern.MatchString(env) {
			add("M-022", fmt.Sprintf("declared.environments[%d]", i),
				fmt.Sprintf("环境标签 %q 不合法（应形如 windows 或 linux/amd64）", env))
		}
	}

	// M-023 插件配置声明（M23）。
	cfgNames := make([]string, 0, len(d.Config))
	for name := range d.Config {
		cfgNames = append(cfgNames, name)
	}
	sort.Strings(cfgNames)
	for _, name := range cfgNames {
		p := d.Config[name]
		base := "declared.config." + name
		if strings.TrimSpace(name) == "" {
			add("M-023", base, "配置项名称不能为空")
		}
		if !configTypes[p.Type] {
			add("M-023", base+".type", fmt.Sprintf("配置项类型只能是 string/number/boolean/object/array，实际 %q", p.Type))
		}
		if len(p.Default) > 0 && !configTypeMatches(p.Default, p.Type) {
			add("M-023", base+".default", "默认值类型与 type 不一致")
		}
	}

	// M-019 健康检查配置。
	//
	// 声明了 call 却不写工具名，运行时只能猜；猜错的代价是插件永远起不来。
	// 这类「配置不完整」必须在安装期就拦下。
	switch d.Runtime.Health.Type {
	case "", "http", "call", "tcp", "none":
	default:
		add("M-019", "declared.runtime.health.type",
			fmt.Sprintf("必须是 call / tcp / none / http 之一，实际是 %q", d.Runtime.Health.Type))
	}
	if d.Runtime.Health.Type == "call" {
		if d.Runtime.Health.Tool == "" {
			add("M-019", "declared.runtime.health.tool", "type=call 时必须指定 tool")
		} else if !hasTool(d.Tools, d.Runtime.Health.Tool) {
			add("M-019", "declared.runtime.health.tool",
				fmt.Sprintf("健康检查工具 %q 不在 tools 里", d.Runtime.Health.Tool))
		}
	}

	return out
}

// hasTool 判断工具名是否在清单里。
func hasTool(tools []Tool, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

// toSet 把字符串切片转成集合，用于 O(1) 的包含判断。
func toSet(xs []string) map[string]bool {
	s := make(map[string]bool, len(xs))
	for _, x := range xs {
		s[x] = true
	}
	return s
}

// looksLikeSchema 做 JSON Schema 的浅校验。
//
// 目前只要求「能被解析成对象，且带 type 字段」。完整的 JSON Schema 校验需要引入
// 第三方库（会增加二进制体积），留到 v2 再评估——v1 阶段「生成物是否合规」的
// 主要矛盾在依赖声明，不在 schema 的深层结构。
func looksLikeSchema(raw json.RawMessage) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	_, ok := obj["type"]
	return ok
}
