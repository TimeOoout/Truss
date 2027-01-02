// 本文件（help.go）：`truss help` 与顶层 `--help` 的统一命令目录（M31）。
//
// truss: v2.7.12-alpha
package main

import (
	"fmt"
	"os"
	"strings"
)

type helpEntry struct {
	Name string
	Desc string
}

var topLevelHelp = []helpEntry{
	{"new", "创建 workspace / 语言无关项目骨架（ROADMAP、AGENTS、最小 workflow）"},
	{"quickstart", "new project 的首次使用入口（默认参数 + 下一步提示）"},
	{"workflow", "workflow list / add（可选内建 devnote、cr、release）"},
	{"template", "template export / import（项目配置、workflow、ROADMAP、插件源码往返）"},
	{"roadmap", "roadmap check（ROADMAP.md 唯一事实来源结构 + 元数据一致性校验）"},
	{"docs", "docs <topic>（内嵌专题文档：plugin/workflow/schema/quickstart 等）"},
	{"explain", "explain <RULE-ID>（查单条校验规则：含义、来源）"},
	{"approval", "list/show/approve/deny 运行时权限审批（M32）"},
	{"goal", "goal start/status/context/next/check/finish/abort（项目目标状态机）"},
	{"project", "project check / init / mode / activate / list / remove（项目注册与开发模式）"},
	{"workspace", "workspace check"},
	{"instance", "实例注册表 list / register / unregister（DSH hook 与 MCP 按会话路由发现）"},
	{"run", "执行项目 workflow；run list / run get <id> 查历史"},
	{"serve", "启动宿主（前台/ -daemon 后台）；-stop 或 truss stop 停止；默认本机免登录，-require-local-auth 强制登录"},
	{"stop", "停止当前 dataDir 下的宿主（前台或 -daemon）"},
	{"twc", "context、round、plan、answer 等 TWC 工作流工具"},
	{"hook", "agent 宿主 hook（session-start / pre-tool / post-tool；-host claude-code）"},
	{"mcp", "stdio MCP 治理面（默认只读；-allow-write 启用写工具）"},
	{"plugin", "install（zip/目录 bundle）、list、status、manifest、describe、open/close/uninstall"},
	{"workbench", "打开工作台（本机直接访问 URL 免登录；本命令用一次性 ticket 打开，严格模式需登录）"},
	{"version", "离线打印版本号（等价于 --version / -version）"},
	{"status", "宿主健康与插件状态"},
	{"logs", "宿主最近事件（-lines N / -json）"},
	{"check", "通过宿主调用 /v1/check（manifest JSON 文件或 stdin）"},
	{"repair", "通过宿主调用 /v1/repair [-budget N]（manifest 文件或 stdin）"},
	{"build", "构建插件（exec / wasm / python）"},
	{"api", "通用 HTTP API 客户端（覆盖插件令牌端点与未来端点）"},
	{"help", "显示本命令目录或某个命令的帮助"},
}

