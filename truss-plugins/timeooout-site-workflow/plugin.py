"""Documentation-site workflow tools for the Truss page session."""

import os
import subprocess
import sys
from pathlib import Path

from truss_sdk import Plugin, Tool, serve

RUN_TIMEOUT_SECONDS = 900


def find_root(project_root=None):
    """Find the repository root: per-call projectRoot, host env, cwd, then installed plugin path."""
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


def site_python(root):
    """Prefer the repository docs venv; allow an explicit override for other layouts."""
    override = os.environ.get("TRUSS_SITE_PYTHON", "").strip()
    if override:
        return override
    for relative in (
        os.path.join(".venv", "Scripts", "python.exe"),
        os.path.join(".venv", "bin", "python"),
    ):
        candidate = os.path.join(root, relative)
        if os.path.isfile(candidate):
            return candidate
    return sys.executable


def run(args, root):
    env = dict(os.environ)
    env["TRUSS_SITE_ROOT"] = root
    env["PYTHONUTF8"] = "1"
    env["PYTHONIOENCODING"] = "utf-8"
    try:
        proc = subprocess.run(
            args,
            cwd=root,
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=RUN_TIMEOUT_SECONDS,
        )
    except subprocess.TimeoutExpired as exc:
        raise RuntimeError(
            "%s timed out after %ds" % (" ".join(args), RUN_TIMEOUT_SECONDS)
        ) from exc
    return {
        "ok": proc.returncode == 0,
        "exitCode": proc.returncode,
        "stdout": proc.stdout[-8000:],
        "stderr": proc.stderr[-8000:],
    }


def checked(result, name):
    if not result["ok"]:
        detail = (result.get("stderr") or result.get("stdout") or "").strip()
        raise RuntimeError(
            "%s failed (exit %s): %s" % (name, result["exitCode"], detail[:2000])
        )
    return result


def run_steps(root, steps):
    results = []
    for name, args in steps:
        result = checked(run(args, root), name)
        results.append({"name": name, **result})
    return results


def _project_root(data):
    return find_root(data.get("projectRoot") if isinstance(data, dict) else None)


def site_build(data):
    root = _project_root(data)
    python = site_python(root)
    plugin_dir = Path(__file__).resolve().parent
    steps = run_steps(
        root,
        [
            ("generate", [python, str(plugin_dir / "build_site.py")]),
            ("mkdocs-strict", [python, "-m", "mkdocs", "build", "--strict"]),
        ],
    )
    return {"ok": True, "steps": steps}


def site_check(data):
    root = _project_root(data)
    python = site_python(root)
    script = Path(__file__).resolve().with_name("check_site.py")
    return checked(run([python, str(script)], root), "site check")


if __name__ == "__main__":
    serve(
        Plugin(
            name="site-workflow",
            tools=[
                Tool("site-build", site_build),
                Tool("site-check", site_check),
            ],
        )
    )
