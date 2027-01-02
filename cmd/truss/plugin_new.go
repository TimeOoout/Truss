// 本文件（plugin_new.go）：`truss plugin new` —— 生成最小可运行 Python 插件骨架（v2-26）。
//
// 生成物只有三个文件：plugin.json（合规 name/version/publisher/tools，tool 与字段都带 description）、
// plugin.py（truss_sdk 的 Plugin/Tool/serve + echo 示例，公开函数带 docstring）与 README.md。
// 生成前用 build.Assemble + manifest 校验兜底，保证骨架能直接 `truss build --target=python`；
// 命令不依赖宿主、不写 truss.project/，由作者决定把骨架放到 truss-plugins/<dir> 还是独立目录。
// 目标目录非空时默认拒绝，-force 只覆盖三个生成文件、保留其它文件。
//
// truss: v2.7.12-alpha

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/build"
)

// 生成骨架的默认参数。版本号与发布者可在生成时用 flag 覆盖，不在模板里写死 Truss 版本。
const (
	defaultPluginNewVersion   = "0.1.0"
	defaultPluginNewPublisher = "local"
)

var (
	// pluginNamePattern 与 internal/contract/manifest 的 M-002 名称规则保持一致。
	pluginNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

	// pluginPublisherPattern 与 manifest M-013 的发布者规则保持一致（反向域名或用户名）。
	pluginPublisherPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9./-]*$`)
)

// pluginNewOptions 是一次骨架生成的全部输入。
type pluginNewOptions struct {
	Dir       string
	Name      string
	Publisher string
	Version   string
	Force     bool
}

// usagePluginNew 打印子命令用法。
func usagePluginNew() {
	fmt.Fprintln(os.Stderr, "用法: truss plugin new [-force] [-name 名称] [-publisher 发布者] [-version 版本] <目录>")
	fmt.Fprintln(os.Stderr, "      生成最小可运行 Python 插件骨架（plugin.json / plugin.py / README.md）；")
	fmt.Fprintln(os.Stderr, "      目标目录非空时拒绝写入，加 -force 覆盖同名生成文件（保留其它文件）。")
	fmt.Fprintln(os.Stderr, "      名称默认取目录名清洗后的小写连字符形式；显式 -name 只接受小写字母、数字与连字符。")
}

// runPluginNew 实现 `truss plugin new` 子命令。
func runPluginNew(args []string) int {
	fs := flag.NewFlagSet("truss plugin new", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "目标目录非空时仍写入骨架（覆盖 plugin.json / plugin.py / README.md，保留其它文件）")
	name := fs.String("name", "", "插件名（默认取目录名清洗；只允许小写字母、数字与连字符）")
	publisher := fs.String("publisher", defaultPluginNewPublisher, "发布者标识（反向域名或用户名，只能含字母、数字、点、斜杠与连字符）")
	version := fs.String("version", defaultPluginNewVersion, "插件版本（MAJOR.MINOR.PATCH，例如 0.1.0）")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 || strings.TrimSpace(fs.Arg(0)) == "" {
		usagePluginNew()
		return 2
	}
	opts, err := buildPluginNewOptions(fs.Arg(0), *name, *publisher, *version, *force)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin new:", err)
		return 1
	}
	if err := generatePluginSkeleton(opts); err != nil {
		fmt.Fprintln(os.Stderr, "truss plugin new:", err)
		return 1
	}
	printPluginNewNextSteps(opts)
	return 0
}

// buildPluginNewOptions 清洗/校验名称、发布者与版本，并解析目标目录的绝对路径。
//
// 目录名用于推导默认插件名（清洗）；显式 -name 是契约输入，不合法时直接拒绝并给出可改用值。
func buildPluginNewOptions(dir, name, publisher, version string, force bool) (pluginNewOptions, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return pluginNewOptions{}, fmt.Errorf("解析目标目录 %q 失败: %w", dir, err)
	}
	base := filepath.Base(abs)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return pluginNewOptions{}, fmt.Errorf("无法从目录 %q 推导插件名，请用 -name 指定", dir)
	}

	name = strings.TrimSpace(name)
	if name == "" {
		name = sanitizePluginName(base)
		if name == "" {
			name = "plugin"
		}
	} else if !pluginNamePattern.MatchString(name) {
		hint := "只允许小写字母、数字与连字符，且以字母或数字开头"
		if suggestion := sanitizePluginName(name); suggestion != "" {
			hint += "；可改用 " + suggestion
		}
		return pluginNewOptions{}, fmt.Errorf("插件名 %q 不合法：%s", name, hint)
	}

	publisher = strings.TrimSpace(publisher)
	if publisher == "" {
		publisher = defaultPluginNewPublisher
	}
	if err := validatePluginPublisher(publisher); err != nil {
		return pluginNewOptions{}, err
	}

	version = strings.TrimSpace(version)
	if version == "" {
		version = defaultPluginNewVersion
	}
	if _, verr := manifest.ParseVersion(version); verr != nil {
		return pluginNewOptions{}, fmt.Errorf("版本号不合法: %v（需要 MAJOR.MINOR.PATCH，例如 0.1.0）", verr)
	}

	return pluginNewOptions{Dir: filepath.Clean(dir), Name: name, Publisher: publisher, Version: version, Force: force}, nil
}

// sanitizePluginName 把任意字符串清洗成 manifest M-002 接受的小写连字符名称。
// 连续非法字符折叠为一个连字符，去掉首尾连字符；结果为空时返回空串（调用方决定回退名）。
func sanitizePluginName(raw string) string {
	var b strings.Builder
	pendingDash := false
	wrote := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingDash && wrote {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
			wrote = true
			continue
		}
		pendingDash = true
	}
	return strings.Trim(b.String(), "-")
}

// validatePluginPublisher 校验发布者标识；与 manifest M-013 一致，并挡住路径穿越段。
func validatePluginPublisher(publisher string) error {
	if !pluginPublisherPattern.MatchString(publisher) {
		return fmt.Errorf("发布者 %q 不合法：只能含字母、数字、点、斜杠与连字符，且以字母或数字开头", publisher)
	}
	for _, seg := range strings.Split(publisher, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("发布者 %q 的每一段都不能为空、. 或 ..", publisher)
		}
	}
	return nil
}

// generatePluginSkeleton 校验目标目录后写入三个骨架文件。
func generatePluginSkeleton(opts pluginNewOptions) error {
	manifestJSON, err := renderPluginNewManifest(opts)
	if err != nil {
		return err
	}
	python := renderPluginNewPython(opts.Name)
	readme := renderPluginNewREADME(opts)

	if err := preparePluginNewTarget(opts.Dir, opts.Force); err != nil {
		return err
	}
	files := []struct {
		name    string
		content []byte
	}{
		{"plugin.json", manifestJSON},
		{"plugin.py", []byte(python)},
		{"README.md", []byte(readme)},
	}
	for _, f := range files {
		path := filepath.Join(opts.Dir, f.name)
		if werr := os.WriteFile(path, f.content, 0o644); werr != nil {
			return fmt.Errorf("写入 %s 失败: %w", filepath.ToSlash(path), werr)
		}
	}
	return nil
}

// preparePluginNewTarget 确保目标目录可用：不存在则创建；存在且非空时要求 -force；
// 已存在但不是目录时拒绝。
func preparePluginNewTarget(dir string, force bool) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("目标 %q 已存在且不是目录", filepath.ToSlash(dir))
		}
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			return fmt.Errorf("读取目标目录 %q 失败: %w", filepath.ToSlash(dir), rerr)
		}
		if len(entries) > 0 && !force {
			return fmt.Errorf("目标目录 %q 非空；确认要写入骨架请加 -force（只覆盖 plugin.json / plugin.py / README.md，保留其它文件）", filepath.ToSlash(dir))
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取目标 %q 失败: %w", filepath.ToSlash(dir), err)
	}
	if mkerr := os.MkdirAll(dir, 0o755); mkerr != nil {
		return fmt.Errorf("创建目录 %q 失败: %w", filepath.ToSlash(dir), mkerr)
	}
	return nil
}

// printPluginNewNextSteps 打印生成结果与可执行的后续步骤（不依赖宿主是否在运行）。
func printPluginNewNextSteps(opts pluginNewOptions) {
	abs, err := filepath.Abs(opts.Dir)
	if err != nil {
		abs = opts.Dir
	}
	base := filepath.Base(abs)
	fmt.Printf("已生成 Python 插件骨架: %s\n", filepath.ToSlash(opts.Dir))
	fmt.Printf("  插件: %s/%s@%s\n", opts.Publisher, opts.Name, opts.Version)
	fmt.Printf("  文件: plugin.json, plugin.py, README.md\n")
	fmt.Printf("下一步:\n")
	fmt.Printf("  1) 按需修改 plugin.json 的 description/schema 与 plugin.py 里的 echo 工具\n")
	fmt.Printf("  2) 构建: truss build --target=python %s（默认输出 .truss/.temp/%s-python.zip）\n", filepath.ToSlash(opts.Dir), base)
	fmt.Printf("  3) 安装: truss plugin install -data <dataDir> .truss/.temp/%s-python.zip\n", base)
	fmt.Printf("  4) 在 truss.project/project.json 的 plugins 登记 %q: {\"version\": %q}，再运行 truss project check .\n", opts.Publisher+"/"+opts.Name, opts.Version)
}

// pluginNewManifest 是生成 plugin.json 的字段子集（与 build 的 pluginMeta 严格解码兼容）。
type pluginNewManifest struct {
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	Publisher string          `json:"publisher"`
	Tools     []pluginNewTool `json:"tools"`
}

// pluginNewTool 是生成清单里的一个 tool。
type pluginNewTool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
}

// echo 工具的输入 schema：单字段 message，带 description、required 与 additionalProperties:false。
const pluginNewEchoInputSchema = `{
  "type": "object",
  "properties": {
    "message": {
      "type": "string",
      "description": "Text to echo back; must be a non-empty string"
    }
  },
  "required": ["message"],
  "additionalProperties": false
}`

// echo 工具的输出 schema：{ok, data:{message}}，每个字段都带 description。
const pluginNewEchoOutputSchema = `{
  "type": "object",
  "properties": {
    "ok": {
      "type": "boolean",
      "description": "True when the call succeeded"
    },
    "data": {
      "type": "object",
      "description": "Echo payload returned on success",
      "properties": {
        "message": {
          "type": "string",
          "description": "The echoed text"
        }
      },
      "required": ["message"]
    }
  },
  "required": ["ok", "data"]
}`

// renderPluginNewManifest 生成并自检 plugin.json。
//
// 自检用 build.Assemble + manifest 规则跑一遍占位产物：生成的清单必须能通过 M-* 结构校验，
// 否则等用户 `truss build` 才发现就太晚了（发布者/版本/工具名/schema 都在这里先挡住）。
func renderPluginNewManifest(opts pluginNewOptions) ([]byte, error) {
	m := pluginNewManifest{
		Name:      opts.Name,
		Version:   opts.Version,
		Publisher: opts.Publisher,
		Tools: []pluginNewTool{
			{
				Name: "echo",
				Description: "Echo a required message back to the caller; returns {\"ok\": true, \"data\": {\"message\": ...}} " +
					"and fails explicitly for a missing or blank message (pure, idempotent, no side effects)",
				InputSchema:  json.RawMessage(pluginNewEchoInputSchema),
				OutputSchema: json.RawMessage(pluginNewEchoOutputSchema),
			},
		},
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化 plugin.json 失败: %w", err)
	}
	raw = append(raw, '\n')
	// 占位产物只用于触发 manifest 结构校验；不会被写出或安装。
	if _, _, aerr := build.Assemble(raw, []byte("# placeholder artifact for manifest validation\n"), build.TargetPython, "python"); aerr != nil {
		return nil, fmt.Errorf("生成的 plugin.json 未通过现有 manifest 校验: %w", aerr)
	}
	return raw, nil
}

// renderPluginNewPython 生成 plugin.py 入口骨架。
func renderPluginNewPython(name string) string {
	return `"""` + name + `: minimal Truss Python plugin generated by truss plugin new.

The host launches this file as a mode=python plugin. serve() binds a local HTTP
port and prints TRUSS_ADDR so the host can call the registered tools over /call.
"""

