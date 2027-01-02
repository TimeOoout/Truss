// 本文件（plugin_new.go）：`truss plugin new` —— 生成最小可运行 Python 插件骨架（v2-26）。
//
// 生成物四个文件：plugin.json（合规 name/version/publisher/tools，tool 与字段都带 description）、
// plugin.py（truss_sdk 的 Plugin/Tool/serve + echo 示例，公开函数带 docstring）、
// test_plugin.py（纯标准库 unittest，stub truss_sdk 后验证 echo 与 manifest 一致，无需安装）与 README.md。
// 生成前用 build.Assemble + manifest 校验兜底，保证骨架能直接 `truss build --target=python`；
// 命令不依赖宿主、不写 truss.project/，由作者决定把骨架放到 truss-plugins/<dir> 还是独立目录。
// 目标目录非空时默认拒绝，-force 只覆盖四个生成文件、保留其它文件。
// 安全边界（CR-400）：目标目录、其祖先与每个目标文件都做逐组件 Lstat，任何 symlink/junction 或
// 非普通文件都拒绝写入；写入复用 newproject.go 的 safeWriteNewFile。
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
	fmt.Fprintln(os.Stderr, "      生成最小可运行 Python 插件骨架（plugin.json / plugin.py / test_plugin.py / README.md）；")
	fmt.Fprintln(os.Stderr, "      目标目录非空时拒绝写入，加 -force 覆盖同名生成文件（保留其它文件）。")
	fmt.Fprintln(os.Stderr, "      名称默认取目录名清洗后的小写连字符形式；显式 -name 只接受小写字母、数字与连字符。")
}

