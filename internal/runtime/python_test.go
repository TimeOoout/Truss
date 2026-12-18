// 本文件（python_test.go）：Python 脚本运行时（M11）的基本校验与（有解释器时）端到端调用测试。
//
// truss: v2.1.0-alpha
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
)

func TestNewPythonFromManifestValidation(t *testing.T) {
	m := &manifest.Manifest{Declared: manifest.Declared{Name: "p", Version: "1.0.0", Mode: manifest.ModeExec,
		Runtime: manifest.Runtime{Command: "plugin.py"}}}
	if _, err := NewPythonFromManifest(m); err == nil {
		t.Fatal("mode=exec 不应被 Python 运行时接受")
	}
	m.Declared.Mode = manifest.ModePython
	m.Declared.Runtime.Command = ""
	if _, err := NewPythonFromManifest(m); err == nil {
		t.Fatal("缺脚本名应报错")
	}
}

func TestPythonRuntimeCall(t *testing.T) {
	py := os.Getenv("TRUSS_PYTHON")
	if py == "" {
		if p, err := exec.LookPath("python"); err == nil {
			py = p
		} else if p, err := exec.LookPath("python3"); err == nil {
			py = p
		}
	}
	if py == "" {
		t.Skip("本机没有可用的 Python 解释器")
	}
	t.Setenv("TRUSS_PYTHON", py)
	dir := t.TempDir()
	// 用小型内联脚本验证协议（不依赖 truss_sdk.py 的复制路径）。
	script := `import json, os, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
TOKEN = os.environ.get("TRUSS_HOST_TOKEN", "")
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        self.send_response(200); self.end_headers()
    def do_POST(self):
        if self.headers.get("X-Truss-Token") != TOKEN:
            self.send_response(200); self.end_headers(); self.wfile.write(b'{"error":"token"}'); return
        n = int(self.headers.get("Content-Length", "0"))
        req = json.loads(self.rfile.read(n) or b"{}")
        out = {"echo": req.get("data")}
        body = json.dumps({"data": out}).encode()
        self.send_response(200); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
print("TRUSS_ADDR=%s:%d" % (srv.server_address[0], srv.server_address[1]), flush=True)
srv.serve_forever()
`
	if err := os.WriteFile(filepath.Join(dir, "plugin.py"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{Declared: manifest.Declared{Name: "py", Version: "1.0.0", Mode: manifest.ModePython,
		Runtime: manifest.Runtime{Command: "plugin.py"}}}
	rt, err := NewPythonFromManifest(m, WithWorkDir(dir, dir), WithToken("tok"), WithEnv("TRUSS_HOST_TOKEN=tok"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := rt.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = rt.Stop(ctx) }()
	out, err := rt.Call(ctx, "Echo", json.RawMessage(`{"hello":1}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	var got struct {
		Echo map[string]float64 `json:"echo"`
	}
	if err := json.Unmarshal(out, &got); err != nil || got.Echo["hello"] != 1 {
		t.Fatalf("Python 插件返回不对: %s (%v)", out, err)
	}
}
