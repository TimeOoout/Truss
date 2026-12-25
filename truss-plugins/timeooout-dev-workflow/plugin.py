"""Truss repository dev-workflow as a Python plugin (M30 self-dogfood)."""
import os
import subprocess
from truss_sdk import Plugin, Tool, serve


def find_root(project_root=None):
    """Find the project root: per-call projectRoot, host env, cwd, then plugin path."""
    for candidate in (project_root, os.environ.get("TRUSS_PROJECT_ROOT", "").strip()):
        if candidate and os.path.isdir(os.path.join(candidate, "truss.project")):
            return os.path.abspath(candidate)
    for start in (os.getcwd(), os.path.dirname(os.path.abspath(__file__))):
        cur = os.path.abspath(start)
        while True:
            if os.path.isdir(os.path.join(cur, "truss.project")):
                return cur
            parent = os.path.dirname(cur)
            if parent == cur:
                break
            cur = parent
    return os.getcwd()


def _project_root(data):
    return data.get("projectRoot") if isinstance(data, dict) else None


def run(args, env_extra=None, project_root=None):
    env = dict(os.environ)
    if env_extra:
        env.update(env_extra)
    p = subprocess.run(args, cwd=find_root(project_root), env=env, capture_output=True, text=True)
    return {
        "ok": p.returncode == 0,
        "exitCode": p.returncode,
        "stdout": p.stdout[-8000:],
        "stderr": p.stderr[-8000:],
    }


def checked(res, name):
    if not res["ok"]:
        raise RuntimeError(name + " failed: " + (res.get("stderr") or res.get("stdout") or "")[:2000])
    return res


def project_check(data):
    root = _project_root(data)
    return checked(run(["go", "run", "./cmd/truss", "project", "check", find_root(root)], project_root=root), "project check")


def go_test(data):
    return checked(run(["go", "test", "./..."], project_root=_project_root(data)), "go test")


def go_vet(data):
    return checked(run(["go", "vet", "./..."], project_root=_project_root(data)), "go vet")


def cross_build(data):
    return checked(run(["go", "build", "./..."], {"GOOS": "linux", "GOARCH": "amd64"}, project_root=_project_root(data)), "cross build")


def doc_sync(data):
    return checked(run(["go", "test", "./internal/support/repocheck"], project_root=_project_root(data)), "doc-sync")


if __name__ == "__main__":
    serve(Plugin(name="dev-workflow", tools=[
        Tool("project-check", project_check),
        Tool("go-test", go_test),
        Tool("go-vet", go_vet),
        Tool("cross-build", cross_build),
        Tool("doc-sync", doc_sync),
    ]))