from truss_sdk import Plugin, Tool, serve


def echo(data):
    """Echo a required 'message' string back to the caller.

    Input:  {"message": "hello"} (a non-empty string).
    Output: {"ok": true, "data": {"message": "hello"}}.
    Errors: raises ValueError when the input object or 'message' is missing or
            blank; the SDK turns that into an error response.
    Side effects: none; pure and idempotent.
    """
    if not isinstance(data, dict):
        raise ValueError('echo requires an input object like {"message": "hello"}')
    message = data.get("message")
    if not isinstance(message, str) or not message.strip():
        raise ValueError('echo requires a non-empty string: {"message": "hello"}')
    return {"ok": True, "data": {"message": message}}


def main():
    """Register the echo tool and start serving (blocks until the host stops it)."""
    serve(Plugin(name="` + name + `", tools=[Tool("echo", echo)]))


if __name__ == "__main__":
    main()
`
}

// renderPluginNewREADME 生成插件 README.md，说明文件、工具语义、构建/安装/接入步骤与规范。
func renderPluginNewREADME(opts pluginNewOptions) string {
	lines := []string{
		"# " + opts.Name,
		"",
		"由 `truss plugin new` 生成的最小可运行 Python 插件骨架（`mode=python`）。",
		"`plugin.json` 声明清单与工具 schema，`plugin.py` 用 `truss_sdk` 的 `Plugin` / `Tool` / `serve`",
		"注册工具并启动本地 HTTP 服务；`truss_sdk.py` 由 `truss build --target=python` 自动注入，无需手工复制。",
		"",
		"## 文件",
		"",
		"- `plugin.json`：插件清单；`name`/`version`/`publisher` 与 `tools` 均在生成时通过 manifest 校验。",
		"- `plugin.py`：入口脚本；`echo` 与 `main` 都带 docstring。",
		"- `README.md`：本文件。",
		"",
		"## 工具",
		"",
		"- `echo`：输入 `{\"message\": \"hello\"}`，返回 `{\"ok\": true, \"data\": {\"message\": \"hello\"}}`；",
		"  `message` 缺失、不是字符串或为空白时抛出 `ValueError`（宿主收到错误响应，调用方拿到明确失败）。",
		"  纯函数、无副作用、幂等。",
		"",
		"## 构建",
		"",
		"```powershell",
		"truss build --target=python <目录>",
		"```",
		"",
		"产物默认写到当前目录的 `.truss/.temp/<目录名>-python.zip`，清单写到 `.truss/.temp/<目录名>-manifest.json`。",
		"",
		"## 安装与接入",
		"",
		"```powershell",
		"truss plugin install -data <dataDir> .truss/.temp/<目录名>-python.zip",
		"```",
		"",
		"然后在 `truss.project/project.json` 的 `plugins` 中登记：",
		"",
		"```json",
		"\"" + opts.Publisher + "/" + opts.Name + "\": {\"version\": \"" + opts.Version + "\"}",
		"```",
		"",
		"并让 workflow 节点用 `\"plugin\": \"" + opts.Publisher + "/" + opts.Name + "\"` 与 `\"tool\": \"echo\"` 引用它；",
		"改完运行 `truss project check .` 与对应 workflow（例如 `truss run -workflow default .`）。",
		"",
		"## 规范",
		"",
		"`plugin-check` 会检查本目录：tool 与每个输入/输出字段都要有非空 `description`，",
		"`inputSchema`/`outputSchema` 顶层为 `{\"type\": \"object\"}`，字段 `type` 必须合法，",
		"`required` 只能引用已声明属性（`SCHEMA-001`/`SCHEMA-002`）。修改 schema 时保持这些约束。",
		"",
	}
	return strings.Join(lines, "\n")
}