func helpFor(name string) (string, bool) {
	switch name {
	case "new":
		return "用法:\n  truss new workspace [-force] [-list] <目录>\n  truss new project [--mode governance|embedded|framework] [--workflow id,id] [--agents 文件] [--template minimal] [-force] [-list] <目录>\n\n生成语言无关 Truss 项目骨架/workspace；不启动宿主、不执行模板脚本、不生成语言源码。\n--mode 默认 governance，写入 project.json#developmentMode 并生成 base + 模式 overlay 的 AGENTS.md 托管块及含 project-check / mode-boundary 的 default workflow（未配置 governance.forbidTrussRuntime 时 mode-boundary 直接通过）；--mode framework 额外生成 truss.project/architecture.json 预设和含 arch-check / plugin-check / decision-gate / review-gate 节点的 default workflow；--mode embedded 额外生成 truss.project/embed.json 预设和含 mode-boundary 节点的 default workflow。--agents 自定义文件仍原样复制（不追加托管块），与 --mode 可同时使用。", true
	case "quickstart":
		return "用法: truss quickstart [--mode governance|embedded|framework] [--workflow id,id] [--agents 文件] [目录] [-list]\n等价于 truss new project 使用默认 starter，并打印把 AGENTS.md + ROADMAP.md 交给 coding agent 的下一步指引。--mode 默认 governance（default workflow 含 project-check + mode-boundary）；--agents 自定义文件原样复制、不加托管块（与 --mode 可同时使用）。", true
	case "workflow":
		return "用法:\n  truss workflow list [-dir 目录] [--available]\n  truss workflow add [--dir 目录] [-force] <id>\n内建可选 workflow: devnote、cr、release（exe 内嵌，不默认安装）。", true
	case "template":
		return "用法:\n  truss template export [-o 文件] [--include 路径]... <项目目录>\n  truss template import [-force] [--agents 文件] <模板.zip|目录> <目标目录>", true
	case "roadmap":
		return "用法: truss roadmap check [-dir 项目目录]\n校验 ROADMAP.md 的必填元信息、章节与 Workflows 链接，以及 currentVersion/updatedAt/latestRound/latestCommit 与 README、.codereview/ledger.json、变更记录和 git 提交的一致性。", true
	case "docs":
		return "用法: truss docs [topic]\n可用 topic：plugin、plugin-ui、workbench、notes、workflow、schema、quickstart、agent-hooks、dsh-plugin、mcp、cli、templates、architecture、modes（无参数列主题）。", true
	case "explain":
		return "用法: truss explain <RULE-ID>\n例: truss explain P-017 / M-000 / W-009（读取内嵌 docs 的规则表）。", true
	case "approval":
		return "用法:\n  truss approval list [-status pending]\n  truss approval show <id>\n  truss approval approve|deny <id> [-scope once|run] [-by human|agent] [-reason 文本]", true
	case "goal":
		return "用法: truss goal start -file <goal.json> [-dir 目录] [-addr 地址] [-data 目录] [-session <session-id>]\n      truss goal status|context|next|check|finish|abort [-dir 目录] [-addr 地址] [-data 目录]\n      truss goal finish -outcome done|failed [-reason 文本]", true
	case "project":
		return "用法:\n  truss project check [-json] [目录]\n  truss project init [-force] [-template <名字|目录>] [-templates-dir <根>] [-mode framework|embedded|governance] [-list] [项目目录]\n  truss project mode <framework|embedded|governance> [项目目录]\n  truss project activate [-data 目录] [项目目录]\n  truss project list [-json] [-addr 地址] [-data 目录]\n  truss project remove <project-id | 项目根目录 | project:<id>> [-addr 地址] [-data 目录]\n\nproject init：-mode 可选；传了才写入 project.json#developmentMode 并确保项目根 AGENTS.md 托管块（块外内容保留，不存在则创建），framework 模式同时补齐 architecture.json 预设与 default workflow 门禁节点，embedded 模式补齐 embed.json 预设与 mode-boundary 节点，governance 模式补齐 mode-boundary 节点；不传 -mode 保持模板原样。\nproject mode：机械更新 project.json#developmentMode 与根 AGENTS.md 托管块（块外内容保留）；framework 缺 architecture.json、embedded 缺 embed.json 时写预设；不静默修改已有 workflow/schema，并打印需同步的 workflow/架构/嵌入配置/devnote/CR 提示；framework 已有 minimal default workflow 时只提示需补的 arch-check / decision-gate / review-gate 节点（否则 MODE-003），embedded/governance 只提示需补 mode-boundary。非法模式退出码 2，项目缺失/写入失败退出码 1。\nproject list：宿主可达时走 GET /v1/admin/projects（含 runtime/active 运行态）；不可达时离线扫描 <data>/projects 注册目录，-json 输出同一字段结构。\nproject remove：宿主可达时走 DELETE /v1/admin/projects/{id}；仅连接失败时离线删除注册文件并提示。只注销注册（<data>/projects/<id>/root.txt、project.token），不删除项目源码/工作区，保留 rounds/runs/插件数据；有活动 run 时宿主拒绝（409）。", true
	case "workspace":
		return "用法: truss workspace check [-json] [目录]", true
	case "instance":
		return "用法:\n  truss instance list [-json]\n  truss instance register [-data 数据目录] [-exe truss 路径] [-addr 地址] [-workspace 工作区目录] [-version 版本]\n  truss instance unregister [-data 数据目录]\n\n实例注册表默认位于 <用户目录>/.truss/instances（TRUSS_INSTANCE_DIR 可覆盖）；宿主启动时自动注册。路径匹配使用每个实例 <dataDir>/projects/*/root.txt 的动态项目清单；workspace 默认取 dataDir 名为 .truss 时的父目录。旧宿主升级后可运行 register 补登记。", true
	case "run":
		return "用法:\n  truss run [-addr 地址] [-data 目录] [-workflow id] [项目目录]\n  truss run list [-addr 地址] [-data 目录] [-json]\n  truss run get <run-id> [-addr 地址] [-data 目录] [-json]", true
	case "plugin":
		return "用法:\n  truss plugin install [-addr 地址] [-data 目录] [--builtin id,id] [--replace] [<zip | 含 *.zip 的目录>...]\n  truss plugin list|status [-addr 地址] [-data 目录]\n  truss plugin manifest <id> [-addr 地址] [-data 目录]\n  truss plugin describe <id|publisher/name|name|name@version> [-addr 地址] [-data 目录]\n  truss plugin new [-force] [-name 名称] [-publisher 发布者] [-version 版本] <目录>\n  truss plugin open|close|uninstall <id|publisher/name|name> ...\n  truss plugin ui <plugin|publisher/name> [-no-open]\n  truss plugin call <plugin> <tool> [-input JSON]\n插件发现：list 返回已安装插件（含工具名/简述与运行状态）；describe 返回每个工具的 description/inputSchema/outputSchema/capabilities，供 plugin call / MCP plugin_call 构造参数。生命周期动作接受 UUID、publisher/name 或唯一短名；--replace 允许同版本重装（先卸载后安装，数据保留）。内嵌 bundle: dev-workflow / cr-ledger（--builtin；site-workflow 仅用于本仓库文档站构建，不再内嵌）。插件运维通过运行中的宿主 HTTP + admin.token 执行。带 UI 的插件：本机可直接打开 /ui/<插件>/（默认免登录）；truss plugin ui 用一次性 ticket 打开（严格模式需登录）。plugin new 离线生成最小可运行 Python 插件骨架（plugin.json / plugin.py / test_plugin.py / README.md）；目标目录/祖先或目标文件含符号链接/junction 时拒绝写入。", true
	case "workbench":
		return "用法: truss workbench [-addr 地址] [-data 目录] [-no-open]\n本机可直接打开 /workbench/（默认免登录）；本命令读 <data>/admin.token 申请一次性 60 秒 ticket，打开 /workbench/#ticket=...，由工作台页面换 HttpOnly truss_workbench cookie（严格模式/兼容用途；本机严格模式或非本机访问时走此流程）。", true
	case "version":
		return "用法: truss version（或 truss --version / truss -version）\n离线打印构建时 -ldflags \"-X main.version=...\" 注入的版本号并 exit 0；不启动宿主、不监听端口、不初始化 dataDir、不读取项目。不支持 -v（避免与 verbose 冲突）。", true
	case "status":
		return "用法: truss status [-addr 地址] [-data 目录] [-json]", true
	case "logs":
		return "用法: truss logs [-addr 地址] [-data 目录] [-lines 50] [-json]", true
	case "twc":
		return "用法:\n  truss twc context -node <节点> [-workflow id] [-dir 目录]\n  truss twc round start -node <节点> [-workflow id] [--access write|read] [-session <id>] [-dir 目录]（默认 write；read 独立只读记录，不占写锁、不授权编辑）\n  truss twc round state|journal [-round <id>] [-dir 目录]\n  truss twc round renew -round <id> -fencing <token> [-dir 目录]\n  truss twc round finish -round <id> -fencing <token> [-outcome ok|failed] [-summary 文本] [-dir 目录]（write round 必填 -fencing；read round 显式 finish/release 可省略，未结束时 30 分钟 lease 自动过期）\n  truss twc plan -provider <插件> -intent <意图> [-workflow id] [-dir 目录] [-apply]\n  truss twc answer -run <run-id> -node <节点> -answer <文本>\n仅准备修改项目文件时才需要 write round；纯问答/只读可选 read round 或不用 round。", true
	case "hook":
		return "用法: truss hook --event session-start|pre-tool|post-tool|stop [--dir 目录] [--host claude-code] [--route-by-project [--instance-dir 目录]] [--route-by-session（仅 session owner 校验）]（或 stdin JSON）\n      truss hook install --host claude-code [-dir 项目目录] [-exe truss 路径] [-data 数据目录]\n      truss hook install --host dsh [-exe truss 路径] [-data 兜底数据目录] [-instance-dir 实例注册目录] [-dsh-version 版本]（全局安装 Truss 原生 hook 插件 + MCP 会话 router 两个 bundle，默认 dataDir=安装 exe 同级 .truss）\n      truss hook install --host dsh -dir <项目或工作区> [-project <子项目>] [-exe ...] [-data ...]（写显式路由覆盖 truss.project/hook.json 或 <工作区>/.truss/hook.json）", true
	case "mcp":
		return "用法: truss mcp [-data 目录] [-addr 地址] [-allow-write]\n默认只读治理工具 + round 检查点；-allow-write 才暴露 workflow/run/answer/plan/plugin 写工具。", true
	case "api":
		return "用法: truss api [-addr 地址] [-data 目录] [-token 令牌] [-body JSON|@file] [-header 'K: V']... METHOD PATH", true
	case "check":
		return "用法: truss check [manifest.json...] [-addr 地址] [-data 目录]\n省略文件时从 stdin 读 JSON；退出码非 0 表示 ok=false。", true
	case "repair":
		return "用法: truss repair [-budget N] [manifest.json...] [-addr 地址] [-data 目录]", true
	case "serve":
		return "用法: truss serve [-addr 地址] [-data 目录] [-idle-timeout 时长] [-daemon|-stop] [-repl=true|false] [-require-local-auth]\n无子命令启动宿主等价于 truss serve；终端默认启动 REPL；-daemon 脱离终端并写 data/truss.log。默认本机回环访问工作台/插件 UI 免登录（仍保留同源/CSRF 防护）；-require-local-auth 强制本机也登录，-daemon 会透传。前台与 daemon 宿主启动就绪后都写 data/truss.pid 与 data/truss.addr（退出时只清理自己的 PID），都可用 truss stop 或 POST /v1/admin/stop（X-Truss-Token: admin.token，body {\"pid\":<pid>}）停止；前台也可 Ctrl+C。", true
	case "stop":
		return "用法: truss stop [-data 数据目录]\n停止当前 dataDir 下的宿主（前台或 serve -daemon 启动）并清理 PID/addr 文件；读 <data>/truss.pid，向 <data>/truss.addr 的 POST /v1/admin/stop 发送 {\"pid\":<pid>}（X-Truss-Token: admin.token）。前台宿主也可直接 Ctrl+C。", true
	case "build":
		return "用法: truss build [--target=exec|wasm|python] [--out 目录] [--work 目录] [--go go路径] [--data 数据目录] [插件源码目录]\n构建插件包；默认输出到 .truss/.temp。", true
	case "help":
		return "用法: truss help [command]\n不带参数列出顶层命令；带 command 显示该命令的用法。在 REPL 内输入 help 只列出 REPL 可用的命令。", true
	}
	return "", false
}

