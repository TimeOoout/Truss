// 本文件（host_pid_test.go）：runHost 的前台 PID 文件生命周期测试（018）。
//
// 验证：OnReady 后写 <data>/truss.pid 与 truss.addr；退出只删内容等于自己的 PID；
// 启动失败清理自己的 PID；不删除已被其它 PID 接管的 PID 文件。
//
// truss: v2.7.7-alpha

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/app"
)

func TestRunHostWritesPIDOnReadyAndRemovesOwnPID(t *testing.T) {
	data := t.TempDir()
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	pidPath := filepath.Join(data, "truss.pid")
	sawPID := ""
	code := runHostWith(hostOptions{DataDir: data}, func(_ context.Context, cfg app.Config) error {
		if cfg.OnReady == nil {
			t.Fatal("runHost 必须注入 OnReady 以便写 PID/addr")
		}
		if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
			t.Fatalf("OnReady 前不应写 PID 文件: %v", err)
		}
		if err := cfg.OnReady("127.0.0.1:39999"); err != nil {
			t.Fatalf("OnReady error: %v", err)
		}
		raw, err := os.ReadFile(pidPath)
		if err != nil {
			t.Fatalf("OnReady 后应写 PID 文件: %v", err)
		}
		sawPID = strings.TrimSpace(string(raw))
		if sawPID != strconv.Itoa(os.Getpid()) {
			t.Fatalf("PID 文件应写当前进程 pid: got %q want %d", sawPID, os.Getpid())
		}
		addrRaw, err := os.ReadFile(filepath.Join(data, "truss.addr"))
		if err != nil || strings.TrimSpace(string(addrRaw)) != "127.0.0.1:39999" {
			t.Fatalf("OnReady 后应写实际地址: raw=%q err=%v", addrRaw, err)
		}
		return nil
	})
	if code != 0 || sawPID == "" {
		t.Fatalf("runHostWith code=%d sawPID=%q", code, sawPID)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("退出后应删除自己的 PID 文件: %v", err)
	}
}

func TestRunHostFailureCleansOwnPID(t *testing.T) {
	data := t.TempDir()
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	pidPath := filepath.Join(data, "truss.pid")
	code := runHostWith(hostOptions{DataDir: data}, func(_ context.Context, cfg app.Config) error {
		_ = cfg.OnReady("127.0.0.1:39999")
		return errors.New("boom")
	})
	if code != 1 {
		t.Fatalf("app.run 失败应返回 1，实际 %d", code)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("启动失败也应清理自己的 PID 文件: %v", err)
	}
}

func TestRunHostPIDCleanupDoesNotRemoveForeignPID(t *testing.T) {
	data := t.TempDir()
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	pidPath := filepath.Join(data, "truss.pid")
	code := runHostWith(hostOptions{DataDir: data}, func(_ context.Context, cfg app.Config) error {
		_ = cfg.OnReady("127.0.0.1:39999")
		// 模拟 PID 文件已被另一个宿主接管。
		return os.WriteFile(pidPath, []byte("424242\n"), 0o644)
	})
	if code != 0 {
		t.Fatalf("runHostWith code=%d", code)
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil || strings.TrimSpace(string(raw)) != "424242" {
		t.Fatalf("退出时不得删除/改写其它 PID 的文件: raw=%q err=%v", raw, err)
	}
}

func TestRunHostRegistersInstanceOnReady(t *testing.T) {
	workspace := t.TempDir()
	data := filepath.Join(workspace, ".truss")
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	code := runHostWith(hostOptions{DataDir: data}, func(_ context.Context, cfg app.Config) error {
		if err := cfg.OnReady("127.0.0.1:39999"); err != nil {
			t.Fatalf("OnReady error: %v", err)
		}
		entries, errs := readInstanceRegistry()
		if len(errs) != 0 || len(entries) != 1 {
			t.Fatalf("OnReady 后应写一条实例注册: entries=%+v errs=%v", entries, errs)
		}
		entry := entries[0]
		if entry.DataDir != data || entry.Workspace != workspace || entry.Addr != "127.0.0.1:39999" || entry.PID != os.Getpid() {
			t.Fatalf("实例注册字段不符: %+v", entry)
		}
		return nil
	})
	if code != 0 {
		t.Fatalf("runHostWith code=%d", code)
	}
	entries, errs := readInstanceRegistry()
	if len(errs) != 0 || len(entries) != 1 || entries[0].DataDir != data {
		t.Fatalf("实例注册应保留到下次启动: entries=%+v errs=%v", entries, errs)
	}
}

func TestRunHostWritesInstanceRegistrationFailureIntoHostLog(t *testing.T) {
	// 019：OnReady 的注册失败不仅要打 stderr，也必须进入宿主的 events.jsonl /
	// framework.log，`truss logs` 或日志文件才能发现「记录没更新」。这里走真实
	// app.Run：OnReady 返回 error，然后检查日志事件。
	workspace := t.TempDir()
	data := filepath.Join(workspace, ".truss")
	t.Setenv(instanceRegistryDirEnv, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	started := make(chan struct{}, 1)
	go func() {
		done <- app.Run(ctx, app.Config{
			Addr: "127.0.0.1:0", Version: "v-test", DataDir: data,
			OnReady: func(addr string) error {
				started <- struct{}{}
				return errors.New("simulated instance registration failure")
			},
		})
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("app.Run exited early: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("app.Run did not become ready")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("app.Run after cancel: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("app.Run did not stop")
	}
	var found bool
	logRoot := filepath.Join(data, ".log")
	entries, _ := os.ReadDir(logRoot)
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(logRoot, ent.Name(), "events.jsonl"))
		if err != nil {
			continue
		}
		if strings.Contains(string(raw), "host.ready.failed") && strings.Contains(string(raw), "simulated instance registration failure") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("host log should contain host.ready.failed event under %s", logRoot)
	}
}
