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
GO = os.environ.get("TRUSS_TEST_GO") or shutil.which("go") or str(ROOT / ".goSDK" / "go1.27.5" / "bin" / "go.exe")
BASE = ROOT / ".cache" / os.environ.get("TRUSS_E2E_VENV_DIR", "e2e-py-venv-run8")
UV = os.environ.get("TRUSS_TEST_UV", "").strip()
if UV:
    # 显式指定真实 uv 二进制：服务端继承该环境，走 uv pip install/check 路径。
    os.environ["TRUSS_UV"] = UV
    print("uv mode:", UV, flush=True)
if BASE.exists():
    shutil.rmtree(BASE)
BASE.mkdir(parents=True)

wheel = BASE / "demo_pkg-1.0.0-py3-none-any.whl"
with zipfile.ZipFile(wheel, "w", zipfile.ZIP_DEFLATED) as z:
    z.writestr("demo_pkg/__init__.py", 'VALUE = "wheel-ok"\n')
    z.writestr("demo_pkg-1.0.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: demo-pkg\nVersion: 1.0.0\n")
    z.writestr("demo_pkg-1.0.0.dist-info/WHEEL", "Wheel-Version: 1.0\nGenerator: handmade\nRoot-Is-Purelib: true\nTag: py3-none-any\n")
    z.writestr("demo_pkg-1.0.0.dist-info/RECORD", "demo_pkg/__init__.py,,\ndemo_pkg-1.0.0.dist-info/METADATA,,\ndemo_pkg-1.0.0.dist-info/WHEEL,,\ndemo_pkg-1.0.0.dist-info/RECORD,,\n")

src = BASE / "src"
src.mkdir()
(src / "plugin.py").write_text('''import demo_pkg
from truss_sdk import Plugin, Tool, serve

def value(data):
    return {"value": demo_pkg.VALUE, "echo": data}

serve(Plugin(name="e2e-py-venv", tools=[Tool("Value", value)]))
''', encoding="utf-8")
shutil.copyfile(ROOT / "sdk" / "python" / "truss_sdk.py", src / "truss_sdk.py")
(src / "plugin.json").write_text(json.dumps({
    "name": "e2e-py-venv", "version": "1.0.0", "publisher": "github.com/timeooout",
    "python": {"requiresPython": ">=3.12,<4", "dependencies": [wheel.as_posix()]},
    "tools": [{"name": "Value", "description": "value", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}, "capabilities": []}],
}), encoding="utf-8")
print("build...", flush=True)
res = subprocess.run([TRUSS, "build", "--target=python", "--go", GO, "--out", str(BASE / "out"), "--work", str(BASE / "work"), str(src)], capture_output=True, text=True, encoding="utf-8", errors="replace")
print(res.stdout)
print(res.stderr, flush=True)
if res.returncode != 0:
    sys.exit("python build failed")
zpath = next((BASE / "out").glob("*.zip"))

port = 17923
data = BASE / "data"
log = open(BASE / "server.log", "wb")
run_cwd = pathlib.Path(tempfile.gettempdir()) / "truss-e2e-py-venv-run"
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
        with urllib.request.urlopen(req, timeout=180) as resp:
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
    code, out = request("GET", "/v1/plugins/status", token=token)
    print("status", code, out[:2000], flush=True)
    proj = BASE / "proj"
    (proj / "truss.project").mkdir(parents=True)
    (proj / "truss.project" / "project.json").write_text(json.dumps({
        "schemaVersion": "twc/v1", "name": "e2e-py-venv", "description": "e2e python venv smoke", "acceptance": ["ok"],
        "plugins": {"github.com/timeooout/e2e-py-venv": {"version": "1.0.0"}},
    }), encoding="utf-8")
    (proj / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    (proj / "truss.project" / "workflows" / "default.json").write_text(json.dumps({
        "schemaVersion": "twc/v1",
        "nodes": [{"id": "py", "plugin": "github.com/timeooout/e2e-py-venv", "tool": "Value", "inputs": {"x": "hello"}}],
    }), encoding="utf-8")
    code, out = request("POST", "/v1/project/run", {"dir": str(proj)}, token)
    print("project run", code, out[:1500], flush=True)
    if code != 200 or "wheel-ok" not in out:
        sys.exit("project run failed")
    venv = data / ".venv" / "e2e-py-venv-1.0.0"
    print("venv exists:", venv.exists(), "python:", (venv / "Scripts" / "python.exe").exists(), flush=True)
    if not (venv / "Scripts" / "python.exe").exists():
        sys.exit("venv missing")
    print("PY VENV E2E OK" + (" (uv)" if UV else " (pip)"))
finally:
    server.terminate()
    try:
        server.wait(timeout=10)
    except Exception:
        server.kill()
    log.close()
    print("server log tail:")
    print((BASE / "server.log").read_text(encoding="utf-8", errors="replace")[-3000:])
