// Command truss 是 Truss 桌面微内核框架的唯一入口。
//
// 这个文件刻意保持极薄：只做三件事——解析命令行参数、接管系统信号、
// 把控制权交给 internal/app。所有依赖的组装都发生在 app 里，不在 main。
//
// 这样做的原因：main 一旦开始 new 各种对象，就会变成整个项目最大的耦合点，
// 后面加一个子系统就要改一次 main。保持它是"壳"，加多少功能都不用动它。
// 本文件（main.go）：进程入口：子命令分发、监听参数、信号处理。
//
// truss: v2.7.11-alpha
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

// version 是构建时注入的版本号，默认 dev。
//
// 正式构建时通过链接器写入：
//
//	go build -ldflags "-X main.version=0.1.0"
//
// 注入而不是从文件读取，是为了让单个 exe 自带版本信息，
// 不依赖任何外部资源文件。
var version = "dev"

func main() {
	// 版本查询在任何宿主/flag/dataDir 初始化之前短路：离线、不创建目录、不监听端口（CR-382）。
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Printf("truss version %s\n", version)
		os.Exit(0)
	}
	// 子命令先于 flag 解析：`truss build` 用的是自己的 FlagSet，
	// 混在一起会让 -addr 之类的参数出现在不该出现的地方。
	if len(os.Args) > 1 && (os.Args[1] == "help" || os.Args[1] == "-h" || os.Args[1] == "--help") {
		os.Exit(runHelp(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "new" {
		os.Exit(runNew(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "quickstart" {
		os.Exit(runQuickstart(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "workflow" {
		os.Exit(runWorkflowCommand(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "template" {
		os.Exit(runTemplate(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "roadmap" {
		os.Exit(runRoadmap(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "docs" {
		os.Exit(runDocs(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "explain" {
		os.Exit(runExplain(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "approval" {
		os.Exit(runApproval(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "goal" {
		os.Exit(runGoal(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "build" {
		os.Exit(runBuild(os.Args[2:]))
	}
	// `truss project ...`：TWC L1 的项目校验入口（离线，不启动 HTTP）。
	if len(os.Args) > 1 && os.Args[1] == "project" {
		os.Exit(runProject(os.Args[2:]))
	}
	// `truss workspace ...`：TWC L1 的工作区配置校验入口（离线）。
	if len(os.Args) > 1 && os.Args[1] == "workspace" {
		os.Exit(runWorkspace(os.Args[2:]))
	}
	// `truss instance ...`：用户级 Truss 实例注册表（DSH hook/MCP 路由发现）。
	if len(os.Args) > 1 && os.Args[1] == "instance" {
		os.Exit(runInstance(os.Args[2:]))
	}

	// `truss mcp`：只读 MCP 治理面（stdio，JSON-RPC 2.0）。
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(runMCP(os.Args[2:]))
	}
	// `truss run [目录]`：通过运行中的宿主执行项目工作流（M21 CLI）。
	if len(os.Args) > 1 && os.Args[1] == "run" {
		os.Exit(runWorkflowCLI(os.Args[2:]))
	}

	// `truss twc plan`：调用 TWC planner 的 CLI 客户端。
	if len(os.Args) > 1 && os.Args[1] == "twc" {
		os.Exit(runTWC(os.Args[2:]))
	}
	// `truss hook`：agent 宿主 opt-in hook（M14；session-start / pre-tool 等）。
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		os.Exit(runHook(os.Args[2:]))
	}
	// `truss plugin ...`：安装 / 列表 / 状态 / 生命周期（通过运行中的宿主 HTTP）。
	if len(os.Args) > 1 && os.Args[1] == "plugin" {
		os.Exit(runPlugin(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "workbench" {
		os.Exit(runWorkbench(os.Args[2:]))
	}
	// `truss status` / `truss logs`：宿主级观测 CLI。
	if len(os.Args) > 1 && os.Args[1] == "status" {
		os.Exit(runStatus(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "logs" {
		os.Exit(runLogs(os.Args[2:]))
	}
	// `truss api`：通用 HTTP API 客户端（覆盖插件令牌端点与未来端点）。
	if len(os.Args) > 1 && os.Args[1] == "api" {
		os.Exit(runAPI(os.Args[2:]))
	}
	// `truss check` / `truss repair`：通过宿主 HTTP 调 TrussGate 的 CLI。
	if len(os.Args) > 1 && os.Args[1] == "check" {
		os.Exit(runGateCLI("check", os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "repair" {
		os.Exit(runGateCLI("repair", os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		os.Exit(runServe(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "stop" {
		os.Exit(runStop(os.Args[2:]))
	}
	// 首参不是 flag 且不在已知子命令表里：明确报错，不能悄悄启动宿主。
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		fmt.Fprintf(os.Stderr, "truss: 未知命令 %q（查看 truss help）\n", os.Args[1])
		os.Exit(2)
	}

	// 监听地址做成参数而不是写死，理由是：
	//   - 端口冲突时不用改代码重编译（这对答辩演示很重要）；
	//   - 以后可以支持多实例同时运行、各自监听不同端口。
	addr := flag.String("addr", "127.0.0.1:7777", "HTTP 监听地址")

	// 数据目录：注册表索引与插件产物都放这里。
	// 留空则用工作目录下的 .truss，
	// 显式指定在演示和测试时很有用——可以一套数据一个目录，互不干扰。
	dataDir := flag.String("data", defaultDataDir(), "数据目录（默认 exe 同级 .truss；TRUSS_DATA 可覆盖）")

	// 空闲回收：打开的插件超过该时长未被使用就自动关闭（0 关闭）。
	idle := flag.Duration("idle-timeout", 30*time.Minute, "打开插件的空闲回收阈值（0 关闭）")
	repl := flag.Bool("repl", stdinIsTerminal(), "宿主启动后提供交互 REPL（终端默认；管道/后台不启用）")
	requireLocalAuth := flag.Bool("require-local-auth", false, "要求本机访问工作台/插件 UI 也必须登录（禁用本机免登录）")

	// 注意默认值绑的是 127.0.0.1 而不是 0.0.0.0：
	// 这是本地软件，只应被本机访问，不该暴露到局域网。
	flag.Parse()
	if _, err := project.FindProjectRoot("."); err != nil {
		fmt.Fprintln(os.Stderr, "提示: 当前目录没有 truss.project。")
		fmt.Fprintln(os.Stderr, "  新项目: truss quickstart my-app   （或 truss new project my-app）")
		fmt.Fprintln(os.Stderr, "  全部命令: truss help")
	}

	os.Exit(runHost(hostOptions{Addr: *addr, DataDir: *dataDir, Idle: *idle, Repl: *repl, RequireLocalAuth: *requireLocalAuth}))
}
