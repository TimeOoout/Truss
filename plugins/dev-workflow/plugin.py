"""Truss repository dev-workflow as a Python plugin (M30 self-dogfood)."""
import os
import subprocess
from truss_sdk import Plugin, Tool, serve


def find_root():
    cur = os.getcwd()
    while True:
        if os.path.isdir(os.path.join(cur, "truss.project")):
            return cur
        parent = os.path.dirname(cur)
        if parent == cur:
            return os.getcwd()
        cur = parent


def run(args, env_extra=None):
    env = dict(os.environ)
    if env_extra:
        env.update(env_extra)
    p = subprocess.run(args, cwd=find_root(), env=env, capture_output=True, text=True)
    return {
        "ok": p.returncode == 0,
        "exitCode": p.returncode,
        "stdout": p.stdout[-8000:],
        "stderr": p.stderr[-8000:],
    }


def project_check(_data):
    res = run(["go", "run", "./cmd/truss", "project", "check", find_root()])
    if res["exitCode"] != 0:
        raise RuntimeError("project check failed: " + res["stderr"] + res["stdout"])
    return {"ok": True, "detail": res["stdout"]}


def go_test(_data):
    return run(["go", "test", "./..."])


def go_vet(_data):
    return run(["go", "vet", "./..."])


def cross_build(_data):
    return run(["go", "build", "./..."], {"GOOS": "linux", "GOARCH": "amd64"})


def doc_sync(_data):
    return run(["go", "test", "./internal/repocheck"])


serve(Plugin(name="dev-workflow", tools=[
    Tool("project-check", project_check),
    Tool("go-test", go_test),
    Tool("go-vet", go_vet),
    Tool("cross-build", cross_build),
    Tool("doc-sync", doc_sync),
]))