// replUnavailableHelp keeps top-level CLI commands that cannot run inside the
// in-process REPL visible with a specific reason. Every other topLevelHelp
// command must be present in replDispatch (guarded by repl_sync_test.go).
var replUnavailableHelp = map[string]string{
	"serve": "当前 REPL 已经在一个前台本地服务里；后台启动宿主请在 REPL 外运行 truss serve -daemon",
	"stop":  "stop 用于停止当前 dataDir 下的宿主（前台或 daemon），请在 REPL 外运行；退出当前前台宿主请输入 quit",
	"mcp":   "MCP 需要独立的 stdio 会话，请在 REPL 外运行 truss mcp",
}

// runREPLHelp prints only commands the REPL actually dispatches and lists the
// commands that must run in a separate process. `truss>` already selects the
// interpreter, so interactive input is entered without a `truss` prefix.
func runREPLHelp(args []string) int {
	if len(args) > 0 {
		name := strings.TrimSpace(args[0])
		if reason, ok := replUnavailableHelp[name]; ok {
			fmt.Fprintf(os.Stderr, "%s 不能在 REPL 中运行：%s\n", name, reason)
			return 2
		}
		return runHelp(args)
	}
	fmt.Println("Truss REPL — 直接输入命令，不需要 `truss` 前缀。")
	fmt.Println()
	fmt.Println("可用命令：")
	for _, e := range topLevelHelp {
		if _, ok := replDispatch[e.Name]; !ok {
			continue
		}
		desc := e.Desc
		if e.Name == "hook" {
			desc += "；REPL 中仅支持 hook install"
		}
		fmt.Printf("  %-12s %s\n", e.Name, desc)
	}
	fmt.Printf("  %-12s %s\n", "pwd", "显示当前目录或 project use 选中的项目")
	fmt.Printf("  %-12s %s\n", "quit/exit", "退出 REPL 并停止当前前台宿主")
	fmt.Println()
	fmt.Println("请在 REPL 外运行：")
	for _, e := range topLevelHelp {
		if reason, ok := replUnavailableHelp[e.Name]; ok {
			fmt.Printf("  %-12s %s\n", e.Name, reason)
		}
	}
	fmt.Println()
	fmt.Println("更多: help <command>；输入命令时不要加 `truss` 前缀。")
	return 0
}

func runHelp(args []string) int {
	if len(args) == 0 {
		fmt.Println("Truss — 项目治理与多插件协作运行时")
		fmt.Println("用法: truss <command> [args]；不带子命令启动宿主（默认 127.0.0.1:7777）")
		fmt.Println()
		for _, e := range topLevelHelp {
			fmt.Printf("  %-12s %s\n", e.Name, e.Desc)
		}
		fmt.Println()
		fmt.Println("更多: truss help <command>；每个子命令也可用 --help。")
		return 0
	}
	name := strings.TrimSpace(args[0])
	if text, ok := helpFor(name); ok {
		fmt.Println(text)
		return 0
	}
	fmt.Fprintf(os.Stderr, "truss help: 未知命令 %q\n", name)
	return 2
}
