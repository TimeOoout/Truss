// 本文件（repl.go）：宿主启动后的交互 REPL —— 复用同一套 CLI 函数，不重新实现业务逻辑（M33）。
//
// truss: v2.7.7-alpha
package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// replCurrentProject 是 REPL 会话级当前项目（不改进程 cwd，见 CR-248）。
var replCurrentProject string

func effectiveDataDir(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = defaultDataDir()
	}
	if abs, err := filepath.Abs(dataDir); err == nil {
		return abs
	}
	return dataDir
}

// defaultDataDir 是全局数据目录默认值：TRUSS_DATA > exe 同级 .truss。
// 它让单 exe 用户从任何项目目录启动都连到同一个宿主数据/插件注册表，不污染项目目录。
func defaultDataDir() string {
	if env := strings.TrimSpace(os.Getenv("TRUSS_DATA")); env != "" {
		return env
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), ".truss")
	}
	return ".truss"
}

func waitHostReady(addr string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 400 * time.Millisecond}
	for time.Now().Before(deadline) {
		resp, err := client.Get(hostBaseURL(addr) + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// hostFlagsForREPL 把宿主启动时的 -addr / -data 注入需要 http 的命令。
// 参数顺序保持 CLI 的 flag-before-positional 约定。
func hostFlagsForREPL(name string, args []string, addr, dataDir string) []string {
	flags := []string{"-addr", addr, "-data", dataDir}
	prepend := func(rest []string) []string { return append(append([]string{}, flags...), rest...) }
	switch name {
	case "run":
		if len(args) > 0 && (args[0] == "list" || args[0] == "get") {
			return append(append([]string{args[0]}, flags...), args[1:]...)
		}
		runFlags := append([]string{}, flags...)
		// CR-269：显式目录优先；仅在没有显式目录时注入会话当前项目（"." 视为会话目录）。
		if replCurrentProject != "" && !replRunExplicitDir(args) {
			runFlags = append(runFlags, "-project", replCurrentProject)
		}
		return append(runFlags, args...)
	case "plugin":
		if len(args) == 0 {
			return args
		}
		return append(append([]string{args[0]}, flags...), args[1:]...)
	case "twc":
		if len(args) > 0 && (args[0] == "plan" || args[0] == "answer") {
			return append(append([]string{args[0]}, flags...), args[1:]...)
		}
		if len(args) > 1 && args[0] == "round" && (args[1] == "start" || args[1] == "renew" || args[1] == "finish") {
			out := append([]string{"round", args[1]}, flags...)
			return append(out, args[2:]...)
		}
		return args
	case "approval":
		if len(args) == 0 {
			return args
		}
		aFlags := append([]string{}, flags...)
		if replCurrentProject != "" {
			aFlags = append(aFlags, "-project", replCurrentProject)
		}
		return append(append([]string{args[0]}, aFlags...), args[1:]...)
	case "goal":
		if len(args) == 0 {
			return args
		}
		return append(append([]string{args[0]}, flags...), args[1:]...)
	case "project":
		// 只有 list/remove 接受 -addr/-data；check/init/activate 不注入（否则未知 flag）。
		if len(args) > 0 && (args[0] == "list" || args[0] == "remove") {
			return append(append([]string{args[0]}, flags...), args[1:]...)
		}
		return args
	case "hook":
		if len(args) > 0 && args[0] == "install" {
			return append([]string{"install", "-data", dataDir}, args[1:]...)
		}
		return args
	case "status", "logs", "check", "repair", "api", "workbench":
		return prepend(args)
	case "build":
		// build 不需要 -addr，但托管工具链应与宿主使用同一个 -data。
		return append([]string{"-data", dataDir}, args...)
	default:
		return args
	}
}

func replRunExplicitDir(args []string) bool {
	valueFlags := map[string]bool{"workflow": true, "addr": true, "data": true, "project": true}
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			name := strings.TrimLeft(args[i], "-")
			if strings.Contains(name, "=") {
				continue
			}
			if valueFlags[name] && i+1 < len(args) {
				i++
			}
			continue
		}
		if args[i] != "." {
			return true
		}
	}
	return false
}

// replDispatch is the single REPL command table. runREPLHelp reads the same
// table so help, topLevelHelp and actual dispatch stay in sync; unavailable
// commands must have an explicit reason in replUnavailableHelp.
var replDispatch map[string]func(args []string, addr, dataDir string) int

