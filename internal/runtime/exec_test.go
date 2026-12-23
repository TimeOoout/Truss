package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestMain 复用测试二进制自身作为「假插件」。
//
// 这是 Go 里常用的小技巧：子进程带着 TRUSS_TEST_PLUGIN=1 启动时，
// 不跑测试，而是起一个 HTTP 服务充当插件。好处是不必在测试里再编译一个二进制，
// 也不会引入外部依赖。
func TestMain(m *testing.M) {
	// B6 测试用的"孙进程"：只记录自己的 PID 然后永久阻塞。
	// 必须排在 TRUSS_TEST_PLUGIN 之前判断：父进程派生它时会继承父进程的环境。
	if os.Getenv("TRUSS_TEST_IDLE_CHILD") == "1" {
		runIdleChild()
		return
	}
	if os.Getenv("TRUSS_TEST_PLUGIN") == "1" {
		runFakePlugin()
		return
	}
	os.Exit(m.Run())
}

// runIdleChild 是一个不会自己退出的子进程，供进程树终止测试使用。
func runIdleChild() {
	if f := os.Getenv("TRUSS_TEST_CHILD_PID_FILE"); f != "" {
		_ = os.WriteFile(f, []byte(strconv.Itoa(os.Getpid())), 0o644)
	}
	select {}
}

func runFakePlugin() {
	// B6：父假插件先派生一个长期存活的子进程，验证 Stop 会连同它一起结束。
	if os.Getenv("TRUSS_TEST_SPAWN_CHILD") == "1" {
		child := exec.Command(os.Args[0], "-test.run=^$")
		child.Env = append(os.Environ(),
			"TRUSS_TEST_IDLE_CHILD=1",
			"TRUSS_TEST_CHILD_PID_FILE="+os.Getenv("TRUSS_TEST_CHILD_PID_FILE"),
		)
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "spawn child:", err)
			os.Exit(1)
		}
	}

	// 可选延迟，用来测试启动超时。
	if v := os.Getenv("TRUSS_TEST_PLUGIN_DELAY_MS"); v != "" {
		if d, err := strconv.Atoi(v); err == nil {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "listen:", err)
		os.Exit(1)
	}
	fmt.Printf("%s%s\n", addrPrefix, ln.Addr().String())

	mux := http.NewServeMux()
	mux.HandleFunc(PathHealth, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc(PathCall, func(w http.ResponseWriter, r *http.Request) {
		var req CallRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

		// method == "fail" 时返回业务错误，用来验证错误透传。
		if req.Method == "fail" {
			_ = json.NewEncoder(w).Encode(CallResponse{Error: "boom"})
			return
		}
		// 未知方法也要报错：真实插件的工具是白名单，不会"什么都能调"。
		if req.Method != "echo" {
			_ = json.NewEncoder(w).Encode(CallResponse{Error: "unknown method: " + req.Method})
			return
		}
		// echo 原样回声，方便断言载荷没有被改动。
		_ = json.NewEncoder(w).Encode(CallResponse{Data: req.Data})
	})

	_ = http.Serve(ln, mux)
}

// TestExecLifecycle 覆盖完整生命周期：启动 → 健康检查 → 调用 → 停止。
func TestExecLifecycle(t *testing.T) {
	ctx := context.Background()

	e, err := NewExec(os.Args[0], []string{"-test.run=^$"}, WithEnv("TRUSS_TEST_PLUGIN=1"))
	if err != nil {
		t.Fatalf("NewExec 失败: %v", err)
	}

	if err := e.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	defer func() { _ = e.Stop(ctx) }()

	if e.Addr() == "" {
		t.Fatal("Start 后应拿到监听地址")
	}
	if err := e.Health(ctx); err != nil {
		t.Fatalf("Health 失败: %v", err)
	}

	out, err := e.Call(ctx, "echo", json.RawMessage(`{"x":1}`))
	if err != nil {
		t.Fatalf("Call 失败: %v", err)
	}
	if string(out) != `{"x":1}` {
		t.Fatalf("回显不一致: %s", out)
	}

	// 业务错误要能透传出来，而不是被当成传输层错误吞掉。
	if _, err := e.Call(ctx, "fail", nil); err == nil {
		t.Fatal("fail 方法应返回错误")
	} else if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("错误里应带上插件返回的原因，实际: %v", err)
	}

	if err := e.Stop(ctx); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	if _, err := e.Call(ctx, "echo", nil); !errors.Is(err, ErrStopped) {
		t.Fatalf("停止后调用应返回 ErrStopped，实际: %v", err)
	}
	// Stop 幂等
	if err := e.Stop(ctx); err != nil {
		t.Fatalf("重复 Stop 应幂等，实际: %v", err)
	}
}

