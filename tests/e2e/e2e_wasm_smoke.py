import json
import os
import pathlib
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
GO = os.environ.get("TRUSS_TEST_GO") or shutil.which("go") or str(ROOT / ".goSDK" / "go1.27.5" / "bin" / "go.exe")
TRUSS = os.environ.get("TRUSS_TEST_BIN") or str(ROOT / "bin" / "truss.exe")
BASE = ROOT / ".cache" / "e2e-wasm-smoke"
if BASE.exists():
    shutil.rmtree(BASE)
BASE.mkdir(parents=True)
plugin = BASE / "plugin"
plugin.mkdir()


def write(path, text):
    path.write_text(text, encoding="utf-8")


write(plugin / "go.mod", "module e2ewasm\n\ngo 1.27\n\nrequire github.com/TimeOoout/truss v0.0.0\n\nreplace github.com/TimeOoout/truss => " + str(ROOT).replace("\\", "/") + "\n")
write(plugin / "plugin.json", json.dumps({
    "name": "e2e-wasm", "version": "1.0.0", "publisher": "github.com/timeooout",
    "tools": [{"name": "Echo", "description": "echo", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}, "capabilities": []}],
}))
write(plugin / "main.go", '''package main

import (
	"context"
	"encoding/json"
	"github.com/TimeOoout/truss/sdk"
)

func main() {
	sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{{Name: "Echo", Run: func(_ context.Context, in []byte) ([]byte, error) {
		var v any
		_ = json.Unmarshal(in, &v)
		return json.Marshal(map[string]any{"echo": v, "from": "wasm"})
	}}}})
}
''')
print("build...", flush=True)
res = subprocess.run([TRUSS, "build", "--target=wasm", "--go", GO, "--out", str(BASE / "out"), "--work", str(BASE / "work"), str(plugin)], capture_output=True, text=True, encoding="utf-8", errors="replace")
print(res.stdout)
print(res.stderr, flush=True)
if res.returncode != 0:
    sys.exit("build failed")
zips = list((BASE / "out").glob("*.zip"))
if not zips:
    sys.exit("no zip")
zpath = zips[0]
print("zip:", zpath, zpath.stat().st_size, flush=True)

port = 17919
data = BASE / "data"
log = open(BASE / "server.log", "wb")
server = subprocess.Popen([TRUSS, "-addr", f"127.0.0.1:{port}", "-data", str(data), "-idle-timeout", "0"], cwd=str(BASE), stdout=log, stderr=subprocess.STDOUT)
baseurl = f"http://127.0.0.1:{port}"


def request(method, path, body=None, token=None):
    req = urllib.request.Request(baseurl + path, data=body, method=method)
    if token:
        req.add_header("X-Truss-Token", token)
    if body is not None and not isinstance(body, (bytes, bytearray)):
        req.add_header("Content-Type", "application/json")
        req.data = json.dumps(body).encode()
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return resp.status, resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", "replace")


try:
    token_file = data / "admin.token"
    for _ in range(100):
        if token_file.exists() and token_file.stat().st_size > 0:
            try:
                code, _ = request("GET", "/healthz")
                if code == 200:
                    break
            except Exception:
                pass
        time.sleep(0.2)
    else:
        sys.exit("server not ready")
    token = token_file.read_text(encoding="utf-8").strip()
    print("server ready", flush=True)
    code, out = request("POST", "/v1/plugins/install", zpath.read_bytes(), token)
    print("install", code, out[:400], flush=True)
    if code != 200:
        sys.exit("install failed")
    proj = BASE / "proj"
    (proj / "truss.project").mkdir(parents=True)
    write(proj / "truss.project" / "project.json", json.dumps({
        "schemaVersion": "twc/v1", "name": "e2e", "description": "e2e wasm smoke", "acceptance": ["ok"],
        "plugins": {"github.com/timeooout/e2e-wasm": {"version": "1.0.0"}},
    }))
    (proj / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    write(proj / "truss.project" / "workflows" / "default.json", json.dumps({
        "schemaVersion": "twc/v1",
        "nodes": [{"id": "echo", "plugin": "github.com/timeooout/e2e-wasm", "tool": "Echo", "inputs": {"x": "hello"}}],
    }))
    code, out = request("POST", "/v1/project/run", {"dir": str(proj)}, token)
    print("project run", code, out[:1200], flush=True)
    if code != 200 or "hello" not in out:
        sys.exit("project run failed")
    print("E2E OK")
finally:
    server.terminate()
    try:
        server.wait(timeout=10)
    except Exception:
        server.kill()
    log.close()
    print("server log tail:")
    print((BASE / "server.log").read_text(encoding="utf-8", errors="replace")[-2000:])