func init() {
	replDispatch = map[string]func(args []string, addr, dataDir string) int{
		"help": func(args []string, _, _ string) int { return runREPLHelp(args) },
		"version": func(_ []string, _, _ string) int {
			fmt.Printf("truss version %s\n", version)
			return 0
		},
		"new":        func(args []string, _, _ string) int { return runNew(args) },
		"quickstart": func(args []string, _, _ string) int { return runQuickstart(args) },
		"workflow": func(args []string, _, _ string) int {
			if replCurrentProject != "" && len(args) > 0 && (args[0] == "list" || args[0] == "add") {
				return runWorkflowCommand(append([]string{args[0], "-dir", replCurrentProject}, args[1:]...))
			}
			return runWorkflowCommand(args)
		},
		"template": func(args []string, _, _ string) int { return runTemplate(args) },
		"roadmap":  func(args []string, _, _ string) int { return runRoadmap(args) },
		"docs":     func(args []string, _, _ string) int { return runDocs(args) },
		"explain":  func(args []string, _, _ string) int { return runExplain(args) },
		"approval": func(args []string, addr, dataDir string) int {
			return runApproval(hostFlagsForREPL("approval", args, addr, dataDir))
		},
		"goal": func(args []string, addr, dataDir string) int {
			return runGoal(hostFlagsForREPL("goal", args, addr, dataDir))
		},
		"project": func(args []string, addr, dataDir string) int {
			if len(args) > 0 && args[0] == "use" {
				if len(args) != 2 {
					fmt.Fprintln(os.Stderr, "用法: project use <项目目录>")
					return 2
				}
				root, _, err := cliProjectContext(args[1])
				if err != nil {
					fmt.Fprintln(os.Stderr, "project use:", err)
					return 1
				}
				replCurrentProject = root
				fmt.Println("当前项目:", root)
				return 0
			}
			return runProject(hostFlagsForREPL("project", args, addr, dataDir))
		},
		"workspace": func(args []string, _, _ string) int { return runWorkspace(args) },
		"instance":  func(args []string, _, _ string) int { return runInstance(args) },
		"run": func(args []string, addr, dataDir string) int {
			return runWorkflowCLI(hostFlagsForREPL("run", args, addr, dataDir))
		},
		"twc": func(args []string, addr, dataDir string) int {
			return runTWC(hostFlagsForREPL("twc", args, addr, dataDir))
		},
		"hook": func(args []string, addr, dataDir string) int {
			if len(args) > 0 && args[0] == "install" {
				return runHook(hostFlagsForREPL("hook", args, addr, dataDir))
			}
			fmt.Fprintln(os.Stderr, "hook 事件模式需要独立 stdio，请在 REPL 外运行 `truss hook ...`；REPL 中仅支持 `hook install ...`。")
			return 2
		},
		"plugin": func(args []string, addr, dataDir string) int {
			return runPlugin(hostFlagsForREPL("plugin", args, addr, dataDir))
		},
		"workbench": func(args []string, addr, dataDir string) int {
			return runWorkbench(hostFlagsForREPL("workbench", args, addr, dataDir))
		},
		"status": func(args []string, addr, dataDir string) int {
			return runStatus(hostFlagsForREPL("status", args, addr, dataDir))
		},
		"logs": func(args []string, addr, dataDir string) int {
			return runLogs(hostFlagsForREPL("logs", args, addr, dataDir))
		},
		"check": func(args []string, addr, dataDir string) int {
			return runGateCLI("check", hostFlagsForREPL("check", args, addr, dataDir))
		},
		"repair": func(args []string, addr, dataDir string) int {
			return runGateCLI("repair", hostFlagsForREPL("repair", args, addr, dataDir))
		},
		"build": func(args []string, addr, dataDir string) int {
			return runBuild(hostFlagsForREPL("build", args, addr, dataDir))
		},
		"api": func(args []string, addr, dataDir string) int {
			return runAPI(hostFlagsForREPL("api", args, addr, dataDir))
		},
	}
}

func dispatchREPL(tokens []string, cancel context.CancelFunc, addr, dataDir string) int {
	if len(tokens) == 0 {
		return 0
	}
	name := tokens[0]
	args := tokens[1:]
	if name == "quit" || name == "exit" {
		cancel()
		return 0
	}
	if name == "pwd" {
		if len(args) != 0 {
			return 2
		}
		if replCurrentProject != "" {
			fmt.Println(replCurrentProject)
		} else if wd, err := os.Getwd(); err == nil {
			fmt.Println(wd)
		}
		return 0
	}
	if fn, ok := replDispatch[name]; ok {
		return fn(args, addr, dataDir)
	}
	if reason, ok := replUnavailableHelp[name]; ok {
		fmt.Fprintf(os.Stderr, "%s 不能在 REPL 中运行：%s\n", name, reason)
		return 2
	}
	fmt.Fprintf(os.Stderr, "未知命令 %q；输入 help 查看。\n", name)
	return 2
}

func splitREPLLine(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "\ufeff")
	var out []string
	var b strings.Builder
	quote := rune(0)
	inToken := false
	flush := func() {
		if inToken {
			out = append(out, b.String())
			b.Reset()
			inToken = false
		}
	}
	for _, r := range line {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
			inToken = true
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			inToken = true
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			flush()
			continue
		}
		// 反斜杠在引号外按字面保存（保护 Windows 路径/UNC/尾反斜杠）；空格请用引号包住（CR-281）。
		b.WriteRune(r)
		inToken = true
	}
	flush()
	return out
}

// runREPL 在宿主启动后的终端提供 prompt 循环；quit/exit 或 EOF 会取消宿主 context。
func runREPL(ctx context.Context, cancel context.CancelFunc, addr, dataDir string) {
	defer cancel()
	// 宿主监听就绪后再显示提示符，避免第一条命令误报连接失败。
	waitHostReady(addr, 15*time.Second)
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	fmt.Print("truss> ")
	for sc.Scan() {
		tokens := splitREPLLine(sc.Text())
		if len(tokens) == 0 {
			fmt.Print("truss> ")
			continue
		}
		if tokens[0] == "quit" || tokens[0] == "exit" {
			cancel()
			return
		}
		code := dispatchREPL(tokens, cancel, addr, dataDir)
		if code != 0 {
			fmt.Fprintf(os.Stderr, "(exit %d)\n", code)
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
		fmt.Print("truss> ")
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "truss REPL: 读取输入失败:", err)
	}
}

// runREPLReady 等 app.OnReady 回传真实监听地址（端口占用 fallback 时不能再用 opts.Addr）。
func runREPLReady(ctx context.Context, cancel context.CancelFunc, fallback string, ready <-chan string, dataDir string) {
	addr := fallback
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	select {
	case actual := <-ready:
		addr = actual
	case <-time.After(15 * time.Second):
	}
	runREPL(ctx, cancel, addr, dataDir)
}
