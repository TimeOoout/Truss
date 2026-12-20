import os
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
TRUSS = os.environ.get("TRUSS_TEST_BIN") or str(ROOT / "bin" / "truss.exe")
BASE = ROOT / ".cache" / "e2e-py-smoke"
if BASE.exists():
    shutil.rmtree(BASE)
BASE.mkdir(parents=True)

plugin_py = '''from truss_sdk import Plugin, Tool, serve, config, data_dir, read_file, write_file, stat, list_dir


def echo(data):
    return {"echo": data, "from": "python"}


def storage(data):
    write_file("plugin:data/e2e-py.txt", "hello-py")
    text = read_file("plugin:data/e2e-py.txt").decode("utf-8")
    return {
        "text": text,
        "stat": stat("plugin:data/e2e-py.txt"),
        "list": list_dir("plugin:data"),
        "data_dir_set": bool(data_dir()),
        "config": config(),
    }


serve(Plugin(name="e2e-py", tools=[Tool("Echo", echo), Tool("Storage", storage)]))
'''
manifest = {
    "apiVersion": "truss/v1",
    "declared": {
        "name": "e2e-py", "version": "1.0.0", "publisher": "github.com/timeooout",
        "mode": "python", "sdk": True,
        "dependencies": {},
        "capabilities": {"requires": ["fs.read", "fs.write", "fs.stat", "fs.list"]},
        "tools": [
            {"name": "Echo", "description": "echo", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}, "capabilities": []},
            {"name": "Storage", "description": "storage", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}, "capabilities": []},
        ],
        "runtime": {"command": "plugin.py", "health": {"type": ""}},
        "metadata": {},
    },
}
zpath = BASE / "e2e-py.zip"
with zipfile.ZipFile(zpath, "w", zipfile.ZIP_DEFLATED) as z:
    z.writestr("manifest.json", json.dumps(manifest))
    z.writestr("plugin.py", plugin_py)
    z.write(ROOT / "sdk" / "python" / "truss_sdk.py", "truss_sdk.py")
print("zip built", zpath.stat().st_size, flush=True)

port = 17920
data = BASE / "data"
log = open(BASE / "server.log", "wb")
run_cwd = pathlib.Path(tempfile.gettempdir()) / "truss-e2e-py-run"
if run_cwd.exists():
    shutil.rmtree(run_cwd)
run_cwd.mkdir()
server = subprocess.Popen([TRUSS, "-addr", f"127.0.0.1:{port}", "-data", str(data), "-idle-timeout", "0"], cwd=str(run_cwd), stdout=log, stderr=subprocess.STDOUT)
baseurl = f"http://127.0.0.1:{port}"


def request(method, path, body=None, token=None):
    req = urllib.request.Request(baseurl + path, data=body, method=method)
    if token:
        req.add_header("X-Truss-Token", token)
    if body is not None and not isinstance(body, (bytes, bytearray)):
        req.add_header("Content-Type", "application/json")
        req.data = json.dumps(body).encode()
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            return resp.status, resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", "replace")


try:
    token_file = data / "admin.token"
    for _ in range(150):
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
    code, out = request("POST", "/v1/plugins/install", zpath.read_bytes(), token)
    print("install", code, out[:500], flush=True)
    if code != 200:
        sys.exit("install failed")
    proj = BASE / "proj"
    (proj / "truss.project").mkdir(parents=True)
    (proj / "truss.project" / "project.json").write_text(json.dumps({
        "schemaVersion": "twc/v1", "name": "e2e-py", "description": "e2e python smoke", "acceptance": ["ok"],
        "plugins": {"github.com/timeooout/e2e-py": {"version": "1.0.0"}},
        "permissions": ["fs.read", "fs.write", "fs.stat", "fs.list"],
    }), encoding="utf-8")
    (proj / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    (proj / "truss.project" / "workflows" / "default.json").write_text(json.dumps({
        "schemaVersion": "twc/v1",
        "nodes": [{"id": "py", "plugin": "github.com/timeooout/e2e-py", "tool": "Storage", "inputs": {"x": "hello"}}],
    }), encoding="utf-8")
    code, out = request("POST", "/v1/project/run", {"dir": str(proj)}, token)
    print("project run", code, out[:1500], flush=True)
    if code != 200 or "hello-py" not in out:
        sys.exit("project run failed")
    print("PY E2E OK")
finally:
    server.terminate()
    try:
        server.wait(timeout=10)
    except Exception:
        server.kill()
    log.close()
    print("server log tail:")
    print((BASE / "server.log").read_text(encoding="utf-8", errors="replace")[-2500:])
