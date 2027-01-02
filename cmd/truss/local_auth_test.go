// 本文件（local_auth_test.go）：0117 `truss serve -require-local-auth` 的 flag 解析与透传回归。
//
// truss: v2.7.11-alpha
package main

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/app"
)

func TestServeRequireLocalAuthFlag(t *testing.T) {
	f, err := parseServeFlags(nil)
	if err != nil {
		t.Fatalf("default parse: %v", err)
	}
	if f.RequireLocalAuth {
		t.Fatal("default -require-local-auth must be false")
	}
	if f.Addr != "127.0.0.1:7777" || f.Daemon || f.Stop {
		t.Fatalf("defaults changed unexpectedly: %+v", f)
	}
	f, err = parseServeFlags([]string{"-require-local-auth", "-addr", "127.0.0.1:9000", "-data", "d", "-idle-timeout", "2m", "-daemon", "-repl=false"})
	if err != nil {
		t.Fatalf("parse explicit flags: %v", err)
	}
	if !f.RequireLocalAuth || f.Addr != "127.0.0.1:9000" || f.DataDir != "d" || f.Idle != 2*time.Minute || !f.Daemon || f.Repl {
		t.Fatalf("explicit flags parsed wrong: %+v", f)
	}
	f, err = parseServeFlags([]string{"-require-local-auth=false"})
	if err != nil || f.RequireLocalAuth {
		t.Fatalf("-require-local-auth=false: %+v err=%v", f, err)
	}
	if _, err := parseServeFlags([]string{"extra"}); err != errServeExtraArgs {
		t.Fatalf("extra args error = %v, want errServeExtraArgs", err)
	}
}

func TestRunHostPassesRequireLocalAuth(t *testing.T) {
	for _, want := range []bool{false, true} {
		data := t.TempDir()
		t.Setenv(instanceRegistryDirEnv, t.TempDir())
		var got bool
		code := runHostWith(hostOptions{DataDir: data, RequireLocalAuth: want}, func(_ context.Context, cfg app.Config) error {
			got = cfg.RequireLocalAuth
			return nil
		})
		if code != 0 || got != want {
			t.Fatalf("RequireLocalAuth=%v: code=%d cfg.RequireLocalAuth=%v", want, code, got)
		}
	}
}

func TestDaemonServeArgsPassRequireLocalAuth(t *testing.T) {
	for _, want := range []bool{false, true} {
		args := daemonServeArgs("127.0.0.1:7777", "data-dir", 30*time.Minute, false, want)
		joined := strings.Join(args, " ")
		wantFlag := "-require-local-auth=" + strconv.FormatBool(want)
		if !strings.Contains(joined, wantFlag) {
			t.Fatalf("daemon args missing %s: %s", wantFlag, joined)
		}
		if !strings.Contains(joined, "-repl=false") || args[0] != "serve" {
			t.Fatalf("daemon args changed unexpectedly: %v", args)
		}
	}
}
