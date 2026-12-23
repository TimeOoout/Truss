//go:build !wasip1

// 本文件（serve.go）：把业务函数装配成本机 HTTP 服务。
//
// 作者不碰传输层：监听、上报地址、信号处理、令牌校验都在这里完成；启动钩子允许插件在服务前使用一次能力。
//
// truss: v1.0.9-beta.4

package sdk

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

// 与宿主约定的协议路径，和 internal/platform/runtime 保持一致。
const (
	pathHealth = "/health"
	pathCall   = "/call"

	addrPrefix = "TRUSS_ADDR="
)

// Serve 启动插件并阻塞，直到收到退出信号。
//
// 它负责作者不该关心的三件事：监听随机端口、把地址上报给宿主、优雅退出。
func Serve(p Plugin) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("sdk: 监听失败: %w", err)
	}

	// 宿主从 stdout 读这一行来发现端口；先 flush 再开始服务。
	fmt.Printf("%s%s\n", addrPrefix, ln.Addr().String())

	// 启动钩子：在开始服务前跑一次，允许使用能力。
	// 失败只打日志、不阻止启动——插件写不了自己的状态，不该整个起不来。
	if p.Startup != nil {
		if err := p.Startup(withHost(context.Background(), newHost())); err != nil {
			log.Printf("sdk: 启动钩子失败: %v", err)
		}
	}

	srv := &http.Server{
		Handler:           newHandler(p),
		ReadHeaderTimeout: 5 * time.Second,

		// 与宿主侧对齐：读完整请求 30 秒、回写 60 秒（工具可能慢）、
		// 空闲连接 120 秒。只设 ReadHeaderTimeout 挡不住慢速请求体（CR-061）。
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 收到信号后优雅关闭：给正在执行的工具留时间把结果写完。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("sdk: 服务异常退出: %w", err)
	}
	return nil
}

// newHandler 构造协议处理链。
//
// 单独抽出来是为了能在测试里直接调用，不必真的监听端口。
func newHandler(p Plugin) http.Handler {
	tools := make(map[string]Tool, len(p.Tools))
	for _, t := range p.Tools {
		tools[t.Name] = t
	}

	mux := http.NewServeMux()

	mux.HandleFunc(pathHealth, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc(pathCall, func(w http.ResponseWriter, r *http.Request) {
		// 宿主调用必须带令牌：否则本机任意进程都能直接调插件工具。
		if os.Getenv("TRUSS_INSECURE") != "1" {
			want := os.Getenv("TRUSS_HOST_TOKEN")
			// 没有令牌就拒绝：空 == 空 不能被当成"匹配"。
			if want == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Truss-Token")), []byte(want)) != 1 {
				writeCall(w, nil, fmt.Errorf("令牌无效"))
				return
			}
		}

		var req struct {
			Method string          `json:"method"`
			Data   json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeCall(w, nil, fmt.Errorf("请求不是合法 JSON: %w", err))
			return
		}

		// 把宿主句柄与嵌套调用深度注入 ctx：业务函数用 sdk.ReadFile / sdk.Call / 事件 handler 时从这里取。
		depth := 0
		if v := r.Header.Get("X-Truss-Call-Depth"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				depth = n
			}
		}
		ctx := withCallDepth(withHost(r.Context(), newHost()), depth)
		// 保留工具：宿主事件总线投递事件，不走用户 tools 表。
		if req.Method == eventToolName {
			n, err := deliverEvent(ctx, req.Data)
			if err != nil {
				writeCall(w, nil, err)
				return
			}
			writeCall(w, []byte(fmt.Sprintf(`{"delivered":%d}`, n)), nil)
			return
		}

		tool, ok := tools[req.Method]
		if !ok {
			writeCall(w, nil, fmt.Errorf("未知工具 %q", req.Method))
			return
		}
		if tool.Run == nil {
			writeCall(w, nil, fmt.Errorf("工具 %q 没有实现", req.Method))
			return
		}
		out, err := tool.Run(ctx, req.Data)
		writeCall(w, out, err)
	})

	return mux
}

// writeCall 统一写响应：业务错误走响应体，不走状态码。
//
// 和宿主侧的约定一致：传输层错误是 5xx/连接失败，业务错误是 200 + error 字段。
// 混在一起会让调用方无法区分"插件拒绝执行"和"插件挂了"。
func writeCall(w http.ResponseWriter, data []byte, err error) {
	w.Header().Set("Content-Type", "application/json")

	resp := struct {
		Data  json.RawMessage `json:"data,omitempty"`
		Error string          `json:"error,omitempty"`
	}{}
	if err != nil {
		resp.Error = err.Error()
	} else {
		resp.Data = data
	}

	if encErr := json.NewEncoder(w).Encode(resp); encErr != nil {
		log.Printf("sdk: 写响应失败: %v", encErr)
	}
}
