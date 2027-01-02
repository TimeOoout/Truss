// Package contractdocs 提供内置契约/规则文档查询（M31 agent 按需上下文）。
//
// 数据来自 docs/*.md 的 go:embed；truss docs / truss explain / MCP resources 共用，
// 不复制规则文本为第二份。
//
// truss: v2.7.12-alpha
package contractdocs

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/docs"
)

// Topic 是一个 docs 专题及其包含的 Markdown 文件（按展示顺序）。
type Topic struct {
	ID          string
	Description string
	Files       []string
}

var topics = []Topic{
	{ID: "plugin", Description: "写插件：manifest、SDK 能力与入口", Files: []string{"manifest.md", "sdk-capabilities.md"}},
	{ID: "plugin-ui", Description: "插件 Web UI：静态资源、ticket/cookie、postMessage bridge 与 CSP", Files: []string{"plugin-ui.md"}},
	{ID: "workbench", Description: "本地工作台：登录、快照、控制操作、SSE 与自动刷新", Files: []string{"workbench.md"}},
	{ID: "notes", Description: "随笔：临时、尚未规划的想法池（不承诺路线）", Files: []string{"notes.md"}},
	{ID: "workflow", Description: "workflow / project / workspace schema 与 decision 字段", Files: []string{"twc-schemas.md"}},
	{ID: "schema", Description: "TWC L1 schema（project / workspace / workflow）", Files: []string{"twc-schemas.md"}},
	{ID: "quickstart", Description: "单 exe 开始项目（CLI / agent / template）", Files: []string{"quickstart.md"}},
	{ID: "agent-hooks", Description: "agent hook 与 workflow decision 交互", Files: []string{"agent-hooks.md"}},
	{ID: "dsh-plugin", Description: "DSH 插件 / bundle 编写、安装与排查（含 Truss 两个 bundle）", Files: []string{"dsh-plugin.md"}},
	{ID: "mcp", Description: "MCP 治理面与写工具", Files: []string{"mcp.md"}},
	{ID: "cli", Description: "CLI 与 HTTP 对照", Files: []string{"cli.md"}},
	{ID: "templates", Description: "project init 模板接口", Files: []string{"project-templates.md"}},
	{ID: "architecture", Description: "架构、包结构与边界", Files: []string{"architecture.md"}},
	{ID: "modes", Description: "开发模式：framework/embedded/governance、architecture.json 与决策/CR 门禁", Files: []string{"development-modes.md"}},
}

// Topics 返回内置专题列表（按 ID 排序）。
func Topics() []Topic {
	out := append([]Topic{}, topics...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func readFile(name string) (string, error) {
	if strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, ".md") {
		return "", fmt.Errorf("非法文档名 %q", name)
	}
	raw, err := docs.FS.ReadFile(name)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ReadTopic 返回专题的所有文档（文件之间用分隔标题拼接）；未知专题给出可用列表。
func ReadTopic(id string) (string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, t := range topics {
		if t.ID != id {
			continue
		}
		var b strings.Builder
		for i, f := range t.Files {
			text, err := readFile(f)
			if err != nil {
				return "", err
			}
			if i > 0 {
				b.WriteString("\n\n---\n\n")
			}
			fmt.Fprintf(&b, "<!-- docs/%s -->\n\n%s", f, text)
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("未知文档专题 %q；可用: %s", id, TopicIDs())
}

// TopicIDs 返回逗号分隔的专题列表。
func TopicIDs() string {
	var ids []string
	for _, t := range topics {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	return strings.Join(ids, ", ")
}

var ruleIDRE = regexp.MustCompile(`^[A-Z]+-[0-9]{3}$`)

// Explain 返回某条规则（P-*/W-*/M-* 等）在 docs 中的表格行与来源文件。
func Explain(ruleID string) (string, error) {
	id := strings.ToUpper(strings.TrimSpace(ruleID))
	if !ruleIDRE.MatchString(id) {
		return "", fmt.Errorf("规则编号格式应为 e.g. P-017 / M-000，实际 %q", ruleID)
	}
	// 规则表主要在这两个文件；找不到再搜其它文档。
	files := []string{"twc-schemas.md", "manifest.md"}
	seen := map[string]bool{}
	for _, n := range files {
		seen[n] = true
	}
	ents, _ := docs.FS.ReadDir(".")
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && !seen[e.Name()] {
			files = append(files, e.Name())
		}
	}
	var matches []string
	needle := "`" + id + "`"
	for _, name := range files {
		text, err := readFile(name)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(text, "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "|") && strings.Contains(trim, needle) {
				matches = append(matches, formatRuleLine(name, trim))
			}
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("未在 docs 中找到规则 %s", id)
	}
	return fmt.Sprintf("规则 %s\n\n%s\n", id, strings.Join(matches, "\n\n")), nil
}

func formatRuleLine(source, line string) string {
	cells := strings.Split(strings.TrimSpace(line), "|")
	if len(cells) >= 5 {
		rule := strings.Trim(strings.TrimSpace(cells[1]), "`")
		a := strings.TrimSpace(cells[2])
		b := strings.TrimSpace(cells[3])
		if rule != "" {
			switch source {
			case "twc-schemas.md":
				return fmt.Sprintf("规则: %s\n级别: %s\n含义: %s\n来源: docs/%s", rule, a, b, source)
			case "manifest.md":
				return fmt.Sprintf("规则: %s\n含义: %s\n可修复: %s\n来源: docs/%s", rule, a, b, source)
			}
		}
	}
	return fmt.Sprintf("来源: docs/%s\n%s", source, line)
}

// ReadFile 读取指定 docs 文件（MCP resource 内部使用）。
func ReadFile(name string) (string, error) { return readFile(name) }
