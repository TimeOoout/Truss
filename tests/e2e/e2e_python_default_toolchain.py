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
TRUSS = os.environ.get("TRUSS_TEST_BIN") or str(ROOT / "bin" / "truss.exe")
GO = os.environ.get("TRUSS_TEST_GO") or shutil.which("go") or str(ROOT / ".goSDK" / "go1.27.5" / "bin" / "go.exe")
BASE = ROOT / ".cache" / "e2e-py-default-toolchain"
if BASE.exists():
    shutil.rmtree(BASE)
BASE.mkdir(parents=True)
src = BASE / "src"
src.mkdir()
(src / "plugin.py").write_text('''from truss_sdk import Plugin, Tool, serve, read_file, write_file


def storage(data):
    write_file("plugin:data/default-e2e.txt", "toolchain-ok")
    return {"text": read_file("plugin:data/default-e2e.txt").decode("utf-8"), "echo": data}


serve(Plugin(name="e2e-py-default", tools=[Tool("Storage", storage)]))
''', encoding="utf-8")
shutil.copyfile(ROOT / "sdk" / "python" / "truss_sdk.py", src / "truss_sdk.py")
(src / "plugin.json").write_text(json.dumps({
    "name": "e2e-py-default", "version": "1.0.0", "publisher": "github.com/timeooout",
    "capabilities": {"requires": ["fs.read", "fs.write"]},
    "tools": [{"name": "Storage", "description": "storage", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}, "capabilities": []}],
}), encoding="utf-8")
res = subprocess.run([TRUSS, "build", "--target=python", "--go", GO, "--out", str(BASE / "out"), "--work", str(BASE / "work"), str(src)], capture_output=True, text=True, encoding="utf-8", errors="replace")
print(res.stdout)
print(res.stderr, flush=True)
if res.returncode != 0:
    sys.exit("python build failed")
zpath = next((BASE / "out").glob("*.zip"))

port = 17922
log = open(BASE / "server.log", "wb")
env = dict(os.environ)
env.pop("TRUSS_PYTHON", None)
# 去掉 WindowsApps 的 python 假别名，让 app 真的走自动下载路径（而不是 PATH 的 Microsoft Store alias）。
env["PATH"] = r"C:\Windows\System32;C:\Windows"
server = subprocess.Popen([TRUSS, "-addr", f"127.0.0.1:{port}", "-idle-timeout", "0"], cwd=str(ROOT), env=env, stdout=log, stderr=subprocess.STDOUT)
baseurl = f"http://127.0.0.1:{port}"


def request(method, path, body=None, token=None):
    req = urllib.request.Request(baseurl + path, data=body, method=method)
    if token:
        req.add_header("X-Truss-Token", token)
    if body is not None and not isinstance(body, (bytes, bytearray)):
        req.add_header("Content-Type", "application/json")
        req.data = json.dumps(body).encode()
    try:
        with urllib.request.urlopen(req, timeout=120) as resp:
            return resp.status, resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", "replace")


installed_id = None
try:
    for _ in range(150):
        try:
            code, _ = request("GET", "/healthz")
            if code == 200:
                break
        except Exception:
            pass
        time.sleep(0.2)
    else:
        sys.exit("server not ready")
    token = (ROOT / ".truss" / "admin.token").read_text(encoding="utf-8").strip()
    code, out = request("POST", "/v1/plugins/install", zpath.read_bytes(), token)
    print("install", code, out[:500], flush=True)
    if code != 200:
        sys.exit("install failed")
    try:
        installed = json.loads(out).get("installed", [])
        installed_id = installed[0]["id"] if installed else None
    except Exception:
        pass
    proj = BASE / "proj"
    (proj / "truss.project").mkdir(parents=True)
    (proj / "truss.project" / "project.json").write_text(json.dumps({
        "schemaVersion": "twc/v1", "name": "e2e-py-default", "description": "e2e python default toolchain smoke", "acceptance": ["ok"],
        "plugins": {"github.com/timeooout/e2e-py-default": {"version": "1.0.0"}},
    }), encoding="utf-8")
    (proj / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    (proj / "truss.project" / "workflows" / "default.json").write_text(json.dumps({
        "schemaVersion": "twc/v1",
        "nodes": [{"id": "py", "plugin": "github.com/timeooout/e2e-py-default", "tool": "Storage", "inputs": {"x": "hello"}}],
    }), encoding="utf-8")
    code, out = request("POST", "/v1/project/run", {"dir": str(proj)}, token)
    print("project run", code, out[:1500], flush=True)
    if code != 200 or "toolchain-ok" not in out:
        sys.exit("project run failed")
    managed = ROOT / ".truss" / ".toolchain" / "python" / "3.12.10" / "python.exe"
    print("managed python:", managed, "exists:", managed.exists(), flush=True)
    if not managed.exists():
        sys.exit("managed python missing")
    print("DEFAULT TOOLCHAIN E2E OK")
finally:
    if installed_id:
        try:
            code, out = request("DELETE", "/v1/plugins/" + installed_id, token=token)
            print("cleanup uninstall", code, out[:200], flush=True)
        except Exception as exc:
            print("cleanup failed", exc, flush=True)
    server.terminate()
    try:
        server.wait(timeout=10)
    except Exception:
        server.kill()
    log.close()
    print("server log tail:")
    print((BASE / "server.log").read_text(encoding="utf-8", errors="replace")[-2500:])