// TestExecDoubleStart 验证重复启动被拒绝。
func TestExecDoubleStart(t *testing.T) {
	ctx := context.Background()
	e, _ := NewExec(os.Args[0], []string{"-test.run=^$"}, WithEnv("TRUSS_TEST_PLUGIN=1"))
	if err := e.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	defer func() { _ = e.Stop(ctx) }()

	if err := e.Start(ctx); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("重复 Start 应返回 ErrAlreadyStarted，实际: %v", err)
	}
}

// TestExecCallBeforeStart 验证未启动时的调用被拒绝。
func TestExecCallBeforeStart(t *testing.T) {
	e, _ := NewExec("whatever", nil)
	if _, err := e.Call(context.Background(), "x", nil); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("未启动时调用应返回 ErrNotStarted，实际: %v", err)
	}
	if err := e.Health(context.Background()); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("未启动时 Health 应返回 ErrNotStarted，实际: %v", err)
	}
}

// TestExecStartMissingBinary 验证命令不存在时报错。
func TestExecStartMissingBinary(t *testing.T) {
	e, _ := NewExec("truss-definitely-not-a-real-binary-xyz", nil)
	if err := e.Start(context.Background()); err == nil {
		t.Fatal("启动不存在的命令应报错")
	}
}

// TestExecStartupTimeout 验证插件迟迟不上报地址时会超时并清理进程。
func TestExecStartupTimeout(t *testing.T) {
	e, _ := NewExec(os.Args[0], []string{"-test.run=^$"},
		WithEnv("TRUSS_TEST_PLUGIN=1", "TRUSS_TEST_PLUGIN_DELAY_MS=2000"),
		WithTimeouts(100*time.Millisecond, 0, 0),
	)
	err := e.Start(context.Background())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("应返回 ErrTimeout，实际: %v", err)
	}
}

// TestExecRestartAfterFailure 验证启动失败后重试不会 panic。
//
// 回归用例（CR-002）：第一次 Start 超时后，exited 通道已被关闭；
// 如果允许第二次 Start，新的 Wait goroutine 会再次 close 同一通道，
// 直接 panic: close of closed channel。现在运行时是一次性对象。
func TestExecRestartAfterFailure(t *testing.T) {
	e, _ := NewExec(os.Args[0], []string{"-test.run=^$"},
		WithEnv("TRUSS_TEST_PLUGIN=1", "TRUSS_TEST_PLUGIN_DELAY_MS=2000"),
		WithTimeouts(100*time.Millisecond, 0, 0),
	)

	if err := e.Start(context.Background()); !errors.Is(err, ErrTimeout) {
		t.Fatalf("首次 Start 应超时，实际: %v", err)
	}

	// 关键：不 panic，且给出明确错误。
	err := e.Start(context.Background())
	if !errors.Is(err, ErrNotRestartable) {
		t.Fatalf("失败后再次 Start 应返回 ErrNotRestartable，实际: %v", err)
	}
}

