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
BASE = ROOT / ".cache" / "e2e-template-workflow"


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


if BASE.exists():
    shutil.rmtree(BASE, ignore_errors=True)
BASE.mkdir(parents=True)
proj = BASE / "demo-proj"
proj.mkdir()
write(proj / "go.mod", "module tmpdemo\n\ngo 1.27\n")
write(proj / "main.go", 'package main\n\nfunc main() { println("hi") }\n')
write(proj / "bad.go", 'package main\nfunc F(){println("x")}\n')

r = subprocess.run([TRUSS, "project", "init", str(proj)], capture_output=True, text=True, encoding="utf-8", errors="replace")
print(r.stdout, r.stderr, flush=True)
if r.returncode != 0:
    sys.exit("init failed")
r = subprocess.run([TRUSS, "project", "check", str(proj)], capture_output=True, text=True, encoding="utf-8", errors="replace")
print(r.stdout, r.stderr, flush=True)
if r.returncode != 0:
    sys.exit("check failed")

port = 17924
data = BASE / "data"
log = open(BASE / "server.log", "wb")
server = subprocess.Popen([TRUSS, "-addr", f"127.0.0.1:{port}", "-data", str(data), "-idle-timeout", "0"], cwd=str(proj), stdout=log, stderr=subprocess.STDOUT)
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
    code, out = request("POST", "/v1/project/run", {"dir": str(proj)}, token)
    print("project run", code, out[:2000], flush=True)
    if code != 200 or '"builtin": "fix"' in out:
        sys.exit("template run failed")
    formatted = (proj / "bad.go").read_text(encoding="utf-8")
    if "func F() {" not in formatted:
        sys.exit("fix did not format bad.go: " + repr(formatted))
    print("TEMPLATE WORKFLOW E2E OK")
finally:
    server.terminate()
    try:
        server.wait(timeout=10)
    except Exception:
        server.kill()
    log.close()
    print("server log tail:")
    print((BASE / "server.log").read_text(encoding="utf-8", errors="replace")[-2500:])
