#!/usr/bin/env python3
"""CI self-dogfood: build/install the repository Python plugins and run `truss run .`.

Requires `go` on PATH (CI setup-go) and bin/truss(.exe) built, or it will build it.
Uses a temporary data dir, free localhost port and temporary build output; cleans up the host process.
"""
import json
import os
import pathlib
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request

ROOT = next(
    parent
    for parent in pathlib.Path(__file__).resolve().parents
    if (parent / "truss.project").is_dir()
)


def exe_name():
    return "truss.exe" if os.name == "nt" else "truss"


def find_or_build_truss():
    exe = ROOT / "bin" / exe_name()
    if exe.exists():
        return exe
    exe.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(["go", "build", "-trimpath", "-ldflags", "-s -w", "-o", str(exe), "./cmd/truss"], cwd=ROOT, check=True)
    return exe


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def http_json(url, token=None, data=None, content_type="application/json"):
    headers = {}
    if token:
        headers["X-Truss-Token"] = token
    req = urllib.request.Request(url, data=data, headers=headers, method="POST" if data is not None else "GET")
    if data is not None:
        req.add_header("Content-Type", content_type)
    with urllib.request.urlopen(req, timeout=120) as r:
        return r.status, r.read().decode("utf-8", "replace")


def main():
    for stream in (sys.stdout, sys.stderr):
        try: stream.reconfigure(encoding="utf-8", errors="replace")
        except Exception: pass
    exe = find_or_build_truss()
    td = ROOT / ".cache" / ("pywf-selfcheck-" + str(os.getpid()))
    if td.exists(): shutil.rmtree(td, ignore_errors=True)
    data = td / "data"
    out = td / "build"
    data.mkdir(parents=True, exist_ok=True)
    out.mkdir(parents=True, exist_ok=True)
    if True:
        # 1. build the Python plugins declared by truss.project/project.json
        zip_paths = []
        for dirname in (
            "timeooout-dev-workflow",
            "timeooout-site-workflow",
            "timeooout-cr-ledger",
        ):
            source = ROOT / "truss-plugins" / dirname
            b = subprocess.run([str(exe), "build", "-target", "python", "-out", str(out), str(source)],
                               cwd=ROOT, capture_output=True, text=True, encoding="utf-8", errors="replace")
            print(b.stdout.strip()); print(b.stderr.strip(), file=sys.stderr)
            if b.returncode != 0:
                raise SystemExit("truss build --target=python failed for " + dirname)
            zip_path = out / (dirname + "-python.zip")
            if not zip_path.exists():
                raise SystemExit(zip_path.name + " not found: " + str(zip_path))
            zip_paths.append(zip_path)
        # 2. start host with isolated data + port
        port = free_port()
        host = subprocess.Popen([str(exe), "-addr", f"127.0.0.1:{port}", "-data", str(data)], cwd=ROOT,
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            token_path = data / "admin.token"
            ready = False
            for _ in range(100):
                try:
                    st, _ = http_json(f"http://127.0.0.1:{port}/healthz")
                    if st == 200 and token_path.exists() and token_path.read_text(encoding="utf-8").strip():
                        ready = True; break
                except Exception:
                    pass
                if host.poll() is not None:
                    break
                time.sleep(0.2)
            if not ready:
                host.terminate()
                raise SystemExit("host not ready")
            token = token_path.read_text(encoding="utf-8").strip()
            # 3. install every project plugin zip
            for zip_path in zip_paths:
                zip_bytes = zip_path.read_bytes()
                st, body = http_json(f"http://127.0.0.1:{port}/v1/plugins/install", token=token, data=zip_bytes, content_type="application/zip")
                print("install " + zip_path.name + ":", st, body[:300])
                if st != 200:
                    raise SystemExit("install failed for " + zip_path.name)
            # 4. run repo workflow through host
            r = subprocess.run([str(exe), "run", "-addr", f"127.0.0.1:{port}", "-data", str(data), "-workflow", "default", "."],
                               cwd=ROOT, capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=300)
            print(r.stdout[-8000:]); print(r.stderr[-2000:], file=sys.stderr)
            if r.returncode != 0:
                raise SystemExit("truss run . failed")
            for node in ["check", "test", "vet", "cross-build", "doc-sync"]:
                if ('"id": "%s"' % node) not in r.stdout:
                    raise SystemExit("workflow output missing node " + node)
            if r.stdout.count('"status": "ok"') < 5:
                raise SystemExit("not all 5 workflow nodes reported ok")
            print("PYTHON WORKFLOW SELF-CHECK OK")
            # 5. the dedicated CR flow uses the same isolated host and the new cr-ledger plugin
            cr = subprocess.run([str(exe), "run", "-addr", f"127.0.0.1:{port}", "-data", str(data), "-workflow", "cr", "."],
                                cwd=ROOT, capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=120)
            print(cr.stdout[-8000:]); print(cr.stderr[-2000:], file=sys.stderr)
            if cr.returncode != 0:
                raise SystemExit("truss run -workflow cr . failed")
            for node in ["project-check", "cr-render", "cr-check", "doc-sync"]:
                if ('"id": "%s"' % node) not in cr.stdout:
                    raise SystemExit("cr workflow output missing node " + node)
            if cr.stdout.count('"status": "ok"') < 4:
                raise SystemExit("not all 4 CR workflow nodes reported ok")
            print("CR WORKFLOW SELF-CHECK OK")
        finally:
            if host.poll() is None:
                host.terminate()
                try: host.wait(timeout=10)
                except Exception: host.kill()


if __name__ == "__main__":
    main()