// TestNormalizeAddr 验证只接受本机回环地址。
func TestNormalizeAddr(t *testing.T) {
	cases := []struct {
		in string
		ok bool
	}{
		{"127.0.0.1:8080", true},
		{"[::1]:8080", true},
		{"localhost:8080", true},
		{"http://127.0.0.1:9", true},
		{"example.com:80", false},
		{"192.168.1.5:80", false},
		{"nonsense", false},
		{"", false},
	}
	for _, c := range cases {
		_, err := normalizeAddr(c.in)
		if c.ok && err != nil {
			t.Fatalf("%q 应被接受，实际: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Fatalf("%q 应被拒绝", c.in)
		}
	}
}

// TestHealthTimesOutOnSilentServer 验证「接受连接但永不响应」时能按时失败。
//
// 回归用例（CR-007）：healthTimeout 曾经只用于重试间隔，请求本身用的是
// 调用方 ctx，插件不响应就会一直挂着。
func TestHealthTimesOutOnSilentServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	// 只 accept，不读不写。
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn // 故意不关、不响应
		}
	}()

	e, _ := NewExec("x", nil)
	e.addr = ln.Addr().String()
	e.started = true
	e.healthTimeout = 200 * time.Millisecond

	start := time.Now()
	err = e.Health(context.Background())
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("无响应的插件不应通过健康检查")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Health 应在 healthTimeout 附近失败，实际耗时 %v", elapsed)
	}
}

// healthManifest 构造一份带指定健康检查方式的 external 清单。
func healthManifest(t *testing.T, h manifest.Health) *manifest.Manifest {
	t.Helper()
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    "fake",
			Version: "1.0.0",
			Mode:    manifest.ModeExec,
			Tools: []manifest.Tool{{
				Name:         "echo",
				InputSchema:  []byte(`{"type":"object"}`),
				OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{
				Command: os.Args[0],
				Args:    []string{"-test.run=^$"},
				Health:  h,
			},
		},
	}
}

// TestHealthTypeModes 验证清单声明的健康检查方式真的被执行（CR-015）。
func TestHealthTypeModes(t *testing.T) {
	t.Setenv("TRUSS_TEST_PLUGIN", "1")
	ctx := context.Background()

	cases := []struct {
		name string
		h    manifest.Health
		ok   bool
	}{
		{"http", manifest.Health{Type: "http", TimeoutMs: 1000}, true},
		{"call 存在工具", manifest.Health{Type: "call", Tool: "echo", TimeoutMs: 1000}, true},
		{"call 不存在的工具", manifest.Health{Type: "call", Tool: "nope", TimeoutMs: 300}, false},
		{"tcp", manifest.Health{Type: "tcp", TimeoutMs: 1000}, true},
		{"none", manifest.Health{Type: "none"}, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, err := NewExecFromManifest(healthManifest(t, c.h))
			if err != nil {
				t.Fatalf("构造失败: %v", err)
			}
			if err := e.Start(ctx); err != nil {
				t.Fatalf("启动失败: %v", err)
			}
			defer func() { _ = e.Stop(ctx) }()

			err = e.Health(ctx)
			if c.ok && err != nil {
				t.Fatalf("应通过健康检查，实际: %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("应判定为不健康")
			}
		})
	}
}

// TestNewExecFromManifest 验证能从清单构造，并且只接受 external 模式。
func TestNewExecFromManifest(t *testing.T) {
	// 子进程要继承这个变量才会变成假插件。
	t.Setenv("TRUSS_TEST_PLUGIN", "1")

	m := &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    "fake",
			Version: "1.0.0",
			Mode:    manifest.ModeExec,
			Runtime: manifest.Runtime{
				Command: os.Args[0],
				Args:    []string{"-test.run=^$"},
				Health:  manifest.Health{Type: "http", TimeoutMs: 2000},
			},
		},
	}

	e, err := NewExecFromManifest(m)
	if err != nil {
		t.Fatalf("NewExecFromManifest 失败: %v", err)
	}

	ctx := context.Background()
	if err := e.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	defer func() { _ = e.Stop(ctx) }()

	if err := e.Health(ctx); err != nil {
		t.Fatalf("Health 失败: %v", err)
	}
	if _, err := e.Call(ctx, "echo", json.RawMessage(`"ok"`)); err != nil {
		t.Fatalf("Call 失败: %v", err)
	}

	// native 模式应被拒绝。
	native := *m
	native.Declared.Mode = manifest.ModeWasm
	if _, err := NewExecFromManifest(&native); err == nil {
		t.Fatal("native 模式不应构造出 Exec")
	}
}
