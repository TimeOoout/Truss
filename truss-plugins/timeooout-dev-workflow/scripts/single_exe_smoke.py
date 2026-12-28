#!/usr/bin/env python3
"""Release smoke: build truss, copy ONLY the exe into a clean temp dir, then bootstrap a project.

Checks (no repo/templates/network needed by the copied exe):
  help -> quickstart/new project -> project check -> roadmap check
  -> start host -> run -workflow default . -> run list.
Run from anywhere; a repo checkout + Go toolchain is only needed to build the exe.
"""
import os
import pathlib
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request


def repo_root():
    here = pathlib.Path(__file__).resolve()
    for parent in here.parents:
        if (parent / "truss.project" / "project.json").is_file():
            return parent
    raise SystemExit("cannot locate Truss repository root")


def make_temp_dir(prefix):
    """Create a temp directory that child builds can write to as well.

    tempfile.mkdtemp uses mode 0o700. On Windows builds of CPython that yields
    a protected DACL that confined child processes may be unable to enter
    (observed under the DSH sandbox: ``go build -o`` inside it failed with
    Access is denied). Windows relies on the inherited ACL of the temp root,
    so create with the default mode there; keep 0o700 on POSIX.
    """
    if os.name != "nt":
        return pathlib.Path(tempfile.mkdtemp(prefix=prefix))
    base = pathlib.Path(tempfile.gettempdir())
    for _ in range(100):
        path = base / (prefix + secrets.token_hex(8))
        try:
            os.mkdir(path)
        except FileExistsError:
            continue
        return path
    raise SystemExit("cannot create temporary directory under %s" % base)


def run(cmd, cwd, env=None, timeout=180):
    proc = subprocess.run(
        cmd, cwd=str(cwd), env=env, text=True, encoding="utf-8", errors="replace",
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=timeout,
    )
    if proc.returncode != 0:
        sys.stderr.write(proc.stdout)
        raise SystemExit("command failed (%s): %s" % (proc.returncode, " ".join(map(str, cmd))))
    return proc.stdout


def free_port():
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
    sock.close()
    return port


def wait_health(port, timeout=20):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        try:
            with urllib.request.urlopen("http://127.0.0.1:%d/healthz" % port, timeout=1) as resp:
                if resp.status == 200:
                    return
        except Exception as exc:  # noqa: BLE001 - retry until timeout
            last = exc
        time.sleep(0.25)
    raise SystemExit("host health check timed out: %s" % last)


def main():
    root = repo_root()
    exe_name = "truss.exe" if os.name == "nt" else "truss"
    build_dir = make_temp_dir("truss-smoke-build-")
    clean = make_temp_dir("truss-single-exe-smoke-")
    host = None
    try:
        built = build_dir / exe_name
        subprocess.run(
            ["go", "build", "-trimpath", "-ldflags", "-s -w", "-o", str(built), "./cmd/truss"],
            cwd=str(root), check=True,
        )
        # The clean directory contains ONLY the single executable.
        exe = clean / exe_name
        shutil.copy2(built, exe)
        env = dict(os.environ)
        env["PATH"] = str(clean) + os.pathsep + env.get("PATH", "")
        run([str(exe), "help"], clean, env)
        out = run([str(exe), "quickstart", "demo"], clean, env)
        if "下一步" not in out:
            raise SystemExit("quickstart did not print next steps")
        run([str(exe), "docs", "quickstart"], clean, env)
        if "规则: P-026" not in run([str(exe), "explain", "P-026"], clean, env):
            raise SystemExit("explain did not format P-026")
        run([str(exe), "new", "workspace", "wsdemo"], clean, env)
        run([str(exe), "workspace", "check", "wsdemo"], clean, env)
        demo = clean / "demo"
        run([str(exe), "project", "check", "."], demo, env)
        run([str(exe), "roadmap", "check", "."], demo, env)
        archive = clean / "demo.truss-template.zip"
        run([str(exe), "template", "export", "-o", str(archive), "demo"], clean, env)
        run([str(exe), "new", "project", "--template", str(archive), "demo-copy"], clean, env)
        run([str(exe), "project", "check", "."], clean / "demo-copy", env)
        # Only builtin default workflow (project-check) is run: no Go/Python source required.
        port = free_port()
        data = clean / "host-data"
        log_path = clean / "host.log"
        log = open(log_path, "w", encoding="utf-8")
        host = subprocess.Popen(
            [str(exe), "-addr", "127.0.0.1:%d" % port, "-data", str(data)],
            cwd=str(demo), env=env, stdout=log, stderr=subprocess.STDOUT,
        )
        try:
            wait_health(port)
            run([str(exe), "plugin", "install", "--builtin", "dev-workflow",
                 "-addr", "127.0.0.1:%d" % port, "-data", str(data)], demo, env)
            run([str(exe), "plugin", "list", "-addr", "127.0.0.1:%d" % port, "-data", str(data)], demo, env)
            run([str(exe), "run", "-addr", "127.0.0.1:%d" % port, "-data", str(data),
                 "-workflow", "default", "."], demo, env)
            run([str(exe), "run", "list", "-addr", "127.0.0.1:%d" % port, "-data", str(data)],
                demo, env)
            # M33: interactive REPL in the same terminal (forced here because stdin is a pipe).
            rport = free_port()
            repl = subprocess.run(
                [str(exe), "-repl=true", "-addr", "127.0.0.1:%d" % rport,
                 "-data", str(clean / "repl-data")],
                cwd=str(demo), env=env, input="help\nquit\n", text=True,
                encoding="utf-8", errors="replace", stdout=subprocess.PIPE,
                stderr=subprocess.PIPE, timeout=30,
            )
            if repl.returncode != 0 or "truss>" not in repl.stdout:
                raise SystemExit("repl smoke failed: rc=%s out=%r err=%r" % (
                    repl.returncode, repl.stdout[-500:], repl.stderr[-500:]))
            # M33: daemon host + stop (separate addr/data).
            dport = free_port()
            ddata = clean / "daemon-data"
            run([str(exe), "serve", "-daemon", "-addr", "127.0.0.1:%d" % dport,
                 "-data", str(ddata)], clean, env)
            run([str(exe), "stop", "-data", str(ddata)], clean, env)
        finally:
            log.close()
            if host is not None and host.poll() is None:
                host.terminate()
                try:
                    host.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    host.kill()
        print("SINGLE EXE SMOKE OK:", clean)
    finally:
        if host is not None and host.poll() is None:
            host.kill()
        shutil.rmtree(build_dir, ignore_errors=True)
        shutil.rmtree(clean, ignore_errors=True)


if __name__ == "__main__":
    main()