// runPluginNew 实现 `truss plugin new` 子命令。
func runPluginNew(args []string) int {
	fs := flag.NewFlagSet("truss plugin new", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "目标目录非空时仍写入骨架（覆盖 plugin.json / plugin.py / test_plugin.py / README.md，保留其它文件）")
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

// pluginNewFile 是一个待写入的骨架文件。
type pluginNewFile struct {
	name    string
	content []byte
}

// pluginNewSkeletonFiles 按固定顺序生成四个骨架文件。
func pluginNewSkeletonFiles(opts pluginNewOptions) ([]pluginNewFile, error) {
	manifestJSON, err := renderPluginNewManifest(opts)
	if err != nil {
		return nil, err
	}
	return []pluginNewFile{
		{name: "plugin.json", content: manifestJSON},
		{name: "plugin.py", content: []byte(renderPluginNewPython(opts.Name))},
		{name: "test_plugin.py", content: []byte(renderPluginNewTest(opts.Name))},
		{name: "README.md", content: []byte(renderPluginNewREADME(opts))},
	}, nil
}

// generatePluginSkeleton 校验路径安全与目标目录后写入四个骨架文件（CR-400）。
//
// 顺序：先渲染/自检清单（纯内存）→ 从目标目录向上检查链接组件 → 非空目录/-force 判定 →
// 预检所有目标文件（已存在者必须是普通文件，不能是链接/目录）→ safeWriteNewFile 逐个写入。
// 任何链接/非普通文件都在写入第一个文件之前拒绝，避免部分写入或越界覆盖。
func generatePluginSkeleton(opts pluginNewOptions) error {
	files, err := pluginNewSkeletonFiles(opts)
	if err != nil {
		return err
	}
	if err := checkPluginNewLinks(opts.Dir); err != nil {
		return err
	}
	if err := preparePluginNewTarget(opts.Dir, opts.Force); err != nil {
		return err
	}
	if err := checkPluginNewTargetFiles(opts.Dir, files); err != nil {
		return err
	}
	for _, f := range files {
		if werr := safeWriteNewFile(opts.Dir, f.name, f.content, 0o644); werr != nil {
			return fmt.Errorf("写入 %s 失败: %w", filepath.ToSlash(filepath.Join(opts.Dir, f.name)), werr)
		}
	}
	return nil
}

// checkPluginNewLinks 从目标目录 abs 向上逐个 Lstat 已存在的路径组件，拒绝任何 symlink/junction（CR-400）。
//
// 只检查目标自身不够：若祖先是 junction（例如 target = junction/child），Lstat(target) 可能看不到链接。
// 向上逐级检查能在创建任何目录/文件前拦住这类越界写入；尚不存在的组件跳过（由 preparePluginNewTarget 创建）。
// 目标或祖先若是普通文件/其它非目录也在这里给出明确错误。
func checkPluginNewLinks(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("解析目标目录 %q 失败: %w", dir, err)
	}
	cur := abs
	for {
		fi, lerr := os.Lstat(cur)
		switch {
		case lerr == nil:
			if isLinkLike(fi) {
				return fmt.Errorf("拒绝写入：目标目录或其祖先包含符号链接/junction: %s", filepath.ToSlash(cur))
			}
			if !fi.IsDir() {
				if cur == abs {
					return fmt.Errorf("目标 %q 已存在且不是目录", filepath.ToSlash(cur))
				}
				return fmt.Errorf("目标路径的祖先 %q 不是目录", filepath.ToSlash(cur))
			}
		case errors.Is(lerr, os.ErrNotExist):
			// 目标或其祖先尚不存在：继续向上检查已存在的祖先组件。
		default:
			return fmt.Errorf("读取目标路径 %q 失败: %w", filepath.ToSlash(cur), lerr)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return nil
}

// checkPluginNewTargetFiles 在写入前预检全部目标文件：已存在的必须是普通文件，
// 拒绝符号链接/junction、目录、设备等（CR-400）。不存在的文件允许新建。
func checkPluginNewTargetFiles(dir string, files []pluginNewFile) error {
	for _, f := range files {
		path := filepath.Join(dir, f.name)
		fi, err := os.Lstat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("读取目标文件 %q 失败: %w", filepath.ToSlash(path), err)
		}
		if isLinkLike(fi) {
			return fmt.Errorf("拒绝写入：目标文件是符号链接/junction: %s", filepath.ToSlash(path))
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("拒绝写入：目标 %s 不是普通文件", filepath.ToSlash(path))
		}
	}
	return nil
}

// preparePluginNewTarget 确保目标目录可用：不存在则创建；存在且非空时要求 -force；
// 已存在但不是目录或本身是链接时拒绝（链接/祖先检查由 checkPluginNewLinks 先做）。
func preparePluginNewTarget(dir string, force bool) error {
	info, err := os.Lstat(dir)
	if err == nil {
		if isLinkLike(info) {
			return fmt.Errorf("拒绝写入：目标目录是符号链接/junction: %s", filepath.ToSlash(dir))
		}
		if !info.IsDir() {
			return fmt.Errorf("目标 %q 已存在且不是目录", filepath.ToSlash(dir))
		}
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			return fmt.Errorf("读取目标目录 %q 失败: %w", filepath.ToSlash(dir), rerr)
		}
		if len(entries) > 0 && !force {
			return fmt.Errorf("目标目录 %q 非空；确认要写入骨架请加 -force（只覆盖 plugin.json / plugin.py / test_plugin.py / README.md，保留其它文件）", filepath.ToSlash(dir))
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
	fmt.Printf("  文件: plugin.json, plugin.py, test_plugin.py, README.md\n")
	fmt.Printf("下一步:\n")
	fmt.Printf("  1) 按需修改 plugin.json 的 description/schema 与 plugin.py 里的 echo 工具\n")
	fmt.Printf("  2) 本地测试: python %s（纯标准库 unittest，无需安装或启动宿主）\n", filepath.ToSlash(filepath.Join(opts.Dir, "test_plugin.py")))
	fmt.Printf("  3) 构建: truss build --target=python %s（默认输出 .truss/.temp/%s-python.zip）\n", filepath.ToSlash(opts.Dir), base)
	fmt.Printf("  4) 安装: truss plugin install -data <dataDir> .truss/.temp/%s-python.zip\n", base)
	fmt.Printf("  5) 在 truss.project/project.json 的 plugins 登记 %q: {\"version\": %q}，再运行 truss project check .\n", opts.Publisher+"/"+opts.Name, opts.Version)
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

// renderPluginNewTest 生成 test_plugin.py：纯标准库 unittest，不依赖安装/构建/宿主。
//
// 导入 plugin 之前把 truss_sdk 替换为最小 stub（Plugin/Tool/serve），因此测试只验证工具函数、
// manifest 声明与 Plugin/Tool 注册的一致性；覆盖 echo 成功、缺失/空白/非对象参数报错。
func renderPluginNewTest(name string) string {
	return `"""Contract tests for the generated plugin skeleton (stdlib unittest only).

Run from anywhere with: python test_plugin.py
No install or build is needed: truss_sdk is stubbed before importing plugin, so
the tests exercise the tool functions and manifest without starting the server.
"""

import json
import os
import sys
import types
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)


class _FakeTool:
    def __init__(self, name, run):
        self.name = name
        self.run = run


class _FakePlugin:
    def __init__(self, name="", tools=None, startup=None):
        self.name = name
        self.tools = list(tools or [])
        self.startup = startup


_served = []


def _fake_serve(plugin):
    _served.append(plugin)


# Stub truss_sdk before importing plugin.py (its top-level import needs the module).
_stub = types.ModuleType("truss_sdk")
_stub.Plugin = _FakePlugin
_stub.Tool = _FakeTool
_stub.serve = _fake_serve
sys.modules["truss_sdk"] = _stub

import plugin  # noqa: E402  (import after the truss_sdk stub is installed)


class EchoToolTests(unittest.TestCase):
    def test_echo_returns_message(self):
        self.assertEqual(
            plugin.echo({"message": "hello"}),
            {"ok": True, "data": {"message": "hello"}},
        )

    def test_echo_rejects_missing_message(self):
        with self.assertRaises(ValueError):
            plugin.echo({})

    def test_echo_rejects_blank_message(self):
        for bad in ({"message": ""}, {"message": "   "}, {"message": 3}, "not-a-dict"):
            with self.subTest(bad=bad):
                with self.assertRaises(ValueError):
                    plugin.echo(bad)


class ManifestRegistrationTests(unittest.TestCase):
    def test_manifest_matches_echo_tool(self):
        with open(os.path.join(HERE, "plugin.json"), encoding="utf-8") as fh:
            manifest = json.load(fh)
        self.assertEqual(manifest["name"], "` + name + `")
        tools = {tool["name"]: tool for tool in manifest["tools"]}
        self.assertEqual(sorted(tools), ["echo"])
        echo = tools["echo"]
        self.assertTrue(echo["description"].strip())
        self.assertEqual(echo["inputSchema"]["type"], "object")
        message = echo["inputSchema"]["properties"]["message"]
        self.assertEqual(message["type"], "string")
        self.assertTrue(message["description"].strip())
        self.assertEqual(echo["inputSchema"]["required"], ["message"])
        self.assertEqual(echo["outputSchema"]["type"], "object")
        for field in ("ok", "data"):
            self.assertIn(field, echo["outputSchema"]["properties"])
            self.assertTrue(echo["outputSchema"]["properties"][field]["description"].strip())
        # Runtime echo result aligns with outputSchema required fields.
        result = plugin.echo({"message": "hello"})
        self.assertEqual(sorted(result), ["data", "ok"])

    def test_main_registers_echo_tool_and_serves(self):
        _served.clear()
        plugin.main()
        self.assertEqual(len(_served), 1)
        served = _served[0]
        self.assertEqual(served.name, "` + name + `")
        self.assertEqual([tool.name for tool in served.tools], ["echo"])
        self.assertIs(served.tools[0].run, plugin.echo)


if __name__ == "__main__":
    unittest.main()
`
}

// renderPluginNewREADME 生成插件 README.md，说明文件、工具语义、测试、构建/安装/接入步骤与规范。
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
		"- `test_plugin.py`：纯标准库 unittest 契约测试；导入 `plugin` 前 stub `truss_sdk`，无需安装或构建。",
		"- `README.md`：本文件。",
		"",
		"## 工具",
		"",
		"- `echo`：输入 `{\"message\": \"hello\"}`，返回 `{\"ok\": true, \"data\": {\"message\": \"hello\"}}`；",
		"  `message` 缺失、不是字符串或为空白时抛出 `ValueError`（宿主收到错误响应，调用方拿到明确失败）。",
		"  纯函数、无副作用、幂等。",
		"",
		"## 测试",
		"",
		"```powershell",
		"python test_plugin.py",
		"```",
		"",
		"`test_plugin.py` 只用 Python 标准库 `unittest`，覆盖：`echo` 成功返回、缺失/空白/非对象参数报错、",
		"`plugin.json` 与 `echo` 工具 schema 一致，以及 `main()` 通过 `Plugin`/`Tool` 注册 `echo` 并调用 `serve`。",
		"测试在导入 `plugin` 前 stub `truss_sdk`，不需要安装依赖、构建插件包或启动宿主；",
		"改动 `plugin.json` 的 `name`/工具/schema 或 `plugin.py` 的 `echo` 行为后先跑它。",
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
		"`required` 只能引用已声明属性（`SCHEMA-001`）；项目级 `config` 覆盖值类型必须与",
		"`plugin.json#config` 声明一致（`SCHEMA-002`）。修改 schema 或 config 时保持这些约束。",
		"",
	}
	return strings.Join(lines, "\n")
}
